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
	"futebas/gateway/internal/token"
)

type pgEnv struct {
	pool    *pgxpool.Pool
	mux     http.Handler
	tokens  *token.Manager
	ids     map[string]string
	gameA   string
	gameB   string
	extAct  string
	extDead string
}

func newPgEnv(t *testing.T) *pgEnv {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL ausente; pulando integração SQL de paymenttasks")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		t.Fatalf("ParseConfig: %v", err)
	}
	schema := fmt.Sprintf("paymenttasks_test_%d", time.Now().UnixNano())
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

	migrationFiles := []string{
		"../auth/migrations/001_init.sql",
		"../team/migrations/002_mvp_slice.sql",
		"../team/migrations/003_payment_periodicity.sql",
		"../team/migrations/004_lote5_home_racha_jogos.sql",
		"../team/migrations/005_saldo_baixas_ledger.sql",
		"../team/migrations/007_mensal_config_audit.sql",
	}
	for _, f := range migrationFiles {
		sql, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("ler migration %s: %v", f, err)
		}
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("aplicar migration %s: %v", f, err)
		}
	}

	e := &pgEnv{pool: pool, ids: map[string]string{}}
	for _, k := range []string{"pres", "treas", "mem", "other", "memberB"} {
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO users (email, name, provider)
VALUES (gen_random_uuid()::text || '@pt.test', $1, 'email') RETURNING id`, "Nome "+k).Scan(&id); err != nil {
			t.Fatalf("inserir user %s: %v", k, err)
		}
		e.ids[k] = id
	}
	teamA := e.insertTeam(t, "Racha A", e.ids["pres"])
	teamB := e.insertTeam(t, "Racha B", e.ids["other"])
	e.ids["teamA"], e.ids["teamB"] = teamA, teamB
	e.addMember(t, teamA, e.ids["pres"], "presidente")
	e.addMember(t, teamA, e.ids["treas"], "tesoureira")
	e.addMember(t, teamA, e.ids["mem"], "membro")
	e.addMember(t, teamB, e.ids["other"], "presidente")
	e.addMember(t, teamB, e.ids["memberB"], "membro")

	e.gameA = e.insertGame(t, teamA)
	e.gameB = e.insertGame(t, teamB)
	externalsSeed := []struct {
		key, nick string
		active    bool
	}{{"extAct", "Externo Ativo", true}, {"extDead", "Externo Inativo", false}}
	for _, s := range externalsSeed {
		var id string
		err := pool.QueryRow(ctx, `INSERT INTO team_externals (team_id, nickname, active, created_by)
VALUES ($1, $2, $3, $4) RETURNING id`, teamA, s.nick, s.active, e.ids["pres"]).Scan(&id)
		if err != nil {
			t.Fatalf("inserir externo: %v", err)
		}
		e.ids[s.key] = id
	}
	e.extAct, e.extDead = e.ids["extAct"], e.ids["extDead"]

	// Dados contábeis pré-existentes (baixa em monthly_fees, charge PAID e lançamento no ledger).
	var feeID, rsvpID, chargeID string
	if err := pool.QueryRow(ctx, `INSERT INTO monthly_fees (team_id, reference_month, user_id, amount_cents, status, paid_at, paid_by)
VALUES ($1, '2027-04-01', $2, 5000, 'PAID', now(), $3) RETURNING id::text`,
		teamA, e.ids["mem"], e.ids["treas"]).Scan(&feeID); err != nil {
		t.Fatalf("inserir monthly_fee: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO game_rsvps (game_id, user_id, status)
VALUES ($1, $2, 'confirmed') RETURNING id::text`, e.gameA, e.ids["mem"]).Scan(&rsvpID); err != nil {
		t.Fatalf("inserir rsvp: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO charges (team_id, game_id, rsvp_id, amount_cents, status)
VALUES ($1, $2, $3, 5000, 'PAID') RETURNING id::text`, teamA, e.gameA, rsvpID).Scan(&chargeID); err != nil {
		t.Fatalf("inserir charge: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO ledger_entries (team_id, charge_id, kind, signed_amount_cents, created_by)
VALUES ($1, $2, 'charge_payment', 5000, $3)`, teamA, chargeID, e.ids["mem"]); err != nil {
		t.Fatalf("inserir ledger_entry: %v", err)
	}

	tokens, err := token.NewManager("0123456789abcdef0123456789abcdef", "pt-pg", "pt-pg")
	if err != nil {
		t.Fatal(err)
	}
	e.tokens = tokens
	h := NewHandler(NewPgRepository(pool))
	e.mux = auth.NewHandler(nil, tokens, "").AuthMiddleware(h.Routes())
	return e
}

