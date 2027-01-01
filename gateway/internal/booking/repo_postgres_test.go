package booking

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"futebas/gateway/internal/auth"
	"futebas/gateway/internal/team"
	"futebas/gateway/internal/token"
)

const sliceTablesDDL = `
CREATE TABLE IF NOT EXISTS teams (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL,
    kind text NOT NULL CHECK (kind IN ('racha_ancora','coletivo')),
    weekday text NOT NULL DEFAULT '',
    start_time text NOT NULL DEFAULT '',
    venue_name text NOT NULL DEFAULT '',
    rent_amount_cents BIGINT NOT NULL DEFAULT 0 CHECK (rent_amount_cents >= 0),
    welcome_text text NOT NULL DEFAULT '',
    invite_code text UNIQUE NOT NULL,
    created_by uuid NOT NULL REFERENCES users(id),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS memberships (
    team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role text NOT NULL CHECK (role IN ('presidente','tesoureira','membro')),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (team_id, user_id)
);
CREATE TABLE IF NOT EXISTS game_sessions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    starts_at timestamptz NOT NULL,
    closes_at timestamptz NOT NULL,
    venue_name text NOT NULL DEFAULT '',
    rent_amount_cents BIGINT NOT NULL CHECK (rent_amount_cents >= 0),
    created_by uuid NOT NULL REFERENCES users(id),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS game_rsvps (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    game_id uuid NOT NULL REFERENCES game_sessions(id) ON DELETE CASCADE,
    user_id uuid NULL REFERENCES users(id) ON DELETE CASCADE,
    guest_name text NULL,
    status text NOT NULL CHECK (status IN ('confirmed','declined')),
    is_first_time boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((user_id IS NULL) <> (guest_name IS NULL))
);
CREATE UNIQUE INDEX IF NOT EXISTS game_rsvps_user_uniq ON game_rsvps (game_id, user_id) WHERE user_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS game_rsvps_guest_uniq ON game_rsvps (game_id, lower(guest_name)) WHERE guest_name IS NOT NULL;
CREATE TABLE IF NOT EXISTS ledger_entries (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    team_id uuid NULL,
    kind text NOT NULL,
    monthly_fee_id uuid NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
`

// TestPgRepositoryIntegration exige Postgres real via TEST_DATABASE_URL; sem ela roda t.Skip.
func TestPgRepositoryIntegration(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL não definido: pulando teste SQL de booking")
	}
	ctx := context.Background()

	admin, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("conectar admin: %v", err)
	}
	defer admin.Close(ctx)

	schema := "booking_test_" + strings.ReplaceAll(newUUID(), "-", "")[:16]
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("criar schema: %v", err)
	}
	defer func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	}()

	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		t.Fatalf("parse pool config: %v", err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	defer pool.Close()

	if _, err := pool.Exec(ctx, auth.MigrationSQL+sliceTablesDDL+team.PaymentMigrationSQL+team.Lote5MigrationSQL+team.LedgerBaixasMigrationSQL+team.MensalCutoffMigrationSQL+team.MensalConfigAuditMigrationSQL+team.Lote7UxMigrationSQL); err != nil {
		t.Fatalf("migrations no schema isolado: %v", err)
	}

	teamAID, teamBID := newUUID(), newUUID()
	uA, uB := insertUser(t, ctx, pool, "ana@pg.test", "Ana PG"), insertUser(t, ctx, pool, "bia@pg.test", "Bia PG")
	insertTeam(t, ctx, pool, teamAID, uA, "Quadra SQL A")
	insertTeam(t, ctx, pool, teamBID, uB, "Quadra SQL B")
	insertMember(t, ctx, pool, teamAID, uA, "presidente")
	insertMember(t, ctx, pool, teamAID, uB, "membro")
	insertMember(t, ctx, pool, teamBID, uB, "membro")

	mgr, err := token.NewManager("01234567890123456789012345678901", "futebas-gateway", "futebas-app")
	if err != nil {
		t.Fatal(err)
	}
	pgNow := time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)
	h := NewHandler(NewPgRepository(pool), WithClock(func() time.Time { return pgNow }))
	mux := http.NewServeMux()
	RegisterRoutes(mux, h)
	srv := auth.NewHandler(nil, mgr, "").AuthMiddleware(mux)

	pg := &pgSuite{srv: srv, mgr: mgr, t: t, uA: uA, uB: uB, setNow: func(v time.Time) { pgNow = v }}
	pg.createGame(teamAID)
	pg.checkRSVPsAndTenant(teamAID, teamBID)
}

type pgSuite struct {
	srv    http.Handler
	mgr    *token.Manager
	t      *testing.T
	game   string
	uA, uB string
	setNow func(time.Time)
}

func (pg *pgSuite) token(uid string) string {
	pg.t.Helper()
	p, err := pg.mgr.IssuePair(uid, "x@pg.test", "X")
	if err != nil {
		pg.t.Fatal(err)
	}
	return p.AccessToken
}

