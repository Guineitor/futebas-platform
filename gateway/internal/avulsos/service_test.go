package avulsos

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"futebas/gateway/internal/auth"
	"futebas/gateway/internal/token"
)

const (
	teamA = "00000000-0000-0000-0000-0000000000a1"
	teamB = "00000000-0000-0000-0000-0000000000b1"
	uPres = "00000000-0000-0000-0000-000000000001"
	uTre  = "00000000-0000-0000-0000-000000000002"
	uMem  = "00000000-0000-0000-0000-000000000003"
	uOut  = "00000000-0000-0000-0000-0000000000ff"
	gA    = "00000000-0000-0000-0000-00000000000a"
	gA2   = "00000000-0000-0000-0000-00000000000c"
	gB    = "00000000-0000-0000-0000-00000000000b"
)

var baseNow = time.Date(2027, 3, 10, 12, 0, 0, 0, time.UTC)

type unitEnv struct {
	repo   *fakeRepo
	mux    http.Handler
	clock  *time.Time
	tokens *token.Manager
}

func newUnitEnv(t *testing.T) *unitEnv {
	t.Helper()
	repo := newFakeRepo()
	repo.teams[teamA] = &fakeTeam{frequency: "mensal", valorAvulso: 2500, rentAmountCents: 40000, members: map[string]string{
		uPres: "presidente", uTre: "tesoureira", uMem: "membro",
	}}
	repo.teams[teamB] = &fakeTeam{frequency: "mensal", valorAvulso: 3000, rentAmountCents: 30000, members: map[string]string{
		uOut: "presidente",
	}}
	// Time diário para testar frequência e GET permitido.
	repo.teams[teamDia] = &fakeTeam{frequency: "diaria", valorAvulso: 2500, members: map[string]string{uMem: "membro"}}
	repo.games[gDia] = fakeGame{teamID: teamDia, closesAt: baseNow.Add(72 * time.Hour)}

	repo.games[gA] = fakeGame{teamID: teamA, closesAt: baseNow.Add(48 * time.Hour), rentAmountCents: 40000}
	repo.games[gA2] = fakeGame{teamID: teamA, closesAt: baseNow.Add(96 * time.Hour), rentAmountCents: 40000}
	repo.games[gB] = fakeGame{teamID: teamB, closesAt: baseNow.Add(72 * time.Hour), rentAmountCents: 30000}

	tokens, err := token.NewManager("0123456789abcdef0123456789abcdef", "avulsos-test", "avulsos-test")
	if err != nil {
		t.Fatal(err)
	}
	clock := baseNow
	h := NewHandler(repo).WithClock(func() time.Time { return clock })
	mux := auth.NewHandler(nil, tokens, "").AuthMiddleware(h.Routes())
	return &unitEnv{repo: repo, mux: mux, clock: &clock, tokens: tokens}
}

const (
	teamDia = "00000000-0000-0000-0000-0000000000d1"
	gDia    = "00000000-0000-0000-0000-0000000000d2"
)

func (e *unitEnv) call(t *testing.T, method, path, userID, rawBody string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(rawBody))
	if rawBody != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if userID != "" {
		pair, err := e.tokens.IssuePair(userID, userID+"@test.local", userID)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+pair.AccessToken)
	}
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

func decodeBody[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("json inválido (%s): %v", rec.Body.String(), err)
	}
	return out
}

func expectErrorCode(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status esperado %d, veio %d (%s)", status, rec.Code, rec.Body.String())
	}
	out := decodeBody[map[string]map[string]string](t, rec)
	if out["error"]["code"] != code {
		t.Fatalf("código esperado %s, veio %v", code, out)
	}
}

func avulsoURL(teamID, gameID string) string {
	return "/api/teams/" + teamID + "/games/" + gameID + "/avulsos"
}

func settleURL(teamID, avulsoID string) string {
	return "/api/teams/" + teamID + "/avulsos/" + avulsoID + "/settle"
}

