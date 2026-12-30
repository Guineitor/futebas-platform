package ledger

import (
	"fmt"
	"net/http"
	"testing"
)

func mustStatus(code int, _ []byte) int { return code }

func setupConfirmedRSVPs(r *fakeRepo, gameID string, n int) {
	for i := range n {
		id := fmt.Sprintf("rsvp-%03d", i+1)
		uid := fmt.Sprintf("u-player-%03d", i+1)
		r.rsvps[id] = fakeRSVP{gameID: gameID, userID: &uid, name: fmt.Sprintf("Jogadora %d", i+1), status: "confirmed"}
	}
}

func TestRateio20000Entre9ExatoEIdempotente(t *testing.T) {
	e := newTestEnv(t)
	// inserção fora de ordem para provar ordenação por rsvp_id
	for i := 8; i >= 0; i-- {
		id := fmt.Sprintf("rsvp-%03d", i+1)
		uid := fmt.Sprintf("u-%d", i)
		e.repo.rsvps[id] = fakeRSVP{gameID: "game-a", userID: &uid, name: fmt.Sprintf("Nome %d", i), status: "confirmed"}
	}
	// 1 recusada não entra no rateio
	e.repo.rsvps["rsvp-declined"] = fakeRSVP{gameID: "game-a", guestName: "Convidada Fora", status: "declined"}

	var first ChargesResponse
	code, raw := e.request(http.MethodPost, "/api/teams/"+teamA+"/games/game-a/charges", uTreasA, nil)
	e.mustCode(t, code, http.StatusOK, raw)
	decodeInto(t, raw, &first)

	if len(first.Charges) != 9 {
		t.Fatalf("esperado 9 cobranças, veio %d", len(first.Charges))
	}
	var sum int64
	count2223, count2222 := 0, 0
	for i, c := range first.Charges {
		sum += c.AmountCents
		if c.AmountCents == 2223 {
			count2223++
			if i >= 2 {
				t.Fatalf("centavo extra fora das primeiras 2 posições: idx=%d", i)
			}
		} else if c.AmountCents == 2222 {
			count2222++
		}
		if c.RSVPID != fmt.Sprintf("rsvp-%03d", i+1) {
			t.Fatalf("ordenação por rsvp_id quebrada na posição %d: %s", i, c.RSVPID)
		}
	}
	if sum != 20000 || count2223 != 2 || count2222 != 7 {
		t.Fatalf("rateio incorreto: sum=%d, 2223=%d, 2222=%d", sum, count2223, count2222)
	}

	// paga e estorna cobranças para provar que rateio repetido não reescreve PAID/VOID
	paidID := first.Charges[0].ID
	voidID := first.Charges[1].ID
	e.mustCode(t, mustStatus(e.request(http.MethodPost, "/api/teams/"+teamA+"/charges/"+paidID+"/settle", uTreasA, nil)), http.StatusOK, nil)
	e.mustCode(t, mustStatus(e.request(http.MethodPost, "/api/teams/"+teamA+"/charges/"+voidID+"/settle", uTreasA, nil)), http.StatusOK, nil)
	e.mustCode(t, mustStatus(e.request(http.MethodPost, "/api/teams/"+teamA+"/charges/"+voidID+"/reverse", uTreasA, nil)), http.StatusOK, nil)

	code, raw = e.request(http.MethodPost, "/api/teams/"+teamA+"/games/game-a/charges", uTreasA, nil)
	e.mustCode(t, code, http.StatusOK, raw)
	var second ChargesResponse
	decodeInto(t, raw, &second)
	if len(second.Charges) != 9 {
		t.Fatalf("rateio repetido duplicou cobranças: %d", len(second.Charges))
	}
	for i := range first.Charges {
		if first.Charges[i].ID != second.Charges[i].ID {
			t.Fatalf("ID da cobrança mudou no rateio repetido: %s -> %s", first.Charges[i].ID, second.Charges[i].ID)
		}
	}
	if second.Charges[0].Status != StatusPaid || second.Charges[1].Status != StatusVoid {
		t.Fatalf("status PAID/VOID não preservado: %s / %s", second.Charges[0].Status, second.Charges[1].Status)
	}
}

func TestRateioSemConfirmadasERentZero(t *testing.T) {
	e := newTestEnv(t)
	code, raw := e.request(http.MethodPost, "/api/teams/"+teamA+"/games/game-a/charges", uTreasA, nil)
	e.mustCode(t, code, http.StatusUnprocessableEntity, raw)
	if errorCode(t, raw) != "NO_CONFIRMED_RSVP" {
		t.Fatalf("esperado NO_CONFIRMED_RSVP, veio %s", string(raw))
	}

	e.repo.games["game-zero"] = fakeGame{teamID: teamA, rentCents: 0}
	e.repo.rsvps["rsvp-z"] = fakeRSVP{gameID: "game-zero", guestName: "Convidada", status: "confirmed"}
	code, _ = e.request(http.MethodPost, "/api/teams/"+teamA+"/games/game-zero/charges", uTreasA, nil)
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("aluguel zero deveria ser 422, veio %d", code)
	}
}

func TestDisplayNameFallbackNomeEmailEGuest(t *testing.T) {
	e := newTestEnv(t)
	uid1 := "u-named"
	uid2 := "u-noname"
	e.repo.rsvps["r1"] = fakeRSVP{gameID: "game-a", userID: &uid1, name: "Maria Silva", email: "maria@x.com", status: "confirmed"}
	e.repo.rsvps["r2"] = fakeRSVP{gameID: "game-a", userID: &uid2, name: "", email: "semnome@x.com", status: "confirmed"}
	e.repo.rsvps["r3"] = fakeRSVP{gameID: "game-a", guestName: "Convidada Ana", status: "confirmed"}

	res, err := e.svc.GenerateCharges(t.Context(), teamA, "game-a", uTreasA)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, c := range res.Charges {
		got[c.RSVPID] = c.DisplayName
	}
	if got["r1"] != "Maria Silva" || got["r2"] != "semnome@x.com" || got["r3"] != "Convidada Ana" {
		t.Fatalf("displayName incorreto: %v", got)
	}
}

func TestGenerateChargesMensalBloqueadoMesmoComCobrancasAntigas(t *testing.T) {
	e := newTestEnv(t)
	e.repo.games["game-m"] = fakeGame{teamID: teamA, rentCents: 20000, frequency: "mensal"}
	setupConfirmedRSVPs(e.repo, "game-m", 2)
	e.repo.charges["old-1"] = Charge{ID: "old-1", TeamID: teamA, GameID: "game-m", RSVPID: "rsvp-001", AmountCents: 10000, Status: StatusPending}

	code, raw := e.request(http.MethodPost, "/api/teams/"+teamA+"/games/game-m/charges", uPresA, nil)
	e.mustCode(t, code, http.StatusUnprocessableEntity, raw)
	if errorCode(t, raw) != "MONTHLY_USE_MONTHLY_FEES" {
		t.Fatalf("esperado MONTHLY_USE_MONTHLY_FEES, veio %s", string(raw))
	}
	code, raw = e.request(http.MethodGet, "/api/teams/"+teamA+"/games/game-m/charges", uMemA, nil)
	e.mustCode(t, code, http.StatusOK, raw)
	var listed ChargesResponse
	decodeInto(t, raw, &listed)
	if len(listed.Charges) != 1 || listed.Charges[0].ID != "old-1" {
		t.Fatalf("ListCharges deveria retornar cobranças antigas: %+v", listed)
	}
}
