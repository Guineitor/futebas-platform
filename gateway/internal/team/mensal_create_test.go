package team

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestMensalBaseDueDayLimitesEMensagem(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newUser("Ana")

	for _, day := range []int{29, 30, 31} {
		body := fmt.Sprintf(`{"name":"Mensal %d","kind":"coletivo","rentAmountCents":30000,"paymentDueDay":%d,"memberMonthlyFeeCents":5000,"expectedMembers":6}`, day, day)
		rec := env.do(http.MethodPost, "/api/teams", owner.token, body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("dia %d deveria ser aceito: %d %s", day, rec.Code, rec.Body.String())
		}
		tm := decodeTeam(t, rec.Body.String())
		if tm.PaymentFrequency != PaymentFrequencyMensal || tm.PaymentDueDay == nil || *tm.PaymentDueDay != day {
			t.Fatalf("paymentDueDay %d não persistiu: %+v", day, tm)
		}
	}

	for _, day := range []int{0, 32} {
		body := fmt.Sprintf(`{"name":"Dia Ruim","kind":"coletivo","rentAmountCents":30000,"paymentDueDay":%d,"memberMonthlyFeeCents":5000,"expectedMembers":6}`, day)
		rec := env.do(http.MethodPost, "/api/teams", owner.token, body)
		if rec.Code != http.StatusBadRequest || errorCode(rec.Body.String()) != "VALIDATION_ERROR" {
			t.Fatalf("dia %d deveria dar 400: %d %s", day, rec.Code, rec.Body.String())
		}
		var errBody struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		decodeInto(t, rec.Body.String(), &errBody)
		if errBody.Error.Message != "paymentDueDay deve estar entre 1 e 31." {
			t.Fatalf("mensagem inesperada para dia %d: %q", day, errBody.Error.Message)
		}
	}
}

func TestMensalBaseExigenciasObrigatorias(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newUser("Ana")

	bodies := []string{
		`{"name":"Sem Taxa","kind":"coletivo","rentAmountCents":30000,"paymentDueDay":5,"expectedMembers":6}`,
		`{"name":"Taxa Zero","kind":"coletivo","rentAmountCents":30000,"paymentDueDay":5,"memberMonthlyFeeCents":0,"expectedMembers":6}`,
		`{"name":"Taxa Neg","kind":"coletivo","rentAmountCents":30000,"paymentDueDay":5,"memberMonthlyFeeCents":-1,"expectedMembers":6}`,
		`{"name":"Sem Meta","kind":"coletivo","rentAmountCents":30000,"paymentDueDay":5,"memberMonthlyFeeCents":5000}`,
		`{"name":"Meta Zero","kind":"coletivo","rentAmountCents":30000,"paymentDueDay":5,"memberMonthlyFeeCents":5000,"expectedMembers":0}`,
		`{"name":"Sem Quadra","kind":"coletivo","rentAmountCents":0,"paymentDueDay":5,"memberMonthlyFeeCents":5000,"expectedMembers":6}`,
		`{"name":"Sem Dia","kind":"coletivo","rentAmountCents":30000,"memberMonthlyFeeCents":5000,"expectedMembers":6}`,
		`{"name":"Origin Proibido","kind":"coletivo","rentAmountCents":30000,"paymentDueDay":5,"memberMonthlyFeeCents":5000,"expectedMembers":6,"originTeamId":"11111111-1111-1111-1111-111111111111"}`,
		`{"name":"Lock Proibido","kind":"coletivo","rentAmountCents":30000,"paymentDueDay":5,"memberMonthlyFeeCents":5000,"expectedMembers":6,"lockedAt":"2027-01-01T00:00:00Z"}`,
	}
	for _, body := range bodies {
		rec := env.do(http.MethodPost, "/api/teams", owner.token, body)
		if rec.Code != http.StatusBadRequest || errorCode(rec.Body.String()) != "VALIDATION_ERROR" {
			t.Errorf("esperava 400 VALIDATION_ERROR para %s, veio %d %s", body, rec.Code, rec.Body.String())
		}
	}
}

