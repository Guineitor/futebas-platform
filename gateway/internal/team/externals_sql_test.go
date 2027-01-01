package team

import (
	"context"
	"fmt"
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

type externalSQLFixture struct {
	ctx            context.Context
	pool           *pgxpool.Pool
	handler        http.Handler
	clock          func() time.Time
	teamA, teamB   string
	presidentA     string
	memberA        string
	presidentB     string
	tokenA, tokenB string
	tokenMember    string
}

func setupExternalSQLFixture(t *testing.T) *externalSQLFixture {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL não definido: pulando integração SQL de externos")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)

	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		t.Fatalf("ParseConfig: %v", err)
	}
	schema := fmt.Sprintf("fut25_test_%d", time.Now().UnixNano())
	cfg.ConnConfig.RuntimeParams["search_path"] = schema

	bootstrap, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatalf("pool bootstrap: %v", err)
	}
	t.Cleanup(bootstrap.Close)
	if _, err := bootstrap.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatalf("criar schema isolado: %v", err)
	}
	t.Cleanup(func() {
		_, _ = bootstrap.Exec(context.Background(), `DROP SCHEMA `+schema+` CASCADE`)
	})

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("pool isolado: %v", err)
	}
	t.Cleanup(pool.Close)

	for _, m := range []struct{ name, ddl string }{{"auth", auth.MigrationSQL}, {"002", MigrationSQL}, {"003", PaymentMigrationSQL}, {"004", Lote5MigrationSQL}, {"005", LedgerBaixasMigrationSQL}, {"007", MensalConfigAuditMigrationSQL}, {"008", Lote7UxMigrationSQL}} {
		if _, err := pool.Exec(ctx, m.ddl); err != nil {
			t.Fatalf("aplicar migration %s: %v", m.name, err)
		}
	}

	fixedNow := time.Date(2027, 5, 10, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return fixedNow }
	mux := http.NewServeMux()
	RegisterRoutes(mux, NewHandler(NewServiceWithClock(NewPgRepository(pool), clock)))
	tokens, err := token.NewManager(strings.Repeat("0123456789abcdef", 4), "test-issuer", "test-aud")
	if err != nil {
		t.Fatal(err)
	}
	handler := auth.NewHandler(nil, tokens, "").AuthMiddleware(mux)

	f := &externalSQLFixture{ctx: ctx, pool: pool, handler: handler, clock: clock}
	newUser := func() string {
		var id string
		email := fmt.Sprintf("ext-%d@example.com", time.Now().UnixNano())
		if err := pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, name, provider) VALUES ($1, 'hash', 'Pessoa', 'email') RETURNING id`, email).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	f.presidentA, f.memberA, f.presidentB = newUser(), newUser(), newUser()
	newTeam := func(name, invite string) string {
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO teams (name, kind, invite_code, created_by, rent_amount_cents) VALUES ($1, 'racha_ancora', $2, $3, 10000) RETURNING id`, name, invite, f.presidentA).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	f.teamA = newTeam("Racha A", "fut25-a")
	f.teamB = newTeam("Racha B", "fut25-b")
	if _, err := pool.Exec(ctx, `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, 'presidente'), ($1, $3, 'membro')`, f.teamA, f.presidentA, f.memberA); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, 'presidente')`, f.teamB, f.presidentB); err != nil {
		t.Fatal(err)
	}

	tokenFor := func(userID string) string {
		pair, err := tokens.IssuePair(userID, "ext@example.com", "Pessoa")
		if err != nil {
			t.Fatal(err)
		}
		return pair.AccessToken
	}
	f.tokenA, f.tokenB, f.tokenMember = tokenFor(f.presidentA), tokenFor(f.presidentB), tokenFor(f.memberA)
	return f
}

func (f *externalSQLFixture) req(method, path, bearer, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

func (f *externalSQLFixture) insertGame(teamID string, startsAt time.Time) string {
	var id string
	if err := f.pool.QueryRow(f.ctx, `INSERT INTO game_sessions (team_id, starts_at, closes_at, rent_amount_cents, created_by) VALUES ($1, $2, $3, 10000, $4) RETURNING id`,
		teamID, startsAt, startsAt.Add(2*time.Hour), f.presidentA).Scan(&id); err != nil {
		panic(err)
	}
	return id
}

type externalRSVPRow struct {
	userID, guestName, extID *string
	status                   string
}

func (f *externalSQLFixture) readRSVP(gameID string, extIDs ...string) []externalRSVPRow {
	filter := ""
	if len(extIDs) > 0 {
		filter = extIDs[0]
	}
	rows, err := f.pool.Query(f.ctx, `SELECT user_id::text, guest_name, status, external_participant_id::text FROM game_rsvps WHERE game_id = $1 AND ($2 = '' OR external_participant_id::text = $2)`, gameID, filter)
	if err != nil {
		panic(err)
	}
	defer rows.Close()
	out := make([]externalRSVPRow, 0)
	for rows.Next() {
		var r externalRSVPRow
		if err := rows.Scan(&r.userID, &r.guestName, &r.status, &r.extID); err != nil {
			panic(err)
		}
		out = append(out, r)
	}
	return out
}

func TestExternalsCreateSyncSQLPostgres(t *testing.T) {
	f := setupExternalSQLFixture(t)
	now := f.clock()
	gameFuture1 := f.insertGame(f.teamA, now.Add(24*time.Hour))
	gameFuture2 := f.insertGame(f.teamA, now.Add(48*time.Hour))
	gamePast := f.insertGame(f.teamA, now.Add(-24*time.Hour))
	gameOtherTeam := f.insertGame(f.teamB, now.Add(24*time.Hour))
	base := "/api/teams/" + f.teamA + "/externals"

	rec := f.req(http.MethodPost, base, f.tokenMember, `{"nickname":"  Zé da Bola  "}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST membro: %d %s", rec.Code, rec.Body.String())
	}
	ext := decodeExternal(t, rec.Body.String())
	if ext.Nickname != "Zé da Bola" || ext.TeamID != f.teamA || !ext.Active || ext.ID == "" || ext.CreatedAt.IsZero() {
		t.Fatalf("POST retornou ExternalParticipant incorreto: %+v", ext)
	}
	if rec := f.req(http.MethodPost, base, f.tokenMember, `{"nickname":"zé da bola"}`); rec.Code != http.StatusConflict || errorCode(rec.Body.String()) != "EXTERNAL_EXISTS" {
		t.Fatalf("duplicata case-insensitive deveria dar 409 EXTERNAL_EXISTS: %d %s", rec.Code, rec.Body.String())
	}
	for _, gameID := range []string{gameFuture1, gameFuture2} {
		rsvps := f.readRSVP(gameID)
		if len(rsvps) != 1 || rsvps[0].userID != nil || rsvps[0].guestName == nil || *rsvps[0].guestName != "Zé da Bola" ||
			rsvps[0].status != "confirmed" || rsvps[0].extID == nil || *rsvps[0].extID != ext.ID {
			t.Fatalf("RSVP futuro incorreto em %s: %+v", gameID, rsvps)
		}
	}
	if rsvps := f.readRSVP(gamePast); len(rsvps) != 0 {
		t.Fatalf("jogo passado não deveria receber RSVP do externo: %+v", rsvps)
	}
	if rsvps := f.readRSVP(gameOtherTeam); len(rsvps) != 0 {
		t.Fatalf("jogo de outro time não deveria receber RSVP: %+v", rsvps)
	}

	// Convidada avulsa homônima existente é vinculada sem duplicar e sem falhar o POST.
	gameGuest := f.insertGame(f.teamA, now.Add(72*time.Hour))
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO game_rsvps (game_id, user_id, guest_name, status, is_first_time) VALUES ($1, NULL, 'Amigo', 'declined', true)`, gameGuest); err != nil {
		t.Fatal(err)
	}
	rec = f.req(http.MethodPost, base, f.tokenA, `{"nickname":"Amigo"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST externo com convidada homônima falhou: %d %s", rec.Code, rec.Body.String())
	}
	amigo := decodeExternal(t, rec.Body.String())
	if rsvps := f.readRSVP(gameGuest); len(rsvps) != 1 || rsvps[0].extID == nil || *rsvps[0].extID != amigo.ID || rsvps[0].status != "confirmed" {
		t.Fatalf("convidada homônima não foi vinculada corretamente: %+v", rsvps)
	}
	// Helper exportado é idempotente e não sobrescreve vínculo de outro externo.
	for i := 0; i < 2; i++ {
		if err := EnsureExternalRSVP(f.ctx, f.pool, gameGuest, ext.ID, "Amigo"); err != nil {
			t.Fatal(err)
		}
	}
	if rsvps := f.readRSVP(gameGuest); len(rsvps) != 1 || *rsvps[0].extID != amigo.ID {
		t.Fatalf("EnsureExternalRSVP sobrescreveu externo diferente ou duplicou: %+v", rsvps)
	}
}

