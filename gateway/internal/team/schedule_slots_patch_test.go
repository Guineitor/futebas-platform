package team

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestPatchScheduleSlotsMensalSincronizaELoga(t *testing.T) {
	f := setupPatchFixture(t)
	rec := f.patch(f.president, `{"scheduleSlots":[{"weekday":"ter","startTime":"10:00"},{"weekday":"quinta-feira","startTime":"22:00"}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH scheduleSlots: esperava 200, veio %d %s", rec.Code, rec.Body.String())
	}
	tm := decodeTeam(t, rec.Body.String())
	if len(tm.ScheduleSlots) != 2 || tm.ScheduleSlots[0] != (ScheduleSlot{Weekday: "terça-feira", StartTime: "10:00"}) ||
		tm.ScheduleSlots[1] != (ScheduleSlot{Weekday: "quinta-feira", StartTime: "22:00"}) {
		t.Fatalf("scheduleSlots retornado incorreto: %+v", tm.ScheduleSlots)
	}
	if strings.Join(tm.Weekdays, ",") != "terça-feira,quinta-feira" || tm.Weekday != "terça-feira" || tm.StartTime != "10:00" {
		t.Fatalf("sincronia weekdays/weekday/startTime incorreta: %+v", tm)
	}

	// GET também reflete os horários persistidos.
	getRec := f.env.do(http.MethodGet, "/api/teams/"+f.teamID, f.president.token, "")
	got := decodeTeam(t, getRec.Body.String())
	if len(got.ScheduleSlots) != 2 || got.ScheduleSlots[1].StartTime != "22:00" {
		t.Fatalf("GET scheduleSlots divergente: %+v", got.ScheduleSlots)
	}

	logs := f.env.repo.financeLogs
	if len(logs) != 1 {
		t.Fatalf("esperava 1 log, veio %d: %+v", len(logs), logs)
	}
	l := logs[0]
	wantNew, _ := json.Marshal(tm.ScheduleSlots)
	if l.field != "scheduleSlots" || l.newValue != string(wantNew) || l.oldValue == nil ||
		l.referenceMonth == nil || *l.referenceMonth != time.Now().UTC().Format("2006-01") {
		t.Fatalf("log scheduleSlots incorreto: %+v (want new %s)", l, string(wantNew))
	}
}

func TestPatchScheduleSlotsCompatWeekdaysPreservaHorarios(t *testing.T) {
	f := setupPatchFixture(t)
	if rec := f.patch(f.president, `{"scheduleSlots":[{"weekday":"terça-feira","startTime":"10:00"},{"weekday":"quinta-feira","startTime":"22:00"}]}`); rec.Code != http.StatusOK {
		t.Fatalf("setup slots: %d %s", rec.Code, rec.Body.String())
	}
	// Mantém quinta (22:00) e adiciona sexta (usa start_time atual = 10:00).
	rec := f.patch(f.president, `{"weekdays":["sex","qui"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH só weekdays: %d %s", rec.Code, rec.Body.String())
	}
	tm := decodeTeam(t, rec.Body.String())
	if strings.Join(tm.Weekdays, ",") != "quinta-feira,sexta-feira" || tm.Weekday != "quinta-feira" || tm.StartTime != "22:00" {
		t.Fatalf("weekdays legado incorreto: %+v", tm)
	}
	want := []ScheduleSlot{{Weekday: "quinta-feira", StartTime: "22:00"}, {Weekday: "sexta-feira", StartTime: "10:00"}}
	if len(tm.ScheduleSlots) != 2 || tm.ScheduleSlots[0] != want[0] || tm.ScheduleSlots[1] != want[1] {
		t.Fatalf("slots mesclados incorretos: %+v (want %+v)", tm.ScheduleSlots, want)
	}
}

func TestPatchScheduleSlotsRBACInvalidosELocked(t *testing.T) {
	f := setupPatchFixture(t)
	slotsBody := `{"scheduleSlots":[{"weekday":"terça-feira","startTime":"10:00"}]}`

	// Tesoureira recebe 403 mesmo junto com memberMonthlyFeeCents; nada vaza.
	for _, body := range []string{
		slotsBody,
		`{"memberMonthlyFeeCents":19999,"scheduleSlots":[{"weekday":"terça-feira","startTime":"10:00"}]}`,
	} {
		rec := f.patch(f.treasurer, body)
		if rec.Code != http.StatusForbidden || errorCode(rec.Body.String()) != "FORBIDDEN_ROLE" {
			t.Fatalf("tesoureira esperava 403 FORBIDDEN_ROLE, veio %d %s", rec.Code, rec.Body.String())
		}
	}
	if rec := f.patch(f.member, slotsBody); rec.Code != http.StatusForbidden || errorCode(rec.Body.String()) != "FORBIDDEN_ROLE" {
		t.Fatalf("membro esperava 403, veio %d %s", rec.Code, rec.Body.String())
	}
	if rec := f.patch(f.outsider, slotsBody); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-team esperava 403, veio %d %s", rec.Code, rec.Body.String())
	}
	if *f.env.repo.teams[f.teamID].MemberMonthlyFeeCents != 10000 || len(f.env.repo.financeLogs) != 0 {
		t.Fatal("requisições rejeitadas não deveriam alterar estado nem gerar logs")
	}

	badBodies := []string{
		`{"scheduleSlots":[]}`,
		`{"scheduleSlots":[{"weekday":"terça","startTime":"10:00"},{"weekday":"terça-feira","startTime":"11:00"}]}`,
		`{"scheduleSlots":[{"weekday":"terça","startTime":"24:00"}]}`,
		`{"scheduleSlots":[{"weekday":"terça","startTime":"9:00"}]}`,
		`{"scheduleSlots":[{"weekday":"feriado","startTime":"10:00"}]}`,
		`{"scheduleSlots":[{"weekday":"seg","startTime":"10:00"},{"weekday":"ter","startTime":"10:00"},{"weekday":"qua","startTime":"10:00"},{"weekday":"qui","startTime":"10:00"},{"weekday":"sex","startTime":"10:00"},{"weekday":"sab","startTime":"10:00"},{"weekday":"dom","startTime":"10:00"},{"weekday":"sab","startTime":"11:00"}]}`,
	}
	for _, body := range badBodies {
		rec := f.patch(f.president, body)
		if rec.Code != http.StatusBadRequest || errorCode(rec.Body.String()) != "VALIDATION_ERROR" {
			t.Fatalf("inválido %s esperava 400 VALIDATION_ERROR, veio %d %s", body, rec.Code, rec.Body.String())
		}
	}

	now := time.Now()
	f.env.repo.teams[f.teamID].LockedAt = &now
	if rec := f.patch(f.president, slotsBody); rec.Code != http.StatusConflict || errorCode(rec.Body.String()) != "TEAM_LOCKED" {
		t.Fatalf("locked esperava 409 TEAM_LOCKED, veio %d %s", rec.Code, rec.Body.String())
	}
}

func TestPatchScheduleSlotsDiariaPreservaComportamentoAtual(t *testing.T) {
	env := newTestEnv(t)
	pres := env.newUser("Ana Diaria")
	rec := env.do(http.MethodPost, "/api/teams", pres.token, `{"name":"Diária Slots","kind":"racha_ancora","paymentFrequency":"diaria","rentAmountCents":12000,"weekday":"sábado","startTime":"16:45"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("criar diária: %d %s", rec.Code, rec.Body.String())
	}
	tm := decodeTeam(t, rec.Body.String())
	url := "/api/teams/" + tm.ID

	// scheduleSlots não-vazio é recusado com 400 sem alterar weekday/start_time.
	bad := env.do(http.MethodPatch, url, pres.token, `{"scheduleSlots":[{"weekday":"segunda-feira","startTime":"10:00"}]}`)
	if bad.Code != http.StatusBadRequest || errorCode(bad.Body.String()) != "VALIDATION_ERROR" {
		t.Fatalf("diária com scheduleSlots esperava 400 VALIDATION_ERROR, veio %d %s", bad.Code, bad.Body.String())
	}

	// Edição legada da diária segue igual (weekdays + weekday, startTime intacto).
	okRec := env.do(http.MethodPatch, url, pres.token, `{"rentAmountCents":15000,"weekdays":["dom"],"applyToCurrentMonth":true}`)
	if okRec.Code != http.StatusOK {
		t.Fatalf("edição legada diária: %d %s", okRec.Code, okRec.Body.String())
	}
	got := decodeTeam(t, okRec.Body.String())
	if got.Weekday != "domingo" || strings.Join(got.Weekdays, ",") != "domingo" || got.StartTime != "16:45" ||
		got.RentAmountCents != 15000 || len(got.ScheduleSlots) != 0 {
		t.Fatalf("diária alterada indevidamente: %+v", got)
	}

	// PATCH /ball-holder legado segue funcionando na diária.
	memberID := memberIDByToken(env, pres.token)
	ballRec := env.do(http.MethodPatch, url+"/ball-holder", pres.token, `{"userId":"`+memberID+`"}`)
	if ballRec.Code != http.StatusOK {
		t.Fatalf("legacy ball-holder na diária: %d %s", ballRec.Code, ballRec.Body.String())
	}
	bt := decodeTeam(t, ballRec.Body.String())
	if bt.BallHolder == nil || bt.BallHolder.ID != memberID || len(bt.ScheduleSlots) != 0 || bt.StartTime != "16:45" {
		t.Fatalf("ballHolder legado diária divergente: %+v", bt)
	}
}
