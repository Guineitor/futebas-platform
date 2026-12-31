package fees

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestUnitMensalidadeFixaComExternoEValorVigenteParaNovos(t *testing.T) {
	e := newTestEnv(t)
	day := 10
	e.repo.teams["fix"] = &fakeTeam{frequency: "mensal", rent: 99999, memberMonthlyFee: int64Ptr(25000), dueDay: &day,
		members:   map[string]fakeMember{"u-1": {"Ana", "presidente"}, "u-2": {"Bia", "membro"}},
		externals: map[string]fakeExternal{"e-1": {"Ext 1", true}}}
	base := "/api/teams/fix/monthly-fees?month=2027-02"

	res := decodeFees(t, e.call(http.MethodGet, base, "u-1", nil))
	if res.BaseAmountCents != 25000 || res.MonthlyTargetCents != 75000 || len(res.Fees) != 3 {
		t.Fatalf("resumo fixo inicial incorreto: %+v", res)
	}
	for _, f := range res.Fees {
		if f.AmountCents != 25000 {
			t.Fatalf("valor individual deveria ser 25000 para membro e externo: %+v", f)
		}
	}

	// Config muda para 30000: quem entra depois recebe 30000 e antigas seguem 25000.
	e.repo.teams["fix"].memberMonthlyFee = int64Ptr(30000)
	e.repo.teams["fix"].externals["e-2"] = fakeExternal{"Ext 2", true}
	after := decodeFees(t, e.call(http.MethodGet, base, "u-1", nil))
	if after.BaseAmountCents != 30000 || after.MonthlyTargetCents != 4*30000 || len(after.Fees) != 4 {
		t.Fatalf("resumo com valor vigente incorreto: %+v", after)
	}
	for _, f := range after.Fees {
		want := int64(25000)
		if f.ExternalID != nil && *f.ExternalID == "e-2" {
			want = 30000
		}
		if f.AmountCents != want {
			t.Fatalf("linha com valor inesperado (quer %d): %+v", want, f)
		}
	}
}

