package team

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"futebas/gateway/internal/auth"
	"futebas/gateway/internal/token"
)

type switchSQLFixture struct {
	ctx     context.Context
	pool    *pgxpool.Pool
	handler http.Handler
	teamA   string
	presID  string
	tesID   string
	memID   string
	outID   string
	presTok string
	tesTok  string
	memTok  string
	outTok  string
	seq     int
}

func setupSwitchSQLFixture(t *testing.T) *switchSQLFixture {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL não definido: pulando integração SQL de switch-frequency")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)

	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		t.Fatalf("ParseConfig: %v", err)
	}
	schema := fmt.Sprintf("fut43_test_%d", time.Now().UnixNano())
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

	f := &switchSQLFixture{ctx: ctx, pool: pool}
	f.presID = f.mkUser("Ana Presidente")
	f.tesID = f.mkUser("Tati Tesoureira")
	f.memID = f.mkUser("Marcos Membro")
	f.outID = f.mkUser("Outsider Pessoa")
	f.teamA = f.mkMensalTeam("Terça do Futsal", f.presID)
	for _, m := range [][2]string{{f.presID, RolePresidente}, {f.tesID, RoleTesoureira}, {f.memID, RoleMembro}} {
		if _, err := pool.Exec(ctx, `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, $3)`, f.teamA, m[0], m[1]); err != nil {
			t.Fatal(err)
		}
	}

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
	f.presTok, f.tesTok, f.memTok, f.outTok = issue(f.presID), issue(f.tesID), issue(f.memID), issue(f.outID)

	mux := http.NewServeMux()
	RegisterRoutes(mux, NewHandler(NewService(NewPgRepository(pool))))
	f.handler = auth.NewHandler(nil, tokens, "").AuthMiddleware(mux)
	return f
}

func (f *switchSQLFixture) mkUser(name string) string {
	var id string
	email := fmt.Sprintf("fut43-%d-%s@example.com", time.Now().UnixNano(), strings.ToLower(strings.ReplaceAll(name, " ", "-")))
	if err := f.pool.QueryRow(f.ctx, `INSERT INTO users (email, password_hash, name, provider) VALUES ($1, 'hash', $2, 'email') RETURNING id`, email, name).Scan(&id); err != nil {
		panic(err)
	}
	return id
}

func (f *switchSQLFixture) mkMensalTeam(name, creatorID string) string {
	f.seq++
	var id string
	err := f.pool.QueryRow(f.ctx, `INSERT INTO teams (name, kind, weekday, weekdays, start_time, venue_name, invite_code, created_by, rent_amount_cents, payment_frequency, payment_due_day, member_monthly_fee_cents, expected_members, valor_avulso_cents, modality)
		VALUES ($1, 'coletivo', 'terça-feira', ARRAY['terça-feira'], '20:00', 'Quadra Central', $2, $3, 40000, 'mensal', 10, 12000, 10, 2500, 'futsal') RETURNING id`,
		name, fmt.Sprintf("fut43-inv-%d-%d", time.Now().UnixNano(), f.seq), creatorID).Scan(&id)
	if err != nil {
		panic(err)
	}
	return id
}

