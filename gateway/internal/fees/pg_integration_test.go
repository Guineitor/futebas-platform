package fees

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"futebas/gateway/internal/auth"
	"futebas/gateway/internal/team"
	"futebas/gateway/internal/token"
)

type pgFeeEnv struct {
	pool    *pgxpool.Pool
	tokens  *token.Manager
	users   map[string]string
	userIDs []string
}

func newPgFeeEnv(t *testing.T) *pgFeeEnv {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL ausente; pulando integração SQL de fees")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		t.Fatalf("ParseConfig: %v", err)
	}
	schema := fmt.Sprintf("fees_test_%d", time.Now().UnixNano())
	cfg.ConnConfig.RuntimeParams["search_path"] = schema

	bootstrap, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatalf("pool bootstrap: %v", err)
	}
	if _, err := bootstrap.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
		bootstrap.Close()
		t.Fatalf("criar schema isolado: %v", err)
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		_, _ = bootstrap.Exec(context.Background(), `DROP SCHEMA `+schema+` CASCADE`)
		bootstrap.Close()
		t.Fatalf("pool isolado: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = bootstrap.Exec(context.Background(), `DROP SCHEMA `+schema+` CASCADE`)
		bootstrap.Close()
	})

	for _, m := range []string{auth.MigrationSQL, team.MigrationSQL, team.PaymentMigrationSQL, team.Lote5MigrationSQL, team.LedgerBaixasMigrationSQL, team.MensalCutoffMigrationSQL, team.MensalConfigAuditMigrationSQL} {
		if _, err := pool.Exec(ctx, m); err != nil {
			t.Fatalf("aplicar migration: %v", err)
		}
	}
	e := &pgFeeEnv{pool: pool, users: map[string]string{}}
	for _, key := range []string{"treas", "pres", "mem1", "mem2", "out"} {
		id := e.newUser(t, key)
		e.users[key] = id
	}
	tokens, err := token.NewManager("0123456789abcdef0123456789abcdef", "fees-pg", "fees-pg")
	if err != nil {
		t.Fatal(err)
	}
	e.tokens = tokens
	return e
}

func (e *pgFeeEnv) newUser(t *testing.T, label string) string {
	t.Helper()
	var id string
	err := e.pool.QueryRow(context.Background(), `INSERT INTO users (email, name, provider)
VALUES (gen_random_uuid()::text || '@fees.test', $1, 'email') RETURNING id`, label).Scan(&id)
	if err != nil {
		t.Fatalf("inserir usuária %s: %v", label, err)
	}
	e.userIDs = append(e.userIDs, id)
	return id
}

