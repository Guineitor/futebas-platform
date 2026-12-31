package team

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func decodeInto(t *testing.T, body string, dst any) {
	t.Helper()
	if err := json.Unmarshal([]byte(body), dst); err != nil {
		t.Fatalf("JSON inválido (%q): %v", body, err)
	}
}

func decodeTeam(t *testing.T, body string) Team {
	t.Helper()
	var out Team
	decodeInto(t, body, &out)
	return out
}

func decodeMember(t *testing.T, body string) Member {
	t.Helper()
	var out Member
	decodeInto(t, body, &out)
	return out
}

func errorCode(body string) string {
	var v struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		return ""
	}
	return v.Error.Code
}

func createTeamViaAPI(t *testing.T, env *testEnv, bearer, name string) Team {
	t.Helper()
	body := fmt.Sprintf(`{"name":%q,"kind":"racha_ancora","rentAmountCents":20000,"paymentDueDay":10,"memberMonthlyFeeCents":5000,"expectedMembers":8}`, name)
	rec := env.do(http.MethodPost, "/api/teams", bearer, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("criar time status = %d, corpo = %s", rec.Code, rec.Body.String())
	}
	return decodeTeam(t, rec.Body.String())
}

func TestRoutesRequireBearerThroughRealMiddleware(t *testing.T) {
	env := newTestEnv(t)
	cases := []struct{ method, path, body string }{
		{http.MethodGet, "/api/teams", ""},
		{http.MethodPost, "/api/teams", `{}`},
		{http.MethodPost, "/api/teams/join", `{"inviteCode":"abcd"}`},
		{http.MethodGet, "/api/teams/team-1", ""},
		{http.MethodGet, "/api/teams/team-1/members", ""},
		{http.MethodPatch, "/api/teams/team-1/members/user-1/role", `{"role":"membro"}`},
	}
	for _, tc := range cases {
		for _, bearer := range []string{"", "token-invalido"} {
			rec := env.do(tc.method, tc.path, bearer, tc.body)
			if rec.Code != http.StatusUnauthorized || errorCode(rec.Body.String()) != "UNAUTHORIZED" {
				t.Errorf("%s %s com bearer %q: status=%d corpo=%s", tc.method, tc.path, bearer, rec.Code, rec.Body.String())
			}
		}
	}
}