func (f *switchSQLFixture) do(method, path, tok, body string) (int, string) {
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

func TestSwitchFrequencySQLDerivacaoCompletaEBloqueios(t *testing.T) {
	f := setupSwitchSQLFixture(t)
	ctx := f.ctx
	// Externos: 1 ativo e 1 removido.
	var extAtivoID string
	if err := f.pool.QueryRow(ctx, `INSERT INTO team_externals (team_id, nickname, active, created_by) VALUES ($1, 'Zé Ativo', true, $2) RETURNING id`, f.teamA, f.presID).Scan(&extAtivoID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO team_externals (team_id, nickname, active, created_by) VALUES ($1, 'Beto Removido', false, $2)`, f.teamA, f.presID); err != nil {
		t.Fatal(err)
	}
	// Saldo S = 50000 e monthly_fee histórica em A.
	if _, err := f.pool.Exec(ctx, `INSERT INTO ledger_entries (team_id, kind, signed_amount_cents, note, created_by) VALUES
		($1, 'charge_payment', 80000, 'pagamento quadra', $2), ($1, 'venue_payment', -30000, 'adiantamento', $2)`, f.teamA, f.presID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO monthly_fees (team_id, reference_month, user_id, amount_cents, status) VALUES ($1, '2027-05-01', $2, 12000, 'PAID')`, f.teamA, f.memID); err != nil {
		t.Fatal(err)
	}

	// RBAC: não membro, membro e tesoureira.
	for _, tc := range []struct{ tok, code string }{{f.outTok, "FORBIDDEN"}, {f.memTok, "FORBIDDEN_ROLE"}, {f.tesTok, "FORBIDDEN_ROLE"}} {
		st, body := f.do(http.MethodPost, "/api/teams/"+f.teamA+"/switch-frequency", tc.tok, `{"paymentFrequency":"diaria"}`)
		if st != http.StatusForbidden || errorCode(body) != tc.code {
			t.Fatalf("RBAC: esperava 403 %s, veio %d %s", tc.code, st, body)
		}
	}

	st, body := f.do(http.MethodPost, "/api/teams/"+f.teamA+"/switch-frequency", f.presTok, `{"paymentFrequency":"diaria"}`)
	if st != http.StatusCreated {
		t.Fatalf("switch mensal->diaria: esperava 201, veio %d %s", st, body)
	}
	var b Team
	if err := json.Unmarshal([]byte(body), &b); err != nil {
		t.Fatal(err)
	}
	if b.OriginTeamID == nil || *b.OriginTeamID != f.teamA || b.Name != "Diária - Terça do Futsal" || b.Role != RolePresidente || b.LockedAt != nil {
		t.Fatalf("B incorreto: %+v", b)
	}
	if b.Kind != KindColetivo || b.VenueName != "Quadra Central" || b.Modality != ModalityFutsal || b.ValorAvulsoCents != 2500 {
		t.Fatalf("B não herdou campos fixos/modalidade/avulso: %+v", b)
	}
	if len(b.Weekdays) != 1 || b.Weekday != b.Weekdays[0] {
		t.Fatalf("diária deve ter weekday único sincronizado: %+v", b)
	}

	// A no banco: travado, renomeado e payment_frequency intacto.
	var nameA, freqA string
	var lockedA *time.Time
	if err := f.pool.QueryRow(ctx, `SELECT name, payment_frequency, locked_at FROM teams WHERE id=$1`, f.teamA).Scan(&nameA, &freqA, &lockedA); err != nil {
		t.Fatal(err)
	}
	if nameA != "Antigo - Terça do Futsal" || freqA != PaymentFrequencyMensal || lockedA == nil {
		t.Fatalf("A incorreto: name=%q freq=%q locked=%v", nameA, freqA, lockedA)
	}

	// Saldos e lançamentos.
	var sumA, sumB int64
	_ = f.pool.QueryRow(ctx, `SELECT COALESCE(SUM(signed_amount_cents),0) FROM ledger_entries WHERE team_id=$1`, f.teamA).Scan(&sumA)
	_ = f.pool.QueryRow(ctx, `SELECT COALESCE(SUM(signed_amount_cents),0) FROM ledger_entries WHERE team_id=$1`, b.ID).Scan(&sumB)
	if sumA != 0 || sumB != 50000 {
		t.Fatalf("saldos incorretos: A=%d (esperava 0) B=%d (esperava 50000)", sumA, sumB)
	}
	var outCents, inCents int64
	_ = f.pool.QueryRow(ctx, `SELECT signed_amount_cents FROM ledger_entries WHERE team_id=$1 AND kind='transfer_out'`, f.teamA).Scan(&outCents)
	_ = f.pool.QueryRow(ctx, `SELECT signed_amount_cents FROM ledger_entries WHERE team_id=$1 AND kind='transfer_in'`, b.ID).Scan(&inCents)
	if outCents != -50000 || inCents != 50000 {
		t.Fatalf("lançamentos de transferência errados: out=%d in=%d", outCents, inCents)
	}

	// Memberships idênticas.
	var sameMembers bool
	if err := f.pool.QueryRow(ctx, `SELECT (SELECT COUNT(*) FROM memberships WHERE team_id=$1) = (SELECT COUNT(*) FROM memberships WHERE team_id=$2)
		AND NOT EXISTS (SELECT 1 FROM memberships m1 WHERE m1.team_id=$1 AND NOT EXISTS (SELECT 1 FROM memberships m2 WHERE m2.team_id=$2 AND m2.user_id=m1.user_id AND m2.role=m1.role))`, f.teamA, b.ID).Scan(&sameMembers); err != nil {
		t.Fatal(err)
	}
	if !sameMembers {
		t.Fatal("memberships de B não conferem com A")
	}

	// Externos: só o ativo, com ID novo.
	var extCount int
	var extNick, extNewID string
	if err := f.pool.QueryRow(ctx, `SELECT COUNT(*), MAX(nickname), MAX(id::text) FROM team_externals WHERE team_id=$1 AND active=true`, b.ID).Scan(&extCount, &extNick, &extNewID); err != nil {
		t.Fatal(err)
	}
	if extCount != 1 || extNick != "Zé Ativo" || extNewID == extAtivoID {
		t.Fatalf("externos copiados incorretamente: count=%d nick=%q", extCount, extNick)
	}

	// monthly_fees de A inalteradas e nada em B.
	var feeCount, feeBCount int
	_ = f.pool.QueryRow(ctx, `SELECT COUNT(*) FROM monthly_fees WHERE team_id=$1 AND status='PAID' AND amount_cents=12000`, f.teamA).Scan(&feeCount)
	_ = f.pool.QueryRow(ctx, `SELECT COUNT(*) FROM monthly_fees WHERE team_id=$1`, b.ID).Scan(&feeBCount)
	if feeCount != 1 || feeBCount != 0 {
		t.Fatalf("monthly_fees de A alteradas ou copiadas: A=%d B=%d", feeCount, feeBCount)
	}
	if feeBCount != 0 {
		t.Fatalf("B não deveria ter monthly_fees copiadas: %d", feeBCount)
	}

	// Logs das 2 ações com snapshot de username.
	for _, l := range []struct{ teamID, action string }{{b.ID, "team.switch_created"}, {f.teamA, "team.locked_by_switch"}} {
		var actorName, oldV, newV string
		if err := f.pool.QueryRow(ctx, `SELECT actor_username, old_value, new_value FROM team_finance_logs WHERE team_id=$1 AND action=$2`, l.teamID, l.action).Scan(&actorName, &oldV, &newV); err != nil {
			t.Fatalf("log %s: %v", l.action, err)
		}
		if actorName != "Ana Presidente" || oldV != "mensal" || newV != "diaria" {
			t.Fatalf("log %s valores errados: %q %q %q", l.action, actorName, oldV, newV)
		}
	}

	// GET de A travado continua 200.
	stGet, _ := f.do(http.MethodGet, "/api/teams/"+f.teamA, f.presTok, "")
	if stGet != http.StatusOK {
		t.Fatalf("GET de A travado deveria ser 200, veio %d", stGet)
	}

	// Tentar derivar B (já derivado) -> 409 TEAM_IS_DERIVED.
	stB, bodyB := f.do(http.MethodPost, "/api/teams/"+b.ID+"/switch-frequency", f.presTok, switchMensalBody())
	if stB != http.StatusConflict || errorCode(bodyB) != "TEAM_IS_DERIVED" {
		t.Fatalf("derivar B: esperava 409 TEAM_IS_DERIVED, veio %d %s", stB, bodyB)
	}
	// Tentar derivar A pela 2ª vez -> 409, sem criar nova linha.
	var countA int
	_ = f.pool.QueryRow(ctx, `SELECT COUNT(*) FROM teams WHERE origin_team_id=$1`, f.teamA).Scan(&countA)
	stA2, _ := f.do(http.MethodPost, "/api/teams/"+f.teamA+"/switch-frequency", f.presTok, `{"paymentFrequency":"diaria"}`)
	var countAAfter int
	_ = f.pool.QueryRow(ctx, `SELECT COUNT(*) FROM teams WHERE origin_team_id=$1`, f.teamA).Scan(&countAAfter)
	if stA2 != http.StatusConflict || countA != 1 || countAAfter != 1 {
		t.Fatalf("2ª derivação de A: status=%d count=%d/%d", stA2, countA, countAAfter)
	}
}

func TestSwitchFrequencySQLConcorrenciaESaldoZero(t *testing.T) {
	f := setupSwitchSQLFixture(t)
	ctx := f.ctx

	// Caso S == 0: nenhum lançamento de transferência.
	teamZero := f.mkMensalTeam("Racha Saldo Zero", f.presID)
	if _, err := f.pool.Exec(ctx, `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, 'presidente')`, teamZero, f.presID); err != nil {
		t.Fatal(err)
	}
	st0, body0 := f.do(http.MethodPost, "/api/teams/"+teamZero+"/switch-frequency", f.presTok, `{"paymentFrequency":"diaria"}`)
	if st0 != http.StatusCreated {
		t.Fatalf("switch saldo zero: %d %s", st0, body0)
	}
	var b0 Team
	_ = json.Unmarshal([]byte(body0), &b0)
	var ledB0 int
	_ = f.pool.QueryRow(ctx, `SELECT COUNT(*) FROM ledger_entries WHERE team_id=$1`, b0.ID).Scan(&ledB0)
	if ledB0 != 0 {
		t.Fatalf("saldo zero não deveria gerar lançamentos em B: %d", ledB0)
	}

	// Concorrência: 2 switches simultâneos em A_conc -> exatamente 1 derivado e 1 transferência.
	teamConc := f.mkMensalTeam("Racha Concorrente", f.presID)
	if _, err := f.pool.Exec(ctx, `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, 'presidente'), ($1, $3, 'tesoureira')`, teamConc, f.presID, f.tesID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO ledger_entries (team_id, kind, signed_amount_cents, note, created_by) VALUES ($1, 'charge_payment', 25000, 'caixa', $2)`, teamConc, f.presID); err != nil {
		t.Fatal(err)
	}

	statuses := make(chan int, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			st, _ := f.do(http.MethodPost, "/api/teams/"+teamConc+"/switch-frequency", f.presTok, `{"paymentFrequency":"diaria"}`)
			statuses <- st
		}()
	}
	wg.Wait()
	close(statuses)
	got201, got409 := 0, 0
	for st := range statuses {
		if st == http.StatusCreated {
			got201++
		} else if st == http.StatusConflict {
			got409++
		}
	}
	var derivedCount, logCount int
	var balConc, balDerived int64
	_ = f.pool.QueryRow(ctx, `SELECT COUNT(*) FROM teams WHERE origin_team_id=$1`, teamConc).Scan(&derivedCount)
	_ = f.pool.QueryRow(ctx, `SELECT COALESCE(SUM(signed_amount_cents),0) FROM ledger_entries WHERE team_id=$1`, teamConc).Scan(&balConc)
	_ = f.pool.QueryRow(ctx, `SELECT COALESCE(SUM(l.signed_amount_cents),0) FROM ledger_entries l JOIN teams t ON t.id=l.team_id WHERE t.origin_team_id=$1`, teamConc).Scan(&balDerived)
	_ = f.pool.QueryRow(ctx, `SELECT COUNT(*) FROM team_finance_logs WHERE action='team.locked_by_switch' AND team_id=$1`, teamConc).Scan(&logCount)
	if got201 != 1 || got409 != 1 || derivedCount != 1 || balConc != 0 || balDerived != 25000 || logCount != 1 {
		t.Fatalf("concorrência falhou: 201=%d 409=%d derivados=%d saldoA=%d saldoB=%d logsA=%d", got201, got409, derivedCount, balConc, balDerived, logCount)
	}
}
