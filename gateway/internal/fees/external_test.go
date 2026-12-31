package fees

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestValorFixoIgualParaMembroEExternosSemResto(t *testing.T) {
	e := newTestEnv(t)
	day := 10
	e.repo.teams["mix"] = &fakeTeam{frequency: "mensal", rent: 80002, memberMonthlyFee: int64Ptr(25000), dueDay: &day,
		members: map[string]fakeMember{"u-1": {"Ana", "membro"}}, // membro + 2 externos ativos
		externals: map[string]fakeExternal{
			"e-1": {"Ext 1", true}, "e-2": {"Ext 2", true}, "e-off": {"Inativo", false},
		}}
	res := decodeFees(t, e.call(http.MethodGet, "/api/teams/mix/monthly-fees?month=2027-01", "u-1", nil))
	if res.MonthlyTargetCents != 75000 || res.BaseAmountCents != 25000 || len(res.Fees) != 3 {
		t.Fatalf("resumo com valor fixo e externo incorreto: %+v", res)
	}
	amounts := map[string]int64{}
	var sum int64
	for _, f := range res.Fees {
		sum += f.AmountCents
		if f.AmountCents != 25000 {
			t.Fatalf("mensalidade deveria ser fixa 25000 sem resto: %+v", f)
		}
		if f.IsExternal {
			if f.ExternalID == nil || f.UserID != nil || f.Role != nil {
				t.Fatalf("item de externo mal formado: %+v", f)
			}
			amounts[*f.ExternalID] = f.AmountCents
		} else {
			if f.UserID == nil || *f.UserID != "u-1" || f.ExternalID != nil || f.Role == nil {
				t.Fatalf("item de membro mal formado: %+v", f)
			}
			amounts["u-1"] = f.AmountCents
		}
	}
	if amounts["u-1"] != 25000 || amounts["e-1"] != 25000 || amounts["e-2"] != 25000 || sum != 75000 {
		t.Fatalf("valor fixo divergente: %v sum=%d", amounts, sum)
	}
	for _, f := range res.Fees {
		if f.IsExternal && *f.ExternalID == "e-off" {
			t.Fatal("externo inativo recebeu linha")
		}
	}
}

func TestFallbackLegadoRateioComRestoEOrdemDeterministica(t *testing.T) {
	e := newTestEnv(t)
	day := 10
	e.repo.teams["legacy"] = &fakeTeam{frequency: "mensal", rent: 80002, memberMonthlyFee: nil, dueDay: &day,
		members: map[string]fakeMember{"u-1": {"Ana", "membro"}},
		externals: map[string]fakeExternal{
			"e-1": {"Ext 1", true}, "e-2": {"Ext 2", true},
		}}
	res := decodeFees(t, e.call(http.MethodGet, "/api/teams/legacy/monthly-fees?month=2027-01", "u-1", nil))
	amounts := map[string]int64{}
	for _, f := range res.Fees {
		amounts[itemSortID(f)] = f.AmountCents
	}
	if res.MonthlyTargetCents != 80002 || res.BaseAmountCents != 26667 ||
		amounts["u-1"] != 26668 || amounts["e-1"] != 26667 || amounts["e-2"] != 26667 {
		t.Fatalf("fallback legado com resto incorreto: %+v amounts=%v", res, amounts)
	}
}

