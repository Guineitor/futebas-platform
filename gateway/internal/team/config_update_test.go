package team

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type patchFixture struct {
	env                  *testEnv
	teamID               string
	presID, tesID, memID string
	president, treasurer fakeUser
	member, outsider     fakeUser
}

func (f *patchFixture) userID(u fakeUser) string {
	for id, ru := range f.env.repo.users {
		if ru.email == u.email {
			return id
		}
	}
	return ""
}

func setupPatchFixture(t *testing.T) *patchFixture {
	t.Helper()
	env := newTestEnv(t)
	f := &patchFixture{
		env:       env,
		president: env.newUser("Ana Pres"),
		treasurer: env.newUser("Bia Tes"),
		member:    env.newUser("Caio Mem"),
		outsider:  env.newUser("Duda Out"),
	}
	rec := env.do(http.MethodPost, "/api/teams", f.president.token, `{
		"name":"Racha Config","kind":"coletivo","paymentFrequency":"mensal","rentAmountCents":30000,
		"paymentDueDay":10,"memberMonthlyFeeCents":10000,"expectedMembers":10,
		"weekdays":["sábado"],"startTime":"19:00","modality":"society","valorAvulsoCents":1500}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("criar racha mensal: %d %s", rec.Code, rec.Body.String())
	}
	f.teamID = decodeTeam(t, rec.Body.String()).ID
	f.presID, f.tesID, f.memID = f.userID(f.president), f.userID(f.treasurer), f.userID(f.member)
	ctx := context.Background()
	for _, uid := range []string{f.tesID, f.memID} {
		if _, err := env.repo.Join(ctx, f.teamID, uid); err != nil {
			t.Fatal(err)
		}
	}
	env.repo.mu.Lock()
	env.repo.memberships[f.teamID][f.tesID] = fakeMembership{role: RoleTesoureira, joinedAt: time.Now()}
	env.repo.mu.Unlock()
	return f
}

func (f *patchFixture) patch(u fakeUser, body string) *httptest.ResponseRecorder {
	return f.env.do(http.MethodPatch, "/api/teams/"+f.teamID, u.token, body)
}

func TestPatchConfigPresidenteEditaCamposELoga(t *testing.T) {
	f := setupPatchFixture(t)
	rec := f.patch(f.president, `{"memberMonthlyFeeCents":15000,"applyToCurrentMonth":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200: %d %s", rec.Code, rec.Body.String())
	}
	tm := decodeTeam(t, rec.Body.String())
	if tm.MemberMonthlyFeeCents == nil || *tm.MemberMonthlyFeeCents != 15000 || tm.Role != RolePresidente {
		t.Fatalf("team retornado incorreto: %+v", tm)
	}
	if len(f.env.repo.financeLogs) != 1 {
		t.Fatalf("esperava 1 log, veio %d", len(f.env.repo.financeLogs))
	}
	l := f.env.repo.financeLogs[0]
	if l.field != "memberMonthlyFeeCents" || l.oldValue == nil || *l.oldValue != "10000" || l.newValue != "15000" || !l.appliedCurrent || l.referenceMonth == nil {
		t.Fatalf("log incorreto: %+v", l)
	}

	// Reenvio com mesmo valor: 200 sem log novo.
	rec = f.patch(f.president, `{"memberMonthlyFeeCents":15000,"applyToCurrentMonth":true}`)
	if rec.Code != http.StatusOK || len(f.env.repo.financeLogs) != 1 {
		t.Fatalf("reenvio idempotente gerou log ou erro: %d logs=%d", rec.Code, len(f.env.repo.financeLogs))
	}

	rec = f.patch(f.president, `{
		"rentAmountCents":32000,"valorAvulsoCents":2500,"expectedMembers":12,"paymentDueDay":31,
		"weekdays":["sáb","qui"],"modality":"futsal"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200 na edição múltipla: %d %s", rec.Code, rec.Body.String())
	}
	tm = decodeTeam(t, rec.Body.String())
	if tm.Weekday != "quinta-feira" || strings.Join(tm.Weekdays, ",") != "quinta-feira,sábado" || tm.StartTime != "19:00" {
		t.Fatalf("weekdays/weekday/startTime incorretos: %+v", tm)
	}
	if tm.PaymentDueDay == nil || *tm.PaymentDueDay != 31 || tm.ValorAvulsoCents != 2500 || tm.Modality != "futsal" {
		t.Fatalf("campos não atualizados: %+v", tm)
	}

	logs := f.env.repo.financeLogs[1:]
	wantFields := []string{"rentAmountCents", "valorAvulsoCents", "expectedMembers", "paymentDueDay", "weekdays", "modality"}
	if len(logs) != len(wantFields) {
		t.Fatalf("esperava %d logs novos, veio %d", len(wantFields), len(logs))
	}
	for i, field := range wantFields {
		if logs[i].field != field {
			t.Fatalf("log[%d].field = %q, esperava %q", i, logs[i].field, field)
		}
		if field == "rentAmountCents" {
			if logs[i].referenceMonth == nil || logs[i].appliedCurrent {
				t.Fatalf("rentAmountCents mensal deveria ter referenceMonth e appliedCurrent=false: %+v", logs[i])
			}
		} else if logs[i].referenceMonth != nil || logs[i].appliedCurrent {
			t.Fatalf("%s deveria ter referenceMonth NULL e appliedCurrent=false: %+v", field, logs[i])
		}
	}
	if logs[4].newValue != "quinta-feira, sábado" {
		t.Fatalf("weekdays newValue = %q", logs[4].newValue)
	}
	if len(f.env.repo.teams) != 1 {
		t.Fatalf("edição não deveria criar novo racha: %d", len(f.env.repo.teams))
	}
}

func TestPatchConfigRBACEBody(t *testing.T) {
	f := setupPatchFixture(t)
	cases := []struct {
		name   string
		user   fakeUser
		body   string
		status int
		code   string
	}{
		{"tesoureira edita fee", f.treasurer, `{"memberMonthlyFeeCents":11000}`, 200, ""},
		{"tesoureira envia avulso", f.treasurer, `{"valorAvulsoCents":2000}`, 403, "FORBIDDEN_ROLE"},
		{"tesoureira envia weekdays junto com fee", f.treasurer, `{"memberMonthlyFeeCents":12000,"weekdays":["seg"]}`, 403, "FORBIDDEN_ROLE"},
		{"tesoureira envia rent", f.treasurer, `{"rentAmountCents":31000}`, 403, "FORBIDDEN_ROLE"},
		{"membro edita fee", f.member, `{"memberMonthlyFeeCents":12000}`, 403, "FORBIDDEN_ROLE"},
		{"não membro", f.outsider, `{"memberMonthlyFeeCents":12000}`, 403, "FORBIDDEN"},
		{"não membro com paymentFrequency", f.outsider, `{"paymentFrequency":"diaria"}`, 403, "FORBIDDEN"},
		{"presidente paymentFrequency", f.president, `{"paymentFrequency":"diaria"}`, 400, "VALIDATION_ERROR"},
		{"tesoureira paymentFrequency", f.treasurer, `{"paymentFrequency":"diaria"}`, 400, "VALIDATION_ERROR"},
		{"body vazio", f.president, `{}`, 400, "VALIDATION_ERROR"},
		{"só applyToCurrentMonth", f.president, `{"applyToCurrentMonth":true}`, 400, "VALIDATION_ERROR"},
		{"weekdays vazio", f.president, `{"weekdays":[]}`, 400, "VALIDATION_ERROR"},
		{"dueDay 32", f.president, `{"paymentDueDay":32}`, 400, "VALIDATION_ERROR"},
		{"dueDay 0", f.president, `{"paymentDueDay":0}`, 400, "VALIDATION_ERROR"},
		{"fee zero", f.president, `{"memberMonthlyFeeCents":0}`, 400, "VALIDATION_ERROR"},
		{"modality inválida", f.president, `{"modality":"beach"}`, 400, "VALIDATION_ERROR"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			beforeFee := *f.env.repo.teams[f.teamID].MemberMonthlyFeeCents
			beforeLogs := len(f.env.repo.financeLogs)
			rec := f.patch(tc.user, tc.body)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, esperava %d: %s", rec.Code, tc.status, rec.Body.String())
			}
			if tc.code != "" && errorCode(rec.Body.String()) != tc.code {
				t.Fatalf("code = %s, esperava %s", errorCode(rec.Body.String()), tc.code)
			}
			if tc.status != 200 && (*f.env.repo.teams[f.teamID].MemberMonthlyFeeCents != beforeFee || len(f.env.repo.financeLogs) != beforeLogs) {
				t.Fatal("requisição rejeitada não deveria alterar estado nem logs")
			}
			if tc.name == "presidente paymentFrequency" && !strings.Contains(rec.Body.String(), "switch-frequency") {
				t.Fatalf("mensagem deveria orientar switch-frequency: %s", rec.Body.String())
			}
		})
	}

	// dueDay 31 válido
	if rec := f.patch(f.president, `{"paymentDueDay":31}`); rec.Code != http.StatusOK {
		t.Fatalf("dueDay 31 deveria passar: %d %s", rec.Code, rec.Body.String())
	}
}

func TestPatchConfigDiariaRestricoes(t *testing.T) {
	env := newTestEnv(t)
	pres := env.newUser("Ana")
	rec := env.do(http.MethodPost, "/api/teams", pres.token, `{"name":"Diária","kind":"racha_ancora","paymentFrequency":"diaria","rentAmountCents":12000,"valorAvulsoCents":2000}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("criar diária: %d %s", rec.Code, rec.Body.String())
	}
	tm := decodeTeam(t, rec.Body.String())
	url := "/api/teams/" + tm.ID
	for _, body := range []string{`{"memberMonthlyFeeCents":5000}`, `{"expectedMembers":8}`, `{"paymentDueDay":10}`} {
		if r := env.do(http.MethodPatch, url, pres.token, body); r.Code != http.StatusBadRequest {
			t.Fatalf("diária deveria rejeitar %s: %d %s", body, r.Code, r.Body.String())
		}
	}
	r := env.do(http.MethodPatch, url, pres.token, `{"rentAmountCents":14000,"valorAvulsoCents":0,"weekdays":["dom"],"applyToCurrentMonth":true}`)
	if r.Code != http.StatusOK {
		t.Fatalf("diária permitida deveria dar 200: %d %s", r.Code, r.Body.String())
	}
	logs := env.repo.financeLogs
	if len(logs) != 3 || logs[0].referenceMonth != nil || logs[0].appliedCurrent {
		t.Fatalf("logs da diária incorretos: %+v", logs)
	}
}

func TestLockedTeamBloqueiaCincoMutacoesMasPermiteGetEJoin(t *testing.T) {
	f := setupPatchFixture(t)
	// Externo criado antes de travar para testar DELETE.
	rec := f.env.do(http.MethodPost, "/api/teams/"+f.teamID+"/externals", f.member.token, `{"nickname":"Zé"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("criar externo: %d %s", rec.Code, rec.Body.String())
	}
	var ext ExternalParticipant
	if err := json.Unmarshal(rec.Body.Bytes(), &ext); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	f.env.repo.teams[f.teamID].LockedAt = &now

	requests := []struct{ method, path, body string }{
		{http.MethodPatch, "/api/teams/" + f.teamID, `{"memberMonthlyFeeCents":12000}`},
		{http.MethodPatch, "/api/teams/" + f.teamID, `{"paymentDueDay":99}`},
		{http.MethodPatch, "/api/teams/" + f.teamID + "/members/" + f.memID + "/role", `{"role":"tesoureira"}`},
		{http.MethodPatch, "/api/teams/" + f.teamID + "/ball-holder", `{"userId":"` + f.presID + `"}`},
		{http.MethodPost, "/api/teams/" + f.teamID + "/externals", `{"nickname":"Outro"}`},
		{http.MethodDelete, "/api/teams/" + f.teamID + "/externals/" + ext.ID, ""},
	}
	for _, rq := range requests {
		r := f.env.do(rq.method, rq.path, f.president.token, rq.body)
		if r.Code != http.StatusConflict || errorCode(r.Body.String()) != "TEAM_LOCKED" {
			t.Fatalf("%s %s: esperava 409 TEAM_LOCKED, veio %d %s", rq.method, rq.path, r.Code, r.Body.String())
		}
	}
	if r := f.env.do(http.MethodGet, "/api/teams/"+f.teamID, f.president.token, ""); r.Code != http.StatusOK {
		t.Fatalf("GET deveria seguir 200: %d", r.Code)
	}
	joiner := f.env.newUser("Novo Join")
	if r := f.env.do(http.MethodPost, "/api/teams/join", joiner.token, `{"inviteCode":"`+f.env.repo.teams[f.teamID].InviteCode+`"}`); r.Code != http.StatusOK {
		t.Fatalf("joinTeam não deve ser bloqueado: %d %s", r.Code, r.Body.String())
	}
}
