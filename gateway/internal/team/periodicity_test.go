package team

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

func TestCreateTeamPaymentPeriodicityDefaultAndDiaria(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newUser("Ana")

	rec := env.do(http.MethodPost, "/api/teams", owner.token, `{"name":"Time Default","kind":"coletivo","rentAmountCents":10000}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("criar default: status=%d corpo=%s", rec.Code, rec.Body.String())
	}
	var raw map[string]json.RawMessage
	decodeInto(t, rec.Body.String(), &raw)
	created := decodeTeam(t, rec.Body.String())
	if created.PaymentFrequency != PaymentFrequencyDiaria || created.PaymentDueDay != nil {
		t.Fatalf("default deveria ser diaria/null: %+v", created)
	}
	if string(raw["paymentDueDay"]) != "null" {
		t.Fatalf("paymentDueDay no JSON deveria ser null, veio %s", raw["paymentDueDay"])
	}

	rec = env.do(http.MethodPost, "/api/teams", owner.token,
		`{"name":"Time Diaria","kind":"coletivo","rentAmountCents":10000,"paymentFrequency":"diaria","paymentDueDay":10}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("criar diaria com dia: status=%d corpo=%s", rec.Code, rec.Body.String())
	}
	diaria := decodeTeam(t, rec.Body.String())
	if diaria.PaymentFrequency != PaymentFrequencyDiaria || diaria.PaymentDueDay != nil {
		t.Fatalf("diaria deveria normalizar paymentDueDay para null: %+v", diaria)
	}
}

func TestCreateTeamMensalPersisteEPropagaPeriodicidade(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newUser("Ana")
	member := env.newUser("Bia")

	rec := env.do(http.MethodPost, "/api/teams", owner.token,
		`{"name":"Time Mensal","kind":"racha_ancora","rentAmountCents":20000,"paymentFrequency":"mensal","paymentDueDay":10}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("criar mensal: status=%d corpo=%s", rec.Code, rec.Body.String())
	}
	created := decodeTeam(t, rec.Body.String())
	assertMensalDia10(t, created)

	rec = env.do(http.MethodGet, "/api/teams", owner.token, "")
	var listed struct {
		Teams []Team `json:"teams"`
	}
	decodeInto(t, rec.Body.String(), &listed)
	if rec.Code != http.StatusOK || len(listed.Teams) != 1 {
		t.Fatalf("GET /api/teams: %d %s", rec.Code, rec.Body.String())
	}
	assertMensalDia10(t, listed.Teams[0])

	rec = env.do(http.MethodGet, "/api/teams/"+created.ID, owner.token, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/teams/{id}: %d", rec.Code)
	}
	assertMensalDia10(t, decodeTeam(t, rec.Body.String()))

	rec = env.do(http.MethodPost, "/api/teams/join", member.token, `{"inviteCode":"`+created.InviteCode+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("join: %d %s", rec.Code, rec.Body.String())
	}
	assertMensalDia10(t, decodeTeam(t, rec.Body.String()))
}

func assertMensalDia10(t *testing.T, tm Team) {
	t.Helper()
	if tm.PaymentFrequency != PaymentFrequencyMensal || tm.PaymentDueDay == nil || *tm.PaymentDueDay != 10 {
		t.Fatalf("esperado mensal/10, veio %+v", tm)
	}
}

func TestCreateTeamPaymentPeriodicityInvalidaRetorna400(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newUser("Ana")

	bodies := []string{
		`{"name":"Time","kind":"coletivo","rentAmountCents":1000,"paymentFrequency":"semanal"}`,
		`{"name":"Time","kind":"coletivo","rentAmountCents":1000,"paymentFrequency":"mensal"}`,
		`{"name":"Time","kind":"coletivo","rentAmountCents":1000,"paymentFrequency":"mensal","paymentDueDay":null}`,
		`{"name":"Time","kind":"coletivo","rentAmountCents":1000,"paymentFrequency":"mensal","paymentDueDay":0}`,
		`{"name":"Time","kind":"coletivo","rentAmountCents":1000,"paymentFrequency":"mensal","paymentDueDay":29}`,
		`{"name":"Time","kind":"coletivo","rentAmountCents":1000,"paymentFrequency":"mensal","paymentDueDay":-1}`,
		`{"name":"Time","kind":"coletivo","rentAmountCents":1000,"paymentFrequency":"diaria","paymentDueDay":0}`,
		`{"name":"Time","kind":"coletivo","rentAmountCents":1000,"paymentFrequency":"diaria","paymentDueDay":29}`,
	}
	for _, body := range bodies {
		rec := env.do(http.MethodPost, "/api/teams", owner.token, body)
		if rec.Code != http.StatusBadRequest || errorCode(rec.Body.String()) != "VALIDATION_ERROR" {
			t.Errorf("body %s: status=%d corpo=%s", body, rec.Code, rec.Body.String())
		}
	}

	for _, day := range []int{1, 28} {
		body := fmt.Sprintf(`{"name":"Limite Mensal","kind":"coletivo","rentAmountCents":1000,"paymentFrequency":"mensal","paymentDueDay":%d}`, day)
		rec := env.do(http.MethodPost, "/api/teams", owner.token, body)
		if rec.Code != http.StatusCreated {
			t.Errorf("dia limite %d deveria ser aceito: %d %s", day, rec.Code, rec.Body.String())
		}
	}
}
