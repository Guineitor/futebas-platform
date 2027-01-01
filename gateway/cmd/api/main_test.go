package main

import (
	"bytes"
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
	"futebas/gateway/internal/booking"
	"futebas/gateway/internal/ledger"
	"futebas/gateway/internal/tasks"
	"futebas/gateway/internal/team"
	"futebas/gateway/internal/token"
)

func protectedTestRoutes() [][2]string {
	const (
		teamID   = "00000000-0000-0000-0000-000000000001"
		userID   = "00000000-0000-0000-0000-000000000002"
		gameID   = "00000000-0000-0000-0000-000000000003"
		chargeID = "00000000-0000-0000-0000-000000000004"
		taskID   = "00000000-0000-0000-0000-000000000005"
		avulsoID = "00000000-0000-0000-0000-000000000006"
	)
	base := "/api/teams/" + teamID
	game := base + "/games/" + gameID
	return [][2]string{
		{http.MethodPost, "/api/teams"},
		{http.MethodGet, "/api/teams"},
		{http.MethodPost, "/api/teams/join"},
		{http.MethodGet, base},
		{http.MethodGet, base + "/members"},
		{http.MethodPatch, base + "/members/" + userID + "/role"},
		{http.MethodPost, base + "/games"},
		{http.MethodGet, base + "/games"},
		{http.MethodGet, game},
		{http.MethodPost, game + "/rsvp"},
		{http.MethodPost, game + "/charges"},
		{http.MethodGet, game + "/charges"},
		{http.MethodPost, base + "/charges/" + chargeID + "/settle"},
		{http.MethodPost, base + "/charges/" + chargeID + "/reverse"},
		{http.MethodGet, base + "/ledger"},
		{http.MethodPost, game + "/tasks"},
		{http.MethodGet, game + "/tasks"},
		{http.MethodPatch, base + "/tasks/" + taskID},
		{http.MethodGet, base + "/monthly-fees"},
		{http.MethodPost, base + "/monthly-fees/" + userID + "/settle"},
		{http.MethodGet, game + "/avulsos"},
		{http.MethodPost, game + "/avulsos"},
		{http.MethodPost, base + "/avulsos/" + avulsoID + "/settle"},
		{http.MethodGet, base + "/payment-tasks"},
		{http.MethodPost, base + "/payment-tasks"},
		{http.MethodDelete, base + "/payment-tasks/" + taskID},
	}
}

func TestWithAPICORSPreflightAllowsDelete(t *testing.T) {
	h := withAPICORS(http.NotFoundHandler(), "http://localhost:4200")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodOptions, "/api/teams/x/payment-tasks/y", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("esperado 204, veio %d", rec.Code)
	}
	if !strings.Contains(rec.Header().Get("Access-Control-Allow-Methods"), "DELETE") {
		t.Fatalf("Allow-Methods sem DELETE: %q", rec.Header().Get("Access-Control-Allow-Methods"))
	}
}

func TestNewPoolAplicaMigration008Idempotente(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL nao definido")
	}
	pool, err := newPool(dbURL)
	if err != nil {
		t.Fatalf("newPool: %v", err)
	}
	defer pool.Close()
	if _, err := pool.Exec(context.Background(), team.Lote7UxMigrationSQL); err != nil {
		t.Fatalf("reaplicar Lote7UxMigrationSQL: %v", err)
	}
	for _, col := range [][2]string{
		{"teams", "schedule_slots"}, {"memberships", "has_ball"}, {"team_externals", "has_ball"},
	} {
		var exists bool
		if err := pool.QueryRow(context.Background(), `SELECT EXISTS (
			SELECT 1 FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = $1 AND column_name = $2
		)`, col[0], col[1]).Scan(&exists); err != nil || !exists {
			t.Fatalf("coluna %s.%s ausente após newPool: exists=%v err=%v", col[0], col[1], exists, err)
		}
	}
}