func TestCreateListAndIdempotentJoin(t *testing.T) {
	env := newTestEnv(t)
	president := env.newUser("Ana Presidente")
	member := env.newUser("Bia Membra")

	created := createTeamViaAPI(t, env, president.token, "  Rachinha Âncora  ")
	if created.Name != "Rachinha Âncora" || created.Role != RolePresidente || created.InviteCode == "" || created.CreatedBy != "user-1" {
		t.Fatalf("Team criado incorreto: %+v", created)
	}
	if created.Kind != KindRachaAncora || created.RentAmountCents != 20000 || created.CreatedAt.IsZero() {
		t.Fatalf("Campos obrigatórios do Team ausentes: %+v", created)
	}

	rec := env.do(http.MethodGet, "/api/teams", president.token, "")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"teams":null`) {
		t.Fatalf("GET /api/teams status=%d corpo=%s", rec.Code, rec.Body.String())
	}
	var listed struct {
		Teams []Team `json:"teams"`
	}
	decodeInto(t, rec.Body.String(), &listed)
	if len(listed.Teams) != 1 || listed.Teams[0].Role != RolePresidente {
		t.Fatalf("Lista com papel incorreto: %+v", listed)
	}

	joinBody := fmt.Sprintf(`{"inviteCode":%q}`, created.InviteCode)
	rec = env.do(http.MethodPost, "/api/teams/join", member.token, joinBody)
	if rec.Code != http.StatusOK || decodeTeam(t, rec.Body.String()).Role != RoleMembro {
		t.Fatalf("join inicial falhou: %d %s", rec.Code, rec.Body.String())
	}

	patchPath := "/api/teams/" + created.ID + "/members/user-2/role"
	rec = env.do(http.MethodPatch, patchPath, president.token, `{"role":"tesoureira"}`)
	if rec.Code != http.StatusOK || decodeMember(t, rec.Body.String()).Role != RoleTesoureira {
		t.Fatalf("promover a tesoureira falhou: %d %s", rec.Code, rec.Body.String())
	}
	for range 2 {
		rec = env.do(http.MethodPost, "/api/teams/join", member.token, `{"inviteCode":"  `+created.InviteCode+`  "}`)
		if rec.Code != http.StatusOK || decodeTeam(t, rec.Body.String()).Role != RoleTesoureira {
			t.Fatalf("join repetido rebaixou papel: %d %s", rec.Code, rec.Body.String())
		}
	}
	rec = env.do(http.MethodPost, "/api/teams/join", president.token, joinBody)
	if rec.Code != http.StatusOK || decodeTeam(t, rec.Body.String()).Role != RolePresidente {
		t.Fatalf("presidente perdeu papel no rejoin: %d %s", rec.Code, rec.Body.String())
	}
	if got := env.repo.memberCount(created.ID); got != 2 {
		t.Fatalf("membership duplicada: total=%d, esperado=2", got)
	}

	rec = env.do(http.MethodGet, "/api/teams/"+created.ID, member.token, "")
	if rec.Code != http.StatusOK || decodeTeam(t, rec.Body.String()).Role != RoleTesoureira {
		t.Fatalf("GET team por membro: %d %s", rec.Code, rec.Body.String())
	}
	rec = env.do(http.MethodGet, "/api/teams/"+created.ID+"/members", member.token, "")
	var members struct {
		Members []Member `json:"members"`
	}
	decodeInto(t, rec.Body.String(), &members)
	if rec.Code != http.StatusOK || len(members.Members) != 2 || members.Members[0].Email == "" {
		t.Fatalf("GET members: %d %+v", rec.Code, members)
	}

	rec = env.do(http.MethodPost, "/api/teams/join", member.token, `{"inviteCode":"NAOEXISTE"}`)
	if rec.Code != http.StatusNotFound || errorCode(rec.Body.String()) != "INVITE_NOT_FOUND" {
		t.Fatalf("join inexistente: %d %s", rec.Code, rec.Body.String())
	}
	empty := env.newUser("Sem Time")
	rec = env.do(http.MethodGet, "/api/teams", empty.token, "")
	if strings.TrimSpace(rec.Body.String()) != `{"teams":[]}` {
		t.Fatalf("lista vazia deveria ser [], corpo=%s", rec.Body.String())
	}
}

func TestCrossTeamAndRoleAuthorization(t *testing.T) {
	env := newTestEnv(t)
	ownerA := env.newUser("Ana")
	memberA := env.newUser("Beatriz")
	ownerB := env.newUser("Carla")
	memberB := env.newUser("Duda")

	teamA := createTeamViaAPI(t, env, ownerA.token, "Time A")
	teamB := createTeamViaAPI(t, env, ownerB.token, "Time B")
	rec := env.do(http.MethodPost, "/api/teams/join", memberB.token, `{"inviteCode":"`+teamB.InviteCode+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("join B: %d", rec.Code)
	}
	rec = env.do(http.MethodPost, "/api/teams/join", memberA.token, `{"inviteCode":"`+teamA.InviteCode+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("join A: %d", rec.Code)
	}

	baseB := "/api/teams/" + teamB.ID
	memberAID := "user-2"
	memberBID := "user-4"
	for _, path := range []string{baseB, baseB + "/members"} {
		if rec := env.do(http.MethodGet, path, ownerA.token, ""); rec.Code != http.StatusForbidden {
			t.Errorf("cross-team GET %s: status=%d", path, rec.Code)
		}
		if rec := env.do(http.MethodGet, path, memberB.token, ""); rec.Code != http.StatusOK {
			t.Errorf("membra de B GET %s: status=%d", path, rec.Code)
		}
	}
	patchB := baseB + "/members/" + memberBID + "/role"
	for _, actor := range []fakeUser{ownerA, memberB} {
		rec = env.do(http.MethodPatch, patchB, actor.token, `{"role":"presidente"}`)
		if rec.Code != http.StatusForbidden {
			t.Errorf("PATCH papel por %s: status=%d corpo=%s", actor.name, rec.Code, rec.Body.String())
		}
	}
	if code := errorCode(env.do(http.MethodPatch, patchB, memberB.token, `{"role":"presidente"}`).Body.String()); code != "FORBIDDEN_ROLE" {
		t.Fatalf("membro deveria receber FORBIDDEN_ROLE, veio %s", code)
	}

	// Alvo do time A no path do time B retorna 404 e não altera o time A.
	rec = env.do(http.MethodPatch, baseB+"/members/"+memberAID+"/role", ownerB.token, `{"role":"tesoureira"}`)
	if rec.Code != http.StatusNotFound || errorCode(rec.Body.String()) != "NOT_FOUND" {
		t.Fatalf("alvo cross-team deveria ser 404: %d %s", rec.Code, rec.Body.String())
	}
	rec = env.do(http.MethodPatch, patchB, ownerB.token, `{"role":"admin"}`)
	if rec.Code != http.StatusBadRequest || errorCode(rec.Body.String()) != "VALIDATION_ERROR" {
		t.Fatalf("role inválido: %d %s", rec.Code, rec.Body.String())
	}

	rec = env.do(http.MethodPatch, patchB, ownerB.token, `{"role":"tesoureira"}`)
	updated := decodeMember(t, rec.Body.String())
	if rec.Code != http.StatusOK || updated.UserID != memberBID || updated.Role != "tesoureira" || updated.Email == "" || updated.JoinedAt.IsZero() {
		t.Fatalf("PATCH role formato OpenAPI inválido: %d %+v", rec.Code, updated)
	}
}