func TestModalityDefaultValoresENormalizacao(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newUser("Ana")

	cases := []struct{ input, want string }{
		{"", ModalitySociety},
		{"society", ModalitySociety},
		{"Society", ModalitySociety},
		{"futsal", ModalityFutsal},
		{"varzea", ModalityVarzea},
		{"outros", ModalityOutros},
	}
	for i, tc := range cases {
		field := `""`
		if tc.input != "" {
			field = `"` + tc.input + `"`
		}
		body := fmt.Sprintf(`{"name":"Mod %d","kind":"coletivo","rentAmountCents":30000,"paymentDueDay":5,"memberMonthlyFeeCents":5000,"expectedMembers":6,"modality":%s}`, i, field)
		rec := env.do(http.MethodPost, "/api/teams", owner.token, body)
		if rec.Code != http.StatusCreated || decodeTeam(t, rec.Body.String()).Modality != tc.want {
			t.Errorf("modality %q: esperava %s, veio %d %s", tc.input, tc.want, rec.Code, rec.Body.String())
		}
	}

	rec := env.do(http.MethodPost, "/api/teams", owner.token,
		`{"name":"Mod Ruim","kind":"coletivo","rentAmountCents":30000,"paymentDueDay":5,"memberMonthlyFeeCents":5000,"expectedMembers":6,"modality":"campo"}`)
	if rec.Code != http.StatusBadRequest || errorCode(rec.Body.String()) != "VALIDATION_ERROR" {
		t.Fatalf("modality campo deveria dar 400: %d %s", rec.Code, rec.Body.String())
	}
}

func TestWeekdaysNormalizacaoSincroniaEJsonNulos(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newUser("Ana")

	rec := env.do(http.MethodPost, "/api/teams", owner.token,
		`{"name":"Multi Dia","kind":"coletivo","rentAmountCents":30000,"paymentDueDay":5,"memberMonthlyFeeCents":5000,"expectedMembers":6,"weekday":"domingo","weekdays":["sábado","ter","terça-feira","seg"]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("criar multi dia: %d %s", rec.Code, rec.Body.String())
	}
	tm := decodeTeam(t, rec.Body.String())
	wantDays := []string{"segunda-feira", "terça-feira", "sábado"}
	if strings.Join(tm.Weekdays, ",") != strings.Join(wantDays, ",") || tm.Weekday != "segunda-feira" {
		t.Fatalf("weekdays normalizados incorretos: weekday=%q weekdays=%v", tm.Weekday, tm.Weekdays)
	}

	rec = env.do(http.MethodPost, "/api/teams", owner.token,
		`{"name":"Fallback Dia","kind":"coletivo","rentAmountCents":30000,"paymentDueDay":5,"memberMonthlyFeeCents":5000,"expectedMembers":6,"weekday":"sabado"}`)
	tm = decodeTeam(t, rec.Body.String())
	if tm.Weekday != "sábado" || strings.Join(tm.Weekdays, ",") != "sábado" {
		t.Fatalf("fallback weekday -> weekdays falhou: %+v", tm)
	}

	rec = env.do(http.MethodPost, "/api/teams", owner.token,
		`{"name":"Diaria Sem Dia","kind":"coletivo","paymentFrequency":"diaria","rentAmountCents":15000}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("diaria sem dias deveria criar: %d %s", rec.Code, rec.Body.String())
	}
	var raw map[string]json.RawMessage
	decodeInto(t, rec.Body.String(), &raw)
	for _, key := range []string{"memberMonthlyFeeCents", "expectedMembers", "originTeamId", "lockedAt", "paymentDueDay"} {
		v, ok := raw[key]
		if !ok || string(v) != "null" {
			t.Errorf("chave %s deveria estar presente com null, veio %s (ok=%v)", key, v, ok)
		}
	}
	if string(raw["weekdays"]) != "[]" || string(raw["modality"]) != `"society"` {
		t.Fatalf("weekdays/modality defaults JSON incorretos: weekdays=%s modality=%s", raw["weekdays"], raw["modality"])
	}
	listRec := env.do(http.MethodGet, "/api/teams", owner.token, "")
	if listRec.Code != http.StatusOK {
		t.Fatal(listRec.Body.String())
	}
	var listBody struct {
		Teams []map[string]any `json:"teams"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listBody); err != nil {
		t.Fatal(err)
	}
	for _, item := range listBody.Teams {
		if _, ok := item["originTeamId"]; !ok {
			t.Fatal("originTeamId ausente na listagem JSON")
		}
		if _, ok := item["lockedAt"]; !ok {
			t.Fatal("lockedAt ausente na listagem JSON")
		}
	}

	for _, bad := range []string{
		`{"name":"Dia Ruim","kind":"coletivo","rentAmountCents":30000,"paymentDueDay":5,"memberMonthlyFeeCents":5000,"expectedMembers":6,"weekdays":["segunda","feriado"]}`,
		`{"name":"Dia Ruim 2","kind":"coletivo","rentAmountCents":30000,"paymentDueDay":5,"memberMonthlyFeeCents":5000,"expectedMembers":6,"weekday":"banana"}`,
	} {
		badRec := env.do(http.MethodPost, "/api/teams", owner.token, bad)
		if badRec.Code != http.StatusBadRequest || errorCode(badRec.Body.String()) != "VALIDATION_ERROR" {
			t.Errorf("weekday inválido deveria dar 400: %d %s", badRec.Code, badRec.Body.String())
		}
	}
}
