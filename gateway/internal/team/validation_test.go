package team

import (
	"net/http"
	"strings"
	"testing"
)

func TestInvalidPayloadsReturn400ValidationError(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newUser("Ana")
	team := createTeamViaAPI(t, env, owner.token, "Time Válido")

	validPrefix := `{"name":"Time","kind":"coletivo",`
	cases := []string{
		`{}`,
		`{"name":"Time","kind":"coletivo"}`,
		`{"name":"A","kind":"coletivo","rentAmountCents":0}`,
		`{"name":"` + strings.Repeat("a", 81) + `","kind":"coletivo","rentAmountCents":0}`,
		`{"name":"Time","kind":"outro","rentAmountCents":0}`,
		`{"name":"Time","kind":"coletivo","rentAmountCents":-1}`,
		validPrefix + `"weekday":"` + strings.Repeat("x", 21) + `","rentAmountCents":0}`,
		validPrefix + `"startTime":"12345678901","rentAmountCents":0}`,
		validPrefix + `"venueName":"` + strings.Repeat("v", 121) + `","rentAmountCents":0}`,
		validPrefix + `"welcomeText":"` + strings.Repeat("w", 501) + `","rentAmountCents":0}`,
		`{"name":"Time","kind":"coletivo","rentAmountCents":"abc"}`,
		`{quebrado`,
		`{"name":"Time","kind":"coletivo","rentAmountCents":0} {}`,
	}
	for _, body := range cases {
		rec := env.do(http.MethodPost, "/api/teams", owner.token, body)
		if rec.Code != http.StatusBadRequest || errorCode(rec.Body.String()) != "VALIDATION_ERROR" {
			t.Errorf("body %q: status=%d corpo=%s", body, rec.Code, rec.Body.String())
		}
	}

	for _, body := range []string{`{"inviteCode":"abc"}`, `{"inviteCode":"   "}`, `{`, `{}`} {
		rec := env.do(http.MethodPost, "/api/teams/join", owner.token, body)
		if rec.Code != http.StatusBadRequest || errorCode(rec.Body.String()) != "VALIDATION_ERROR" {
			t.Errorf("join body %q: status=%d corpo=%s", body, rec.Code, rec.Body.String())
		}
	}
	for _, body := range []string{`{}`, `{"role":"invalido"}`, `{`} {
		path := "/api/teams/" + team.ID + "/members/" + team.CreatedBy + "/role"
		rec := env.do(http.MethodPatch, path, owner.token, body)
		if rec.Code != http.StatusBadRequest || errorCode(rec.Body.String()) != "VALIDATION_ERROR" {
			t.Errorf("patch body %q: status=%d corpo=%s", body, rec.Code, rec.Body.String())
		}
	}
}

func TestMigrationSQLContainsSevenTablesAndBigIntMoney(t *testing.T) {
	if got := strings.Count(MigrationSQL, "CREATE TABLE IF NOT EXISTS"); got != 7 {
		t.Fatalf("esperado 7 tabelas na migration, encontrado %d", got)
	}
	for _, col := range []string{"rent_amount_cents BIGINT", "amount_cents BIGINT", "signed_amount_cents BIGINT", "lower(guest_name)"} {
		if !strings.Contains(MigrationSQL, col) {
			t.Errorf("migration sem trecho obrigatório %q", col)
		}
	}
}