func (e *pgEnv) insertTeam(t *testing.T, name, creator string) string {
	var id string
	err := e.pool.QueryRow(context.Background(), `INSERT INTO teams (name, kind, rent_amount_cents, invite_code, created_by)
VALUES ($1, 'racha_ancora', 50000, $2, $3) RETURNING id::text`, name, "inv-"+name+fmt.Sprint(time.Now().UnixNano()), creator).Scan(&id)
	if err != nil {
		t.Fatalf("inserir time: %v", err)
	}
	return id
}

func (e *pgEnv) addMember(t *testing.T, teamID, userID, role string) {
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, $3)`, teamID, userID, role); err != nil {
		t.Fatalf("inserir membership: %v", err)
	}
}

func (e *pgEnv) insertGame(t *testing.T, teamID string) string {
	var id string
	err := e.pool.QueryRow(context.Background(), `INSERT INTO game_sessions (team_id, starts_at, closes_at, rent_amount_cents, created_by)
VALUES ($1, now(), now() - interval '48 hours', 50000, $2) RETURNING id::text`, teamID, e.ids["pres"]).Scan(&id)
	if err != nil {
		t.Fatalf("inserir game_session: %v", err)
	}
	return id
}

func (e *pgEnv) call(t *testing.T, method, path, userKey string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if userKey != "" {
		pair, err := e.tokens.IssuePair(e.ids[userKey], userKey+"@pt.test", userKey)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+pair.AccessToken)
	}
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

func (e *pgEnv) bearer(t *testing.T, userKey string) string {
	t.Helper()
	pair, err := e.tokens.IssuePair(e.ids[userKey], userKey+"@pt.test", userKey)
	if err != nil {
		t.Fatal(err)
	}
	return pair.AccessToken
}

func (e *pgEnv) accountingSnapshot(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	var snap string
	err := e.pool.QueryRow(ctx, `
SELECT
  (SELECT count(*)::text || ':' || COALESCE(sum(amount_cents), 0)::text FROM monthly_fees) || '|' ||
  (SELECT string_agg(status || ':' || COALESCE(paid_at::text, 'null'), ',') FROM monthly_fees) || '|' ||
  (SELECT count(*)::text || ':' || COALESCE(sum(amount_cents), 0)::text FROM charges) || '|' ||
  (SELECT count(*)::text || ':' || COALESCE(sum(signed_amount_cents), 0)::text FROM ledger_entries) || '|' ||
  (SELECT string_agg(user_id::text || '=' || role, ',' ORDER BY user_id) FROM memberships)`).Scan(&snap)
	if err != nil {
		t.Fatalf("snapshot contábil: %v", err)
	}
	return snap
}

func TestPgConcurrentUpsertIsolationAndAccounting(t *testing.T) {
	e := newPgEnv(t)
	base := "/api/teams/" + e.ids["teamA"] + "/payment-tasks"
	before := e.accountingSnapshot(t)

	// Concorrência: 2 goroutines na mesma chave mensal (alvo member mem).
	presToken := e.bearer(t, "pres")
	treasToken := e.bearer(t, "treas")
	recCh := make(chan *httptest.ResponseRecorder, 2)
	for _, key := range []string{"lavar_coletes", "levar_bola"} {
		go func(k string) {
			body, _ := json.Marshal(map[string]any{
				"month": "2027-03", "targetType": "member", "targetId": e.ids["mem"], "taskKey": k,
			})
			req := httptest.NewRequest(http.MethodPost, base, bytes.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+presToken)
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			e.mux.ServeHTTP(rec, req)
			recCh <- rec
		}(key)
	}
	for i := 0; i < 2; i++ {
		if rec := <-recCh; rec.Code != http.StatusOK {
			t.Fatalf("POST concorrente retornou %d: %s", rec.Code, rec.Body.String())
		}
	}

	ctx := context.Background()
	var monthCount int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM payment_task_settlements
WHERE team_id = $1 AND reference_month = '2027-03-01' AND target_user_id = $2`, e.ids["teamA"], e.ids["mem"]).Scan(&monthCount); err != nil {
		t.Fatal(err)
	}
	if monthCount != 1 {
		t.Fatalf("esperado exatamente 1 linha mensal após concorrência, veio %d", monthCount)
	}

	// Concorrência diária com alvo externo (2 goroutines).
	recChDaily := make(chan *httptest.ResponseRecorder, 2)
	for _, note := range []string{"nota um", "nota dois"} {
		go func(n string) {
			body, _ := json.Marshal(map[string]any{
				"gameId": e.gameA, "targetType": "external", "targetId": e.extAct, "taskKey": "outros", "note": n,
			})
			req := httptest.NewRequest(http.MethodPost, base, bytes.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+treasToken)
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			e.mux.ServeHTTP(rec, req)
			recChDaily <- rec
		}(note)
	}
	for i := 0; i < 2; i++ {
		if rec := <-recChDaily; rec.Code != http.StatusOK {
			t.Fatalf("POST diário concorrente retornou %d: %s", rec.Code, rec.Body.String())
		}
	}
	var gameCount int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM payment_task_settlements