func TestMesGeradoPreservaAntigasENovoRecebeBaseAtualComExternos(t *testing.T) {
	e := newTestEnv(t)
	base := "/api/teams/" + teamA + "/monthly-fees?month=2027-02"
	first := decodeFees(t, e.call(http.MethodGet, base, uPres, nil))
	e.repo.teams[teamA].externals = map[string]fakeExternal{
		"00000000-0000-0000-0000-0000000000e1": {"Externo Novo", true},
		"00000000-0000-0000-0000-0000000000e2": {"Externo Off", false},
	}
	e.repo.teams[teamA].members["00000000-0000-0000-0000-0000000000aa"] = fakeMember{"Novo", "membro"}
	after := decodeFees(t, e.call(http.MethodGet, base, uPres, nil))
	// Valor fixo 20000: todos recebem 20000 e meta = 6 participantes atuais * 20000.
	if after.BaseAmountCents != 20000 || after.MonthlyTargetCents != 120000 || len(after.Fees) != 6 {
		t.Fatalf("base fixa/meta esperados 20000/120000: %+v", after)
	}
	amounts := map[string]int64{}
	for _, f := range after.Fees {
		amounts[itemSortID(f)] = f.AmountCents
	}
	for _, f := range first.Fees {
		if amounts[itemSortID(f)] != 20000 {
			t.Fatalf("linha antiga foi alterada: %+v", amounts)
		}
	}
	if amounts["00000000-0000-0000-0000-0000000000e1"] != 20000 || amounts["00000000-0000-0000-0000-0000000000e2"] != 0 {
		t.Fatalf("linhas de novos externos incorretas: %+v", amounts)
	}
}

func TestPaidCentsPreservaExMembroEExternoInativo(t *testing.T) {
	e := newTestEnv(t)
	e.repo.teams[teamA].memberMonthlyFee = int64Ptr(25000)
	e.repo.teams[teamA].externals = map[string]fakeExternal{"ext-1": {"Zeca", true}}
	base := "/api/teams/" + teamA + "/monthly-fees?month=2027-02"
	decodeFees(t, e.call(http.MethodGet, base, uTreas, nil))

	if rec := e.call(http.MethodPost, base[:strings.Index(base, "?")]+"/"+uMem1+"/settle", uTreas, nil); rec.Code != 200 {
		t.Fatalf("baixa membro: %d %s", rec.Code, rec.Body.String())
	}
	extPath := "/api/teams/" + teamA + "/monthly-fees/externals/ext-1/settle"
	if rec := e.call(http.MethodPost, extPath, uTreas, nil); rec.Code != 200 {
		t.Fatalf("baixa externo: %d %s", rec.Code, rec.Body.String())
	}
	// Sai do time (sem membership) e externo é desativado.
	delete(e.repo.teams[teamA].members, uMem1)
	ext := e.repo.teams[teamA].externals["ext-1"]
	ext.active = false
	e.repo.teams[teamA].externals["ext-1"] = ext

	res := decodeFees(t, e.call(http.MethodGet, base, uTreas, nil))
	// Universo atual após saída: 3 membros e 0 externos ativos -> meta 75000; PAID histórico continua 50000.
	if res.MonthlyTargetCents != 75000 || res.PaidCents != 50000 || res.RemainingCents != 25000 || len(res.Fees) != 5 {
		t.Fatalf("P3-02: paidCents/histórico perdidos: %+v", res)
	}
	var foundExMember, foundExt bool
	for _, f := range res.Fees {
		if f.UserID != nil && *f.UserID == uMem1 {
			foundExMember = f.Role != nil && *f.Role == "membro" && f.Status == StatusPaid
		}
		if f.ExternalID != nil && *f.ExternalID == "ext-1" {
			foundExt = f.Role == nil && f.Status == StatusPaid
		}
	}
	if !foundExMember || !foundExt {
		t.Fatalf("linhas históricas ausentes ou inválidas: exMem=%v ext=%v", foundExMember, foundExt)
	}
}

