package team

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func decodeExternal(t *testing.T, body string) ExternalParticipant {
	t.Helper()
	var out ExternalParticipant
	decodeInto(t, body, &out)
	return out
}

func decodeExternals(t *testing.T, body string) []ExternalParticipant {
	t.Helper()
	var out struct {
		Externals []ExternalParticipant `json:"externals"`
	}
	decodeInto(t, body, &out)
	if out.Externals == nil {
		t.Fatalf("externals veio null: %s", body)
	}
	return out.Externals
}

func TestExternalsRequireBearerAndMembership(t *testing.T) {
	env := newTestEnv(t)
	ownerA := env.newUser("Ana")
	memberB := env.newUser("Bia")
	teamA := createTeamViaAPI(t, env, ownerA.token, "Racha A")
	teamB := createTeamViaAPI(t, env, memberB.token, "Racha B")
	extPathA := "/api/teams/" + teamA.ID + "/externals"
	extPathB := "/api/teams/" + teamB.ID + "/externals"

	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, extPathA, ""},
		{http.MethodPost, extPathA, `{"nickname":"Zé"}`},
		{http.MethodDelete, extPathA + "/ext-1", ""},
	} {
		rec := env.do(tc.method, tc.path, "", tc.body)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("sem JWT %s %s: status=%d", tc.method, tc.path, rec.Code)
		}
		// Não-membro (dono de outro racha) recebe 403 em todas as operações.
		rec = env.do(tc.method, tc.path, memberB.token, tc.body)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("cross-team %s %s: status=%d corpo=%s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// Externo criado no time A não pode ser removido por path do time B nem por outro racha.
	rec := env.do(http.MethodPost, extPathA, ownerA.token, `{"nickname":"Zé"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST externo A: %d %s", rec.Code, rec.Body.String())
	}
	extA := decodeExternal(t, rec.Body.String())
	rec = env.do(http.MethodDelete, extPathB+"/"+extA.ID, memberB.token, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("DELETE cross-team alvo inexistente no time B deveria dar 404, veio %d", rec.Code)
	}
	rec = env.do(http.MethodGet, extPathA, ownerA.token, "")
	if list := decodeExternals(t, rec.Body.String()); len(list) != 1 {
		t.Fatalf("externo do time A foi alterado por cross-team: %+v", list)
	}
}

func TestExternalsRolesAndCRUDRules(t *testing.T) {
	env := newTestEnv(t)
	president := env.newUser("Ana")
	treasurer := env.newUser("Tati")
	member := env.newUser("Bia")
	team := createTeamViaAPI(t, env, president.token, "Racha Roles")
	for _, u := range []fakeUser{treasurer, member} {
		rec := env.do(http.MethodPost, "/api/teams/join", u.token, `{"inviteCode":"`+team.InviteCode+`"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("join: %d", rec.Code)
		}
	}
	base := "/api/teams/" + team.ID + "/externals"
	patchRole := "/api/teams/" + team.ID + "/members/" + memberIDByToken(env, treasurer.token) + "/role"
	if rec := env.do(http.MethodPatch, patchRole, president.token, `{"role":"tesoureira"}`); rec.Code != http.StatusOK {
		t.Fatalf("promover tesoureira: %d", rec.Code)
	}

	// Lista vazia devolve [] e não null.
	rec := env.do(http.MethodGet, base, member.token, "")
	if strings.TrimSpace(rec.Body.String()) != `{"externals":[]}` {
		t.Fatalf("lista vazia incorreta: %d %s", rec.Code, rec.Body.String())
	}

	for i, actor := range []fakeUser{president, treasurer, member} {
		// Todos os papéis fazem GET, POST e DELETE.
		nick := fmt.Sprintf("Externo %d", i)
		rec = env.do(http.MethodPost, base, actor.token, fmt.Sprintf(`{"nickname":%q}`, nick))
		if rec.Code != http.StatusCreated {
			t.Fatalf("POST papel %d: status=%d corpo=%s", i, rec.Code, rec.Body.String())
		}
		created := decodeExternal(t, rec.Body.String())
		if created.TeamID != team.ID || created.Nickname != nick || !created.Active || created.CreatedAt.IsZero() || created.ID == "" {
			t.Fatalf("payload ExternalParticipant inválido: %+v", created)
		}
		if strings.Contains(rec.Body.String(), "phone") || strings.Contains(rec.Body.String(), "telefone") {
			t.Fatalf("payload com telefone indevido: %s", rec.Body.String())
		}
		rec = env.do(http.MethodGet, base, actor.token, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET papel %d: %d", i, rec.Code)
		}
		rec = env.do(http.MethodDelete, base+"/"+created.ID, actor.token, "")
		if rec.Code != http.StatusNoContent || rec.Body.String() != "" {
			t.Fatalf("DELETE papel %d: status=%d corpo=%q", i, rec.Code, rec.Body.String())
		}
	}
}

