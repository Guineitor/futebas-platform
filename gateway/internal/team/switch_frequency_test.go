package team

import (
	"fmt"
	"net/http"
	"testing"
)

func userIDByToken(env *testEnv, tok string) string {
	env.repo.mu.Lock()
	defer env.repo.mu.Unlock()
	for id, u := range env.repo.users {
		if u.token == tok {
			return id
		}
	}
	return ""
}

func createSwitchOriginA(t *testing.T, env *testEnv, tok, name string) Team {
	t.Helper()
	body := fmt.Sprintf(`{"name":%q,"kind":"coletivo","weekday":"terça-feira","startTime":"20:00","venueName":"Quadra Central","rentAmountCents":40000,"paymentFrequency":"mensal","paymentDueDay":10,"memberMonthlyFeeCents":12000,"expectedMembers":10,"valorAvulsoCents":2500}`, name)
	rec := env.do(http.MethodPost, "/api/teams", tok, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("criar A: %d %s", rec.Code, rec.Body.String())
	}
	return decodeTeam(t, rec.Body.String())
}

func switchBody(freq string) string {
	return `{"paymentFrequency":"` + freq + `"}`
}

func switchMensalBody() string {
	return `{"paymentFrequency":"mensal","rentAmountCents":45000,"memberMonthlyFeeCents":15000,"expectedMembers":12,"paymentDueDay":15}`
}