func TestSettleExternalRBACValidacaoCrossTeamEIdempotencia(t *testing.T) {
	e := newTestEnv(t)
	const extA = "00000000-0000-0000-0000-0000000000e1"
	const extB = "00000000-0000-0000-0000-0000000000b2"
	e.repo.teams[teamA].externals = map[string]fakeExternal{extA: {"Externo A", true}, "ext-off": {"Off", false}, "ext-pres": {"Externo Pres", true}}
	e.repo.teams[teamB].externals = map[string]fakeExternal{extB: {"Externo B", true}}
	base := "/api/teams/" + teamA + "/monthly-fees/externals/"
	path := base + extA + "/settle"

	if rec := e.call(http.MethodPost, path, "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("sem Bearer esperado 401, veio %d", rec.Code)
	}
	if rec := e.call(http.MethodPost, path, uMem1, nil); rec.Code != 403 || errorCode(t, rec) != "FORBIDDEN_ROLE" {
		t.Fatalf("membro esperado 403 FORBIDDEN_ROLE, veio %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.call(http.MethodPost, base+"ext-pres/settle", uPres, nil); rec.Code != 200 {
		t.Fatalf("presidente settle externo esperado 200, veio %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.call(http.MethodPost, path, uOut, nil); rec.Code != 403 || errorCode(t, rec) != "FORBIDDEN" {
		t.Fatalf("sem membership no time esperado 403 FORBIDDEN, veio %d", rec.Code)
	}
	if rec := e.call(http.MethodPost, base+extB+"/settle", uTreas, nil); rec.Code != 404 || errorCode(t, rec) != "NOT_FOUND" {
		t.Fatalf("externo cross-team esperado 404, veio %d", rec.Code)
	}
	for _, body := range []any{`{"month":"2027-13"}`, `{"month":"2027-1"}`, `{bad`} {
		rec := e.call(http.MethodPost, path, uTreas, body)
		if rec.Code != 400 || rec.Code == 422 || errorCode(t, rec) != "VALIDATION_ERROR" {
			t.Fatalf("month inválido esperado 400 VALIDATION_ERROR, veio %d %s", rec.Code, rec.Body.String())
		}
	}
	if rec := e.call(http.MethodPost, "/api/teams/"+teamA+"/monthly-fees/"+uMem1+"/settle", uTreas, `{"month":"bad"}`); rec.Code != 400 || rec.Code == 422 {
		t.Fatalf("settle membro month inválido deveria ser 400, veio %d", rec.Code)
	}
	// Inativo retorna 404.
	if rec := e.call(http.MethodPost, base+"ext-off/settle", uTreas, nil); rec.Code != 404 {
		t.Fatalf("externo inativo settle esperado 404, veio %d", rec.Code)
	}

	// Mês default do relógio (body vazio).
	rec := e.call(http.MethodPost, path, uTreas, nil)
	if rec.Code != 200 {
		t.Fatalf("tesoureira settle externo esperado 200: %d %s", rec.Code, rec.Body.String())
	}
	var first ExternalSettleResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &first); err != nil || first.ExternalID != extA || first.Status != StatusPaid || first.Month != "2027-02" {
		t.Fatalf("resposta settle externo inválida: %+v err=%v", first, err)
	}
	e.hClock(t, "2027-02-25T18:00:00Z")
	rec2 := e.call(http.MethodPost, path, uTreas, nil)
	var second ExternalSettleResponse
	_ = json.Unmarshal(rec2.Body.Bytes(), &second)
	if rec2.Code != 200 || !second.PaidAt.Equal(first.PaidAt) {
		t.Fatalf("baixa repetida alterou paidAt: %v -> %v", first.PaidAt, second.PaidAt)
	}
}

func TestMesSemParticipantesElegiveisDevolveTotaisZerados(t *testing.T) {
	e := newTestEnv(t)
	day := 8
	e.repo.teams["empty"] = &fakeTeam{frequency: "mensal", rent: 80000, dueDay: &day,
		members: map[string]fakeMember{}, externals: map[string]fakeExternal{"off": {"Off", false}}}
	res, err := e.repo.MonthlySummary(t.Context(), "empty", time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC))
	if err != nil || len(res.Fees) != 0 || res.MonthlyTargetCents != 0 || res.PaidCents != 0 || res.RemainingCents != 0 {
		t.Fatalf("resumo degenerado inesperado: %+v err=%v", res, err)
	}
	if res.DueDate == nil || *res.DueDate != "2027-02-08" {
		t.Fatalf("dueDate mensal deveria ser coerente: %+v", res)
	}
}
