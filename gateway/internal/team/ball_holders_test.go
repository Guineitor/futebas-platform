package team

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type ballEnvFixture struct {
	env                  *testEnv
	team                 Team
	pres, tes, mem, out  fakeUser
	presID, tesID, memID string
	extID                string
}

func setupBallEnv(t *testing.T) *ballEnvFixture {
	t.Helper()
	env := newTestEnv(t)
	f := &ballEnvFixture{
		env:  env,
		pres: env.newUser("Pres Bola"),
		tes:  env.newUser("Tes Bola"),
		mem:  env.newUser("Mem Bola"),
		out:  env.newUser("Out Bola"),
	}
	f.team = createTeamViaAPI(t, env, f.pres.token, "Racha Bola")
	f.presID, f.tesID, f.memID = memberIDByToken(env, f.pres.token), memberIDByToken(env, f.tes.token), memberIDByToken(env, f.mem.token)
	for _, u := range []fakeUser{f.tes, f.mem} {
		if rec := env.do(http.MethodPost, "/api/teams/join", u.token, fmt.Sprintf(`{"inviteCode":%q}`, f.team.InviteCode)); rec.Code != http.StatusOK {
			t.Fatalf("join: %d %s", rec.Code, rec.Body.String())
		}
	}
	if rec := env.do(http.MethodPatch, "/api/teams/"+f.team.ID+"/members/"+f.tesID+"/role", f.pres.token, `{"role":"tesoureira"}`); rec.Code != http.StatusOK {
		t.Fatalf("promover tes: %d %s", rec.Code, rec.Body.String())
	}
	rec := env.do(http.MethodPost, "/api/teams/"+f.team.ID+"/externals", f.pres.token, `{"nickname":"Zé Bola"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("criar externo: %d %s", rec.Code, rec.Body.String())
	}
	f.extID = decodeExternal(t, rec.Body.String()).ID
	return f
}

func (f *ballEnvFixture) putBall(u fakeUser, body string) *httptest.ResponseRecorder {
	return f.env.do(http.MethodPut, "/api/teams/"+f.team.ID+"/ball-holders", u.token, body)
}

func TestPutBallHoldersMultiplosERBAC(t *testing.T) {
	f := setupBallEnv(t)
	path := "/api/teams/" + f.team.ID + "/ball-holders"

	if rec := f.env.do(http.MethodPut, path, "", fmt.Sprintf(`{"targetType":"member","targetId":%q,"hasBall":true}`, f.presID)); rec.Code != http.StatusUnauthorized {
		t.Fatalf("sem Bearer esperava 401, veio %d", rec.Code)
	}
	// Cross-team: dono de outro racha (out) não é membro deste racha -> 403.
	if rec := f.putBall(f.out, fmt.Sprintf(`{"targetType":"member","targetId":%q,"hasBall":true}`, f.presID)); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-team esperava 403, veio %d %s", rec.Code, rec.Body.String())
	}
	// membro -> 403 FORBIDDEN_ROLE sem efeito.
	if rec := f.putBall(f.mem, fmt.Sprintf(`{"targetType":"member","targetId":%q,"hasBall":true}`, f.memID)); rec.Code != http.StatusForbidden || errorCode(rec.Body.String()) != "FORBIDDEN_ROLE" {
		t.Fatalf("membro esperava 403 FORBIDDEN_ROLE, veio %d %s", rec.Code, rec.Body.String())
	}
	// Body inválido.
	for _, body := range []string{
		`{"targetType":"coach","targetId":"` + f.memID + `","hasBall":true}`,
		`{"targetType":"member","targetId":"","hasBall":true}`,
		`{"targetType":"member","targetId":"   ","hasBall":true}`,
	} {
		if rec := f.putBall(f.pres, body); rec.Code != http.StatusBadRequest || errorCode(rec.Body.String()) != "VALIDATION_ERROR" {
			t.Fatalf("body inválido %s esperava 400 VALIDATION_ERROR, veio %d %s", body, rec.Code, rec.Body.String())
		}
	}
	// Alvo inexistente / de outro time / externo inativo -> 422 TARGET_NOT_IN_TEAM.
	otherUserID := memberIDByToken(f.env, f.out.token)
	inactiveRec := f.env.do(http.MethodPost, "/api/teams/"+f.team.ID+"/externals", f.pres.token, `{"nickname":"Inativo Ext"}`)
	inactiveID := decodeExternal(t, inactiveRec.Body.String()).ID
	if rec := f.env.do(http.MethodDelete, "/api/teams/"+f.team.ID+"/externals/"+inactiveID, f.pres.token, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("soft delete ext: %d", rec.Code)
	}
	for _, body := range []string{
		fmt.Sprintf(`{"targetType":"member","targetId":%q,"hasBall":true}`, otherUserID),
		`{"targetType":"member","targetId":"user-inexistente","hasBall":true}`,
		fmt.Sprintf(`{"targetType":"external","targetId":%q,"hasBall":true}`, inactiveID),
	} {
		if rec := f.putBall(f.tes, body); rec.Code != http.StatusUnprocessableEntity || errorCode(rec.Body.String()) != "TARGET_NOT_IN_TEAM" {
			t.Fatalf("alvo fora do time %s esperava 422 TARGET_NOT_IN_TEAM, veio %d %s", body, rec.Code, rec.Body.String())
		}
	}

	// Portador único legado definido antes; não pode mudar com PUT /ball-holders.
	legacy := f.env.do(http.MethodPatch, "/api/teams/"+f.team.ID+"/ball-holder", f.pres.token, `{"externalId":"`+f.extID+`"}`)
	if legacy.Code != http.StatusOK {
		t.Fatalf("legacy PATCH ball-holder: %d %s", legacy.Code, legacy.Body.String())
	}

	// Presidente e tesoureira marcam 2 membros e 1 externo simultaneamente.
	for _, tc := range []struct {
		actor      fakeUser
		tt, id     string
		wantStatus int
	}{
		{f.pres, "member", f.memID, 200},
		{f.tes, "member", f.presID, 200},
		{f.tes, "external", f.extID, 200},
	} {
		body := fmt.Sprintf(`{"targetType":%q,"targetId":%q,"hasBall":true}`, tc.tt, tc.id)
		rec := f.putBall(tc.actor, body)
		if rec.Code != tc.wantStatus {
			t.Fatalf("PUT %s: esperava %d, veio %d %s", body, tc.wantStatus, rec.Code, rec.Body.String())
		}
		var got BallHolderFlagResult
		decodeInto(t, rec.Body.String(), &got)
		if got.TargetType != tc.tt || got.TargetID != tc.id || !got.HasBall {
			t.Fatalf("resposta PUT incorreta: %+v", got)
		}
	}

	mrec := f.env.do(http.MethodGet, "/api/teams/"+f.team.ID+"/members", f.mem.token, "")
	var membersResp struct {
		Members []Member `json:"members"`
	}
	decodeInto(t, mrec.Body.String(), &membersResp)
	balls := map[string]bool{}
	for _, m := range membersResp.Members {
		balls[m.UserID] = m.HasBall
	}
	if !balls[f.memID] || !balls[f.presID] || balls[f.tesID] {
		t.Fatalf("hasBall de members incorreto: %+v", balls)
	}

	erec := f.env.do(http.MethodGet, "/api/teams/"+f.team.ID+"/externals", f.mem.token, "")
	exts := decodeExternals(t, erec.Body.String())
	if len(exts) != 1 || !exts[0].HasBall || exts[0].ID != f.extID {
		t.Fatalf("hasBall de externals incorreto: %+v", exts)
	}

	// Desmarcar apenas um membro preserva o outro e não toca ballHolder legado.
	if rec := f.putBall(f.pres, fmt.Sprintf(`{"targetType":"member","targetId":%q,"hasBall":false}`, f.memID)); rec.Code != http.StatusOK {
		t.Fatalf("desmarcar mem: %d %s", rec.Code, rec.Body.String())
	}
	tm := decodeTeam(t, f.env.do(http.MethodGet, "/api/teams/"+f.team.ID, f.pres.token, "").Body.String())
	if tm.BallHolder == nil || tm.BallHolder.ID != f.extID || tm.BallHolder.Kind != "external" {
		t.Fatalf("ballHolder legado foi alterado: %+v", tm.BallHolder)
	}
	mrec = f.env.do(http.MethodGet, "/api/teams/"+f.team.ID+"/members", f.pres.token, "")
	decodeInto(t, mrec.Body.String(), &membersResp)
	balls = map[string]bool{}
	for _, m := range membersResp.Members {
		balls[m.UserID] = m.HasBall
	}
	if balls[f.memID] || !balls[f.presID] {
		t.Fatalf("desmarcação alterou outra pessoa: %+v", balls)
	}
}

func TestPutBallHoldersLockedTeam(t *testing.T) {
	f := setupBallEnv(t)
	now := time.Now()
	f.env.repo.mu.Lock()
	f.env.repo.teams[f.team.ID].LockedAt = &now
	f.env.repo.mu.Unlock()
	rec := f.putBall(f.pres, fmt.Sprintf(`{"targetType":"member","targetId":%q,"hasBall":true}`, f.presID))
	if rec.Code != http.StatusConflict || errorCode(rec.Body.String()) != "TEAM_LOCKED" {
		t.Fatalf("locked esperava 409 TEAM_LOCKED, veio %d %s", rec.Code, rec.Body.String())
	}
}
