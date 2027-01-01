package paymenttasks

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"futebas/gateway/internal/auth"
	"futebas/gateway/internal/fees"
	"futebas/gateway/internal/team"
	"futebas/gateway/internal/token"
)

type consistencyEnv struct {
	pool   *pgxpool.Pool
	mux    http.Handler
	tokens *token.Manager
	ids    map[string]string
	gameID string
}

func newConsistencyEnv(t *testing.T) *consistencyEnv {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL ausente; pulando integração SQL de consistência paymenttasks/fees")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		t.Fatalf("ParseConfig: %v", err)
	}
	schema := fmt.Sprintf("pt_consistency_%d", time.Now().UnixNano())
	cfg.ConnConfig.RuntimeParams["search_path"] = schema

	bootstrap, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatalf("pool bootstrap: %v", err)
	}
	if _, err := bootstrap.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
		bootstrap.Close()
		t.Fatalf("criar schema: %v", err)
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

	migs := []string{
		auth.MigrationSQL, team.MigrationSQL, team.PaymentMigrationSQL, team.Lote5MigrationSQL,
		team.LedgerBaixasMigrationSQL, team.MensalCutoffMigrationSQL, team.MensalConfigAuditMigrationSQL,
	}
	for _, m := range migs {
		if _, err := pool.Exec(ctx, m); err != nil {
			t.Fatalf("aplicar migration: %v", err)
		}
	}

	e := &consistencyEnv{pool: pool, ids: map[string]string{}}
	for _, k := range []string{"pres", "treas", "mem1", "mem2"} {
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO users (email, name, provider)
VALUES (gen_random_uuid()::text || '@cons.test', $1, 'email') RETURNING id::text`, k).Scan(&id); err != nil {
			t.Fatalf("inserir user %s: %v", k, err)
		}
		e.ids[k] = id
	}
	var teamID string
	if err := pool.QueryRow(ctx, `INSERT INTO teams
    (name, kind, rent_amount_cents, invite_code, created_by, payment_frequency, payment_due_day, member_monthly_fee_cents)
VALUES ('Mensal', 'racha_ancora', 100000, $1, $2, 'mensal', 10, 20000) RETURNING id::text`,
		"inv-cons-"+fmt.Sprint(time.Now().UnixNano()), e.ids["pres"]).Scan(&teamID); err != nil {
		t.Fatalf("inserir time mensal: %v", err)
	}
	e.ids["team"] = teamID
	for k, role := range map[string]string{"pres": "presidente", "treas": "tesoureira", "mem1": "membro", "mem2": "membro"} {
		if _, err := pool.Exec(ctx, `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, $3)`, teamID, e.ids[k], role); err != nil {
			t.Fatalf("membership: %v", err)
		}
	}
	var extID string
	if err := pool.QueryRow(ctx, `INSERT INTO team_externals (team_id, nickname, active, created_by)
VALUES ($1, 'Ext Cons', true, $2) RETURNING id::text`, teamID, e.ids["pres"]).Scan(&extID); err != nil {
		t.Fatalf("inserir externo: %v", err)
	}
	e.ids["ext"] = extID
	if err := pool.QueryRow(ctx, `INSERT INTO game_sessions (team_id, starts_at, closes_at, rent_amount_cents, created_by)
VALUES ($1, now(), now() + interval '24 hours', 50000, $2) RETURNING id::text`, teamID, e.ids["pres"]).Scan(&e.gameID); err != nil {
		t.Fatalf("inserir jogo: %v", err)
	}

	tokens, err := token.NewManager("0123456789abcdef0123456789abcdef", "pt-cons", "pt-cons")
	if err != nil {
		t.Fatal(err)
	}
	e.tokens = tokens
	mux := http.NewServeMux()
	fees.RegisterRoutes(mux, fees.NewHandler(fees.NewPgRepository(pool)))
	RegisterRoutes(mux, NewHandler(NewPgRepository(pool)))
	e.mux = auth.NewHandler(nil, tokens, "").AuthMiddleware(mux)
	return e
}

func (e *consistencyEnv) call(t *testing.T, method, path, userKey string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	pair, err := e.tokens.IssuePair(e.ids[userKey], userKey+"@cons.test", userKey)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+pair.AccessToken)
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

func (e *consistencyEnv) feeState(t *testing.T, targetType, targetID, month string) (string, *string) {
	t.Helper()
	col := "user_id"
	if targetType == "external" {
		col = "external_id"
	}
	var status string
	var entryID *string
	err := e.pool.QueryRow(context.Background(), `SELECT status, payment_entry_id::text FROM monthly_fees
