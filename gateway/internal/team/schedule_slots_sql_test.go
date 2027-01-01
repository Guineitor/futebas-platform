package team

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

	"github.com/jackc/pgx/v5/pgxpool"

	"futebas/gateway/internal/auth"
	"futebas/gateway/internal/token"
)

func TestLote7UxMigration008EScheduleSlotsSQL(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL não definido: pulando integração SQL da migration 008")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		t.Fatalf("ParseConfig: %v", err)
	}
	schema := fmt.Sprintf("fut53_test_%d", time.Now().UnixNano())
	cfg.ConnConfig.RuntimeParams["search_path"] = schema

	bootstrap, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatalf("pool bootstrap: %v", err)
	}
	defer bootstrap.Close()
	if _, err := bootstrap.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatalf("criar schema isolado: %v", err)
	}
	defer func() {
		_, _ = bootstrap.Exec(context.Background(), `DROP SCHEMA `+schema+` CASCADE`)
	}()

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("pool isolado: %v", err)
	}
	defer pool.Close()

	pre := []struct{ name, ddl string }{
		{"auth", auth.MigrationSQL}, {"002", MigrationSQL}, {"003", PaymentMigrationSQL},
		{"004", Lote5MigrationSQL}, {"005", LedgerBaixasMigrationSQL}, {"006", MensalCutoffMigrationSQL},
		{"007", MensalConfigAuditMigrationSQL},
	}
	for _, m := range pre {
		if _, err := pool.Exec(ctx, m.ddl); err != nil {
			t.Fatalf("aplicar %s: %v", m.name, err)
		}
	}

	countTables := func() int {
		var n int
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = $1 AND table_type = 'BASE TABLE'`, schema).Scan(&n); err != nil {
			t.Fatalf("contar tabelas: %v", err)
		}
		return n
	}
	tablesBefore := countTables()

	userID := insertTestUser(t, ctx, pool, "fut53-"+fmt.Sprint(time.Now().UnixNano())+"@example.com")
	var legacyID string
	if err := pool.QueryRow(ctx, `INSERT INTO teams (name, kind, weekday, weekdays, start_time, invite_code, created_by, rent_amount_cents, payment_frequency, payment_due_day, member_monthly_fee_cents, expected_members)
		VALUES ('Legacy Mensal', 'coletivo', 'sábado', ARRAY['quinta-feira','sábado'], '19:00', 'fut53-leg', $1, 30000, 'mensal', 10, 5000, 6) RETURNING id`, userID).Scan(&legacyID); err != nil {
		t.Fatalf("inserir time pré-008: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, 'presidente')`, legacyID, userID); err != nil {
		t.Fatalf("membership legacy: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO team_externals (team_id, nickname, created_by) VALUES ($1, 'Externo Bola', $2)`, legacyID, userID); err != nil {
		t.Fatalf("external legacy: %v", err)
	}

	for run := 1; run <= 2; run++ {
		if _, err := pool.Exec(ctx, Lote7UxMigrationSQL); err != nil {
			t.Fatalf("executar 008 rodada %d: %v", run, err)
		}
	}
	if got := countTables(); got != tablesBefore {
		t.Fatalf("migration 008 criou tabelas novas: antes=%d depois=%d", tablesBefore, got)
	}

	var rawLegacy string
	var memBall, extBall bool
	if err := pool.QueryRow(ctx, `SELECT schedule_slots::text FROM teams WHERE id = $1`, legacyID).Scan(&rawLegacy); err != nil {
		t.Fatalf("ler schedule_slots legacy: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT has_ball FROM memberships WHERE team_id = $1 AND user_id = $2`, legacyID, userID).Scan(&memBall); err != nil {
		t.Fatalf("ler memberships.has_ball: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT has_ball FROM team_externals WHERE team_id = $1`, legacyID).Scan(&extBall); err != nil {
		t.Fatalf("ler team_externals.has_ball: %v", err)
	}
	if rawLegacy != "[]" || memBall || extBall {
		t.Fatalf("defaults 008 inesperados: schedule_slots=%s memBall=%v extBall=%v", rawLegacy, memBall, extBall)
	}

	tokens, err := token.NewManager(strings.Repeat("0123456789abcdef", 4), "test-issuer", "test-aud")
	if err != nil {
		t.Fatalf("token manager: %v", err)
	}
	pair, err := tokens.IssuePair(userID, "fut53@example.com", "Ana")
	if err != nil {
		t.Fatalf("IssuePair: %v", err)
	}
	mux := http.NewServeMux()
	RegisterRoutes(mux, NewHandler(NewService(NewPgRepository(pool))))
	h := auth.NewHandler(nil, tokens, "").AuthMiddleware(mux)
	do := func(method, path, body string, bearer string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// Rota privada sem Bearer -> 401.
	if rec := do(http.MethodPost, "/api/teams", `{}`, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("POST /api/teams sem Bearer esperado 401, veio %d", rec.Code)
	}

	// GET de time pré-008 devolve fallback e não grava UPDATE no banco.
	getLeg := do(http.MethodGet, "/api/teams/"+legacyID, "", pair.AccessToken)
	if getLeg.Code != http.StatusOK {
		t.Fatalf("GET legacy: %d %s", getLeg.Code, getLeg.Body.String())
	}
	legTeam := decodeTeam(t, getLeg.Body.String())
	if len(legTeam.ScheduleSlots) != 2 || legTeam.ScheduleSlots[0].Weekday != "quinta-feira" || legTeam.ScheduleSlots[1].StartTime != "19:00" {
		t.Fatalf("fallback de GET pré-008 incorreto: %+v", legTeam.ScheduleSlots)
	}
	if err := pool.QueryRow(ctx, `SELECT schedule_slots::text FROM teams WHERE id = $1`, legacyID).Scan(&rawLegacy); err != nil || rawLegacy != "[]" {
		t.Fatalf("GET não deveria atualizar schedule_slots: raw=%s err=%v", rawLegacy, err)
	}

	// Mensal com 2 slots de horários próprios.
	bodySlots := `{"name":"Mensal Slots","kind":"coletivo","rentAmountCents":30000,"paymentDueDay":10,"memberMonthlyFeeCents":5000,"expectedMembers":8,"scheduleSlots":[{"weekday":"terça-feira","startTime":"10:00"},{"weekday":"quinta-feira","startTime":"22:00"}]}`
	rec := do(http.MethodPost, "/api/teams", bodySlots, pair.AccessToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST mensal scheduleSlots: %d %s", rec.Code, rec.Body.String())
	}
	created := decodeTeam(t, rec.Body.String())
	if len(created.ScheduleSlots) != 2 || created.ScheduleSlots[0].StartTime != "10:00" || created.ScheduleSlots[1].StartTime != "22:00" ||
		created.Weekday != "terça-feira" || created.StartTime != "10:00" || strings.Join(created.Weekdays, ",") != "terça-feira,quinta-feira" {
		t.Fatalf("resposta mensal slots/sincronia incorreta: %+v", created)
	}
	getRec := do(http.MethodGet, "/api/teams/"+created.ID, "", pair.AccessToken)
	got := decodeTeam(t, getRec.Body.String())
	if len(got.ScheduleSlots) != 2 || got.ScheduleSlots[1].Weekday != "quinta-feira" || got.ScheduleSlots[1].StartTime != "22:00" {
		t.Fatalf("GET mensal perdeu horários próprios: %+v", got.ScheduleSlots)
	}

	// Body antigo só com weekdays -> fallback aceito.
	recOld := do(http.MethodPost, "/api/teams", `{"name":"Mensal Legado Body","kind":"coletivo","rentAmountCents":30000,"paymentDueDay":5,"memberMonthlyFeeCents":5000,"expectedMembers":6,"weekdays":["ter","qui"],"startTime":"20:00"}`, pair.AccessToken)
	if recOld.Code != http.StatusCreated {
		t.Fatalf("POST mensal body antigo: %d %s", recOld.Code, recOld.Body.String())
	}
	oldTeam := decodeTeam(t, recOld.Body.String())
	if len(oldTeam.ScheduleSlots) != 2 || oldTeam.ScheduleSlots[0].StartTime != "20:00" || oldTeam.ScheduleSlots[1].Weekday != "quinta-feira" {
		t.Fatalf("fallback de body antigo incorreto: %+v", oldTeam.ScheduleSlots)
	}

	// Validações 400.
	for _, bad := range []string{
		`{"name":"Dup","kind":"coletivo","rentAmountCents":30000,"paymentDueDay":5,"memberMonthlyFeeCents":5000,"expectedMembers":6,"scheduleSlots":[{"weekday":"terça","startTime":"10:00"},{"weekday":"terça-feira","startTime":"11:00"}]}`,
		`{"name":"Time Ruim","kind":"coletivo","rentAmountCents":30000,"paymentDueDay":5,"memberMonthlyFeeCents":5000,"expectedMembers":6,"scheduleSlots":[{"weekday":"terça-feira","startTime":"25:00"}]}`,
		`{"name":"Oito Dias","kind":"coletivo","rentAmountCents":30000,"paymentDueDay":5,"memberMonthlyFeeCents":5000,"expectedMembers":6,"scheduleSlots":[{"weekday":"seg","startTime":"10:00"},{"weekday":"ter","startTime":"10:00"},{"weekday":"qua","startTime":"10:00"},{"weekday":"qui","startTime":"10:00"},{"weekday":"sex","startTime":"10:00"},{"weekday":"sab","startTime":"10:00"},{"weekday":"dom","startTime":"10:00"},{"weekday":"seg","startTime":"11:00"}]}`,
	} {
		badRec := do(http.MethodPost, "/api/teams", bad, pair.AccessToken)
		if badRec.Code != http.StatusBadRequest || errorCode(badRec.Body.String()) != "VALIDATION_ERROR" {
			t.Errorf("esperava 400 VALIDATION_ERROR para %s, veio %d %s", bad, badRec.Code, badRec.Body.String())
		}
	}

	// Não-regressão diária via SQL real.
	diariaBody := `{"name":"Diaria SQL","kind":"coletivo","paymentFrequency":"diaria","rentAmountCents":12000,"weekday":"domingo","startTime":"09:15","scheduleSlots":[{"weekday":"segunda-feira","startTime":"10:00"}]}`
	recDiaria := do(http.MethodPost, "/api/teams", diariaBody, pair.AccessToken)
	if recDiaria.Code != http.StatusCreated {
		t.Fatalf("POST diária SQL: %d %s", recDiaria.Code, recDiaria.Body.String())
	}
	var rawDiaria map[string]json.RawMessage
	decodeInto(t, recDiaria.Body.String(), &rawDiaria)
	dt := decodeTeam(t, recDiaria.Body.String())
	if string(rawDiaria["scheduleSlots"]) != "[]" || dt.Weekday != "domingo" || dt.StartTime != "09:15" || strings.Join(dt.Weekdays, ",") != "domingo" || dt.PaymentDueDay != nil {
		t.Fatalf("diária SQL alterada: body=%s", recDiaria.Body.String())
	}
	var storedSlots string
	if err := pool.QueryRow(ctx, `SELECT schedule_slots::text FROM teams WHERE id = $1`, dt.ID).Scan(&storedSlots); err != nil || storedSlots != "[]" {
		t.Fatalf("schedule_slots diária no banco deveria ser []: %s err=%v", storedSlots, err)
	}
}