func TestAPIRequiresBearerOnAllRoutes(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, "postgres://futebas:futebas@127.0.0.1:1/nao_conecta?sslmode=disable")
	if err != nil {
		t.Fatalf("criar pool lazy: %v", err)
	}
	defer pool.Close()

	tokens, err := token.NewManager("segredo-de-teste-fut09-com-32-caracteres", "futebas-gateway", "futebas-app")
	if err != nil {
		t.Fatalf("criar token manager: %v", err)
	}
	svc, err := auth.NewService(auth.NewPgRepository(pool), tokens, auth.OAuthConfig{})
	if err != nil {
		t.Fatalf("criar auth service: %v", err)
	}
	authH := auth.NewHandler(svc, tokens, "")
	teamH := team.NewHandler(team.NewService(team.NewPgRepository(pool)))
	mux := newMux(authH, teamH, domainRegistrars(pool)...)

	routes := protectedTestRoutes()
	for _, route := range routes {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(route[0], route[1], nil))
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["error"] == nil {
			t.Fatalf("%s %s: esperado JSON com error, status=%d body=%s", route[0], route[1], rec.Code, rec.Body.String())
		}
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s: esperado 401, veio %d", route[0], route[1], rec.Code)
		}
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodOptions, "/api/teams", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("OPTIONS /api/teams: esperado 204, veio %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/auth/email/login", strings.NewReader("")))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST /auth/email/login inválido: esperado 400, veio %d (%s)", rec.Code, rec.Body.String())
	}
	t.Logf("verificadas %d combinações método+rota /api sem Bearer", len(routes))
}

type authPayload struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	User         struct {
		ID string `json:"id"`
	} `json:"user"`
}

type journeyEnv struct {
	t                                     *testing.T
	mux                                   http.Handler
	emailBase                             string
	tokenA, userAID, tokenB, userBID      string
	tokenC, userCID, tokenD, userDID      string
	teamAID, inviteCode, teamB2ID, gameID string
	chargeID, paidAmount, taskID          string
	amountCents                           int64
}

func (e *journeyEnv) request(method, path, bearer string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var data []byte
	if body != nil {
		var err error
		data, err = json.Marshal(body)
		if err != nil {
			e.t.Fatalf("marshal body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

func expectStatus(t *testing.T, rec *httptest.ResponseRecorder, statuses ...int) {
	t.Helper()
	for _, want := range statuses {
		if rec.Code == want {
			return
		}
	}
	t.Fatalf("status inesperado: veio %d, esperado %v, body=%s", rec.Code, statuses, rec.Body.String())
}

func decodeJSON(t *testing.T, rec *httptest.ResponseRecorder, dst any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), dst); err != nil {
		t.Fatalf("decodificar resposta (%s): %v", rec.Body.String(), err)
	}
}

func registerUser(t *testing.T, mux http.Handler, email string) authPayload {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"email": email, "password": "SenhaTeste123"})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/auth/email/register", bytes.NewReader(body)))
	expectStatus(t, rec, http.StatusOK, http.StatusCreated)
	var out authPayload
	decodeJSON(t, rec, &out)
	if out.AccessToken == "" || out.RefreshToken == "" || out.User.ID == "" {
		t.Fatalf("registro sem tokens/user.id: %+v", out)
	}
	return out
}

func (e *journeyEnv) register(label string) authPayload {
	return registerUser(e.t, e.mux, fmt.Sprintf("%s-%s@e2e.test", e.emailBase, label))
}

func (e *journeyEnv) joinTeam(token string) team.Team {
	e.t.Helper()
	rec := e.request(http.MethodPost, "/api/teams/join", token, map[string]string{"inviteCode": e.inviteCode})
	expectStatus(e.t, rec, http.StatusOK)
	var out team.Team
	decodeJSON(e.t, rec, &out)
	return out
}

func (e *journeyEnv) members() []team.Member {
	e.t.Helper()
	rec := e.request(http.MethodGet, "/api/teams/"+e.teamAID+"/members", e.tokenA, nil)
	expectStatus(e.t, rec, http.StatusOK)
	var out struct {
		Members []team.Member `json:"members"`
	}
	decodeJSON(e.t, rec, &out)
	return out.Members
}