func (pg *pgSuite) call(method, path, tokenStr, body string) (int, map[string]any) {
	pg.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+tokenStr)
	rec := httptest.NewRecorder()
	pg.srv.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m
}

func (pg *pgSuite) createGame(teamAID string) {
	pg.t.Helper()
	starts := time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC).Add(72 * time.Hour).Format(time.RFC3339)
	code, body := pg.call(http.MethodPost, "/api/teams/"+teamAID+"/games", pg.token(pg.uA),
		fmt.Sprintf(`{"startsAt":%q,"rentAmountCents":25000}`, starts))
	if code != http.StatusCreated || body["venueName"] != "Quadra SQL A" {
		pg.t.Fatalf("POST jogo SQL: code=%d body=%v", code, body)
	}
	pg.game = body["id"].(string)
	closesAt, _ := time.Parse(time.RFC3339, body["closesAt"].(string))
	if !closesAt.Equal(time.Date(2026, 12, 29, 15, 0, 0, 0, time.UTC)) {
		pg.t.Fatalf("closes_at SQL = %v", closesAt)
	}
}

func (pg *pgSuite) checkRSVPsAndTenant(teamAID, teamBID string) {
	pg.t.Helper()
	rsvp := fmt.Sprintf("/api/teams/%s/games/%s/rsvp", teamAID, pg.game)
	uBtok := pg.token(pg.uB)
	code, _ := pg.call(http.MethodPost, rsvp, uBtok,
		`{"status":"confirmed","guestName":"Convidada Ana","isFirstTime":true}`)
	if code != http.StatusOK {
		pg.t.Fatalf("RSVP convidada SQL: %d", code)
	}
	code, body := pg.call(http.MethodPost, rsvp, uBtok,
		`{"status":"confirmed","guestName":"convidada ana","isFirstTime":true}`)
	if code != http.StatusOK || body["confirmedCount"].(float64) != 1 {
		pg.t.Fatalf("upsert convidada case-insensitive SQL duplicou: code=%d body=%v", code, body)
	}
	first := body["confirmed"].([]any)[0].(map[string]any)
	if first["userId"] != nil || first["name"] != "Convidada Ana" {
		pg.t.Fatalf("convidada SQL inesperada: %v", first)
	}
	pg.checkCountersAndClose(rsvp, teamAID, teamBID, uBtok)
}

func (pg *pgSuite) checkCountersAndClose(rsvp, teamAID, teamBID, uBtok string) {
	pg.t.Helper()
	pg.call(http.MethodPost, rsvp, uBtok, `{"status":"confirmed","isFirstTime":true}`)
	_, body := pg.call(http.MethodPost, rsvp, uBtok, `{"status":"confirmed","isFirstTime":true}`)
	if body["confirmedCount"].(float64) != 2 || body["firstTimeCount"].(float64) != 2 {
		pg.t.Fatalf("contadores SQL: %v", body)
	}
	code, _ := pg.call(http.MethodGet, fmt.Sprintf("/api/teams/%s/games/%s", teamBID, pg.game), uBtok, "")
	if code != http.StatusNotFound {
		pg.t.Fatalf("cross-team SQL deveria dar 404, deu %d", code)
	}
	pg.setNow(time.Date(2026, 12, 29, 15, 0, 0, 0, time.UTC)) // closesAt exato: lista fechada
	code, body = pg.call(http.MethodPost, rsvp, uBtok, `{"status":"confirmed"}`)
	if code != http.StatusConflict {
		pg.t.Fatalf("confirmar após fechamento SQL esperado 409, veio %d (%v)", code, body)
	}
	code, _ = pg.call(http.MethodPost, rsvp, uBtok, `{"status":"declined"}`)
	if code != http.StatusOK {
		pg.t.Fatalf("declined após fechamento SQL deveria dar 200, deu %d", code)
	}
}

func insertUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool, email, name string) string {
	t.Helper()
	var id string
	err := pool.QueryRow(ctx, `INSERT INTO users (email, name, provider) VALUES ($1, $2, 'email') RETURNING id`, email, name).Scan(&id)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	return id
}

func insertTeam(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id, creator, venue string) {
	t.Helper()
	_, err := pool.Exec(ctx, `INSERT INTO teams (id, name, kind, venue_name, invite_code, created_by)
		VALUES ($1, $2, 'racha_ancora', $3, $4, $5)`, id, "Racha "+venue, venue, "INV-"+id[:8], creator)
	if err != nil {
		t.Fatalf("insert team: %v", err)
	}
}

func insertMember(t *testing.T, ctx context.Context, pool *pgxpool.Pool, teamID, userID, role string) {
	t.Helper()
	_, err := pool.Exec(ctx, `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, $3)`, teamID, userID, role)
	if err != nil {
		t.Fatalf("insert membership: %v", err)
	}
}
