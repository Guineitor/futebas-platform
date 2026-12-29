package fees

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"futebas/gateway/internal/auth"
	"futebas/gateway/internal/token"
)

const (
	teamA    = "00000000-0000-0000-0000-0000000000a1"
	teamB    = "00000000-0000-0000-0000-0000000000b1"
	uPres    = "00000000-0000-0000-0000-000000000001"
	uTreas   = "00000000-0000-0000-0000-000000000002"
	uMem1    = "00000000-0000-0000-0000-000000000003"
	uMem2    = "00000000-0000-0000-0000-000000000004"
	uOut     = "00000000-0000-0000-0000-0000000000ff"
	fixedNow = "2027-02-15T12:00:00Z"
)

type testEnv struct {
	repo *fakeRepo
	mux  http.Handler
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	repo := newFakeRepo()
	day := 10
	repo.teams[teamA] = &fakeTeam{frequency: "mensal", rent: 20000, dueDay: &day, weekday: "sábado",
		members: map[string]fakeMember{
			uPres:  {"Ana", "presidente"},
			uTreas: {"Bia", "tesoureira"},
			uMem1:  {"Caio", "membro"},
			uMem2:  {"Duda", "membro"},
		}}
	repo.teams[teamB] = &fakeTeam{frequency: "mensal", rent: 20000, dueDay: &day, weekday: "sábado",
		members: map[string]fakeMember{uOut: {"Eva", "presidente"}}}
	repo.fees[teamB] = map[string]map[string]*fakeFee{
		"2027-02": {uOut: {amount: 20000, status: StatusPending}},
	}
	tokens, err := token.NewManager("0123456789abcdef0123456789abcdef", "fees-test", "fees-test")
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(repo).WithClock(func() time.Time {
		tm, _ := time.Parse(time.RFC3339, fixedNow)
		return tm
	})
	mux := auth.NewHandler(nil, tokens, "").AuthMiddleware(h.Routes())
	return &testEnv{repo: repo, mux: mux}
}