func TestUnitRotasExigemBearerEMembership(t *testing.T) {
	e := newUnitEnv(t)
	for _, route := range [][2]string{
		{http.MethodGet, avulsoURL(teamA, gA)},
		{http.MethodPost, avulsoURL(teamA, gA)},
		{http.MethodPost, settleURL(teamA, uuidFromSeq(1))},
	} {
		rec := e.call(t, route[0], route[1], "", "{}")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("sem Bearer %s: esperado 401, veio %d", route[1], rec.Code)
		}
		// Usuária de outro time recebe 403 (sem membership em teamA).
		rec = e.call(t, route[0], route[1], uOut, `{"name":"Visitante"}`)
		expectErrorCode(t, rec, http.StatusForbidden, "FORBIDDEN")
	}
}

func TestUnitListaVaziaEListaDeOutroTime(t *testing.T) {
	e := newUnitEnv(t)
	rec := e.call(t, http.MethodGet, avulsoURL(teamA, gA), uMem, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET lista: esperado 200, veio %d (%s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"avulsos":[]`) {
		t.Fatalf("lista vazia deve serializar [], veio %s", rec.Body.String())
	}

	// GET funciona inclusive para jogo diário e devolve registros do jogo.
	rec = e.call(t, http.MethodGet, avulsoURL(teamDia, gDia), uMem, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET em jogo diário deveria ser 200, veio %d (%s)", rec.Code, rec.Body.String())
	}

	// gameId de outro time na URL do meu time -> 404.
	rec = e.call(t, http.MethodGet, avulsoURL(teamA, gB), uMem, "")
	expectErrorCode(t, rec, http.StatusNotFound, "NOT_FOUND")

	// Membro de teamA tentando ler avulsos de teamB -> 403.
	rec = e.call(t, http.MethodGet, avulsoURL(teamB, gB), uMem, "")
	expectErrorCode(t, rec, http.StatusForbidden, "FORBIDDEN")
}

func TestUnitCreateSnapshotTrimIsFirstTimeEDuplicidade(t *testing.T) {
	e := newUnitEnv(t)
	for _, roleUser := range []string{uPres, uTre, uMem} {
		rec := e.call(t, http.MethodPost, avulsoURL(teamA, gA), roleUser,
			fmt.Sprintf(`{"name":"  Pessoa %s  ","isFirstTime":true}`, roleUser[len(roleUser)-2:]))
		if rec.Code != http.StatusCreated {
			t.Fatalf("POST por %s: esperado 201, veio %d (%s)", roleUser, rec.Code, rec.Body.String())
		}
		a := decodeBody[GameAvulso](t, rec)
		if !strings.HasPrefix(a.Name, "Pessoa") || strings.TrimSpace(a.Name) != a.Name {
			t.Fatalf("name deveria estar trimado: %q", a.Name)
		}
		if !a.IsFirstTime || a.AmountCents != 2500 || a.Status != StatusPending || a.PaidAt != nil {
			t.Fatalf("campos do avulso incorretos: %+v", a)
		}
	}

	// Snapshot: mudar valor_avulso_cents do racha depois não altera lançamentos antigos, e novo pega novo valor.
	e.repo.mu.Lock()
	e.repo.teams[teamA].valorAvulso = 3200
	e.repo.mu.Unlock()
	rec := e.call(t, http.MethodPost, avulsoURL(teamA, gA), uMem, `{"name":"Nova Pessoa"}`)
	novo := decodeBody[GameAvulso](t, rec)
	if novo.AmountCents != 3200 || novo.IsFirstTime {
		t.Fatalf("novo avulso deveria usar snapshot 3200 e isFirstTime=false: %+v", novo)
	}
	list := decodeBody[GameAvulsosResponse](t, e.call(t, http.MethodGet, avulsoURL(teamA, gA), uMem, ""))
	if len(list.Avulsos) != 4 || list.Avulsos[0].AmountCents != 2500 {
		t.Fatalf("avulsos antigos não podem mudar de valor: %+v", list.Avulsos)
	}

	// Valor zero é permitido.
	e.repo.mu.Lock()
	e.repo.teams[teamA].valorAvulso = 0
	e.repo.mu.Unlock()
	rec = e.call(t, http.MethodPost, avulsoURL(teamA, gA), uMem, `{"name":"Zero Reais"}`)
	if rec.Code != http.StatusCreated || decodeBody[GameAvulso](t, rec).AmountCents != 0 {
		t.Fatalf("amount 0 deveria ser permitido: %d %s", rec.Code, rec.Body.String())
	}

	// Duplicidade case-insensitive e trimada.
	rec = e.call(t, http.MethodPost, avulsoURL(teamA, gA), uMem, `{"name":"  NOVA pessoa "}`)
	expectErrorCode(t, rec, http.StatusConflict, "AVULSO_EXISTS")
	// Mesmo nome em outro jogo é permitido.
	rec = e.call(t, http.MethodPost, avulsoURL(teamA, gA2), uMem, `{"name":"Nova Pessoa"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("mesmo nome em outro jogo deveria ser 201: %d", rec.Code)
	}
}

func TestUnitCreateOrdemDeChecagensENomes(t *testing.T) {
	e := newUnitEnv(t)
	// 404 antes de body inválido, 422 e lista fechada.
	*e.clock = baseNow.Add(49 * time.Hour) // lista fechada (closes_at = baseNow+48h)
	rec := e.call(t, http.MethodPost, avulsoURL(teamA, gB), uMem, `{}`)
	expectErrorCode(t, rec, http.StatusNotFound, "NOT_FOUND")

	// Racha diário -> 422 AVULSO_ONLY_MONTHLY antes de body inválido e lista fechada.
	diaURL := avulsoURL(teamDia, gDia)
	*e.clock = baseNow.Add(100 * time.Hour)
	rec = e.call(t, http.MethodPost, diaURL, uMem, `{"name":"x"}`)
	expectErrorCode(t, rec, http.StatusUnprocessableEntity, "AVULSO_ONLY_MONTHLY")
	*e.clock = baseNow

	for _, bad := range []string{`{"name":""}`, `{"name":"  a  "}`, `{"name":"a"}`, `{"name":"` + strings.Repeat("é", 81) + `"}`, `{}`, `nao-json`} {
		rec = e.call(t, http.MethodPost, avulsoURL(teamA, gA), uMem, bad)
		expectErrorCode(t, rec, http.StatusBadRequest, "VALIDATION_ERROR")
	}
	// 2 e 80 runas (multibyte) válidos.
	for _, good := range []string{"  Jo  ", strings.Repeat("é", 80)} {
		b, _ := json.Marshal(CreateGameAvulsoRequest{Name: good})
		rec = e.call(t, http.MethodPost, avulsoURL(teamA, gA), uMem, string(b))
		if rec.Code != http.StatusCreated {
			t.Fatalf("nome válido rejeitado: %d %s", rec.Code, rec.Body.String())
		}
	}

	// Lista fechada: 48h+1s antes vs exatamente 48h do início (closes_at = início-48h).
	// Aqui closes_at de gA = baseNow+48h.
	*e.clock = baseNow.Add(48*time.Hour - time.Second)
	rec = e.call(t, http.MethodPost, avulsoURL(teamA, gA), uMem, `{"name":"Antes Fechar"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("1s antes de closes_at deveria permitir: %d %s", rec.Code, rec.Body.String())
	}
	*e.clock = baseNow.Add(48 * time.Hour)
	rec = e.call(t, http.MethodPost, avulsoURL(teamA, gA), uMem, `{"name":"No Fechamento"}`)
	expectErrorCode(t, rec, http.StatusConflict, "LIST_CLOSED")
	// LIST_CLOSED tem precedência sobre duplicidade.
	rec = e.call(t, http.MethodPost, avulsoURL(teamA, gA), uMem, `{"name":"Antes Fechar"}`)
	expectErrorCode(t, rec, http.StatusConflict, "LIST_CLOSED")
}

func TestUnitSettleRBACIdempotenciaConcorrenciaECrossTeam(t *testing.T) {
	e := newUnitEnv(t)
	a1 := decodeBody[GameAvulso](t, e.call(t, http.MethodPost, avulsoURL(teamA, gA), uMem, `{"name":"Ana Avulsa"}`))
	a2 := decodeBody[GameAvulso](t, e.call(t, http.MethodPost, avulsoURL(teamA, gA), uMem, `{"name":"Bia Avulsa"}`))

	// membro comum -> 403 FORBIDDEN_ROLE; body vazio aceito para roles permitidas.
	expectErrorCode(t, e.call(t, http.MethodPost, settleURL(teamA, a1.ID), uMem, ""), http.StatusForbidden, "FORBIDDEN_ROLE")
	rec := e.call(t, http.MethodPost, settleURL(teamA, a1.ID), uPres, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("presidente settle: esperado 200, veio %d (%s)", rec.Code, rec.Body.String())
	}
	s1 := decodeBody[SettleGameAvulsoResponse](t, rec)
	if s1.Status != StatusPaid || s1.AmountCents != 2500 || !s1.PaidAt.Equal(baseNow) {
		t.Fatalf("settle response inválido: %+v", s1)
	}

	// Concorrência em a2: tesoureira com relógios diferentes preserva o primeiro paid_at e amountCents.
	var wg sync.WaitGroup
	results := make(chan SettleGameAvulsoResponse, 20)
	svc := NewService(e.repo).WithClock(func() time.Time { return baseNow.Add(time.Hour) })
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := svc
			if i%2 == 0 {
				s = NewService(e.repo).WithClock(func() time.Time { return baseNow.Add(2 * time.Hour) })
			}
			res, err := s.Settle(context.Background(), teamA, a2.ID, uTre)
			if err != nil {
				t.Errorf("settle concorrente: %v", err)
				return
			}
			results <- *res
		}(i)
	}
	wg.Wait()
	close(results)
	for r := range results {
		if r.PaidAt != baseNow.Add(time.Hour) && r.PaidAt != baseNow.Add(2*time.Hour) {
			t.Fatalf("paidAt inconsistente: %v", r.PaidAt)
		}
	}
	gotA2 := decodeBody[GameAvulsosResponse](t, e.call(t, http.MethodGet, avulsoURL(teamA, gA), uTre, "")).Avulsos[1]
	firstPaid := *gotA2.PaidAt
	if firstPaid != baseNow.Add(time.Hour) && firstPaid != baseNow.Add(2*time.Hour) {
		t.Fatalf("paidAt deveria vir de um dos clocks da primeira baixa: %v", firstPaid)
	}
	// Chamada repetida depois preserva paidAt e amountCents.
	repeat := decodeBody[SettleGameAvulsoResponse](t, e.call(t, http.MethodPost, settleURL(teamA, a2.ID), uPres, "{}"))
	if !repeat.PaidAt.Equal(firstPaid) || repeat.AmountCents != 2500 {
		t.Fatalf("settle repetido alterou paidAt/amount: %+v vs %v", repeat, firstPaid)
	}

	// Cross-team: avulso de teamA passado na URL de teamB (onde uOut é presidente) -> 404 sem vazar.
	expectErrorCode(t, e.call(t, http.MethodPost, settleURL(teamB, a1.ID), uOut, "{}"), http.StatusNotFound, "NOT_FOUND")
	// Usuária de teamB tentando baixar na URL de teamA -> 403 FORBIDDEN (sem membership).
	expectErrorCode(t, e.call(t, http.MethodPost, settleURL(teamA, a1.ID), uOut, "{}"), http.StatusForbidden, "FORBIDDEN")

	// Verificação por design do fake: nenhum acesso a tabelas financeiras/RSVP proibidas.
	e.repo.mu.Lock()
	defer e.repo.mu.Unlock()
	for _, tbl := range e.repo.touched {
		switch tbl {
		case "monthly_fees", "charges", "ledger_entries", "game_rsvps":
			t.Fatalf("tabela proibida tocada: %s", tbl)
		}
	}
	if e.repo.teams[teamA].rentAmountCents != 40000 || e.repo.games[gA].rentAmountCents != 40000 {
		t.Fatal("rent_amount_cents não pode ser alterado")
	}
}