func TestSwitchFrequencyHTTPRBAC(t *testing.T) {
	env := newTestEnv(t)
	pres := env.newUser("Ana")
	mem := env.newUser("Bia")
	tes := env.newUser("Cris")
	outsider := env.newUser("Duda")

	a := createSwitchOriginA(t, env, pres.token, "Terça do Futsal")
	memID, tesID := userIDByToken(env, mem.token), userIDByToken(env, tes.token)
	env.repo.mu.Lock()
	env.repo.memberships[a.ID][memID] = fakeMembership{role: RoleMembro}
	env.repo.memberships[a.ID][tesID] = fakeMembership{role: RoleTesoureira}
	before := len(env.repo.teams)
	env.repo.mu.Unlock()

	for _, tc := range []struct {
		name, tok, wantCode string
		wantStatus          int
	}{
		{"nao_membro", outsider.token, "FORBIDDEN", http.StatusForbidden},
		{"membro", mem.token, "FORBIDDEN_ROLE", http.StatusForbidden},
		{"tesoureira", tes.token, "FORBIDDEN_ROLE", http.StatusForbidden},
	} {
		rec := env.do(http.MethodPost, "/api/teams/"+a.ID+"/switch-frequency", tc.tok, switchBody("diaria"))
		if rec.Code != tc.wantStatus || errorCode(rec.Body.String()) != tc.wantCode {
			t.Errorf("%s: esperava %d %s, veio %d %s", tc.name, tc.wantStatus, tc.wantCode, rec.Code, rec.Body.String())
		}
	}
	env.repo.mu.Lock()
	after := len(env.repo.teams)
	env.repo.mu.Unlock()
	if after != before {
		t.Fatalf("tentativas negadas não podem criar times: antes=%d depois=%d", before, after)
	}

	rec := env.do(http.MethodPost, "/api/teams/"+a.ID+"/switch-frequency", pres.token, switchBody("diaria"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("presidente deveria receber 201: %d %s", rec.Code, rec.Body.String())
	}
	b := decodeTeam(t, rec.Body.String())
	if b.Role != RolePresidente || b.OriginTeamID == nil || *b.OriginTeamID != a.ID {
		t.Fatalf("B com role/origin incorretos: %+v", b)
	}
}

func TestSwitchFrequencyHTTPValidacoes(t *testing.T) {
	env := newTestEnv(t)
	pres := env.newUser("Ana")
	diaria := createSwitchOriginA(t, env, pres.token, "Racha Diário")
	// Tornar o time diário para alvo mensal ser diferente da origem.
	env.repo.mu.Lock()
	d := env.repo.teams[diaria.ID]
	d.PaymentFrequency = PaymentFrequencyDiaria
	d.PaymentDueDay = nil
	d.MemberMonthlyFeeCents = nil
	d.ExpectedMembers = nil
	env.repo.mu.Unlock()

	missingCases := []string{
		`{"paymentFrequency":"mensal","memberMonthlyFeeCents":15000,"expectedMembers":12,"paymentDueDay":15}`,
		`{"paymentFrequency":"mensal","rentAmountCents":45000,"expectedMembers":12,"paymentDueDay":15}`,
		`{"paymentFrequency":"mensal","rentAmountCents":45000,"memberMonthlyFeeCents":15000,"paymentDueDay":15}`,
		`{"paymentFrequency":"mensal","rentAmountCents":45000,"memberMonthlyFeeCents":15000,"expectedMembers":12}`,
		`{"paymentFrequency":"mensal","rentAmountCents":45000,"memberMonthlyFeeCents":15000,"expectedMembers":0,"paymentDueDay":15}`,
		`{"paymentFrequency":"mensal","rentAmountCents":45000,"memberMonthlyFeeCents":15000,"expectedMembers":12,"paymentDueDay":32}`,
		`{"paymentFrequency":"invalido"}`,
		`{}`,
	}
	before := func() int {
		env.repo.mu.Lock()
		defer env.repo.mu.Unlock()
		return len(env.repo.teams)
	}
	n0 := before()
	for _, body := range missingCases {
		rec := env.do(http.MethodPost, "/api/teams/"+diaria.ID+"/switch-frequency", pres.token, body)
		if rec.Code != http.StatusBadRequest || errorCode(rec.Body.String()) != "VALIDATION_ERROR" {
			t.Errorf("esperava 400 VALIDATION_ERROR para %s, veio %d %s", body, rec.Code, rec.Body.String())
		}
	}
	mensal := createSwitchOriginA(t, env, pres.token, "Mensal Atual")
	n1 := before()
	rec := env.do(http.MethodPost, "/api/teams/"+mensal.ID+"/switch-frequency", pres.token, switchMensalBody())
	if rec.Code != http.StatusBadRequest || errorCode(rec.Body.String()) != "VALIDATION_ERROR" {
		t.Fatalf("mensal->mensal deveria ser 400: %d %s", rec.Code, rec.Body.String())
	}
	if n := before(); n != n1 {
		t.Fatalf("validações 400 criaram times indevidamente: %d -> %d", n0, n)
	}
}

func TestSwitchFrequencyHTTPPrefixosETrava(t *testing.T) {
	env := newTestEnv(t)
	pres := env.newUser("Ana")
	a := createSwitchOriginA(t, env, pres.token, "Terça do Futsal")

	rec := env.do(http.MethodPost, "/api/teams/"+a.ID+"/switch-frequency", pres.token, switchBody("diaria"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("esperava 201: %d %s", rec.Code, rec.Body.String())
	}
	b := decodeTeam(t, rec.Body.String())
	if b.Name != "Diária - Terça do Futsal" {
		t.Fatalf("nome B inesperado: %q", b.Name)
	}
	if b.PaymentDueDay != nil || b.MemberMonthlyFeeCents != nil || b.ExpectedMembers != nil || b.LockedAt != nil {
		t.Fatalf("campos de diária/lock incorretos em B: %+v", b)
	}
	if len(b.Weekdays) != 1 || b.Weekday != b.Weekdays[0] || b.Modality != ModalitySociety || b.ValorAvulsoCents != 2500 {
		t.Fatalf("herança de config incorreta em B: %+v", b)
	}
	gotA, err := env.repo.GetForMember(t.Context(), a.ID, userIDByToken(env, pres.token))
	if err != nil || gotA == nil {
		t.Fatalf("ler A: %v", err)
	}
	if gotA.Name != "Antigo - Terça do Futsal" || gotA.LockedAt == nil || gotA.PaymentFrequency != PaymentFrequencyMensal {
		t.Fatalf("A deveria estar Antigo -, travado e mensal: %+v", gotA)
	}

	// GET de A continua legível.
	recGet := env.do(http.MethodGet, "/api/teams/"+a.ID, pres.token, "")
	if recGet.Code != http.StatusOK {
		t.Fatalf("GET de A travado deveria dar 200: %d", recGet.Code)
	}

	// Prefixos repetidos e fallback de nome vazio.
	rec2 := env.do(http.MethodPost, "/api/teams", pres.token, `{"name":"Antigo - Mensal - Terça do Futsal","kind":"coletivo","rentAmountCents":10000,"paymentFrequency":"diaria"}`)
	if rec2.Code != http.StatusCreated {
		t.Fatalf("criar segundo A: %d %s", rec2.Code, rec2.Body.String())
	}
	a2 := decodeTeam(t, rec2.Body.String())
	rec3 := env.do(http.MethodPost, "/api/teams/"+a2.ID+"/switch-frequency", pres.token, switchMensalBody())
	if rec3.Code != http.StatusCreated || decodeTeam(t, rec3.Body.String()).Name != "Mensal - Terça do Futsal" {
		t.Fatalf("limpeza de prefixos falhou: %d %s", rec3.Code, rec3.Body.String())
	}
}

func TestBaseTeamNameRemovePrefixosRepetidos(t *testing.T) {
	cases := map[string]string{
		"Terça do Futsal":                            "Terça do Futsal",
		"Antigo - Mensal - Terça do Futsal":          "Terça do Futsal",
		"Diária - Antigo - Diária - Terça do Futsal": "Terça do Futsal",
		"Mensal -   ":                                "Racha",
		"  Diária - Mensal - ":                       "Racha",
	}
	for in, want := range cases {
		if got := baseTeamName(in); got != want {
			t.Errorf("baseTeamName(%q) = %q, esperava %q", in, got, want)
		}
	}
}