func TestJornadaCompletaE2E(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL nao definido")
	}
	pool, err := newPool(dbURL)
	if err != nil {
		t.Fatalf("newPool: %v", err)
	}
	defer pool.Close()

	tokens, err := token.NewManager("segredo-de-teste-fut09-com-32-caracteres", "futebas-gateway", "futebas-app")
	if err != nil {
		t.Fatalf("token.NewManager: %v", err)
	}
	svc, err := auth.NewService(auth.NewPgRepository(pool), tokens, auth.OAuthConfig{})
	if err != nil {
		t.Fatalf("auth.NewService: %v", err)
	}
	authH := auth.NewHandler(svc, tokens, "http://localhost:4200")
	teamH := team.NewHandler(team.NewService(team.NewPgRepository(pool)))
	e := &journeyEnv{
		t:         t,
		mux:       newMux(authH, teamH, domainRegistrars(pool)...),
		emailBase: fmt.Sprintf("fut09-%d", time.Now().UnixNano()),
	}

	t.Run("a_b_auth_e_time_A", func(t *testing.T) { e.authAndTeamA() })
	t.Run("c_d_membros_e_rbac", func(t *testing.T) { e.membersAndRoles() })
	t.Run("e_f_jogo_e_rsvp", func(t *testing.T) { e.gameAndRSVP() })
	t.Run("g_h_rateio_baixa_e_ledger", func(t *testing.T) { e.chargesAndLedger() })
	t.Run("i_tarefas_sem_alterar_role", func(t *testing.T) { e.tasksFlow() })
	t.Run("j_cross_team_na_mux", func(t *testing.T) { e.crossTeam() })
	t.Run("k_nao_regressao_auth_e_teams", func(t *testing.T) {
		rec := e.request(http.MethodGet, "/api/teams", e.tokenA, nil)
		expectStatus(t, rec, http.StatusOK)
		var out struct {
			Teams []team.Team `json:"teams"`
		}
		decodeJSON(t, rec, &out)
		if len(out.Teams) != 1 || out.Teams[0].ID != e.teamAID {
			t.Fatalf("lista de times de A inesperada: %+v", out.Teams)
		}
	})
}

func (e *journeyEnv) authAndTeamA() {
	t := e.t
	a := e.register("a")
	e.tokenA, e.userAID = a.AccessToken, a.User.ID

	body, _ := json.Marshal(map[string]string{"email": fmt.Sprintf("%s-a@e2e.test", e.emailBase), "password": "SenhaTeste123"})
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/auth/email/login", bytes.NewReader(body)))
	expectStatus(e.t, rec, http.StatusOK)

	rec = e.request(http.MethodGet, "/auth/me", e.tokenA, nil)
	expectStatus(e.t, rec, http.StatusOK)
	var me struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	decodeJSON(e.t, rec, &me)
	if me.User.ID != e.userAID {
		t.Fatalf("auth/me retornou id %q, esperado %q", me.User.ID, e.userAID)
	}

	rec = e.request(http.MethodPost, "/auth/refresh", "", map[string]string{"refreshToken": a.RefreshToken})
	expectStatus(e.t, rec, http.StatusOK)
	var refreshed authPayload
	decodeJSON(e.t, rec, &refreshed)
	if refreshed.AccessToken == "" || refreshed.RefreshToken == "" || refreshed.RefreshToken == a.RefreshToken {
		t.Fatalf("refresh não retornou novo par válido")
	}
	e.tokenA = refreshed.AccessToken

	rec = e.request(http.MethodPost, "/api/teams", e.tokenA, map[string]any{
		"name": "Racha E2E", "kind": "racha_ancora", "rentAmountCents": 20000, "venueName": "Quadra Central",
		"paymentFrequency": "diaria",
	})
	expectStatus(e.t, rec, http.StatusCreated)
	var created team.Team
	decodeJSON(e.t, rec, &created)
	if created.Role != "presidente" || created.InviteCode == "" {
		t.Fatalf("time criado inválido: %+v", created)
	}
	e.teamAID, e.inviteCode = created.ID, created.InviteCode
}

