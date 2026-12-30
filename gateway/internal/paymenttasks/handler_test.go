package paymenttasks

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"futebas/gateway/internal/auth"
	"futebas/gateway/internal/token"
)

const (
	teamA = "00000000-0000-0000-0000-0000000000a1"
	teamB = "00000000-0000-0000-0000-0000000000b1"

	uPres  = "00000000-0000-0000-0000-000000000001"
	uTreas = "00000000-0000-0000-0000-000000000002"
	uMem   = "00000000-0000-0000-0000-000000000003"
	uOther = "00000000-0000-0000-0000-0000000000ff"

	gameA1 = "00000000-0000-0000-0000-0000000000c1"
	gameB1 = "00000000-0000-0000-0000-0000000000c9"
	noneID = "00000000-0000-0000-0000-000000000099"

	extActive   = "00000000-0000-0000-0000-0000000000e1"
	extInactive = "00000000-0000-0000-0000-0000000000e2"
	extOther    = "00000000-0000-0000-0000-0000000000e3"
)

type testEnv struct {
	repo   *fakeRepo
	mux    http.Handler
	rawMux http.Handler
	tokens *token.Manager
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	repo := newFakeRepo()
	tokens, err := token.NewManager("0123456789abcdef0123456789abcdef", "pt-test", "pt-test")
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(repo)
	return &testEnv{
		repo:   repo,
		mux:    auth.NewHandler(nil, tokens, "").AuthMiddleware(h.Routes()),
		rawMux: h.Routes(),
		tokens: tokens,
	}
}

func (e *testEnv) call(method, path, userID string, body any) *httptest.ResponseRecorder {
	var data []byte
	if s, ok := body.(string); ok {
		data = []byte(s)
	} else if body != nil {
		data, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if userID != "" {
		pair, err := e.tokens.IssuePair(userID, userID+"@test.local", "Teste")
		if err != nil {
			panic(err)
		}
		req.Header.Set("Authorization", "Bearer "+pair.AccessToken)
	}
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

func decodeList(t *testing.T, rec *httptest.ResponseRecorder) []PaymentTaskItem {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	var out PaymentTasksResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Items == nil {
		t.Fatal("items não pode ser null")
	}
	return out.Items
}

func assertErr(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("esperado status %d, veio %d: %s", status, rec.Code, rec.Body.String())
	}
	var out struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Error.Code != code {
		t.Fatalf("esperado código %q, veio %s (err=%v)", code, rec.Body.String(), err)
	}
}

func postBody(mut map[string]any) map[string]any {
	m := map[string]any{
		"month": "2027-03", "targetType": "member", "targetId": uMem, "taskKey": "levar_bola",
	}
	for k, v := range mut {
		m[k] = v
	}
	return m
}

func TestListRolesPeriodAndTargets(t *testing.T) {
	e := newTestEnv(t)
	base := "/api/teams/" + teamA + "/payment-tasks"

	for _, uid := range []string{uPres, uTreas, uMem} {
		if got := decodeList(t, e.call(http.MethodGet, base+"?month=2027-03", uid, nil)); len(got) != 0 {
			t.Fatalf("esperado lista vazia, veio %v", got)
		}
	}
	rec := e.call(http.MethodGet, base+"?month=2027-03", uMem, nil)
	if !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Fatalf("lista vazia deve serializar items:[], veio %s", rec.Body.String())
	}

	for _, q := range []string{"", "?month=2027-03&gameId=" + gameA1, "?month=", "?gameId=", "?month=2027-1", "?month=2027-13", "?month=abc"} {
		assertErr(t, e.call(http.MethodGet, base+q, uMem, nil), 400, "VALIDATION_ERROR")
	}
	assertErr(t, e.call(http.MethodGet, base+"?gameId="+gameB1, uMem, nil), 404, "NOT_FOUND")
	assertErr(t, e.call(http.MethodGet, base+"?gameId="+noneID, uMem, nil), 404, "NOT_FOUND")
	assertErr(t, e.call(http.MethodGet, base+"?gameId=nao-uuid", uMem, nil), 404, "NOT_FOUND")
	assertErr(t, e.call(http.MethodGet, base+"?month=2027-03", uOther, nil), 403, "FORBIDDEN")
	assertErr(t, e.call(http.MethodGet, base+"?month=2027-03", "", nil), 401, "UNAUTHORIZED")

	// Sem userID no contexto (sem AuthMiddleware): handler devolve 401.
	req := httptest.NewRequest(http.MethodGet, base+"?month=2027-03", nil)
	recNoCtx := httptest.NewRecorder()
	e.rawMux.ServeHTTP(recNoCtx, req)
	assertErr(t, recNoCtx, 401, "UNAUTHORIZED")
}