func TestUnitReverseRBACCicloDuploEstornoEValidacao(t *testing.T) {
	e := newTestEnv(t)
	base := "/api/teams/" + teamA + "/monthly-fees"
	memberRev := base + "/" + uMem1 + "/reverse"

	// Gera linhas PENDING do mês; não pago ainda: 409 MONTHLY_FEE_NOT_PAID exato.
	_ = decodeFees(t, e.call(http.MethodGet, base+"?month=2027-02", uPres, nil))
	rec := e.call(http.MethodPost, memberRev, uPres, map[string]string{"month": "2027-02"})
	if rec.Code != 409 || errorCode(t, rec) != "MONTHLY_FEE_NOT_PAID" {
		t.Fatalf("estorno de não paga esperado 409 MONTHLY_FEE_NOT_PAID, veio %d %s", rec.Code, rec.Body.String())
	}
	// RBAC: membro 403 FORBIDDEN_ROLE, outsider 403 FORBIDDEN.
	if rec = e.call(http.MethodPost, base+"/"+uMem2+"/settle", uPres, map[string]string{"month": "2027-02"}); rec.Code != 200 {
		t.Fatal("setup settle uMem2 falhou")
	}
	if rec = e.call(http.MethodPost, base+"/"+uMem2+"/reverse", uMem1, map[string]string{"month": "2027-02"}); rec.Code != 403 || errorCode(t, rec) != "FORBIDDEN_ROLE" {
		t.Fatalf("membro reverse esperado 403 FORBIDDEN_ROLE, veio %d", rec.Code)
	}
	if rec = e.call(http.MethodPost, memberRev, uOut, map[string]string{"month": "2027-02"}); rec.Code != 403 || errorCode(t, rec) != "FORBIDDEN" {
		t.Fatalf("outsider reverse esperado 403 FORBIDDEN, veio %d", rec.Code)
	}

	// Body vazio usa mês default do relógio (2027-02): settle e reverse por presidente/tesoureira.
	if rec = e.call(http.MethodPost, base+"/"+uMem1+"/settle", uPres, nil); rec.Code != 200 {
		t.Fatalf("settle pres falhou: %d", rec.Code)
	}
	rec = e.call(http.MethodPost, memberRev, uTreas, nil)
	if rec.Code != 200 {
		t.Fatalf("reverse tesoureira esperado 200: %d %s", rec.Code, rec.Body.String())
	}
	var rev ReverseResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &rev); err != nil {
		t.Fatal(err)
	}
	if rev.UserID == nil || *rev.UserID != uMem1 || rev.ExternalID != nil || rev.IsExternal ||
		rev.Status != StatusPending || rev.PaidAt != nil || rev.Month != "2027-02" || rev.AmountCents != 20000 {
		t.Fatalf("ReverseResponse de membro inválido: %+v", rev)
	}
	if !strings.Contains(rec.Body.String(), `"paidAt":null`) || !strings.Contains(rec.Body.String(), `"externalId":null`) {
		t.Fatalf("JSON de estorno deveria serializar paidAt e externalId null: %s", rec.Body.String())
	}
	if len(e.repo.logs) == 0 || e.repo.logs[len(e.repo.logs)-1].actorUsername != "Bia" ||
		e.repo.logs[len(e.repo.logs)-1].note != "Estorno de baixa equivocada" {
		t.Fatalf("log de estorno default incorreto: %+v", e.repo.logs[len(e.repo.logs)-1])
	}

	// Duplo estorno seguido: exato 409 MONTHLY_FEE_NOT_PAID e saldo não muda.
	sumBefore := int64(0)
	for _, le := range e.repo.ledger {
		sumBefore += le.amount
	}
	rec = e.call(http.MethodPost, memberRev, uPres, `{"month":"2027-02","reason":"duplo"}`)
	if rec.Code != 409 || errorCode(t, rec) != "MONTHLY_FEE_NOT_PAID" {
		t.Fatalf("duplo estorno esperado 409 MONTHLY_FEE_NOT_PAID, veio %d %s", rec.Code, rec.Body.String())
	}
	sumAfter := int64(0)
	for _, le := range e.repo.ledger {
		sumAfter += le.amount
	}
	if sumAfter != sumBefore {
		t.Fatalf("duplo estorno alterou saldo: antes=%d depois=%d", sumBefore, sumAfter)
	}

	// Reverse por presidente após novo settle e ciclo settle->reverse->settle no fake.
	if rec = e.call(http.MethodPost, base+"/"+uMem1+"/settle", uTreas, nil); rec.Code != 200 {
		t.Fatal("2º settle falhou")
	}
	rec = e.call(http.MethodPost, memberRev, uPres, `{"month":"2027-02","reason":"  Baixa errada  "}`)
	if rec.Code != 200 {
		t.Fatalf("reverse presidente esperado 200: %d", rec.Code)
	}
	if e.repo.logs[len(e.repo.logs)-1].note != "Baixa errada" {
		t.Fatalf("reason trim não aplicado no log: %q", e.repo.logs[len(e.repo.logs)-1].note)
	}

	// Validações: month inválido, JSON quebrado, reason > 200, item inexistente 404.
	for _, body := range []string{`{"month":"2027-13"}`, `{"month":"bad"}`, `{bad`, `{"reason":"` + strings.Repeat("a", 201) + `"}`} {
		if rec = e.call(http.MethodPost, memberRev, uPres, body); rec.Code != 400 || errorCode(t, rec) != "VALIDATION_ERROR" {
			t.Fatalf("body %q esperado 400 VALIDATION_ERROR, veio %d", body, rec.Code)
		}
	}
	if rec = e.call(http.MethodPost, base+"/00000000-0000-0000-0000-0000000000ee/reverse", uPres, nil); rec.Code != 404 || errorCode(t, rec) != "NOT_FOUND" {
		t.Fatalf("reverse inexistente esperado 404 NOT_FOUND, veio %d", rec.Code)
	}
}