func (e *journeyEnv) membersAndRoles() {
	t := e.t
	b := e.register("b")
	e.tokenB, e.userBID = b.AccessToken, b.User.ID
	if joined := e.joinTeam(e.tokenB); joined.Role != "membro" {
		t.Fatalf("join deveria dar role membro, veio %q", joined.Role)
	}
	if rejoined := e.joinTeam(e.tokenB); rejoined.Role != "membro" {
		t.Fatalf("rejoin alterou role: %q", rejoined.Role)
	}
	if got := len(e.members()); got != 2 {
		t.Fatalf("esperado 2 membros sem duplicar, veio %d", got)
	}

	base := "/api/teams/" + e.teamAID
	rec := e.request(http.MethodPatch, base+"/members/"+e.userBID+"/role", e.tokenA, map[string]string{"role": "tesoureira"})
	expectStatus(e.t, rec, http.StatusOK)
	var promoted team.Member
	decodeJSON(e.t, rec, &promoted)
	if promoted.Role != "tesoureira" {
		t.Fatalf("esperado tesoureira, veio %q", promoted.Role)
	}
	rec = e.request(http.MethodPatch, base+"/members/"+e.userAID+"/role", e.tokenB, map[string]string{"role": "membro"})
	expectStatus(e.t, rec, http.StatusForbidden)
}

func (e *journeyEnv) gameAndRSVP() {
	t := e.t
	startsAt := time.Now().UTC().Add(7 * 24 * time.Hour).Truncate(time.Second)
	base := "/api/teams/" + e.teamAID + "/games"
	rec := e.request(http.MethodPost, base, e.tokenA, map[string]any{
		"startsAt": startsAt.Format(time.RFC3339), "rentAmountCents": 20000, "venueName": "Quadra Central",
	})
	expectStatus(e.t, rec, http.StatusCreated)
	var game booking.Game
	decodeJSON(e.t, rec, &game)
	if game.ClosesAt.Sub(startsAt) != -48*time.Hour || game.ListClosed {
		t.Fatalf("jogo com closesAt/listClosed inválidos: starts=%s closes=%s closed=%v", startsAt, game.ClosesAt, game.ListClosed)
	}
	e.gameID = game.ID

	rsvpURL := base + "/" + e.gameID + "/rsvp"
	for _, tok := range []string{e.tokenA, e.tokenB} {
		rec = e.request(http.MethodPost, rsvpURL, tok, map[string]string{"status": "confirmed"})
		expectStatus(e.t, rec, http.StatusOK)
	}
	for i := 1; i <= 7; i++ {
		rec = e.request(http.MethodPost, rsvpURL, e.tokenA, map[string]any{
			"status": "confirmed", "guestName": fmt.Sprintf("Convidada %d", i),
		})
		expectStatus(e.t, rec, http.StatusOK)
		decodeJSON(e.t, rec, &game)
	}
	if game.ConfirmedCount != 9 {
		t.Fatalf("esperado confirmedCount=9, veio %d", game.ConfirmedCount)
	}
}