func (e *pgFeeEnv) newTeam(t *testing.T, freq, weekday string, rent int64, dueDay *int, members map[string]string) string {
	t.Helper()
	ctx := context.Background()
	var teamID string
	err := e.pool.QueryRow(ctx, `INSERT INTO teams (name, kind, weekday, rent_amount_cents, invite_code, created_by, payment_frequency, payment_due_day)
VALUES ('Racha Fees IT', 'racha_ancora', $1, $2, 'fees-it-' || gen_random_uuid()::text, $3, $4, $5) RETURNING id`,
		weekday, rent, e.users["pres"], freq, dueDay).Scan(&teamID)
	if err != nil {
		t.Fatalf("inserir team: %v", err)
	}
	for key, role := range members {
		if _, err := e.pool.Exec(ctx, `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, $3)`,
			teamID, e.users[key], role); err != nil {
			t.Fatalf("inserir membership: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), `DELETE FROM teams WHERE id = $1`, teamID)
	})
	return teamID
}

func (e *pgFeeEnv) handlerAt(ts time.Time) http.Handler {
	mux := http.NewServeMux()
	RegisterRoutes(mux, NewHandler(NewPgRepository(e.pool)).WithClock(func() time.Time { return ts }))
	return auth.NewHandler(nil, e.tokens, "").AuthMiddleware(mux)
}

func (e *pgFeeEnv) do(t *testing.T, h http.Handler, method, path, userKey, body string) (int, []byte) {
	t.Helper()
	var rdr *bytes.Reader
	if body != "" {
		rdr = bytes.NewReader([]byte(body))
	} else {
		rdr = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rdr)
	if e.tokens != nil && userKey != "" {
		pair, err := e.tokens.IssuePair(e.users[userKey], userKey+"@fees.test", userKey)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+pair.AccessToken)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func TestPgRateioSomaExataConcorrenteEIsolamentoContabil(t *testing.T) {
	e := newPgFeeEnv(t)
	day := 10
	members := map[string]string{"treas": "tesoureira", "pres": "presidente", "mem1": "membro", "mem2": "membro"}
	teamID := e.newTeam(t, "mensal", "sábado", 80000, &day, members)
	// 7 membros para testar resto de centavos com soma exata.
	for i := 0; i < 3; i++ {
		uid := e.newUser(t, "extra")
		if _, err := e.pool.Exec(context.Background(), `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, 'membro')`, teamID, uid); err != nil {
			t.Fatal(err)
		}
	}

	ts, _ := time.Parse(time.RFC3339, "2027-02-15T12:00:00Z")
	h := e.handlerAt(ts)
	url := "/api/teams/" + teamID + "/monthly-fees?month=2027-02"

	// 8 GETs simultâneos: geração deve ocorrer uma única vez.
	var wg sync.WaitGroup
	codes := make(chan int, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, url, nil)
			pair, _ := e.tokens.IssuePair(e.users["mem1"], "m@fees.test", "mem1")
			req.Header.Set("Authorization", "Bearer "+pair.AccessToken)
			h.ServeHTTP(rec, req)
			codes <- rec.Code
		}()
	}
	wg.Wait()
	close(codes)
	for c := range codes {
		if c != http.StatusOK {
			t.Fatalf("GET concorrente retornou %d", c)
		}
	}

	var count int
	var sum int64
	if err := e.pool.QueryRow(context.Background(), `SELECT COUNT(*), COALESCE(SUM(amount_cents),0)
FROM monthly_fees WHERE team_id = $1 AND reference_month = '2027-02-01'`, teamID).Scan(&count, &sum); err != nil {
		t.Fatal(err)
	}
	if count != 7 || sum != 80000 {
		t.Fatalf("esperado 7 linhas somando 80000, veio count=%d sum=%d", count, sum)
	}
}