func TestUnitReverseExternoERespostaJSON(t *testing.T) {
	e := newTestEnv(t)
	extID := "00000000-0000-0000-0000-0000000000e1"
	e.repo.teams[teamA].externals = map[string]fakeExternal{extID: {"Zeca Externo", true}}
	settlePath := "/api/teams/" + teamA + "/monthly-fees/externals/" + extID + "/settle"
	revPath := "/api/teams/" + teamA + "/monthly-fees/externals/" + extID + "/reverse"

	if rec := e.call(http.MethodPost, settlePath, uMem1, nil); rec.Code != 403 || errorCode(t, rec) != "FORBIDDEN_ROLE" {
		t.Fatalf("settle externo por membro deveria ser 403, veio %d", rec.Code)
	}
	if rec := e.call(http.MethodPost, settlePath, uPres, `{"month":"2027-02"}`); rec.Code != 200 {
		t.Fatalf("settle externo pres falhou: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.call(http.MethodPost, revPath, uMem1, `{"month":"2027-02"}`); rec.Code != 403 || errorCode(t, rec) != "FORBIDDEN_ROLE" {
		t.Fatalf("reverse externo membro esperado 403 FORBIDDEN_ROLE, veio %d", rec.Code)
	}
	rec := e.call(http.MethodPost, revPath, uPres, `{"month":"2027-02"}`)
	if rec.Code != 200 {
		t.Fatalf("reverse externo pres esperado 200: %d %s", rec.Code, rec.Body.String())
	}
	var raw map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &raw)
	if raw["userId"] != nil || raw["externalId"] != extID || raw["isExternal"] != true ||
		raw["status"] != StatusPending || raw["paidAt"] != nil {
		t.Fatalf("JSON reverse externo inválido: %s", rec.Body.String())
	}
}

func TestUnitRachaTravadoNaoGeraLinhasENaoBaixaNemEstorna(t *testing.T) {
	e := newTestEnv(t)
	base := "/api/teams/" + teamA + "/monthly-fees"
	// Gera lote e paga um membro antes de travar.
	first := decodeFees(t, e.call(http.MethodGet, base+"?month=2027-02", uPres, nil))
	if len(first.Fees) != 4 {
		t.Fatal("setup geração falhou")
	}
	if rec := e.call(http.MethodPost, base+"/"+uMem1+"/settle", uPres, `{"month":"2027-02"}`); rec.Code != 200 {
		t.Fatal("setup settle falhou")
	}
	now := time.Date(2027, 2, 16, 12, 0, 0, 0, time.UTC)
	e.repo.teams[teamA].lockedAt = &now
	e.repo.teams[teamA].members["00000000-0000-0000-0000-0000000000bb"] = fakeMember{"Tardio", "membro"}

	for i := 0; i < 3; i++ {
		res := decodeFees(t, e.call(http.MethodGet, base+"?month=2027-02", uPres, nil))
		if len(res.Fees) != 4 {
			t.Fatalf("racha travado inseriu linha nova: %+v", res)
		}
	}
	if rec := e.call(http.MethodPost, base+"/"+uMem2+"/settle", uPres, `{"month":"2027-02"}`); rec.Code != 409 || errorCode(t, rec) != "TEAM_LOCKED" {
		t.Fatalf("settle em racha travado esperado 409 TEAM_LOCKED, veio %d", rec.Code)
	}
	if rec := e.call(http.MethodPost, base+"/"+uMem1+"/reverse", uPres, `{"month":"2027-02"}`); rec.Code != 409 || errorCode(t, rec) != "TEAM_LOCKED" {
		t.Fatalf("reverse em racha travado esperado 409 TEAM_LOCKED, veio %d", rec.Code)
	}
}

func TestUnitDueDateClampFimDeMes(t *testing.T) {
	day31 := 31
	day29 := 29
	for _, tc := range []struct {
		month string
		day   *int
		want  string
	}{
		{"2027-02-01", &day31, "2027-02-28"},
		{"2028-02-01", &day31, "2028-02-29"},
		{"2028-02-01", &day29, "2028-02-29"},
		{"2027-04-01", &day31, "2027-04-30"},
		{"2027-01-01", &day31, "2027-01-31"},
	} {
		ref, _ := time.Parse("2006-01-02", tc.month)
		got := monthDueDate(ref, tc.day)
		if got == nil || *got != tc.want {
			t.Fatalf("dueDate para %s dia %d: quer %s, veio %v", tc.month, *tc.day, tc.want, got)
		}
	}

	e := newTestEnv(t)
	e.repo.teams[teamA].dueDay = &day31
	res := decodeFees(t, e.call(http.MethodGet, "/api/teams/"+teamA+"/monthly-fees?month=2027-02", uPres, nil))
	if res.DueDate == nil || *res.DueDate != "2027-02-28" {
		t.Fatalf("dueDate HTTP em fevereiro com dia 31 deveria ser 2027-02-28, veio %v", res.DueDate)
	}
}
