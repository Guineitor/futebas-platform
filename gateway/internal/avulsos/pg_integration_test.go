package avulsos

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"futebas/gateway/internal/auth"
	"futebas/gateway/internal/token"
)

type pgEnv struct {
	pool    *pgxpool.Pool
	tokens  *token.Manager
	mux     http.Handler
	users   map[string]string
	teamM   string
	teamD   string
	teamB   string
	gameM   string
	closesM time.Time
}

func newPgEnv(t *testing.T) *pgEnv {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL ausente; pulando integração SQL de avulsos")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		t.Fatalf("ParseConfig: %v", err)
	}
	schema := fmt.Sprintf("avulsos_test_%d", time.Now().UnixNano())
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

	migs := []string{auth.MigrationSQL}
	for _, f := range []string{"002_mvp_slice.sql", "003_payment_periodicity.sql", "004_lote5_home_racha_jogos.sql"} {
		raw, err := os.ReadFile("../team/migrations/" + f)
		if err != nil {
			t.Fatalf("ler migration %s: %v", f, err)
		}
		migs = append(migs, string(raw))
	}
	for _, m := range migs {
		if _, err := pool.Exec(ctx, m); err != nil {
			t.Fatalf("aplicar migration no schema isolado: %v", err)
		}
	}

	e := &pgEnv{pool: pool, users: map[string]string{}}
	for _, key := range []string{"pres", "tre", "mem", "out"} {
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO users (email, name, provider)
VALUES (gen_random_uuid()::text || '@avulsos.test', $1, 'email') RETURNING id`, key).Scan(&id); err != nil {
			t.Fatalf("inserir usuária: %v", err)
		}
		e.users[key] = id
	}
	e.teamM = e.insertTeam(t, "mensal", 2500, map[string]string{"pres": "presidente", "tre": "tesoureira", "mem": "membro"})
	e.teamD = e.insertTeam(t, "diaria", 1500, map[string]string{"mem": "membro"})
	e.teamB = e.insertTeam(t, "mensal", 2000, map[string]string{"out": "presidente"})
	base := time.Date(2027, 4, 1, 12, 0, 0, 0, time.UTC)
	e.closesM = base.Add(72 * time.Hour)
	e.gameM = e.insertGame(t, e.teamM, e.closesM)

	tokens, err := token.NewManager("0123456789abcdef0123456789abcdef", "avulsos-pg", "avulsos-pg")
	if err != nil {
		t.Fatal(err)
	}
	e.tokens = tokens
	var tick atomic.Int64
	h := NewHandler(NewPgRepository(pool)).WithClock(func() time.Time {
		return base.Add(time.Duration(tick.Add(1)) * time.Millisecond)
	})
	e.mux = auth.NewHandler(nil, tokens, "").AuthMiddleware(h.Routes())
	return e
}

func (e *pgEnv) insertTeam(t *testing.T, freq string, valor int64, members map[string]string) string {
	t.Helper()
	ctx := context.Background()
	var dueDay *int
	if freq == "mensal" {
		d := 10
		dueDay = &d
	}
	var id string
	err := e.pool.QueryRow(ctx, `INSERT INTO teams
(name, kind, rent_amount_cents, invite_code, created_by, payment_frequency, payment_due_day, valor_avulso_cents)
VALUES ('Racha Avulsos IT', 'racha_ancora', 50000, 'av-it-' || gen_random_uuid()::text, $1, $2, $3, $4) RETURNING id`,
		e.users["pres"], freq, dueDay, valor).Scan(&id)
	if err != nil {
		t.Fatalf("inserir team: %v", err)
	}
	for key, role := range members {
		if _, err := e.pool.Exec(ctx, `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, $3)`, id, e.users[key], role); err != nil {
			t.Fatalf("inserir membership: %v", err)
		}
	}
	return id
}

func (e *pgEnv) insertGame(t *testing.T, teamID string, closes time.Time) string {
	t.Helper()
	var id string
	err := e.pool.QueryRow(context.Background(), `INSERT INTO game_sessions
