package ledger

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"futebas/gateway/internal/auth"
	"futebas/gateway/internal/token"
)

type pgEnv struct {
	pool    *pgxpool.Pool
	handler http.Handler
	tokens  *token.Manager
	users   map[string]string
	teamA   string
	teamB   string
}

func newPgEnv(t *testing.T) *pgEnv {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL ausente; pulando teste de integração SQL real")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("pgxpool: %v", err)
	}
	if _, err := pool.Exec(ctx, auth.MigrationSQL); err != nil {
		t.Fatalf("migration auth: %v", err)
	}
	if _, err := pool.Exec(ctx, pgTestDDL); err != nil {
		t.Fatalf("ddl ledger de teste: %v", err)
	}
	if _, err := pool.Exec(ctx, pgTestVenueDDL); err != nil {
		t.Fatalf("ddl venue de teste: %v", err)
	}

	e := &pgEnv{pool: pool, users: make(map[string]string)}
	for _, key := range []string{"treasA", "presA", "membA", "outA", "treasB"} {
		var id string
		err := pool.QueryRow(ctx, `INSERT INTO users (email, name, provider) VALUES (gen_random_uuid()::text || '@test.local', $1, 'email') RETURNING id`, key).Scan(&id)
		if err != nil {
			t.Fatalf("inserir user %s: %v", key, err)
		}
		e.users[key] = id
	}

	e.teamA = e.insertTeam(ctx, t, e.users["treasA"], "presA", RolePresidente)
	e.teamB = e.insertTeam(ctx, t, e.users["treasB"], "", "")
	e.insertMembership(ctx, t, e.teamA, e.users["membA"], RoleMembro)
	e.insertMembership(ctx, t, e.teamB, e.users["treasA"], RoleTesoureira) // treasA também é membra de B (para teste de 404 de sub-recurso)

	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer ccancel()
		_, _ = pool.Exec(cctx, `DELETE FROM teams WHERE id IN ($1, $2)`, e.teamA, e.teamB)
		for _, id := range e.users {
			_, _ = pool.Exec(cctx, `DELETE FROM users WHERE id = $1`, id)
		}
		pool.Close()
	})

	tokens, err := token.NewManager("0123456789abcdef0123456789abcdef", "pg-test-iss", "pg-test-aud")
	if err != nil {
		t.Fatal(err)
	}
	e.tokens = tokens
	mux := http.NewServeMux()
	RegisterRoutes(mux, NewHandler(NewService(NewPgRepository(pool))))
	e.handler = auth.NewHandler(nil, tokens, "").AuthMiddleware(mux)
	return e
}

func (e *pgEnv) insertTeam(ctx context.Context, t *testing.T, creatorID, roleUser, role string) string {
	t.Helper()
	var teamID string
	err := e.pool.QueryRow(ctx, `INSERT INTO teams (name, kind, rent_amount_cents, invite_code, created_by)
VALUES ('Racha Teste', 'racha_ancora', 20000, gen_random_uuid()::text, $1) RETURNING id`, creatorID).Scan(&teamID)
	if err != nil {
		t.Fatalf("inserir team: %v", err)
	}
	e.insertMembership(ctx, t, teamID, creatorID, RoleTesoureira)
	if roleUser != "" {
		uid := e.users[roleUser]
		if role == "" {
			role = RolePresidente
		}
		e.insertMembership(ctx, t, teamID, uid, role)
	}
	return teamID
}

func (e *pgEnv) insertMembership(ctx context.Context, t *testing.T, teamID, userID, role string) {
	t.Helper()
	_, err := e.pool.Exec(ctx, `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, teamID, userID, role)
	if err != nil {
		t.Fatalf("inserir membership: %v", err)
	}
}

func (e *pgEnv) insertGame(ctx context.Context, t *testing.T, teamID string, rentCents int64) string {
	t.Helper()
	var id string
	err := e.pool.QueryRow(ctx, `INSERT INTO game_sessions (team_id, starts_at, closes_at, rent_amount_cents, created_by)
VALUES ($1, now() + interval '5 days', now() + interval '3 days', $2, $3) RETURNING id`, teamID, rentCents, e.users["treasA"]).Scan(&id)
	if err != nil {
		t.Fatalf("inserir game: %v", err)
	}
	return id
}

func (e *pgEnv) insertGuestRSVP(ctx context.Context, t *testing.T, gameID, guestName, status string) string {
	t.Helper()
	var id string
	err := e.pool.QueryRow(ctx, `INSERT INTO game_rsvps (game_id, guest_name, status) VALUES ($1, $2, $3) RETURNING id`, gameID, guestName, status).Scan(&id)
	if err != nil {
		t.Fatalf("inserir rsvp: %v", err)
	}
	return id
}

func (e *pgEnv) do(userKey, method, path string, body *string) (int, []byte) {
	req := httptest.NewRequest(method, path, strings.NewReader(derefStr(body)))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if userKey != "" {
		pair, err := e.tokens.IssuePair(e.users[userKey], "t@t.local", "T")
		if err != nil {
			panic(err)
		}
		req.Header.Set("Authorization", "Bearer "+pair.AccessToken)
	}
	rr := httptest.NewRecorder()
	e.handler.ServeHTTP(rr, req)
	return rr.Code, rr.Body.Bytes()
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