func memberIDByToken(env *testEnv, tok string) string {
	env.repo.mu.Lock()
	defer env.repo.mu.Unlock()
	for uid, u := range env.repo.users {
		if u.token == tok {
			return uid
		}
	}
	return ""
}

func TestExternalsValidationUniquenessAndReAdd(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newUser("Ana")
	team := createTeamViaAPI(t, env, owner.token, "Racha Uniq")
	base := "/api/teams/" + team.ID + "/externals"

	for _, nickname := range []string{"", "  ", "a", "  x  ", strings.Repeat("é", 81)} {
		rec := env.do(http.MethodPost, base, owner.token, `{"nickname":`+mustJSON(nickname)+`}`)
		if rec.Code != http.StatusBadRequest || errorCode(rec.Body.String()) != "VALIDATION_ERROR" {
			t.Fatalf("nickname %q deveria dar 400 VALIDATION_ERROR: %d %s", nickname, rec.Code, rec.Body.String())
		}
	}

	rec := env.do(http.MethodPost, base, owner.token, `{"nickname":"  Zé  "}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("criar Zé: %d %s", rec.Code, rec.Body.String())
	}
	ze := decodeExternal(t, rec.Body.String())
	if ze.Nickname != "Zé" {
		t.Fatalf("nickname não sofreu TrimSpace: %q", ze.Nickname)
	}

	// 80 runas exatas passa.
	rec = env.do(http.MethodPost, base, owner.token, `{"nickname":`+mustJSON(strings.Repeat("ç", 80))+`}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("nickname 80 runas deveria passar: %d %s", rec.Code, rec.Body.String())
	}

	// Mesmo apelido case-insensitive retorna 409 EXTERNAL_EXISTS.
	rec = env.do(http.MethodPost, base, owner.token, `{"nickname":"zé"}`)
	if rec.Code != http.StatusConflict || errorCode(rec.Body.String()) != "EXTERNAL_EXISTS" {
		t.Fatalf("duplicata case-insensitive: %d %s", rec.Code, rec.Body.String())
	}

	// Soft-delete remove da lista, responde 404 ao repetir e libera o apelido.
	rec = env.do(http.MethodDelete, base+"/"+ze.ID, owner.token, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE Zé: %d", rec.Code)
	}
	rec = env.do(http.MethodDelete, base+"/"+ze.ID, owner.token, "")
	if rec.Code != http.StatusNotFound || errorCode(rec.Body.String()) != "NOT_FOUND" {
		t.Fatalf("segundo DELETE deveria dar 404: %d %s", rec.Code, rec.Body.String())
	}
	rec = env.do(http.MethodDelete, base+"/nao-existe", owner.token, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("DELETE inexistente deveria dar 404: %d", rec.Code)
	}
	rec = env.do(http.MethodGet, base, owner.token, "")
	for _, ext := range decodeExternals(t, rec.Body.String()) {
		if !ext.Active || ext.ID == ze.ID {
			t.Fatalf("GET devolveu externo inativo: %+v", ext)
		}
	}
	rec = env.do(http.MethodPost, base, owner.token, `{"nickname":"Zé"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("recadastrar apelido após soft-delete falhou: %d %s", rec.Code, rec.Body.String())
	}
}

func mustJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