func (e *journeyEnv) chargesAndLedger() {
	t := e.t
	c := e.register("c")
	e.tokenC, e.userCID = c.AccessToken, c.User.ID
	if joined := e.joinTeam(e.tokenC); joined.Role != "membro" {
		t.Fatalf("C deveria entrar como membro, veio %q", joined.Role)
	}

	chargesURL := "/api/teams/" + e.teamAID + "/games/" + e.gameID + "/charges"
	expectStatus(e.t, e.request(http.MethodPost, chargesURL, e.tokenC, nil), http.StatusForbidden)
	expectStatus(e.t, e.request(http.MethodPost, chargesURL, e.tokenA, nil), http.StatusOK)

	rec := e.request(http.MethodPost, chargesURL, e.tokenB, nil)
	expectStatus(e.t, rec, http.StatusOK)
	var first ledger.ChargesResponse
	decodeJSON(e.t, rec, &first)
	assertSplit(t, first.Charges)

	rec = e.request(http.MethodPost, chargesURL, e.tokenB, nil)
	expectStatus(e.t, rec, http.StatusOK)
	var second ledger.ChargesResponse
	decodeJSON(e.t, rec, &second)
	assertSameCharges(e.t, first.Charges, second.Charges)

	settleURL := "/api/teams/" + e.teamAID + "/charges/" + first.Charges[0].ID + "/settle"
	expectStatus(e.t, e.request(http.MethodPost, settleURL, e.tokenC, nil), http.StatusForbidden)
	rec = e.request(http.MethodPost, settleURL, e.tokenB, nil)
	expectStatus(e.t, rec, http.StatusOK)
	var paid ledger.Charge
	decodeJSON(e.t, rec, &paid)
	if paid.Status != "PAID" {
		t.Fatalf("settle esperado PAID, veio %q", paid.Status)
	}
	expectStatus(e.t, e.request(http.MethodPost, settleURL, e.tokenB, nil), http.StatusOK)
	e.chargeID, e.amountCents = paid.ID, paid.AmountCents

	rec = e.request(http.MethodGet, "/api/teams/"+e.teamAID+"/ledger", e.tokenA, nil)
	expectStatus(e.t, rec, http.StatusOK)
	var lg ledger.LedgerResponse
	decodeJSON(e.t, rec, &lg)
	matches := 0
	for _, entry := range lg.Entries {
		if entry.Kind == "charge_payment" && entry.ChargeID != nil && *entry.ChargeID == e.chargeID {
			matches++
		}
	}
	if lg.BalanceCents != e.amountCents || matches != 1 || len(lg.Entries) != 1 {
		t.Fatalf("ledger incorreto após settle idempotente: balance=%d matches=%d entries=%d", lg.BalanceCents, matches, len(lg.Entries))
	}
}

func assertSplit(t *testing.T, charges []ledger.Charge) {
	t.Helper()
	if len(charges) != 9 {
		t.Fatalf("esperado 9 cobranças, veio %d", len(charges))
	}
	counts := map[int64]int{}
	var sum int64
	for _, c := range charges {
		if c.Status != "PENDING" {
			t.Fatalf("cobrança inicial deveria ser PENDING, veio %s", c.Status)
		}
		counts[c.AmountCents]++
		sum += c.AmountCents
	}
	if counts[2223] != 2 || counts[2222] != 7 || sum != 20000 {
		t.Fatalf("rateio incorreto: counts=%v sum=%d", counts, sum)
	}
}

func assertSameCharges(t *testing.T, a, b []ledger.Charge) {
	t.Helper()
	ids := map[string]bool{}
	for _, c := range a {
		ids[c.ID] = true
	}
	if len(b) != len(a) {
		t.Fatalf("POST charges repetido alterou quantidade: %d -> %d", len(a), len(b))
	}
	for _, c := range b {
		if !ids[c.ID] {
			t.Fatalf("POST charges repetido gerou nova cobrança %s", c.ID)
		}
	}
}

