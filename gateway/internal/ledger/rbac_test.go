package ledger

import (
	"net/http"
	"testing"
)

func TestUnauthorizedSemBearer(t *testing.T) {
	e := newTestEnv(t)
	paths := []struct{ method, path string }{
		{http.MethodPost, "/api/teams/" + teamA + "/games/game-a/charges"},
		{http.MethodGet, "/api/teams/" + teamA + "/games/game-a/charges"},
		{http.MethodPost, "/api/teams/" + teamA + "/charges/c-1/settle"},
		{http.MethodPost, "/api/teams/" + teamA + "/charges/c-1/reverse"},
		{http.MethodGet, "/api/teams/" + teamA + "/ledger"},
	}
	for _, p := range paths {
		code, raw := e.request(p.method, p.path, "", nil)
		e.mustCode(t, code, http.StatusUnauthorized, raw)
		if errorCode(t, raw) != "UNAUTHORIZED" {
			t.Fatalf("esperado UNAUTHORIZED, veio %s", string(raw))
		}
	}
}

func TestRBACFinanceiroPresidenteETesoureira(t *testing.T) {
	e := newTestEnv(t)
	setupConfirmedRSVPs(e.repo, "game-a", 2)
	res, err := e.svc.GenerateCharges(t.Context(), teamA, "game-a", uTreasA)
	if err != nil {
		t.Fatalf("rateio tesoureira: %v", err)
	}
	cidPres := res.Charges[0].ID
	cidTreas := res.Charges[1].ID

	// membro recebe 403 FORBIDDEN_ROLE nas três ações, mas lê normalmente.
	for _, actionPath := range []string{
		"/api/teams/" + teamA + "/games/game-a/charges",
		"/api/teams/" + teamA + "/charges/" + cidPres + "/settle",
		"/api/teams/" + teamA + "/charges/" + cidPres + "/reverse",
	} {
		code, raw := e.request(http.MethodPost, actionPath, uMemA, nil)
		e.mustCode(t, code, http.StatusForbidden, raw)
		if errorCode(t, raw) != "FORBIDDEN_ROLE" {
			t.Fatalf("membro deveria receber FORBIDDEN_ROLE, veio %s", string(raw))
		}
	}
	code, raw := e.request(http.MethodGet, "/api/teams/"+teamA+"/games/game-a/charges", uMemA, nil)
	e.mustCode(t, code, http.StatusOK, raw)
	code, raw = e.request(http.MethodGet, "/api/teams/"+teamA+"/ledger", uMemA, nil)
	e.mustCode(t, code, http.StatusOK, raw)

	// presidente executa rateio, baixa e estorno com sucesso.
	code, raw = e.request(http.MethodPost, "/api/teams/"+teamA+"/games/game-a/charges", uPresA, nil)
	e.mustCode(t, code, http.StatusOK, raw)
	code, raw = e.request(http.MethodPost, "/api/teams/"+teamA+"/charges/"+cidPres+"/settle", uPresA, nil)
	e.mustCode(t, code, http.StatusOK, raw)
	code, raw = e.request(http.MethodPost, "/api/teams/"+teamA+"/charges/"+cidPres+"/reverse", uPresA, nil)
	e.mustCode(t, code, http.StatusOK, raw)

	// tesoureira também executa as três ações com sucesso.
	code, raw = e.request(http.MethodPost, "/api/teams/"+teamA+"/games/game-a/charges", uTreasA, nil)
	e.mustCode(t, code, http.StatusOK, raw)
	code, raw = e.request(http.MethodPost, "/api/teams/"+teamA+"/charges/"+cidTreas+"/settle", uTreasA, nil)
	e.mustCode(t, code, http.StatusOK, raw)
	code, raw = e.request(http.MethodPost, "/api/teams/"+teamA+"/charges/"+cidTreas+"/reverse", uTreasA, nil)
	e.mustCode(t, code, http.StatusOK, raw)
}