func TestExternalsDeleteEffectsSQLPostgres(t *testing.T) {
	f := setupExternalSQLFixture(t)
	now := f.clock()
	gameFuture := f.insertGame(f.teamA, now.Add(24*time.Hour))
	gamePast := f.insertGame(f.teamA, now.Add(-24*time.Hour))
	base := "/api/teams/" + f.teamA + "/externals"

	ext := decodeExternal(t, f.req(http.MethodPost, base, f.tokenA, `{"nickname":"Zé da Bola"}`).Body.String())
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO monthly_fees (team_id, reference_month, user_id, external_id, amount_cents, status, paid_at) VALUES
		($1, DATE '2027-05-01', NULL, $2, 8000, 'PENDING', NULL),
		($1, DATE '2027-04-01', NULL, $2, 8000, 'PAID', $3)`, f.teamA, ext.ID, now); err != nil {
		t.Fatal(err)
	}
	// RSVP em jogo passado e linha em outro racha permanecem intactas.
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO game_rsvps (game_id, user_id, guest_name, external_participant_id, status) VALUES ($1, NULL, 'Zé da Bola', $2, 'confirmed')`, gamePast, ext.ID); err != nil {
		t.Fatal(err)
	}

	if rec := f.req(http.MethodDelete, "/api/teams/"+f.teamB+"/externals/"+ext.ID, f.tokenB, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("DELETE cross-team externo A via time B: %d", rec.Code)
	}
	if rec := f.req(http.MethodGet, base, f.tokenB, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("GET cross-team time A: %d", rec.Code)
	}

	if rec := f.req(http.MethodDelete, base+"/"+ext.ID, f.tokenMember, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE membro: %d %s", rec.Code, rec.Body.String())
	}
	var active bool
	var removedAt *time.Time
	if err := f.pool.QueryRow(f.ctx, `SELECT active, removed_at FROM team_externals WHERE id = $1`, ext.ID).Scan(&active, &removedAt); err != nil || active || removedAt == nil {
		t.Fatalf("soft-delete não aplicado: active=%v removedAt=%v err=%v", active, removedAt, err)
	}
	if rsvps := f.readRSVP(gameFuture, ext.ID); len(rsvps) != 1 || rsvps[0].status != "declined" || rsvps[0].extID == nil {
		t.Fatalf("RSVP futuro não foi para declined preservando linha: %+v", rsvps)
	}
	if rsvps := f.readRSVP(gamePast); len(rsvps) != 1 || rsvps[0].status != "confirmed" {
		t.Fatalf("RSVP de jogo passado foi alterado: %+v", rsvps)
	}
	var pendingCount, paidCount int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM monthly_fees WHERE external_id = $1 AND status = 'PENDING'`, ext.ID).Scan(&pendingCount); err != nil || pendingCount != 0 {
		t.Fatalf("mensalidade PENDING não apagada: count=%d err=%v", pendingCount, err)
	}
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM monthly_fees WHERE external_id = $1 AND status = 'PAID'`, ext.ID).Scan(&paidCount); err != nil || paidCount != 1 {
		t.Fatalf("mensalidade PAID não preservada: count=%d err=%v", paidCount, err)
	}
	if rec := f.req(http.MethodDelete, base+"/"+ext.ID, f.tokenA, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("segundo DELETE deveria retornar 404: %d", rec.Code)
	}
	if rec := f.req(http.MethodPost, base, f.tokenMember, `{"nickname":"zé DA bola"}`); rec.Code != http.StatusCreated {
		t.Fatalf("recadastro após soft-delete no Postgres falhou: %d %s", rec.Code, rec.Body.String())
	}
}
