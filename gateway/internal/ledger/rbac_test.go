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

func TestRBACEstritoTesoureira(t *testing.T) {
	e := newTestEnv(t)
	setupConfirmedRSVPs(e.repo, "game-a", 1)
	res, err := e.svc.GenerateCharges(t.Context(), teamA, "game-a", uTreasA)
	if err != nil {
		t.Fatalf("rateio tesoureira: %v", err)
	}
	cid := res.Charges[0].ID

	for _, roleUser := range []string{uPresA, uMemA} {
		for _, action := range []string{"rateio", "settle", "reverse"} {
			var path string
			switch action {
			case "rateio":
				path = "/api/teams/" + teamA + "/games/game-a/charges"
			case "settle":
				path = "/api/teams/" + teamA + "/charges/" + cid + "/settle"
			case "reverse":
				path = "/api/teams/" + teamA + "/charges/" + cid + "/reverse"
			}
			code, raw := e.request(http.MethodPost, path, roleUser, nil)
			e.mustCode(t, code, http.StatusForbidden, raw)
		}
		// leitura permitida para qualquer membra
		code, raw := e.request(http.MethodGet, "/api/teams/"+teamA+"/games/game-a/charges", roleUser, nil)
		e.mustCode(t, code, http.StatusOK, raw)
		code, raw = e.request(http.MethodGet, "/api/teams/"+teamA+"/ledger", roleUser, nil)
		e.mustCode(t, code, http.StatusOK, raw)
	}

	// tesoureira executa as três ações com sucesso
	code, raw := e.request(http.MethodPost, "/api/teams/"+teamA+"/games/game-a/charges", uTreasA, nil)
	e.mustCode(t, code, http.StatusOK, raw)
	code, raw = e.request(http.MethodPost, "/api/teams/"+teamA+"/charges/"+cid+"/settle", uTreasA, nil)
	e.mustCode(t, code, http.StatusOK, raw)
	code, raw = e.request(http.MethodPost, "/api/teams/"+teamA+"/charges/"+cid+"/reverse", uTreasA, nil)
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