func TestNonMemberRecebe403(t *testing.T) {
	e := newTestEnv(t)
	const outsider = "u-outsider"
	setupConfirmedRSVPs(e.repo, "game-a", 1)
	res, err := e.svc.GenerateCharges(t.Context(), teamA, "game-a", uTreasA)
	if err != nil {
		t.Fatal(err)
	}
	chargeID := res.Charges[0].ID
	paths := []struct{ method, path string }{
		{http.MethodPost, "/api/teams/" + teamA + "/games/game-a/charges"},
		{http.MethodGet, "/api/teams/" + teamA + "/games/game-a/charges"},
		{http.MethodPost, "/api/teams/" + teamA + "/charges/" + chargeID + "/settle"},
		{http.MethodPost, "/api/teams/" + teamA + "/charges/" + chargeID + "/reverse"},
		{http.MethodGet, "/api/teams/" + teamA + "/ledger"},
	}
	for _, p := range paths {
		code, raw := e.request(p.method, p.path, outsider, nil)
		e.mustCode(t, code, http.StatusForbidden, raw)
	}
	// tesoureira do time B não é tesoureira (nem membra) do time A
	code, raw := e.request(http.MethodPost, "/api/teams/"+teamA+"/charges/"+chargeID+"/settle", uTreasB, nil)
	e.mustCode(t, code, http.StatusForbidden, raw)
}

func TestCrossTeamSubRecursoRetorna404ENaoAlteraTimeB(t *testing.T) {
	e := newTestEnv(t)
	setupConfirmedRSVPs(e.repo, "game-b", 1)
	// usuária é tesoureira de A, mas passa gameId/chargeId do time B sob teamId de A
	resB, err := e.svc.GenerateCharges(t.Context(), teamB, "game-b", uTreasB)
	if err != nil {
		t.Fatal(err)
	}
	chargeB := resB.Charges[0].ID
	chargeAIDPath := "/api/teams/" + teamA + "/charges/" + chargeB

	code, raw := e.request(http.MethodPost, "/api/teams/"+teamA+"/games/game-b/charges", uTreasA, nil)
	e.mustCode(t, code, http.StatusNotFound, raw)
	code, raw = e.request(http.MethodGet, "/api/teams/"+teamA+"/games/game-b/charges", uTreasA, nil)
	e.mustCode(t, code, http.StatusNotFound, raw)
	code, raw = e.request(http.MethodPost, chargeAIDPath+"/settle", uTreasA, nil)
	e.mustCode(t, code, http.StatusNotFound, raw)
	code, raw = e.request(http.MethodPost, chargeAIDPath+"/reverse", uTreasA, nil)
	e.mustCode(t, code, http.StatusNotFound, raw)

	// cobrança do time B segue PENDING e extrato do time B vazio
	listB, err := e.svc.ListCharges(t.Context(), teamB, "game-b", uTreasB)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range listB.Charges {
		if c.Status != StatusPending {
			t.Fatalf("cobrança do time B alterada cross-team: %+v", c)
		}
	}
	ledgerB, _ := e.svc.GetLedger(t.Context(), teamB, uTreasB, 50)
	if ledgerB.BalanceCents != 0 || len(ledgerB.Entries) != 0 {
		t.Fatalf("ledger do time B alterado cross-team: %+v", ledgerB)
	}
}

func TestGetChargesAntesDoRateioRetornaListaVazia(t *testing.T) {
	e := newTestEnv(t)
	code, raw := e.request(http.MethodGet, "/api/teams/"+teamA+"/games/game-a/charges", uMemA, nil)
	e.mustCode(t, code, http.StatusOK, raw)
	var resp ChargesResponse
	decodeInto(t, raw, &resp)
	if resp.Charges == nil || len(resp.Charges) != 0 || resp.RentAmountCents != 20000 || resp.GameID != "game-a" {
		t.Fatalf("resposta inesperada: %+v", resp)
	}
}

func TestLimitInvalidoRetorna400(t *testing.T) {
	e := newTestEnv(t)
	code, raw := e.request(http.MethodGet, "/api/teams/"+teamA+"/ledger?limit=abc", uMemA, nil)
	e.mustCode(t, code, http.StatusBadRequest, raw)
	code, raw = e.request(http.MethodGet, "/api/teams/"+teamA+"/ledger?limit=0", uMemA, nil)
	e.mustCode(t, code, http.StatusBadRequest, raw)
}