func (e *testEnv) call(method, path, userID string, body any) *httptest.ResponseRecorder {
	var buf *bytes.Reader
	if s, ok := body.(string); ok {
		buf = bytes.NewReader([]byte(s))
	} else if body != nil {
		b, _ := json.Marshal(body)
		buf = bytes.NewReader(b)
	} else {
		buf = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if userID != "" {
		tokens, _ := token.NewManager("0123456789abcdef0123456789abcdef", "fees-test", "fees-test")
		pair, _ := tokens.IssuePair(userID, userID+"@test.local", userID)
		req.Header.Set("Authorization", "Bearer "+pair.AccessToken)
	}
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

func decodeFees(t *testing.T, rec *httptest.ResponseRecorder) MonthlyFeesResponse {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	var out MonthlyFeesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var out struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out.Error.Code
}

func TestGamesInMonth(t *testing.T) {
	// 1/jan/2027 é sexta-feira: sábados em 02, 09, 16, 23, 30 (5 ocorrências).
	if got := GamesInMonth("sábado", 2027, time.January); got != 5 {
		t.Fatalf("jan/2027 sábado: esperado 5, veio %d", got)
	}
	if got := GamesInMonth("sábado", 2027, time.February); got != 4 {
		t.Fatalf("fev/2027 sábado: esperado 4, veio %d", got)
	}
	weekdays := []string{"segunda-feira", "terça-feira", "quarta-feira", "quinta-feira", "sexta-feira", "sábado", "domingo"}
	for _, wd := range weekdays {
		if got := GamesInMonth(wd, 2027, time.February); got != 4 {
			t.Fatalf("fev/2027 %s: esperado 4, veio %d", wd, got)
		}
	}
	if GamesInMonth("", 2027, time.January) != 4 || GamesInMonth("indefinido", 2027, time.January) != 4 {
		t.Fatal("fallback de weekday desconhecido deveria ser 4")
	}
}

func TestMonthlyFeesRateioExatoIdempotenteENovoMembro(t *testing.T) {
	e := newTestEnv(t)
	path := "/api/teams/" + teamA + "/monthly-fees"
	first := decodeFees(t, e.call(http.MethodGet, path, uMem1, nil))
	// fev/2027 tem 4 sábados -> meta 80000, 4 membros -> base 20000.
	if first.Month != "2027-02" || first.MonthlyTargetCents != 80000 || first.BaseAmountCents != 20000 {
		t.Fatalf("resumo inesperado: %+v", first)
	}
	if first.DueDate == nil || *first.DueDate != "2027-02-10" || len(first.Fees) != 4 {
		t.Fatalf("dueDate/fees inválidos: %+v", first)
	}

	// Mês com 5 sábados (jan/2027) e divisão com resto por 7 membros: aluguel 15000 -> meta 75000? usa 4 sábados e n=7.
	day := 5
	e.repo.teams["team7"] = &fakeTeam{frequency: "mensal", rent: 15000, dueDay: &day, weekday: "sábado",
		members: map[string]fakeMember{}}
	ids := []string{"u-01", "u-02", "u-03", "u-04", "u-05", "u-06", "u-07"}
	for i, id := range ids {
		e.repo.teams["team7"].members[id] = fakeMember{"Membro " + string(rune('A'+i)), "membro"}
	}
	res7 := decodeFees(t, e.call(http.MethodGet, "/api/teams/team7/monthly-fees?month=2027-02", "u-01", nil))
	var sum int64
	var minA, maxA int64 = 1 << 62, 0
	for _, f := range res7.Fees {
		sum += f.AmountCents
		minA = min(minA, f.AmountCents)
		maxA = max(maxA, f.AmountCents)
	}
	if res7.MonthlyTargetCents != 60000 || sum != 60000 || res7.BaseAmountCents != 8571 || maxA-minA != 1 {
		t.Fatalf("rateio com resto incorreto: sum=%d base=%d min=%d max=%d", sum, res7.BaseAmountCents, minA, maxA)
	}

	// 2ª chamada não duplica nem reescreve linhas alteradas (mesmo PAID).
	e.repo.mu.Lock()
	e.repo.fees[teamA]["2027-02"][uMem1].amount = 12345
	e.repo.mu.Unlock()
	again := decodeFees(t, e.call(http.MethodGet, path, uTreas, nil))
	if len(again.Fees) != 4 || again.Fees[2].AmountCents != 12345 {
		t.Fatalf("2ª geração reescreveu ou duplicou linhas: %+v", again.Fees)
	}
	// Novo membro entra depois do lote: recebe baseAmountCents atual sem alterar antigas.
	e.repo.teams[teamA].members["00000000-0000-0000-0000-0000000000aa"] = fakeMember{"Bruno", "membro"}
	afterJoin := decodeFees(t, e.call(http.MethodGet, path, uMem1, nil))
	if len(afterJoin.Fees) != 5 {
		t.Fatalf("novo membro não gerou 1 linha: %d", len(afterJoin.Fees))
	}
	for _, f := range afterJoin.Fees {
		if f.UserID == "00000000-0000-0000-0000-0000000000aa" && f.AmountCents != 16000 {
			t.Fatalf("novo membro deveria receber base atual 16000 (80000/5), veio %d", f.AmountCents)
		}
	}
}

func TestMonthlyFeesDefaultMonthCincoOcorrenciasEPrivacidade(t *testing.T) {
	e := newTestEnv(t)
	// Clock fixado em jan/2027 -> mês default 2027-01 tem 5 sábados: meta 100000.
	e.hClock(t, "2027-01-31T23:59:59Z")
	res := decodeFees(t, e.call(http.MethodGet, "/api/teams/"+teamA+"/monthly-fees", uPres, nil))
	if res.Month != "2027-01" || res.MonthlyTargetCents != 100000 || res.BaseAmountCents != 25000 {
		t.Fatalf("default month ou meta de 5 ocorrências errada: %+v", res)
	}
	for _, f := range res.Fees {
		if f.PaidAt != nil || f.Status != StatusPending {
			t.Fatalf("parcela nova deveria estar PENDING com paidAt null: %+v", f)
		}
	}
	names := []string{res.Fees[0].Name, res.Fees[1].Name, res.Fees[2].Name, res.Fees[3].Name}
	if !reflect.DeepEqual(names, []string{"Ana", "Bia", "Caio", "Duda"}) {
		t.Fatalf("ordenação por name ASC incorreta: %v", names)
	}
	raw := e.call(http.MethodGet, "/api/teams/"+teamA+"/monthly-fees?month=2027-02", uPres, nil).Body.String()
	for _, forbidden := range []string{"email", "phone", "telefone", "@test.local"} {
		if strings.Contains(strings.ToLower(raw), forbidden) {
			t.Fatalf("resposta vazou dado privado %q: %s", forbidden, raw)
		}
	}
	if !strings.Contains(raw, `"paidAt":null`) {
		t.Fatalf("paidAt pendente deveria serializar como null: %s", raw)
	}
}

func (e *testEnv) hClock(t *testing.T, ts string) {
	t.Helper()
	tm, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		t.Fatal(err)
	}
	// Acessa via nova instância mantendo repositório e middleware.
	tokens, _ := token.NewManager("0123456789abcdef0123456789abcdef", "fees-test", "fees-test")
	h := NewHandler(e.repo).WithClock(func() time.Time { return tm })
	e.mux = auth.NewHandler(nil, tokens, "").AuthMiddleware(h.Routes())
}

func TestSettleRBACIdempotenciaECrossTeam(t *testing.T) {
	e := newTestEnv(t)
	base := "/api/teams/" + teamA + "/monthly-fees"
	if rec := e.call(http.MethodGet, base, "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET sem Bearer esperado 401, veio %d", rec.Code)
	}
	if rec := e.call(http.MethodPost, base+"/"+uMem1+"/settle", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("settle sem Bearer esperado 401, veio %d", rec.Code)
	}
	if rec := e.call(http.MethodGet, base, uOut, nil); rec.Code != 403 || errorCode(t, rec) != "FORBIDDEN" {
		t.Fatalf("outsider GET esperado 403 FORBIDDEN, veio %d %s", rec.Code, rec.Body.String())
	}
	for _, roleUser := range []string{uPres, uMem1} {
		if rec := e.call(http.MethodGet, base, roleUser, nil); rec.Code != 200 {
			t.Fatalf("%s deveria conseguir GET, veio %d", roleUser, rec.Code)
		}
		rec := e.call(http.MethodPost, base+"/"+uMem1+"/settle", roleUser, nil)
		if rec.Code != 403 || errorCode(t, rec) != "FORBIDDEN_ROLE" {
			t.Fatalf("%s settle esperado 403 FORBIDDEN_ROLE, veio %d %s", roleUser, rec.Code, rec.Body.String())
		}
	}

	rec := e.call(http.MethodPost, base+"/"+uMem1+"/settle", uTreas, map[string]string{"month": "2027-02"})
	if rec.Code != 200 {
		t.Fatalf("tesoureira settle esperado 200: %s", rec.Body.String())
	}
	var paid SettleResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &paid); err != nil || paid.Status != "PAID" {
		t.Fatalf("settle inválido: %+v err=%v", paid, err)
	}
	e.hClock(t, "2027-02-20T10:00:00Z")
	rec2 := e.call(http.MethodPost, base+"/"+uMem1+"/settle", uTreas, map[string]string{"month": "2027-02"})
	var paid2 SettleResponse
	_ = json.Unmarshal(rec2.Body.Bytes(), &paid2)
	if !paid2.PaidAt.Equal(paid.PaidAt) {
		t.Fatalf("2ª baixa alterou paidAt: %v -> %v", paid.PaidAt, paid2.PaidAt)
	}
	summary := decodeFees(t, e.call(http.MethodGet, base+"?month=2027-02", uMem2, nil))
	if summary.PaidCents != 20000 || summary.RemainingCents != 60000 {
		t.Fatalf("paidCents/remainingCents incorretos após 1 baixa: %+v", summary)
	}

	// userId alvo pertence só ao time B: 404 e mensalidade do time B intacta.
	cross := e.call(http.MethodPost, base+"/"+uOut+"/settle", uTreas, map[string]string{"month": "2027-02"})
	if cross.Code != 404 || errorCode(t, cross) != "NOT_FOUND" {
		t.Fatalf("alvo cross-team esperado 404 NOT_FOUND, veio %d", cross.Code)
	}
	e.repo.mu.Lock()
	st := e.repo.fees[teamB]["2027-02"][uOut].status
	e.repo.mu.Unlock()
	if st != StatusPending {
		t.Fatalf("mensalidade do outro time foi alterada: %s", st)
	}
}