WHERE team_id = $1 AND `+col+` = $2 AND reference_month = $3::date`, e.ids["team"], targetID, month+"-01").Scan(&status, &entryID)
	if err != nil {
		t.Fatalf("ler monthly_fee: %v", err)
	}
	return status, entryID
}

func (e *consistencyEnv) ledgerSum(t *testing.T) int64 {
	t.Helper()
	var sum int64
	if err := e.pool.QueryRow(context.Background(),
		`SELECT COALESCE(sum(signed_amount_cents), 0) FROM ledger_entries WHERE team_id = $1`, e.ids["team"]).Scan(&sum); err != nil {
		t.Fatalf("somar ledger: %v", err)
	}
	return sum
}

func (e *consistencyEnv) taskIDs(t *testing.T, month, targetID string) []string {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT id::text FROM payment_task_settlements
WHERE team_id = $1 AND reference_month = $2::date AND game_id IS NULL
  AND (target_user_id::text = $3 OR target_external_id::text = $3)`, e.ids["team"], month+"-01", targetID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return ids
}

func (e *consistencyEnv) taskSettle(t *testing.T, targetType, targetID, month string) {
	t.Helper()
	rec := e.call(t, http.MethodPost, "/api/teams/"+e.ids["team"]+"/monthly-fees/task-settle", "treas", map[string]any{
		"month": month, "targetType": targetType, "targetId": targetID, "taskKey": "levar_bola", "note": "",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("task-settle esperado 200, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestPgTaskSettleLegacyDeleteConsistency(t *testing.T) {
	e := newConsistencyEnv(t)
	base := "/api/teams/" + e.ids["team"]
	initialLedger := e.ledgerSum(t)

	e.taskSettle(t, "member", e.ids["mem1"], "2027-06")
	if st, entry := e.feeState(t, "member", e.ids["mem1"], "2027-06"); st != "PAID" || entry != nil {
		t.Fatalf("esperado PAID por tarefa, veio %s entry=%v", st, entry)
	}
	ids := e.taskIDs(t, "2027-06", e.ids["mem1"])
	if len(ids) != 1 {
		t.Fatalf("esperado 1 tarefa, veio %d", len(ids))
	}

	if rec := e.call(t, http.MethodDelete, base+"/payment-tasks/"+ids[0], "treas", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE esperado 204, veio %d: %s", rec.Code, rec.Body.String())
	}
	if st, _ := e.feeState(t, "member", e.ids["mem1"], "2027-06"); st != "PENDING" {
		t.Fatalf("após DELETE legacy mensalidade deveria voltar PENDING, veio %s", st)
	}
	if got := e.taskIDs(t, "2027-06", e.ids["mem1"]); len(got) != 0 {
		t.Fatalf("tarefa deveria ter sido removida, restou %v", got)
	}
	if e.ledgerSum(t) != initialLedger {
		t.Fatal("DELETE legacy não deveria lançar débito no ledger de baixa por tarefa")
	}

	// Settle em dinheiro volta a funcionar creditando o ledger; reverse em seguida funciona.
	rec := e.call(t, http.MethodPost, base+"/monthly-fees/"+e.ids["mem1"]+"/settle", "treas", map[string]any{"month": "2027-06"})
	if rec.Code != http.StatusOK {
		t.Fatalf("settle dinheiro esperado 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	if st, entry := e.feeState(t, "member", e.ids["mem1"], "2027-06"); st != "PAID" || entry == nil {
		t.Fatalf("esperado PAID em dinheiro com payment_entry_id, veio %s entry=%v", st, entry)
	}
	if e.ledgerSum(t) != initialLedger+20000 {
		t.Fatalf("ledger deveria ter creditado 20000, diff=%d", e.ledgerSum(t)-initialLedger)
	}
	rec = e.call(t, http.MethodPost, base+"/monthly-fees/"+e.ids["mem1"]+"/reverse", "pres", map[string]any{"month": "2027-06", "reason": "Teste"})
	if rec.Code != http.StatusOK {
		t.Fatalf("reverse após settle esperado 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	if st, _ := e.feeState(t, "member", e.ids["mem1"], "2027-06"); st != "PENDING" {
		t.Fatalf("reverse deveria deixar PENDING, veio %s", st)
	}

	// Externo: task-settle -> DELETE legacy -> PENDING -> settle externo em dinheiro credita ledger.
	e.taskSettle(t, "external", e.ids["ext"], "2027-06")
	extTask := e.taskIDs(t, "2027-06", e.ids["ext"])
	if len(extTask) != 1 {
		t.Fatalf("esperado 1 tarefa externa, veio %d", len(extTask))
	}
	if rec := e.call(t, http.MethodDelete, base+"/payment-tasks/"+extTask[0], "pres", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE externo esperado 204, veio %d: %s", rec.Code, rec.Body.String())
	}
	if st, _ := e.feeState(t, "external", e.ids["ext"], "2027-06"); st != "PENDING" {
		t.Fatalf("mensalidade externa deveria voltar PENDING, veio %s", st)
	}
	rec = e.call(t, http.MethodPost, base+"/monthly-fees/externals/"+e.ids["ext"]+"/settle", "treas", map[string]any{"month": "2027-06"})
	if rec.Code != http.StatusOK {
		t.Fatalf("settle externo esperado 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	if st, entry := e.feeState(t, "external", e.ids["ext"], "2027-06"); st != "PAID" || entry == nil {
		t.Fatalf("externo deveria estar PAID em dinheiro, veio %s entry=%v", st, entry)
	}
}

func TestPgTaskSettleLegacyUpsertConsistency(t *testing.T) {
	e := newConsistencyEnv(t)
	base := "/api/teams/" + e.ids["team"]
	initialLedger := e.ledgerSum(t)

	e.taskSettle(t, "member", e.ids["mem2"], "2027-06")
	oldIDs := e.taskIDs(t, "2027-06", e.ids["mem2"])
	if len(oldIDs) != 1 {
		t.Fatalf("esperado 1 tarefa inicial, veio %d", len(oldIDs))
	}

	rec := e.call(t, http.MethodPost, base+"/payment-tasks", "pres", map[string]any{
		"month": "2027-06", "targetType": "member", "targetId": e.ids["mem2"], "taskKey": "sumula_caixa",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST legacy esperado 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	newIDs := e.taskIDs(t, "2027-06", e.ids["mem2"])
	if len(newIDs) != 1 || newIDs[0] == oldIDs[0] {
		t.Fatalf("Upsert deveria substituir a linha antiga, antes=%v depois=%v", oldIDs, newIDs)
	}
	// Sem PAID órfão de baixa por tarefa: mensalidade anterior foi revertida atomicamente.
	if st, _ := e.feeState(t, "member", e.ids["mem2"], "2027-06"); st != "PENDING" {
		t.Fatalf("Upsert legacy não pode deixar monthly_fees PAID órfão; veio %s", st)
	}

	// Settle em dinheiro após substituição credita ledger e protege contra nova baixa por tarefa.
	rec = e.call(t, http.MethodPost, base+"/monthly-fees/"+e.ids["mem2"]+"/settle", "treas", map[string]any{"month": "2027-06"})
	if rec.Code != http.StatusOK {
		t.Fatalf("settle esperado 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	if st, entry := e.feeState(t, "member", e.ids["mem2"], "2027-06"); st != "PAID" || entry == nil {
		t.Fatalf("esperado PAID com entry, veio %s %v", st, entry)
	}
	if e.ledgerSum(t) != initialLedger+20000 {
		t.Fatalf("ledger deveria ter 20000, veio %d", e.ledgerSum(t)-initialLedger)
	}
	rec = e.call(t, http.MethodPost, base+"/monthly-fees/task-settle", "pres", map[string]any{
		"month": "2027-06", "targetType": "member", "targetId": e.ids["mem2"], "taskKey": "lavar_coletes",
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("task-settle sobre pago em dinheiro esperado 409, veio %d", rec.Code)
	}
}

func TestPgPaymentTasksMoneyPaidAndDailyUnchanged(t *testing.T) {
	e := newConsistencyEnv(t)
	base := "/api/teams/" + e.ids["team"]

	// Baixa em dinheiro NUNCA pode ser revertida por CRUD legado de payment-tasks.
	if rec := e.call(t, http.MethodPost, base+"/monthly-fees/"+e.ids["mem1"]+"/settle", "treas", map[string]any{"month": "2027-07"}); rec.Code != http.StatusOK {
		t.Fatalf("settle dinheiro falhou: %d %s", rec.Code, rec.Body.String())
	}
	ledgerAfterSettle := e.ledgerSum(t)
	rec := e.call(t, http.MethodPost, base+"/payment-tasks", "pres", map[string]any{
		"month": "2027-07", "targetType": "member", "targetId": e.ids["mem1"], "taskKey": "levar_bola",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST legacy mensal esperado 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	ids := e.taskIDs(t, "2027-07", e.ids["mem1"])
	if len(ids) != 1 {
		t.Fatalf("esperado 1 tarefa, veio %d", len(ids))
	}
	if st, entry := e.feeState(t, "member", e.ids["mem1"], "2027-07"); st != "PAID" || entry == nil {
		t.Fatalf("Upsert legacy não pode reverter baixa em dinheiro: %s %v", st, entry)
	}
	if rec := e.call(t, http.MethodDelete, base+"/payment-tasks/"+ids[0], "treas", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE legacy esperado 204, veio %d", rec.Code)
	}
	if st, _ := e.feeState(t, "member", e.ids["mem1"], "2027-07"); st != "PAID" {
		t.Fatalf("DELETE legacy não pode reverter baixa em dinheiro: %s", st)
	}
	if e.ledgerSum(t) != ledgerAfterSettle {
		t.Fatal("ledger de baixa em dinheiro foi alterado por payment-tasks")
	}

	// Fluxo diário (game_id) intacto e sem efeito contábil.
	rec = e.call(t, http.MethodPost, base+"/payment-tasks", "treas", map[string]any{
		"gameId": e.gameID, "targetType": "member", "targetId": e.ids["mem2"], "taskKey": "levar_bola",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST diário esperado 200, veio %d", rec.Code)
	}
	var daily PaymentTaskItem
	_ = json.Unmarshal(rec.Body.Bytes(), &daily)
	if rec := e.call(t, http.MethodDelete, base+"/payment-tasks/"+daily.ID, "treas", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE diário esperado 204, veio %d", rec.Code)
	}
	if e.ledgerSum(t) != ledgerAfterSettle {
		t.Fatal("fluxo diário alterou ledger")
	}

	// Estorno canônico task-settle -> reverse segue funcionando.
	e.taskSettle(t, "member", e.ids["mem2"], "2027-08")
	rec = e.call(t, http.MethodPost, base+"/monthly-fees/"+e.ids["mem2"]+"/reverse", "treas", map[string]any{"month": "2027-08"})
	if rec.Code != http.StatusOK {
		t.Fatalf("reverse canônico esperado 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	if st, _ := e.feeState(t, "member", e.ids["mem2"], "2027-08"); st != "PENDING" {
		t.Fatalf("reverse canônico deveria deixar PENDING, veio %s", st)
	}
	if got := e.taskIDs(t, "2027-08", e.ids["mem2"]); len(got) != 0 {
		t.Fatalf("reverse canônico deveria remover tarefa, restou %v", got)
	}
}
