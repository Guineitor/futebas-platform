package tasks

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
	users   map[string]string
	tokens  map[string]string
	teamA   string
	teamB   string
	gameA   string
	gameB   string
}

func newPgEnv(t *testing.T) *pgEnv {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL ausente; pulando integração SQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("pgxpool: %v", err)
	}
	for _, path := range []string{"../auth/migrations/001_init.sql", "../team/migrations/002_mvp_slice.sql"} {
		ddl, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("ler migration %s: %v", path, err)
		}
		if _, err := pool.Exec(ctx, string(ddl)); err != nil {
			t.Fatalf("aplicar migration %s: %v", path, err)
		}
	}

	e := &pgEnv{pool: pool, users: map[string]string{}, tokens: map[string]string{}}
	names := map[string]string{
		"pres": "Presidente PG", "treas": "Tesoureira PG", "member": "Membra PG",
		"noname": "", "userB": "Pessoa Time B", "outside": "Visitante Fora",
	}
	for key, name := range names {
		var id string
		err := pool.QueryRow(ctx, `INSERT INTO users (email, name, provider)
			VALUES (gen_random_uuid()::text || '@pg.local', $1, 'email') RETURNING id`, name).Scan(&id)
		if err != nil {
			t.Fatalf("seed user %s: %v", key, err)
		}
		e.users[key] = id
	}
	e.teamA = e.insertTeam(ctx, t, e.users["pres"])
	e.teamB = e.insertTeam(ctx, t, e.users["userB"])
	for key, role := range map[string]string{"pres": "presidente", "treas": "tesoureira", "member": "membro", "noname": "membro"} {
		uid := e.users[key]
		e.insertMembership(ctx, t, e.teamA, uid, role)
	}
	e.insertMembership(ctx, t, e.teamB, e.users["userB"], "presidente")
	e.gameA = e.insertGame(ctx, t, e.teamA, e.users["pres"])
	e.gameB = e.insertGame(ctx, t, e.teamB, e.users["userB"])

	tm, err := token.NewManager("0123456789abcdef0123456789abcdef", "pg-iss", "pg-aud")
	if err != nil {
		t.Fatal(err)
	}
	for key, userID := range e.users {
		pair, err := tm.IssuePair(userID, "u@pg.local", key)
		if err != nil {
			t.Fatal(err)
		}
		e.tokens[key] = pair.AccessToken
	}
	mux := http.NewServeMux()
	RegisterRoutes(mux, NewHandler(NewPgRepository(pool)))
	e.handler = auth.NewHandler(nil, tm, "").AuthMiddleware(mux)

	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer ccancel()
		_, _ = pool.Exec(cctx, `DELETE FROM teams WHERE id IN ($1, $2)`, e.teamA, e.teamB)
		for _, id := range e.users {
			_, _ = pool.Exec(cctx, `DELETE FROM users WHERE id = $1`, id)
		}
		pool.Close()
	})
	return e
}

func (e *pgEnv) insertTeam(ctx context.Context, t *testing.T, creator string) string {
	t.Helper()
	var id string
	err := e.pool.QueryRow(ctx, `INSERT INTO teams (name, kind, invite_code, created_by)
		VALUES ('Racha Tasks PG', 'racha_ancora', gen_random_uuid()::text, $1) RETURNING id`, creator).Scan(&id)
	if err != nil {
		t.Fatalf("insert team: %v", err)
	}
	return id
}

func (e *pgEnv) insertMembership(ctx context.Context, t *testing.T, teamID, userID, role string) {
	t.Helper()
	if _, err := e.pool.Exec(ctx, `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, $3)`, teamID, userID, role); err != nil {
		t.Fatalf("insert membership: %v", err)
	}
}

func (e *pgEnv) insertGame(ctx context.Context, t *testing.T, teamID, creator string) string {
	t.Helper()
	var id string
	err := e.pool.QueryRow(ctx, `INSERT INTO game_sessions (team_id, starts_at, closes_at, rent_amount_cents, created_by)
		VALUES ($1, '2027-02-03T01:30:00Z'::timestamptz, '2027-02-01T01:30:00Z'::timestamptz, 20000, $2) RETURNING id`,
		teamID, creator).Scan(&id)
	if err != nil {
		t.Fatalf("insert game: %v", err)
	}
	return id
}

func (e *pgEnv) do(user, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if tok, ok := e.tokens[user]; ok {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func (e *pgEnv) taskCount(t *testing.T, gameID string) int {
	t.Helper()
	var count int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM task_occurrences WHERE game_id = $1`, gameID).Scan(&count); err != nil {
		t.Fatalf("count tasks: %v", err)
	}
	return count
}