func TestValidacaoMesEDiariaOuAluguelZero(t *testing.T) {
	e := newTestEnv(t)
	base := "/api/teams/" + teamA + "/monthly-fees"
	for _, m := range []string{"2027-13", "2027-00", "2027-1", "202702", "abc"} {
		if rec := e.call(http.MethodGet, base+"?month="+m, uTreas, nil); rec.Code != 400 || errorCode(t, rec) != "VALIDATION_ERROR" {
			t.Fatalf("month %q esperado 400 VALIDATION_ERROR, veio %d", m, rec.Code)
		}
	}
	if rec := e.call(http.MethodPost, base+"/"+uMem1+"/settle", uTreas, `{"month":"2027-13"}`); rec.Code != 400 {
		t.Fatalf("settle month inválido esperado 400, veio %d", rec.Code)
	}
	if rec := e.call(http.MethodPost, base+"/"+uMem1+"/settle", uTreas, `{invalid`); rec.Code != 400 {
		t.Fatalf("settle JSON quebrado esperado 400, veio %d", rec.Code)
	}

	day := 12
	e.repo.teams["daily"] = &fakeTeam{frequency: "diaria", rent: 20000, weekday: "sábado",
		members: map[string]fakeMember{uTreas: {"Bia", "tesoureira"}}}
	dailyRec := e.call(http.MethodGet, "/api/teams/daily/monthly-fees", uTreas, nil)
	if !strings.Contains(dailyRec.Body.String(), `"fees":[]`) || !strings.Contains(dailyRec.Body.String(), `"dueDate":null`) {
		t.Fatalf("racha diário deveria devolver fees:[] e dueDate:null: %s", dailyRec.Body.String())
	}
	if rec := e.call(http.MethodPost, "/api/teams/daily/monthly-fees/"+uTreas+"/settle", uTreas, nil); rec.Code != 404 || errorCode(t, rec) != "NOT_FOUND" {
		t.Fatalf("settle em racha diário esperado 404 NOT_FOUND, veio %d", rec.Code)
	}

	e.repo.teams["zero"] = &fakeTeam{frequency: "mensal", rent: 0, dueDay: &day, weekday: "",
		members: map[string]fakeMember{uTreas: {"Bia", "tesoureira"}}}
	zero := decodeFees(t, e.call(http.MethodGet, "/api/teams/zero/monthly-fees", uTreas, nil))
	if len(zero.Fees) != 0 || zero.MonthlyTargetCents != 0 || zero.PaidCents != 0 || zero.RemainingCents != 0 {
		t.Fatalf("aluguel zero deveria zerar totais e fees: %+v", zero)
	}
	if zero.DueDate == nil || *zero.DueDate != "2027-02-12" {
		t.Fatalf("dueDate mensal com aluguel 0 deveria ser preenchido: %+v", zero)
	}
}

