package team

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

func TestValorAvulsoCentsDefaultCustomizadoENegativo(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newUser("Ana")

	rec := env.do(http.MethodPost, "/api/teams", owner.token, `{"name":"Racha Default","kind":"coletivo","rentAmountCents":10000,"paymentFrequency":"diaria"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("criar default: %d %s", rec.Code, rec.Body.String())
	}
	var raw map[string]json.RawMessage
	decodeInto(t, rec.Body.String(), &raw)
	created := decodeTeam(t, rec.Body.String())
	if created.ValorAvulsoCents != 0 || created.BallHolder != nil {
		t.Fatalf("defaults inesperados: %+v", created)
	}
	if string(raw["valorAvulsoCents"]) != "0" || string(raw["ballHolder"]) != "null" {
		t.Fatalf("campos novos devem aparecer no JSON: %s", rec.Body.String())
	}

	rec = env.do(http.MethodPost, "/api/teams", owner.token, `{"name":"Racha Avulso","kind":"racha_ancora","rentAmountCents":80000,"valorAvulsoCents":2500,"paymentFrequency":"diaria"}`)
	if rec.Code != http.StatusCreated || decodeTeam(t, rec.Body.String()).ValorAvulsoCents != 2500 {
		t.Fatalf("valorAvulsoCents=2500 não persistiu: %d %s", rec.Code, rec.Body.String())
	}
	custom := decodeTeam(t, rec.Body.String())

	rec = env.do(http.MethodGet, "/api/teams/"+custom.ID, owner.token, "")
	if rec.Code != http.StatusOK || decodeTeam(t, rec.Body.String()).ValorAvulsoCents != 2500 {
		t.Fatalf("GET perdeu valorAvulsoCents: %d %s", rec.Code, rec.Body.String())
	}
	rec = env.do(http.MethodGet, "/api/teams", owner.token, "")
	var listed struct {
		Teams []Team `json:"teams"`
	}
	decodeInto(t, rec.Body.String(), &listed)
	if len(listed.Teams) != 2 || listed.Teams[1].ValorAvulsoCents != 2500 {
		t.Fatalf("ListByUser perdeu valorAvulsoCents: %+v", listed.Teams)
	}

	rec = env.do(http.MethodPost, "/api/teams", owner.token, `{"name":"Racha Inválido","kind":"coletivo","rentAmountCents":1000,"valorAvulsoCents":-1}`)
	if rec.Code != http.StatusBadRequest || errorCode(rec.Body.String()) != "VALIDATION_ERROR" {
		t.Fatalf("valorAvulsoCents negativo deveria dar 400: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSetBallHolderRBACAlvosELimpeza(t *testing.T) {
	env := newTestEnv(t)
	president := env.newUser("Ana Presidente")
	treasurer := env.newUser("Tati Tesoureira")
	member := env.newUser("Bia Membra")
	outsider := env.newUser("Otto Outro Time")

	teamA := createTeamViaAPI(t, env, president.token, "Time A")
	teamB := createTeamViaAPI(t, env, outsider.token, "Time B")
	for _, u := range []fakeUser{treasurer, member} {
		if rec := env.do(http.MethodPost, "/api/teams/join", u.token, fmt.Sprintf(`{"inviteCode":%q}`, teamA.InviteCode)); rec.Code != http.StatusOK {
			t.Fatalf("join A: %d %s", rec.Code, rec.Body.String())
		}
	}
	if rec := env.do(http.MethodPatch, "/api/teams/"+teamA.ID+"/members/"+memberID(env, treasurer)+"/role", president.token, `{"role":"tesoureira"}`); rec.Code != http.StatusOK {
		t.Fatalf("promover tesoureira: %d %s", rec.Code, rec.Body.String())
	}

	pathA := "/api/teams/" + teamA.ID + "/ball-holder"
	if rec := env.do(http.MethodPatch, pathA, "", `{"userId":"user-4"}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("sem bearer deveria dar 401: %d", rec.Code)
	}
	if rec := env.do(http.MethodPatch, pathA, member.token, `{"userId":"user-4"}`); rec.Code != http.StatusForbidden || errorCode(rec.Body.String()) != "FORBIDDEN_ROLE" {
		t.Fatalf("membro deveria receber 403 FORBIDDEN_ROLE: %d %s", rec.Code, rec.Body.String())
	}
	if rec := env.do(http.MethodPatch, pathA, outsider.token, `{"userId":"user-1"}`); rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Fatalf("cross-team deveria dar 403/404: %d %s", rec.Code, rec.Body.String())
	}
	if rec := env.do(http.MethodPatch, pathA, president.token, `{"userId":"user-4","externalId":"ext-1"}`); rec.Code != http.StatusBadRequest || errorCode(rec.Body.String()) != "VALIDATION_ERROR" {
		t.Fatalf("ambos preenchidos deveria dar 400: %d %s", rec.Code, rec.Body.String())
	}

	memberUserID := userIDByName(env, "Bia Membra")
	rec := env.do(http.MethodPatch, pathA, president.token, fmt.Sprintf(`{"userId":%q}`, memberUserID))
	got := decodeTeam(t, rec.Body.String())
	if rec.Code != http.StatusOK || got.Role != RolePresidente || got.BallHolder == nil || got.BallHolder.Kind != "member" || got.BallHolder.ID != memberUserID || got.BallHolder.Name != "Bia Membra" {
		t.Fatalf("presidente definindo membro falhou: %d %+v", rec.Code, got)
	}

	env.repo.mu.Lock()
	env.repo.externals["ext-active"] = fakeExternal{teamID: teamA.ID, nickname: "Caio Externo", active: true}
	env.repo.externals["ext-inactive"] = fakeExternal{teamID: teamA.ID, nickname: "Inativo", active: false}
	env.repo.externals["ext-team-b"] = fakeExternal{teamID: teamB.ID, nickname: "Externo B", active: true}
	env.repo.mu.Unlock()

	rec = env.do(http.MethodPatch, pathA, treasurer.token, `{"externalId":"ext-active"}`)
	got = decodeTeam(t, rec.Body.String())
	if rec.Code != http.StatusOK || got.Role != RoleTesoureira || got.BallHolder == nil || got.BallHolder.Kind != "external" || got.BallHolder.ID != "ext-active" || got.BallHolder.Name != "Caio Externo" {
		t.Fatalf("tesoureira definindo externo ativo falhou: %d %+v", rec.Code, got)
	}

	// Leituras subsequentes preservam ballHolder (inclusive externo que ficou inativo, para exibição histórica).
	env.repo.mu.Lock()
	ext := env.repo.externals["ext-active"]
	ext.active = false
	env.repo.externals["ext-active"] = ext
	env.repo.mu.Unlock()
	if rec := env.do(http.MethodGet, "/api/teams/"+teamA.ID, member.token, ""); rec.Code != http.StatusOK || decodeTeam(t, rec.Body.String()).BallHolder == nil {
		t.Fatalf("GET não preservou ballHolder histórico: %d %s", rec.Code, rec.Body.String())
	}

	for _, body := range []string{`{"externalId":"ext-inactive"}`, `{"externalId":"ext-team-b"}`} {
		rec := env.do(http.MethodPatch, pathA, president.token, body)
		if rec.Code != http.StatusUnprocessableEntity || errorCode(rec.Body.String()) != "BALL_HOLDER_NOT_IN_TEAM" {
			t.Errorf("externo inelegível %s: %d %s", body, rec.Code, rec.Body.String())
		}
	}
	outsiderMemberID := userIDByName(env, "Otto Outro Time")
	rec = env.do(http.MethodPatch, pathA, president.token, fmt.Sprintf(`{"userId":%q}`, outsiderMemberID))
	if rec.Code != http.StatusUnprocessableEntity || errorCode(rec.Body.String()) != "BALL_HOLDER_NOT_IN_TEAM" {
		t.Fatalf("membro de outro time deveria dar 422: %d %s", rec.Code, rec.Body.String())
	}

	for _, body := range []string{`{}`, `{"userId":null,"externalId":null}`} {
		rec = env.do(http.MethodPatch, pathA, treasurer.token, body)
		if rec.Code != http.StatusOK || decodeTeam(t, rec.Body.String()).BallHolder != nil {
			t.Fatalf("limpeza com %s falhou: %d %s", body, rec.Code, rec.Body.String())
		}
	}
}

func userIDByName(env *testEnv, name string) string {
	env.repo.mu.Lock()
	defer env.repo.mu.Unlock()
	for id, u := range env.repo.users {
		if u.name == name {
			return id
		}
	}
	return ""
}

func memberID(env *testEnv, u fakeUser) string {
	env.repo.mu.Lock()
	defer env.repo.mu.Unlock()
	for id, candidate := range env.repo.users {
		if candidate.email == u.email {
			return id
		}
	}
	return ""
}