WHERE game_id = $1 AND target_external_id = $2`, e.gameA, e.extAct).Scan(&gameCount); err != nil || gameCount != 1 {
		t.Fatalf("esperado 1 linha diária, veio %d (err=%v)", gameCount, err)
	}

	// gameId cross-team -> 404 no GET e no POST.
	if rec := e.call(t, http.MethodGet, base+"?gameId="+e.gameB, "mem", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("GET gameId cross-team esperado 404, veio %d", rec.Code)
	}
	if rec := e.call(t, http.MethodPost, base, "pres", map[string]any{
		"gameId": e.gameB, "targetType": "member", "targetId": e.ids["mem"], "taskKey": "levar_bola",
	}); rec.Code != http.StatusNotFound {
		t.Fatalf("POST gameId cross-team esperado 404, veio %d", rec.Code)
	}

	// Externo inativado depois da quitação continua listado com o nickname.
	if _, err := e.pool.Exec(ctx, `UPDATE team_externals SET active = false WHERE id = $1`, e.extAct); err != nil {
		t.Fatal(err)
	}
	recList := e.call(t, http.MethodGet, base+"?gameId="+e.gameA, "mem", nil)
	var listed PaymentTasksResponse
	_ = json.Unmarshal(recList.Body.Bytes(), &listed)
	if recList.Code != http.StatusOK || len(listed.Items) != 1 || listed.Items[0].TargetName != "Externo Ativo" || listed.Items[0].TargetType != "external" {
		t.Fatalf("listagem de externo inativo incorreta: %d %+v", recList.Code, listed.Items)
	}

	// DELETE: membro 403, tesoureira/presidente 204 idempotente, cross-team protegido.
	var dailyID string
	_ = e.pool.QueryRow(ctx, `SELECT id::text FROM payment_task_settlements WHERE game_id = $1`, e.gameA).Scan(&dailyID)
	assertErr(t, e.call(t, http.MethodDelete, base+"/"+dailyID, "mem", nil), http.StatusForbidden, "FORBIDDEN_ROLE")
	if rec := e.call(t, http.MethodDelete, "/api/teams/"+e.ids["teamB"]+"/payment-tasks/"+dailyID, "other", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE cross-team deveria devolver 204, veio %d", rec.Code)
	}
	// Linha de teamA continua existindo após DELETE cross-team no path do time B.
	var stillThere int
	_ = e.pool.QueryRow(ctx, `SELECT count(*) FROM payment_task_settlements WHERE id = $1 AND team_id = $2`, dailyID, e.ids["teamA"]).Scan(&stillThere)
	if stillThere != 1 {
		t.Fatal("DELETE cross-team apagou linha de outro time")
	}
	for i := 0; i < 2; i++ {
		if rec := e.call(t, http.MethodDelete, base+"/"+dailyID, "pres", nil); rec.Code != http.StatusNoContent {
			t.Fatalf("DELETE %d esperado 204, veio %d", i, rec.Code)
		}
	}

	// Lista mensal tinha 1 item; apaga por id e confirma que some do GET.
	monthList := decodeList(t, e.call(t, http.MethodGet, base+"?month=2027-03", "mem", nil))
	if len(monthList) != 1 {
		t.Fatalf("esperado 1 item mensal, veio %d", len(monthList))
	}
	if rec := e.call(t, http.MethodDelete, base+"/"+monthList[0].ID, "treas", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE mensal esperado 204, veio %d", rec.Code)
	}
	if got := decodeList(t, e.call(t, http.MethodGet, base+"?month=2027-03", "mem", nil)); len(got) != 0 {
		t.Fatalf("item mensal deveria ter sumido, sobrou %+v", got)
	}

	// Isolamento contábil absoluto: monthly_fees (inclusive baixa PAID), charges, ledger e roles intactos.
	after := e.accountingSnapshot(t)
	if before != after {
		t.Fatalf("tabelas contábeis/RBAC alteradas:\nantes: %s\ndepois: %s", before, after)
	}
}