func TestRemainingNuncaNegativoEWeekdayFallback(t *testing.T) {
	e := newTestEnv(t)
	// Semana não definida cai no fallback de 4 jogos: meta = 4 * 20000 = 80000.
	e.repo.teams[teamA].weekday = ""
	res := decodeFees(t, e.call(http.MethodGet, "/api/teams/"+teamA+"/monthly-fees?month=2027-02", uPres, nil))
	if res.MonthlyTargetCents != 80000 {
		t.Fatalf("weekday vazio deveria usar 4 jogos (meta 80000), veio %d", res.MonthlyTargetCents)
	}
	// Força soma PAID acima da meta no fake para provar clamp em zero (nunca negativo).
	e.repo.mu.Lock()
	for _, f := range e.repo.fees[teamA]["2027-02"] {
		f.status = StatusPaid
	}
	e.repo.mu.Unlock()
	// Com 4 membros pagando 20000 soma 80000; injeta linha extra paga maior via mapa interno do time.
	e.repo.mu.Lock()
	e.repo.fees[teamA]["2027-02"][uMem1].amount = 90000
	e.repo.mu.Unlock()
	res = decodeFees(t, e.call(http.MethodGet, "/api/teams/"+teamA+"/monthly-fees?month=2027-02", uPres, nil))
	if res.PaidCents <= res.MonthlyTargetCents || res.RemainingCents != 0 {
		t.Fatalf("remainingCents deveria ser 0 quando paidCents > meta: %+v", res)
	}
}
