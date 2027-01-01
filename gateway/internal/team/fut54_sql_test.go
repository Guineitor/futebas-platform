package team

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestPatchScheduleSlotsSQL(t *testing.T) {
	f := setupConfigSQLFixture(t)
	base := "/api/teams/" + f.teamID

	code, body := f.do(http.MethodPatch, base, f.presTok, `{"scheduleSlots":[{"weekday":"terça","startTime":"10:00"},{"weekday":"quinta-feira","startTime":"22:00"}]}`)
	if code != http.StatusOK {
		t.Fatalf("PATCH scheduleSlots: %d %s", code, body)
	}
	tm := decodeTeam(t, body)
	if len(tm.ScheduleSlots) != 2 || tm.ScheduleSlots[0].StartTime != "10:00" || tm.ScheduleSlots[1].StartTime != "22:00" ||
		tm.Weekday != "terça-feira" || tm.StartTime != "10:00" || strings.Join(tm.Weekdays, ",") != "terça-feira,quinta-feira" {
		t.Fatalf("resposta scheduleSlots incorreta: %+v", tm)
	}
	var rawSlots, weekday, startTime string
	var weekdays []string
	if err := f.pool.QueryRow(f.ctx, `SELECT schedule_slots::text, weekdays, weekday, start_time FROM teams WHERE id=$1`, f.teamID).Scan(&rawSlots, &weekdays, &weekday, &startTime); err != nil {
		t.Fatal(err)
	}
	if len(decodeScheduleSlots([]byte(rawSlots))) != 2 || weekday != "terça-feira" || startTime != "10:00" || strings.Join(weekdays, ",") != "terça-feira,quinta-feira" {
		t.Fatalf("banco dessincronizado: raw=%s weekdays=%v weekday=%s start=%s", rawSlots, weekdays, weekday, startTime)
	}
	var logNew, logOld, refMonth, actor string
	if err := f.pool.QueryRow(f.ctx, `SELECT new_value, old_value, reference_month, actor_username FROM team_finance_logs WHERE team_id=$1 AND field='scheduleSlots'`, f.teamID).Scan(&logNew, &logOld, &refMonth, &actor); err != nil {
		t.Fatal(err)
	}
	var wantLog []ScheduleSlot
	if err := json.Unmarshal([]byte(logNew), &wantLog); err != nil || len(wantLog) != 2 || strings.Contains(logNew, ": ") || refMonth != "2027-05" || actor != "Pres SQL" || logOld == "" {
		t.Fatalf("log scheduleSlots inválido: new=%s old=%s ref=%s actor=%s err=%v", logNew, logOld, refMonth, actor, err)
	}

	// PATCH só weekdays preserva 22:00 de quinta e aplica start_time atual (10:00) na sexta.
	code, body = f.do(http.MethodPatch, base, f.presTok, `{"weekdays":["sex","qui"]}`)
	if code != http.StatusOK {
		t.Fatalf("PATCH weekdays compat: %d %s", code, body)
	}
	tm = decodeTeam(t, body)
	if len(tm.ScheduleSlots) != 2 || tm.ScheduleSlots[0] != (ScheduleSlot{Weekday: "quinta-feira", StartTime: "22:00"}) ||
		tm.ScheduleSlots[1] != (ScheduleSlot{Weekday: "sexta-feira", StartTime: "10:00"}) || tm.StartTime != "22:00" || tm.Weekday != "quinta-feira" {
		t.Fatalf("merge weekdays->slots incorreto: %+v", tm)
	}

	// Tesoureira não vaza alteração junto com memberMonthlyFeeCents.
	code, _ = f.do(http.MethodPatch, base, f.tesTok, `{"memberMonthlyFeeCents":99999,"scheduleSlots":[{"weekday":"seg","startTime":"08:00"}]}`)
	if code != http.StatusForbidden {
		t.Fatalf("tesoureira esperava 403, veio %d", code)
	}
	var fee int64
	if err := f.pool.QueryRow(f.ctx, `SELECT member_monthly_fee_cents FROM teams WHERE id=$1`, f.teamID).Scan(&fee); err != nil || fee != 10000 {
		t.Fatalf("fee alterada indevidamente: %d err=%v", fee, err)
	}
	// Inválido -> 400 e locked -> 409.
	if code, _ := f.do(http.MethodPatch, base, f.presTok, `{"scheduleSlots":[{"weekday":"qui","startTime":"10:00"},{"weekday":"quinta-feira","startTime":"11:00"}]}`); code != http.StatusBadRequest {
		t.Fatalf("duplicado esperava 400, veio %d", code)
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE teams SET locked_at = now() WHERE id = $1`, f.teamID); err != nil {
		t.Fatal(err)
	}
	if code, _ := f.do(http.MethodPatch, base, f.presTok, `{"scheduleSlots":[{"weekday":"seg","startTime":"08:00"}]}`); code != http.StatusConflict {
		t.Fatalf("locked esperava 409, veio %d", code)
	}

	// Não-regressão diária com SQL real.
	code, body = f.do(http.MethodPost, "/api/teams", f.presTok, `{"name":"Diaria FUT54 SQL","kind":"coletivo","paymentFrequency":"diaria","rentAmountCents":12000,"weekday":"domingo","startTime":"09:30"}`)
	if code != http.StatusCreated {
		t.Fatalf("criar diária SQL: %d %s", code, body)
	}
	dt := decodeTeam(t, body)
	code, _ = f.do(http.MethodPatch, "/api/teams/"+dt.ID, f.presTok, `{"scheduleSlots":[{"weekday":"seg","startTime":"08:00"}]}`)
	if code != http.StatusBadRequest {
		t.Fatalf("diária com scheduleSlots esperava 400, veio %d", code)
	}
	code, body = f.do(http.MethodPatch, "/api/teams/"+dt.ID+"/ball-holder", f.presTok, `{"userId":"`+f.presID+`"}`)
	if code != http.StatusOK || decodeTeam(t, body).BallHolder == nil {
		t.Fatalf("PATCH /ball-holder legado na diária falhou: %d %s", code, body)
	}
}

func TestBallHoldersFlagSQL(t *testing.T) {
	f := setupConfigSQLFixture(t)
	base := "/api/teams/" + f.teamID

	// Define portador único legado antes para provar que não muda.
	if code, body := f.do(http.MethodPatch, base+"/ball-holder", f.presTok, `{"userId":"`+f.presID+`"}`); code != http.StatusOK {
		t.Fatalf("legacy ball-holder setup: %d %s", code, body)
	}

	mkExt := func(nick string) string {
		code, body := f.do(http.MethodPost, base+"/externals", f.presTok, `{"nickname":"`+nick+`"}`)
		if code != http.StatusCreated {
			t.Fatalf("criar externo %s: %d %s", nick, code, body)
		}
		return decodeExternal(t, body).ID
	}
	ext1, ext2 := mkExt("Bola Um"), mkExt("Bola Dois")

	if code, _ := f.do(http.MethodPut, base+"/ball-holders", "", `{"targetType":"member","targetId":"`+f.presID+`","hasBall":true}`); code != http.StatusUnauthorized {
		t.Fatalf("sem Bearer esperava 401, veio %d", code)
	}
	// Cross-team: memTok cria outro time B onde tesID não é membro.
	code, body := f.do(http.MethodPost, "/api/teams", f.memTok, `{"name":"Time B Bola","kind":"coletivo","rentAmountCents":20000,"paymentDueDay":10,"memberMonthlyFeeCents":5000,"expectedMembers":6}`)
	if code != http.StatusCreated {
		t.Fatalf("criar time B: %d %s", code, body)
	}
	teamB := decodeTeam(t, body).ID
	if code, _ := f.do(http.MethodPut, "/api/teams/"+teamB+"/ball-holders", f.tesTok, `{"targetType":"member","targetId":"`+f.memID+`","hasBall":true}`); code != http.StatusForbidden && code != http.StatusNotFound {
		t.Fatalf("cross-team actor esperava 403/404, veio %d", code)
	}

	// membro do time A -> 403 FORBIDDEN_ROLE.
	if code, b := f.do(http.MethodPut, base+"/ball-holders", f.memTok, `{"targetType":"member","targetId":"`+f.memID+`","hasBall":true}`); code != http.StatusForbidden || !strings.Contains(b, "FORBIDDEN_ROLE") {
		t.Fatalf("membro esperava 403 FORBIDDEN_ROLE, veio %d %s", code, b)
	}

	// Alvo inexistente / externo de outro time -> 422 TARGET_NOT_IN_TEAM.
	var outUser string
	if err := f.pool.QueryRow(f.ctx, `INSERT INTO users (email, password_hash, name, provider) VALUES ('out-fut54@example.com','hash','Outsider','email') RETURNING id`).Scan(&outUser); err != nil {
		t.Fatal(err)
	}
	for _, b := range []string{
		`{"targetType":"member","targetId":"` + outUser + `","hasBall":true}`,
		`{"targetType":"member","targetId":"00000000-0000-0000-0000-000000000099","hasBall":true}`,
	} {
		if code, body := f.do(http.MethodPut, base+"/ball-holders", f.tesTok, b); code != http.StatusUnprocessableEntity || !strings.Contains(body, "TARGET_NOT_IN_TEAM") {
			t.Fatalf("alvo inválido %s esperava 422 TARGET_NOT_IN_TEAM, veio %d %s", b, code, body)
		}
	}

	// Múltiplas bolas simultâneas por pres e tes.
	marks := [][3]string{
		{f.presTok, "member", f.memID},
		{f.tesTok, "member", f.tesID},
		{f.presTok, "external", ext1},
	}
	for _, m := range marks {
		code, body := f.do(http.MethodPut, base+"/ball-holders", m[0], `{"targetType":"`+m[1]+`","targetId":"`+m[2]+`","hasBall":true}`)
		if code != http.StatusOK {
			t.Fatalf("PUT flag %v: %d %s", m, code, body)
		}
	}
	_ = ext2

	_, body = f.do(http.MethodGet, base+"/members", f.memTok, "")
	var mResp struct {
		Members []Member `json:"members"`
	}
	decodeInto(t, body, &mResp)
	gotMem := map[string]bool{}
	for _, m := range mResp.Members {
		gotMem[m.UserID] = m.HasBall
	}
	if gotMem[f.presID] || !gotMem[f.memID] || !gotMem[f.tesID] {
		t.Fatalf("GET /members hasBall incorreto: %+v", gotMem)
	}
	_, body = f.do(http.MethodGet, base+"/externals", f.memTok, "")
	var eResp struct {
		Externals []ExternalParticipant `json:"externals"`
	}
	decodeInto(t, body, &eResp)
	if len(eResp.Externals) != 2 {
		t.Fatalf("externals count: %+v", eResp.Externals)
	}
	for _, e := range eResp.Externals {
		if (e.ID == ext1) != e.HasBall {
			t.Fatalf("GET /externals hasBall incorreto: %+v", e)
		}
	}

	// Colunas legadas ball_holder_* intactas.
	var bUser, bExt *string
	if err := f.pool.QueryRow(f.ctx, `SELECT ball_holder_user_id::text, ball_holder_external_id::text FROM teams WHERE id=$1`, f.teamID).Scan(&bUser, &bExt); err != nil {
		t.Fatal(err)
	}
	if bUser == nil || *bUser != f.presID || bExt != nil {
		t.Fatalf("ball_holder_* alterado: user=%v ext=%v", bUser, bExt)
	}

	// locked_at -> 409 TEAM_LOCKED.
	if _, err := f.pool.Exec(f.ctx, `UPDATE teams SET locked_at = now() WHERE id = $1`, f.teamID); err != nil {
		t.Fatal(err)
	}
	if code, b := f.do(http.MethodPut, base+"/ball-holders", f.presTok, `{"targetType":"member","targetId":"`+f.memID+`","hasBall":false}`); code != http.StatusConflict || !strings.Contains(b, "TEAM_LOCKED") {
		t.Fatalf("locked esperava 409 TEAM_LOCKED, veio %d %s", code, b)
	}
}