(team_id, starts_at, closes_at, rent_amount_cents, created_by)
VALUES ($1, $2, $3, 50000, $4) RETURNING id`, teamID, closes.Add(48*time.Hour), closes, e.users["pres"]).Scan(&id)
	if err != nil {
		t.Fatalf("inserir game_session: %v", err)
	}
	return id
}

func (e *pgEnv) do(t *testing.T, method, path, userKey, body string) (int, []byte) {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if userKey != "" {
		pair, err := e.tokens.IssuePair(e.users[userKey], userKey+"@avulsos.test", userKey)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+pair.AccessToken)
	}
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func (e *pgEnv) countRows(t *testing.T, table string) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM `+table).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

func TestPgAvulsosFluxoCompletoIsolamentoESnapshot(t *testing.T) {
	e := newPgEnv(t)
	url := "/api/teams/" + e.teamM + "/games/" + e.gameM + "/avulsos"

	// Lista inicial vazia serializa [].
	code, body := e.do(t, http.MethodGet, url, "mem", "")
	if code != http.StatusOK || !bytes.Contains(body, []byte(`"avulsos":[]`)) {
		t.Fatalf("GET inicial: code=%d body=%s", code, body)
	}

	// Snapshot 2500 persistido, case-insensitive unique index.
	code, body = e.do(t, http.MethodPost, url, "mem", `{"name":"  Carla Souza  ","isFirstTime":true}`)
	if code != http.StatusCreated {
		t.Fatalf("POST avulso: code=%d body=%s", code, body)
	}
	var first GameAvulso
	if err := json.Unmarshal(body, &first); err != nil {
		t.Fatal(err)
	}
	if first.Name != "Carla Souza" || first.AmountCents != 2500 || !first.IsFirstTime || first.Status != StatusPending {
		t.Fatalf("avulso persistido inesperado: %+v", first)
	}

	// Índice único (game_id, lower(name)) no Postgres real (API e SQL direto).
	if code, body = e.do(t, http.MethodPost, url, "tre", `{"name":"carla SOUZA"}`); code != http.StatusConflict || !bytes.Contains(body, []byte("AVULSO_EXISTS")) {
		t.Fatalf("duplicidade case-insensitive: code=%d body=%s", code, body)
	}
	_, err := e.pool.Exec(context.Background(), `INSERT INTO game_avulsos (game_id, name, amount_cents, created_by) VALUES ($1, 'CARLA SOUZA', 1, $2)`, e.gameM, e.users["mem"])
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("índice único deveria rejeitar com 23505, veio %v", err)
	}

	// Alterar valor do time não muda o avulso existente; valor 0 permitido.
	if _, err := e.pool.Exec(context.Background(), `UPDATE teams SET valor_avulso_cents = 7777 WHERE id = $1`, e.teamM); err != nil {
		t.Fatal(err)
	}
	code, body = e.do(t, http.MethodPost, url, "pres", `{"name":"Segunda Pessoa"}`)
	if code != http.StatusCreated || !bytes.Contains(body, []byte(`"amountCents":7777`)) {
		t.Fatalf("novo snapshot esperado 7777: code=%d body=%s", code, body)
	}
	if _, err := e.pool.Exec(context.Background(), `UPDATE teams SET valor_avulso_cents = 0 WHERE id = $1`, e.teamM); err != nil {
		t.Fatal(err)
	}
	code, body = e.do(t, http.MethodPost, url, "pres", `{"name":"Valor Zero"}`)
	if code != http.StatusCreated || !bytes.Contains(body, []byte(`"amountCents":0`)) {
		t.Fatalf("valor 0 deveria ser aceito: code=%d body=%s", code, body)
	}

	// Settle concorrente real no Postgres: todos 200, mesmo paidAt e amountCents preservados.
	settlePath := "/api/teams/" + e.teamM + "/avulsos/" + first.ID + "/settle"
	const n = 20
	codes := make([]int, n)
	paidAts := make([]string, n)
	amounts := make([]int64, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c, b := e.do(t, http.MethodPost, settlePath, "tre", "")
			codes[i] = c
			var r SettleGameAvulsoResponse
			_ = json.Unmarshal(b, &r)
			paidAts[i] = r.PaidAt.UTC().Format(time.RFC3339Nano)
			amounts[i] = r.AmountCents
		}(i)
	}
	wg.Wait()
	for i := 0; i < n; i++ {
		if codes[i] != http.StatusOK || paidAts[i] == "" || paidAts[i] != paidAts[0] || amounts[i] != 2500 {
			t.Fatalf("settle concorrente divergente em %d: code=%d paidAt=%s (esperado %s) amount=%d", i, codes[i], paidAts[i], paidAts[0], amounts[i])
		}
	}
	// Repetida depois preserva paid_at original no banco.
	_, body = e.do(t, http.MethodPost, settlePath, "pres", `{}`)
	var repeat SettleGameAvulsoResponse
	_ = json.Unmarshal(body, &repeat)
	if repeat.PaidAt.UTC().Format(time.RFC3339Nano) != paidAts[0] {
		t.Fatalf("paidAt original não preservado: %s vs %s", repeat.PaidAt, paidAts[0])
	}

	// GET após baixa mostra PAID e ordenação estável.
	_, body = e.do(t, http.MethodGet, url, "mem", "")
	var list GameAvulsosResponse
	_ = json.Unmarshal(body, &list)
	if len(list.Avulsos) != 3 || list.Avulsos[0].Status != StatusPaid || list.Avulsos[0].AmountCents != 2500 {
		t.Fatalf("lista após settle inesperada: %+v", list.Avulsos)
	}

	// Cross-team: avulso/jogo de A acessado por out na URL de B.
	settleCross := "/api/teams/" + e.teamB + "/avulsos/" + first.ID + "/settle"
	if code, _ = e.do(t, http.MethodPost, settleCross, "out", `{}`); code != http.StatusNotFound {
		t.Fatalf("settle cross-team esperado 404, veio %d", code)
	}
	if code, _ = e.do(t, http.MethodGet, "/api/teams/"+e.teamB+"/games/"+e.gameM+"/avulsos", "out", ""); code != http.StatusNotFound {
		t.Fatalf("GET cross-team esperado 404, veio %d", code)
	}
	if code, _ = e.do(t, http.MethodPost, settlePath, "out", `{}`); code != http.StatusForbidden {
		t.Fatalf("out no time A sem membership esperado 403, veio %d", code)
	}

	// Racha diário: GET 200 (lista vazia), POST 422 AVULSO_ONLY_MONTHLY.
	diaURL := "/api/teams/" + e.teamD + "/games/"
	var gameD string
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM game_sessions WHERE team_id=$1 LIMIT 1`, e.teamD).Scan(&gameD); err != nil || gameD == "" {
		gameD = e.insertGame(t, e.teamD, time.Now().Add(72*time.Hour))
	}
	diaURL += gameD + "/avulsos"
	if code, _ = e.do(t, http.MethodGet, diaURL, "mem", ""); code != http.StatusOK {
		t.Fatalf("GET diário esperado 200, veio %d", code)
	}
	if code, body = e.do(t, http.MethodPost, diaURL, "mem", `{"name":"Avulso Diario"}`); code != http.StatusUnprocessableEntity || !bytes.Contains(body, []byte("AVULSO_ONLY_MONTHLY")) {
		t.Fatalf("POST diário esperado 422 AVULSO_ONLY_MONTHLY: code=%d body=%s", code, body)
	}

	// Isolamento financeiro absoluto no banco real.
	for _, tbl := range []string{"game_rsvps", "monthly_fees", "charges", "ledger_entries"} {
		if got := e.countRows(t, tbl); got != 0 {
			t.Fatalf("tabela %s deveria continuar vazia, tem %d linhas", tbl, got)
		}
	}
	var teamRent, gameRent int64
	_ = e.pool.QueryRow(context.Background(), `SELECT rent_amount_cents FROM teams WHERE id=$1`, e.teamM).Scan(&teamRent)
	_ = e.pool.QueryRow(context.Background(), `SELECT rent_amount_cents FROM game_sessions WHERE id=$1`, e.gameM).Scan(&gameRent)
	if teamRent != 50000 || gameRent != 50000 {
		t.Fatalf("rent_amount_cents alterado: team=%d game=%d", teamRent, gameRent)
	}
}
