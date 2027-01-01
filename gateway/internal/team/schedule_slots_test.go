package team

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestNormalizeScheduleSlotsUnit(t *testing.T) {
	input := []ScheduleSlot{
		{Weekday: "terça", StartTime: "10:00"},
		{Weekday: "quinta-feira", StartTime: "22:00"},
	}
	slots, weekdays, weekday, startTime, err := normalizeScheduleSlots(input, nil, "", "", true)
	if err != nil {
		t.Fatalf("mensal válido falhou: %v", err)
	}
	if len(slots) != 2 || slots[0].Weekday != "terça-feira" || slots[1].StartTime != "22:00" {
		t.Fatalf("slots normalizados incorretos: %+v", slots)
	}
	if strings.Join(weekdays, ",") != "terça-feira,quinta-feira" || weekday != "terça-feira" || startTime != "10:00" {
		t.Fatalf("sincronia legado incorreta: weekdays=%v weekday=%s startTime=%s", weekdays, weekday, startTime)
	}

	for _, bad := range [][]ScheduleSlot{
		{{Weekday: "segunda", StartTime: "10:00"}, {Weekday: "seg", StartTime: "11:00"}},
		{{Weekday: "segunda", StartTime: "24:00"}},
		{{Weekday: "segunda", StartTime: "9:00"}},
		{{Weekday: "segunda", StartTime: "10:60"}},
		{{Weekday: "feriado", StartTime: "10:00"}},
		{
			{Weekday: "segunda", StartTime: "10:00"}, {Weekday: "terça", StartTime: "10:00"},
			{Weekday: "quarta", StartTime: "10:00"}, {Weekday: "quinta", StartTime: "10:00"},
			{Weekday: "sexta", StartTime: "10:00"}, {Weekday: "sábado", StartTime: "10:00"},
			{Weekday: "domingo", StartTime: "10:00"}, {Weekday: "segunda-feira", StartTime: "11:00"},
		},
	} {
		if _, _, _, _, err := normalizeScheduleSlots(bad, nil, "", "", true); err == nil {
			t.Fatalf("esperava erro para input inválido: %+v", bad)
		} else if be, ok := err.(*Error); !ok || be.Status != http.StatusBadRequest || be.Code != "VALIDATION_ERROR" {
			t.Fatalf("erro deveria ser 400 VALIDATION_ERROR, veio %v", err)
		}
	}

	// Fallback mensal a partir de weekdays deduplicando.
	slots, weekdays, weekday, startTime, err = normalizeScheduleSlots(nil, []string{"sábado", "seg", "segunda-feira"}, "", "19:30", true)
	if err != nil || strings.Join(weekdays, ",") != "segunda-feira,sábado" || len(slots) != 2 || weekday != "segunda-feira" || startTime != "19:30" {
		t.Fatalf("fallback weekdays incorreto: slots=%+v weekdays=%v err=%v", slots, weekdays, err)
	}

	// Fallback mensal a partir de legacyWeekday.
	slots, _, weekday, _, err = normalizeScheduleSlots(nil, nil, "domingo", "08:00", true)
	if err != nil || len(slots) != 1 || slots[0].Weekday != "domingo" || slots[0].StartTime != "08:00" || weekday != "domingo" {
		t.Fatalf("fallback weekday incorreto: slots=%+v weekday=%s err=%v", slots, weekday, err)
	}

	// Diária ignora input e preserva exatamente weekday/weekdays/startTime.
	diariaIn := []ScheduleSlot{{Weekday: "segunda-feira", StartTime: "10:00"}}
	slots, weekdays, weekday, startTime, err = normalizeScheduleSlots(diariaIn, []string{"sábado"}, "sábado", "16:45", false)
	if err != nil || slots == nil || len(slots) != 0 || strings.Join(weekdays, ",") != "sábado" || weekday != "sábado" || startTime != "16:45" {
		t.Fatalf("diária alterada indevidamente: slots=%+v weekdays=%v weekday=%s start=%s err=%v", slots, weekdays, weekday, startTime, err)
	}
}

func TestCreateDiariaNaoRegressaoComESemScheduleSlots(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newUser("Ana")

	base := `"name":"Diaria Teste","kind":"coletivo","paymentFrequency":"diaria","rentAmountCents":15000,"weekday":"sábado","startTime":"16:30","paymentDueDay":15,"memberMonthlyFeeCents":5000,"expectedMembers":8`
	rec1 := env.do(http.MethodPost, "/api/teams", owner.token, `{`+base+`}`)
	rec2 := env.do(http.MethodPost, "/api/teams", owner.token, `{`+base+`,"scheduleSlots":[{"weekday":"segunda-feira","startTime":"10:00"}]}`)
	if rec1.Code != http.StatusCreated || rec2.Code != http.StatusCreated {
		t.Fatalf("create diária falhou: %d %s | %d %s", rec1.Code, rec1.Body.String(), rec2.Code, rec2.Body.String())
	}
	tm1, tm2 := decodeTeam(t, rec1.Body.String()), decodeTeam(t, rec2.Body.String())
	for _, tm := range []Team{tm1, tm2} {
		if tm.ScheduleSlots == nil || len(tm.ScheduleSlots) != 0 || tm.Weekday != "sábado" || tm.StartTime != "16:30" ||
			strings.Join(tm.Weekdays, ",") != "sábado" || tm.PaymentDueDay != nil || tm.MemberMonthlyFeeCents != nil {
			t.Fatalf("diária não preservou valores: %+v", tm)
		}
	}
	var raw1, raw2 map[string]json.RawMessage
	decodeInto(t, rec1.Body.String(), &raw1)
	decodeInto(t, rec2.Body.String(), &raw2)
	if string(raw1["scheduleSlots"]) != "[]" || string(raw2["scheduleSlots"]) != "[]" {
		t.Fatalf("scheduleSlots diária deve ser array vazio: %s / %s", raw1["scheduleSlots"], raw2["scheduleSlots"])
	}
}
