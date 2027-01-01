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

type configSQLFixture struct {
	ctx     context.Context
	pool    *pgxpool.Pool
	handler http.Handler
	teamID  string
	presID  string
	tesID   string
	memID   string
	presTok string
	tesTok  string
	memTok  string
}

func setupConfigSQLFixture(t *testing.T) *configSQLFixture {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL não definido: pulando integração SQL de PATCH config")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)

	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		t.Fatalf("ParseConfig: %v", err)
	}
	schema := fmt.Sprintf("fut39_test_%d", time.Now().UnixNano())
	cfg.ConnConfig.RuntimeParams["search_path"] = schema

	bootstrap, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatalf("pool bootstrap: %v", err)
	}
	t.Cleanup(bootstrap.Close)
	if _, err := bootstrap.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatalf("criar schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = bootstrap.Exec(context.Background(), `DROP SCHEMA `+schema+` CASCADE`)
	})

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("pool isolado: %v", err)
	}
	t.Cleanup(pool.Close)

	migs := []struct{ name, ddl string }{
		{"auth", auth.MigrationSQL}, {"002", MigrationSQL}, {"003", PaymentMigrationSQL},
		{"004", Lote5MigrationSQL}, {"005", LedgerBaixasMigrationSQL}, {"006", MensalCutoffMigrationSQL},
		{"007", MensalConfigAuditMigrationSQL}, {"008", Lote7UxMigrationSQL},
	}
	for _, m := range migs {
		if _, err := pool.Exec(ctx, m.ddl); err != nil {
			t.Fatalf("aplicar migration %s: %v", m.name, err)
		}
	}

	f := &configSQLFixture{ctx: ctx, pool: pool}
	mkUser := func(name string) string {
		var id string
		email := fmt.Sprintf("fut39-%s-%d@example.com", strings.ToLower(name), time.Now().UnixNano())
		if err := pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, name, provider) VALUES ($1, 'hash', $2, 'email') RETURNING id`, email, name).Scan(&id); err != nil {
			t.Fatalf("inserir user: %v", err)
		}
		return id
	}
	f.presID, f.tesID, f.memID = mkUser("Pres SQL"), mkUser("Tes SQL"), mkUser("Mem SQL")
	if err := pool.QueryRow(ctx, `INSERT INTO teams (name, kind, invite_code, created_by, rent_amount_cents, payment_frequency, payment_due_day, member_monthly_fee_cents, expected_members, valor_avulso_cents, modality, weekdays)
		VALUES ('Racha SQL', 'coletivo', $1, $2, 30000, 'mensal', 10, 10000, 10, 1500, 'society', ARRAY['sábado']) RETURNING id`,
		"sql-"+fmt.Sprint(time.Now().UnixNano()), f.presID).Scan(&f.teamID); err != nil {
		t.Fatalf("inserir team: %v", err)
	}
	for _, m := range [][2]string{{f.presID, RolePresidente}, {f.tesID, RoleTesoureira}, {f.memID, RoleMembro}} {
		if _, err := pool.Exec(ctx, `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, $3)`, f.teamID, m[0], m[1]); err != nil {
			t.Fatal(err)
		}
	}

	fixedNow := time.Date(2027, 5, 10, 12, 0, 0, 0, time.UTC)
	tokens, err := token.NewManager(strings.Repeat("0123456789abcdef", 4), "test-issuer", "test-aud")
	if err != nil {
		t.Fatal(err)
	}
	issue := func(uid string) string {
		pair, err := tokens.IssuePair(uid, uid+"@example.com", "User")
		if err != nil {
			t.Fatal(err)
		}
		return pair.AccessToken
	}
	f.presTok, f.tesTok, f.memTok = issue(f.presID), issue(f.tesID), issue(f.memID)

	mux := http.NewServeMux()
	RegisterRoutes(mux, NewHandler(NewServiceWithClock(NewPgRepository(pool), func() time.Time { return fixedNow })))
	f.handler = auth.NewHandler(nil, tokens, "").AuthMiddleware(mux)
	return f
}

func (f *configSQLFixture) do(method, path, tok, body string) (int, string) {
	req, _ := http.NewRequestWithContext(f.ctx, method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func TestPatchTeamConfigSQLApplyCompetenceELocks(t *testing.T) {
	f := setupConfigSQLFixture(t)
	curMonth := time.Date(2027, 5, 1, 0, 0, 0, 0, time.UTC)
	prevMonth := time.Date(2027, 4, 1, 0, 0, 0, 0, time.UTC)

	execSQL := func(sql string, args ...any) {
		t.Helper()
		if _, err := f.pool.Exec(f.ctx, sql, args...); err != nil {
			t.Fatalf("sql setup: %v\n%s", err, sql)
		}
	}
	// Mensalidades: PENDING corrente (pres), PAID corrente (tes), PENDING anterior (mem).
	execSQL(`INSERT INTO monthly_fees (team_id, reference_month, user_id, amount_cents, status) VALUES
		($1, $2, $3, 10000, 'PENDING'), ($1, $2, $4, 10000, 'PAID'), ($1, $5, $6, 10000, 'PENDING')`,
		f.teamID, curMonth, f.presID, f.tesID, prevMonth, f.memID)
	execSQL(`INSERT INTO venue_monthly_accounts (team_id, reference_month, amount_cents, due_date, status) VALUES
		($1, $2, 30000, $2, 'PENDING'), ($1, $3, 30000, $3, 'PENDING')`, f.teamID, curMonth, prevMonth)
	execSQL(`INSERT INTO ledger_entries (team_id, kind, signed_amount_cents, created_by, note) VALUES ($1, 'monthly_fee_payment', -10000, $2, 'seed')`, f.teamID, f.tesID)

	// 1. Sem applyToCurrentMonth: nenhuma cobrança muda.
	code, body := f.do(http.MethodPatch, "/api/teams/"+f.teamID, f.presTok, `{"memberMonthlyFeeCents":12000}`)
	if code != http.StatusOK {
		t.Fatalf("PATCH sem flag: %d %s", code, body)
	}
	assertFeeAmounts(t, f, 10000, 10000, 10000)

	// 2. Com applyToCurrentMonth=true altera só PENDING corrente + venue PENDING corrente, sem mexer em ledger.
	code, body = f.do(http.MethodPatch, "/api/teams/"+f.teamID, f.presTok, `{"memberMonthlyFeeCents":15000,"rentAmountCents":35000,"applyToCurrentMonth":true}`)
	if code != http.StatusOK {
		t.Fatalf("PATCH com flag: %d %s", code, body)
	}
	assertFeeAmounts(t, f, 15000, 10000, 10000)

	var venueCur, venuePrev int64
	if err := f.pool.QueryRow(f.ctx, `SELECT amount_cents FROM venue_monthly_accounts WHERE team_id=$1 AND reference_month=$2`, f.teamID, curMonth).Scan(&venueCur); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(f.ctx, `SELECT amount_cents FROM venue_monthly_accounts WHERE team_id=$1 AND reference_month=$2`, f.teamID, prevMonth).Scan(&venuePrev); err != nil {
		t.Fatal(err)
	}
	if venueCur != 35000 || venuePrev != 30000 {
		t.Fatalf("venue_monthly_accounts errado: cur=%d prev=%d", venueCur, venuePrev)
	}
	var ledgerCount int
	var ledgerSum int64
	if err := f.pool.QueryRow(f.ctx, `SELECT COUNT(*), COALESCE(SUM(signed_amount_cents),0) FROM ledger_entries WHERE team_id=$1`, f.teamID).Scan(&ledgerCount, &ledgerSum); err != nil {
		t.Fatal(err)
	}
	if ledgerCount != 1 || ledgerSum != -10000 {
		t.Fatalf("ledger_entries foi alterado: count=%d sum=%d", ledgerCount, ledgerSum)
	}

	// Logs append-only com actor_username e convenções de campo.
	rows, err := f.pool.Query(f.ctx, `SELECT field, actor_username, old_value, new_value, reference_month, applied_current_competence, action
		FROM team_finance_logs WHERE team_id=$1 AND new_value IN ('15000','35000')`, f.teamID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var field, actor, action string
		var oldV, newV, refM *string
		var applied bool
		if err := rows.Scan(&field, &actor, &oldV, &newV, &refM, &applied, &action); err != nil {
			t.Fatal(err)
		}
		if actor != "Pres SQL" || action != "team.update_config" || oldV == nil || refM == nil || *refM != "2027-05" || !applied {
			t.Fatalf("log SQL inválido: field=%s actor=%s old=%v ref=%v applied=%v", field, actor, oldV, refM, applied)
		}
		seen[field] = true
	}
	if !seen["memberMonthlyFeeCents"] || !seen["rentAmountCents"] {
		t.Fatalf("faltam logs esperados: %v", seen)
	}

	// Log de campos fora de mensalidade/quadra tem reference_month NULL e applied_current_competence=false.
	code, _ = f.do(http.MethodPatch, "/api/teams/"+f.teamID, f.presTok, `{"weekdays":["ter","sex"],"expectedMembers":14}`)
	if code != http.StatusOK {
		t.Fatalf("PATCH weekdays falhou: %d", code)
	}
	var refNil bool
	var appliedOther bool
	if err := f.pool.QueryRow(f.ctx, `SELECT reference_month IS NULL, applied_current_competence FROM team_finance_logs WHERE team_id=$1 AND field='weekdays' ORDER BY created_at DESC LIMIT 1`, f.teamID).Scan(&refNil, &appliedOther); err != nil {
		t.Fatal(err)
	}
	if !refNil || appliedOther {
		t.Fatalf("weekdays log deveria ter reference_month NULL e applied=false: refNil=%v applied=%v", refNil, appliedOther)
	}

	var teamsCount int
	if err := f.pool.QueryRow(f.ctx, `SELECT COUNT(*) FROM teams`).Scan(&teamsCount); err != nil || teamsCount != 1 {
		t.Fatalf("edição gerou racha novo ou leu mal: count=%d err=%v", teamsCount, err)
	}

	// Trava locked_at nas 5 mutações + GET livre.
	execSQL(`UPDATE teams SET locked_at = now() WHERE id = $1`, f.teamID)

	lockedCases := [][3]string{
		{http.MethodPatch, "/api/teams/" + f.teamID, `{"memberMonthlyFeeCents":20000}`},
		{http.MethodPatch, "/api/teams/" + f.teamID + "/members/" + f.memID + "/role", `{"role":"tesoureira"}`},
		{http.MethodPatch, "/api/teams/" + f.teamID + "/ball-holder", `{"userId":"` + f.presID + `"}`},
		{http.MethodPost, "/api/teams/" + f.teamID + "/externals", `{"nickname":"Externo"}`},
	}
	for _, lc := range lockedCases {
		c, b := f.do(lc[0], lc[1], f.presTok, lc[2])
		if c != http.StatusConflict || !strings.Contains(b, "TEAM_LOCKED") {
			t.Fatalf("%s %s travado: esperava 409 TEAM_LOCKED, veio %d %s", lc[0], lc[1], c, b)
		}
	}

	// DELETE externals guardado (externo inserido direto para isolar do POST já travado).
	var extID string
	if err := f.pool.QueryRow(f.ctx, `INSERT INTO team_externals (team_id, nickname, created_by) VALUES ($1, 'Ext Antigo', $2) RETURNING id`, f.teamID, f.presID).Scan(&extID); err != nil {
		t.Fatal(err)
	}
	c, b := f.do(http.MethodDelete, "/api/teams/"+f.teamID+"/externals/"+extID, f.presTok, "")
	if c != http.StatusConflict || !strings.Contains(b, "TEAM_LOCKED") {
		t.Fatalf("DELETE externals travado: esperava 409 TEAM_LOCKED, veio %d %s", c, b)
	}

	c, b = f.do(http.MethodGet, "/api/teams/"+f.teamID, f.memTok, "")
	if c != http.StatusOK {
		t.Fatalf("GET racha travado deveria dar 200: %d %s", c, b)
	}
	var got Team
	if err := json.Unmarshal([]byte(b), &got); err != nil {
		t.Fatal(err)
	}
	if got.Role != RoleMembro {
		t.Fatalf("role no GET = %q, esperava membro", got.Role)
	}
}

func assertFeeAmounts(t *testing.T, f *configSQLFixture, wantPres, wantPaid, wantPrev int64) {
	t.Helper()
	curMonth := time.Date(2027, 5, 1, 0, 0, 0, 0, time.UTC)
	prevMonth := time.Date(2027, 4, 1, 0, 0, 0, 0, time.UTC)
	query := `SELECT amount_cents FROM monthly_fees WHERE team_id=$1 AND reference_month=$2 AND user_id=$3`
	var presAmt, paidAmt, prevAmt int64
	if err := f.pool.QueryRow(f.ctx, query, f.teamID, curMonth, f.presID).Scan(&presAmt); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(f.ctx, query, f.teamID, curMonth, f.tesID).Scan(&paidAmt); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(f.ctx, query, f.teamID, prevMonth, f.memID).Scan(&prevAmt); err != nil {
		t.Fatal(err)
	}
	if presAmt != wantPres || paidAmt != wantPaid || prevAmt != wantPrev {
		t.Fatalf("monthly_fees inesperado: curPENDING=%d (want %d), curPAID=%d (want %d), prevPENDING=%d (want %d)",
			presAmt, wantPres, paidAmt, wantPaid, prevAmt, wantPrev)
	}
}