func TestPgExemploNumericoESemEscritaNoLedger(t *testing.T) {
	e := newPgFeeEnv(t)
	day := 10
	ts, _ := time.Parse(time.RFC3339, "2027-02-15T12:00:00Z")
	h := e.handlerAt(ts)
	// Exemplo numérico com 4 membros: 4 parcelas de 20000, 1 baixa -> paid 20000 e remaining 60000.
	members4 := map[string]string{"treas": "tesoureira", "pres": "presidente", "mem1": "membro", "mem2": "membro"}
	team4 := e.newTeam(t, "mensal", "sábado", 80000, &day, members4)
	st, body := e.do(t, h, http.MethodGet, "/api/teams/"+team4+"/monthly-fees?month=2027-02", "mem1", "")
	if st != 200 {
		t.Fatalf("GET team4 status %d: %s", st, body)
	}
	var res MonthlyFeesResponse
	_ = json.Unmarshal(body, &res)
	if res.MonthlyTargetCents != 80000 || res.BaseAmountCents != 20000 || res.PaidCents != 0 || res.RemainingCents != 80000 {
		t.Fatalf("resumo inicial team4 incorreto: %+v", res)
	}
	st, body = e.do(t, h, http.MethodPost, "/api/teams/"+team4+"/monthly-fees/"+e.users["mem1"]+"/settle", "treas", `{"month":"2027-02"}`)
	if st != 200 {
		t.Fatalf("settle status %d: %s", st, body)
	}
	_, body = e.do(t, h, http.MethodGet, "/api/teams/"+team4+"/monthly-fees?month=2027-02", "mem1", "")
	_ = json.Unmarshal(body, &res)
	if res.PaidCents != 20000 || res.RemainingCents != 60000 {
		t.Fatalf("resumo após baixa incorreto: %+v", res)
	}
	// Mês de 5 ocorrências (jan/2027 tem 5 sábados): meta continua o valor cheio 80000.
	_, body = e.do(t, h, http.MethodGet, "/api/teams/"+team4+"/monthly-fees?month=2027-01", "mem1", "")
	_ = json.Unmarshal(body, &res)
	if res.MonthlyTargetCents != 80000 || res.BaseAmountCents != 20000 || len(res.Fees) != 4 {
		t.Fatalf("mês com 5 ocorrências incorreto: %+v", res)
	}
	// Baixa credita 20000 em ledger_entries (kind monthly_fee_payment) sem criar charges.
	var ledgerCount, chargeCount int
	var ledgerSum int64
	_ = e.pool.QueryRow(context.Background(), `SELECT COUNT(*), COALESCE(SUM(signed_amount_cents), 0) FROM ledger_entries WHERE team_id = $1 AND kind = 'monthly_fee_payment'`, team4).Scan(&ledgerCount, &ledgerSum)
	_ = e.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM charges WHERE team_id = $1`, team4).Scan(&chargeCount)
	if ledgerCount != 1 || ledgerSum != 20000 || chargeCount != 0 {
		t.Fatalf("ledger inesperado após baixa: ledger=%d sum=%d charges=%d", ledgerCount, ledgerSum, chargeCount)
	}
}

func TestPgBaixaRepetidaNaoDuplicaLedgerAposMigration007(t *testing.T) {
	e := newPgFeeEnv(t)
	day := 10
	ts, _ := time.Parse(time.RFC3339, "2027-03-15T12:00:00Z")
	h := e.handlerAt(ts)
	teamID := e.newTeam(t, "mensal", "sábado", 80000, &day,
		map[string]string{"pres": "presidente", "mem1": "membro"})

	ctx := context.Background()
	ledgerTotals := func() (int, int64) {
		var n int
		var sum int64
		if err := e.pool.QueryRow(ctx, `SELECT COUNT(*), COALESCE(SUM(signed_amount_cents), 0) FROM ledger_entries WHERE team_id = $1`, teamID).Scan(&n, &sum); err != nil {
			t.Fatalf("consultar ledger: %v", err)
		}
		return n, sum
	}
	_, _ = e.do(t, h, http.MethodGet, "/api/teams/"+teamID+"/monthly-fees?month=2027-03", "pres", "")

	memURL := "/api/teams/" + teamID + "/monthly-fees/" + e.users["mem1"] + "/settle"
	st, b1 := e.do(t, h, http.MethodPost, memURL, "pres", `{"month":"2027-03"}`)
	if st != 200 {
		t.Fatalf("settle membro status %d: %s", st, b1)
	}
	n1, sum1 := ledgerTotals()
	for i := 0; i < 3; i++ {
		st, b2 := e.do(t, h, http.MethodPost, memURL, "pres", `{"month":"2027-03"}`)
		if st != 200 || string(b1) != string(b2) {
			t.Fatalf("repeticao %d settle membro nao idempotente: st=%d b1=%s b2=%s", i, st, b1, b2)
		}
	}
	n2, sum2 := ledgerTotals()
	if n2 != n1 || sum2 != sum1 {
		t.Fatalf("ledger duplicou em baixa repetida de membro: antes=(%d,%d) depois=(%d,%d)", n1, sum1, n2, sum2)
	}

	extID := e.newExternal(t, teamID, "Externo Idem", true)
	extURL := "/api/teams/" + teamID + "/monthly-fees/externals/" + extID + "/settle"
	st, be1 := e.do(t, h, http.MethodPost, extURL, "pres", `{"month":"2027-03"}`)
	if st != 200 {
		t.Fatalf("settle externo status %d: %s", st, be1)
	}
	n3, sum3 := ledgerTotals()
	for i := 0; i < 3; i++ {
		st, be2 := e.do(t, h, http.MethodPost, extURL, "pres", `{"month":"2027-03"}`)
		if st != 200 || string(be1) != string(be2) {
			t.Fatalf("repeticao %d settle externo nao idempotente: st=%d be1=%s be2=%s", i, st, be1, be2)
		}
	}
	n4, sum4 := ledgerTotals()
	if n4 != n3 || sum4 != sum3 {
		t.Fatalf("ledger duplicou em baixa repetida de externo: antes=(%d,%d) depois=(%d,%d)", n3, sum3, n4, sum4)
	}
}

func TestPgBaixaConcorrentePreservaPaidAtOriginal(t *testing.T) {
	e := newPgFeeEnv(t)
	day := 10
	teamID := e.newTeam(t, "mensal", "sábado", 80000, &day,
		map[string]string{"treas": "tesoureira", "pres": "presidente", "mem1": "membro", "mem2": "membro"})
	url := "/api/teams/" + teamID + "/monthly-fees/" + e.users["mem1"] + "/settle"

	results := make(chan time.Time, 6)
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		ts := time.Date(2027, 2, 10+i, 9, 30, 0, 0, time.UTC)
		go func() {
			defer wg.Done()
			h := e.handlerAt(ts)
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, url, bytes.NewBufferString(`{"month":"2027-02"}`))
			pair, _ := e.tokens.IssuePair(e.users["treas"], "t@fees.test", "treas")
			req.Header.Set("Authorization", "Bearer "+pair.AccessToken)
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("settle concorrente status %d: %s", rec.Code, rec.Body.String())
				return
			}
			var out SettleResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
				t.Errorf("decode settle: %v", err)
				return
			}
			results <- out.PaidAt.UTC()
		}()
	}
	wg.Wait()
	close(results)

	var unique []time.Time
	seen := map[int64]bool{}
	for tm := range results {
		if !seen[tm.UnixNano()] {
			seen[tm.UnixNano()] = true
			unique = append(unique, tm)
		}
	}
	if len(unique) != 1 {
		t.Fatalf("baixas concorrentes devolveram paidAt distintos: %v", unique)
	}
	var dbPaidAt time.Time
	var paidBy string
	if err := e.pool.QueryRow(context.Background(), `SELECT paid_at, paid_by FROM monthly_fees
WHERE team_id = $1 AND user_id = $2 AND reference_month = '2027-02-01'`, teamID, e.users["mem1"]).Scan(&dbPaidAt, &paidBy); err != nil {
		t.Fatal(err)
	}
	if !dbPaidAt.UTC().Equal(unique[0]) || paidBy != e.users["treas"] {
		t.Fatalf("paid_at/paid_by persistidos divergem: db=%v want=%v paidBy=%s", dbPaidAt.UTC(), unique[0], paidBy)
	}

	// Novo membro entra após lote: ganha 1 linha com base atual e antigas não mudam.
	newUID := e.newUser(t, "new")
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, 'membro')`, teamID, newUID); err != nil {
		t.Fatal(err)
	}
	h := e.handlerAt(time.Date(2027, 2, 28, 12, 0, 0, 0, time.UTC))
	_, body := e.do(t, h, http.MethodGet, "/api/teams/"+teamID+"/monthly-fees?month=2027-02", "pres", "")
	var res MonthlyFeesResponse
	_ = json.Unmarshal(body, &res)
	if len(res.Fees) != 5 || res.BaseAmountCents != 16000 || res.PaidCents != 20000 || res.RemainingCents != 60000 {
		t.Fatalf("resumo com novo membro inesperado: %+v", res)
	}
	var newAmount int
	_ = e.pool.QueryRow(context.Background(), `SELECT amount_cents FROM monthly_fees WHERE team_id = $1 AND user_id = $2`, teamID, newUID).Scan(&newAmount)
	if newAmount != 16000 {
		t.Fatalf("novo membro deveria receber base atual 16000, veio %d", newAmount)
	}
}