func TestCreateRBACAndFieldValidation(t *testing.T) {
	e := newTestEnv(t)
	url := "/api/teams/" + teamA + "/payment-tasks"

	assertErr(t, e.call(http.MethodPost, url, uMem, postBody(nil)), 403, "FORBIDDEN_ROLE")
	assertErr(t, e.call(http.MethodPost, url, uOther, postBody(nil)), 403, "FORBIDDEN")
	assertErr(t, e.call(http.MethodPost, url, "", postBody(nil)), 401, "UNAUTHORIZED")

	for _, bad := range []map[string]any{
		postBody(map[string]any{"taskKey": "invalida"}),
		postBody(map[string]any{"taskKey": "outros", "note": "ab"}),
		postBody(map[string]any{"taskKey": "outros", "note": "  ab  "}),
		postBody(map[string]any{"taskKey": "outros", "note": strings.Repeat("é", 201)}),
		postBody(map[string]any{"taskKey": "levar_bola", "note": strings.Repeat("a", 201)}),
		postBody(map[string]any{"targetType": "outro"}),
		postBody(map[string]any{"targetId": ""}),
		postBody(map[string]any{"taskKey": ""}),
		postBody(map[string]any{"month": "2027-1"}),
		postBody(map[string]any{"month": "", "gameId": ""}),
		postBody(map[string]any{"gameId": gameA1}), // month e gameId juntos
	} {
		assertErr(t, e.call(http.MethodPost, url, uPres, bad), 400, "VALIDATION_ERROR")
	}
	assertErr(t, e.call(http.MethodPost, url, uPres, "{invalido"), 400, "VALIDATION_ERROR")
	assertErr(t, e.call(http.MethodPost, url, uPres, postBody(map[string]any{"targetType": "", "gameId": gameA1, "month": ""})), 400, "VALIDATION_ERROR")

	// 'outros' com 3 runas após trim passa, note trimada.
	rec := e.call(http.MethodPost, url, uTreas, postBody(map[string]any{"taskKey": "outros", "note": "  abç  "}))
	if rec.Code != http.StatusOK {
		t.Fatalf("outros com 3 chars esperado 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	var it PaymentTaskItem
	_ = json.Unmarshal(rec.Body.Bytes(), &it)
	if it.TaskLabel != "Outros" || it.Note != "abç" || it.ConfirmedBy != uTreas {
		t.Fatalf("item inesperado: %+v", it)
	}

	// Tarefa fixa com nota vazia passa e label vem do servidor (cliente não injeta taskLabel).
	raw := `{"month":"2027-03","targetType":"member","targetId":"` + uMem + `","taskKey":"sumula_caixa","note":"  ","taskLabel":"Fake"}`
	rec = e.call(http.MethodPost, url, uPres, raw)
	if rec.Code != http.StatusOK {
		t.Fatalf("tarefa fixa sem nota esperado 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &it)
	if it.TaskLabel != "Fazer a lista / súmula ou levar o caixa" || it.Note != "" {
		t.Fatalf("label/nota não canônicos: %+v", it)
	}
}

func TestCreateTargetAndGameRules(t *testing.T) {
	e := newTestEnv(t)
	url := "/api/teams/" + teamA + "/payment-tasks"

	for _, tc := range []map[string]any{
		postBody(map[string]any{"targetId": uOther}),                                // membro de outro time
		postBody(map[string]any{"targetId": noneID}),                                // usuário inexistente
		postBody(map[string]any{"targetId": "nao-e-uuid"}),                          // uuid inválido
		postBody(map[string]any{"targetType": "external", "targetId": extInactive}), // externo inativo
		postBody(map[string]any{"targetType": "external", "targetId": extOther}),    // externo de outro time
		postBody(map[string]any{"targetType": "external", "targetId": uMem}),        // id de user como externo
	} {
		assertErr(t, e.call(http.MethodPost, url, uPres, tc), 422, "TARGET_NOT_IN_TEAM")
	}
	assertErr(t, e.call(http.MethodPost, url, uPres, postBody(map[string]any{"month": "", "gameId": gameB1})), 404, "NOT_FOUND")
	assertErr(t, e.call(http.MethodPost, url, uPres, postBody(map[string]any{"month": "", "gameId": noneID})), 404, "NOT_FOUND")

	// Externo ativo funciona; depois fica inativo e continua aparecendo no GET com nickname.
	rec := e.call(http.MethodPost, url, uPres, postBody(map[string]any{"targetType": "external", "targetId": extActive}))
	if rec.Code != http.StatusOK {
		t.Fatalf("externo ativo esperado 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	items := decodeList(t, e.call(http.MethodGet, url+"?month=2027-03", uMem, nil))
	if len(items) != 1 || items[0].TargetType != "external" || items[0].TargetName != "Zeca Externo" {
		t.Fatalf("externo na listagem incorreto: %+v", items)
	}
}

func TestUpsertReplacesAndDeleteIsIdempotent(t *testing.T) {
	e := newTestEnv(t)
	base := "/api/teams/" + teamA
	url := base + "/payment-tasks"

	first := e.call(http.MethodPost, url, uPres, postBody(map[string]any{"note": "primeira"}))
	if first.Code != http.StatusOK {
		t.Fatalf("POST 1 veio %d: %s", first.Code, first.Body.String())
	}
	second := e.call(http.MethodPost, url, uTreas, postBody(map[string]any{"taskKey": "lavar_coletes", "note": "segunda"}))
	if second.Code != http.StatusOK {
		t.Fatalf("POST 2 veio %d: %s", second.Code, second.Body.String())
	}
	// Mesmo alvo em outro mês gera outra quitação; alvo diferente no mesmo mês também.
	_ = e.call(http.MethodPost, url, uPres, postBody(map[string]any{"month": "2027-04"}))
	_ = e.call(http.MethodPost, url, uPres, postBody(map[string]any{"targetType": "external", "targetId": extActive}))

	items := decodeList(t, e.call(http.MethodGet, url+"?month=2027-03", uMem, nil))
	if len(items) != 2 {
		t.Fatalf("esperado 2 itens no mês (1 por alvo), veio %d", len(items))
	}
	// Ordenação por targetName ASC: "Caio Membro" antes de "Zeca Externo".
	if items[0].TargetName != "Caio Membro" || items[1].TargetName != "Zeca Externo" {
		t.Fatalf("ordenação por targetName incorreta: %+v", items)
	}
	got := items[0]
	if got.TaskKey != "lavar_coletes" || got.TaskLabel != "Lavar coletes" || got.Note != "segunda" || got.ConfirmedBy != uTreas {
		t.Fatalf("upsert não substituiu tarefa/nota: %+v", got)
	}

	// Outro time não apaga item de teamA passando id pelo seu próprio path.
	otherDelete := e.call(http.MethodDelete, "/api/teams/"+teamB+"/payment-tasks/"+got.ID, uOther, nil)
	if otherDelete.Code != http.StatusNoContent {
		t.Fatalf("DELETE cross-team deveria devolver 204 sem apagar, veio %d", otherDelete.Code)
	}
	if got := len(decodeList(t, e.call(http.MethodGet, url+"?month=2027-03", uMem, nil))); got != 2 {
		t.Fatalf("DELETE cross-team removeu item de teamA: restou %d", got)
	}

	assertErr(t, e.call(http.MethodDelete, url+"/"+got.ID, uMem, nil), 403, "FORBIDDEN_ROLE")
	for i := 0; i < 2; i++ {
		rec := e.call(http.MethodDelete, url+"/"+got.ID, uTreas, nil)
		if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
			t.Fatalf("DELETE %d: esperado 204 vazio, veio %d (%s)", i, rec.Code, rec.Body.String())
		}
	}
	items = decodeList(t, e.call(http.MethodGet, url+"?month=2027-03", uMem, nil))
	if len(items) != 1 || items[0].ID == got.ID {
		t.Fatalf("item deveria ter sumido do GET: %+v", items)
	}
	// Papel em memberships nunca muda.
	if e.repo.roles[teamA][uMem] != "membro" || e.repo.roles[teamA][uTreas] != "tesoureira" {
		t.Fatal("memberships.role foi alterado")
	}
}