func (e *journeyEnv) tasksFlow() {
	t := e.t
	base := "/api/teams/" + e.teamAID + "/games/" + e.gameID + "/tasks"
	rec := e.request(http.MethodPost, base, e.tokenC, nil)
	expectStatus(e.t, rec, http.StatusOK)
	var list tasks.TasksResponse
	decodeJSON(e.t, rec, &list)
	wantKinds := map[string]bool{"bola": true, "coletes": true, "pagar_aluguel": true, "levar_caixa": true, "sumula": true}
	for _, task := range list.Tasks {
		delete(wantKinds, task.Kind)
	}
	if len(list.Tasks) != 5 || len(wantKinds) != 0 {
		t.Fatalf("esperado as 5 tarefas padrão, veio %+v", list.Tasks)
	}
	rec = e.request(http.MethodPost, base, e.tokenC, nil)
	expectStatus(e.t, rec, http.StatusOK)
	decodeJSON(e.t, rec, &list)
	if len(list.Tasks) != 5 {
		t.Fatalf("POST tasks repetido deveria manter 5 tarefas, veio %d", len(list.Tasks))
	}
	for _, task := range list.Tasks {
		if task.Kind == "bola" {
			e.taskID = task.ID
		}
	}

	patchURL := "/api/teams/" + e.teamAID + "/tasks/" + e.taskID
	rec = e.request(http.MethodPatch, patchURL, e.tokenC, map[string]string{"assigneeId": e.userCID, "status": "open"})
	expectStatus(e.t, rec, http.StatusOK)
	var updated tasks.Task
	decodeJSON(e.t, rec, &updated)
	if updated.AssigneeID == nil || *updated.AssigneeID != e.userCID || updated.AssigneeName == nil || *updated.AssigneeName == "" {
		t.Fatalf("assignee da tarefa bola inválido: %+v", updated)
	}
	for _, status := range []string{"done", "confirmed"} {
		rec = e.request(http.MethodPatch, patchURL, e.tokenC, map[string]string{"status": status})
		expectStatus(e.t, rec, http.StatusOK)
		decodeJSON(e.t, rec, &updated)
		if updated.Status != status {
			t.Fatalf("status esperado %s, veio %s", status, updated.Status)
		}
	}
	for _, m := range e.members() {
		if m.UserID == e.userCID && m.Role != "membro" {
			t.Fatalf("tarefa alterou RBAC de C para %s", m.Role)
		}
	}
}

func (e *journeyEnv) crossTeam() {
	d := e.register("d")
	e.tokenD, e.userDID = d.AccessToken, d.User.ID
	rec := e.request(http.MethodPost, "/api/teams", e.tokenD, map[string]any{
		"name": "Time B2", "kind": "racha_ancora", "rentAmountCents": 15000, "paymentFrequency": "diaria",
	})
	expectStatus(e.t, rec, http.StatusCreated)
	var teamB2 team.Team
	decodeJSON(e.t, rec, &teamB2)
	e.teamB2ID = teamB2.ID

	baseA := "/api/teams/" + e.teamAID
	gameA := baseA + "/games/" + e.gameID
	outsiderCalls := []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, baseA, nil},
		{http.MethodGet, gameA, nil},
		{http.MethodPost, gameA + "/rsvp", map[string]string{"status": "confirmed"}},
		{http.MethodGet, gameA + "/charges", nil},
		{http.MethodPost, baseA + "/charges/" + e.chargeID + "/settle", nil},
		{http.MethodGet, baseA + "/ledger", nil},
		{http.MethodGet, gameA + "/tasks", nil},
		{http.MethodPost, gameA + "/tasks", nil},
		{http.MethodPatch, baseA + "/tasks/" + e.taskID, map[string]string{"status": "open"}},
	}
	for _, call := range outsiderCalls {
		rec := e.request(call.method, call.path, e.tokenD, call.body)
		expectStatus(e.t, rec, http.StatusForbidden, http.StatusNotFound)
	}

	baseB2 := "/api/teams/" + e.teamB2ID
	gameB2WithIDA := baseB2 + "/games/" + e.gameID
	crossPathCalls := []struct {
		method, path string
		want         []int
		body         any
	}{
		{http.MethodGet, gameB2WithIDA, []int{http.StatusNotFound}, nil},
		{http.MethodPost, gameB2WithIDA + "/rsvp", []int{http.StatusNotFound}, map[string]string{"status": "confirmed"}},
		{http.MethodPost, gameB2WithIDA + "/charges", []int{http.StatusNotFound, http.StatusForbidden}, nil},
		{http.MethodGet, gameB2WithIDA + "/tasks", []int{http.StatusNotFound, http.StatusForbidden}, nil},
		{http.MethodPatch, baseB2 + "/tasks/" + e.taskID, []int{http.StatusNotFound}, map[string]string{"status": "open"}},
	}
	for _, call := range crossPathCalls {
		rec := e.request(call.method, call.path, e.tokenD, call.body)
		expectStatus(e.t, rec, call.want...)
	}
}
