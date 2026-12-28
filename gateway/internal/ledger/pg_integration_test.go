package ledger

import (
	"fmt"
	"net/http"
	"sync"
	"testing"
)

func TestPG_RateioExatoEIdempotente(t *testing.T) {
	e := newPgEnv(t)
	ctx := t.Context()
	gameID := e.insertGame(ctx, t, e.teamA, 20000)
	for i := 0; i < 9; i++ {
		e.insertGuestRSVP(ctx, t, gameID, fmt.Sprintf("Convidada %02d", i), "confirmed")
	}
	e.insertGuestRSVP(ctx, t, gameID, "Recusada", "declined")
	path := "/api/teams/" + e.teamA + "/games/" + gameID + "/charges"

	code, raw := e.do("treasA", http.MethodPost, path, nil)
	if code != http.StatusOK {
		t.Fatalf("POST rateio = %d body=%s", code, raw)
	}
	var res ChargesResponse
	decodeInto(t, raw, &res)
	if len(res.Charges) != 9 || res.RentAmountCents != 20000 {
		t.Fatalf("rateio inesperado: %+v", res)
	}
	var sum int64
	n2223, n2222 := 0, 0
	for _, c := range res.Charges {
		sum += c.AmountCents
		if c.AmountCents == 2223 {
			n2223++
		} else if c.AmountCents == 2222 {
			n2222++
		}
	}
	if sum != 20000 || n2223 != 2 || n2222 != 7 {
		t.Fatalf("soma/split errados: sum=%d 2223=%d 2222=%d", sum, n2223, n2222)
	}

	_, raw2 := e.do("treasA", http.MethodPost, path, nil)
	var res2 ChargesResponse
	decodeInto(t, raw2, &res2)
	var count int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM charges WHERE game_id = $1`, gameID).Scan(&count); err != nil || count != 9 {
		t.Fatalf("count charges no banco = %d err=%v", count, err)
	}
	if res.Charges[0].ID != res2.Charges[0].ID {
		t.Fatalf("IDs mudaram em rateio idempotente")
	}

	emptyGame := e.insertGame(ctx, t, e.teamA, 10000)
	code, raw = e.do("treasA", http.MethodPost, "/api/teams/"+e.teamA+"/games/"+emptyGame+"/charges", nil)
	if code != http.StatusUnprocessableEntity || errorCode(t, raw) != "NO_CONFIRMED_RSVP" {
		t.Fatalf("esperado 422 NO_CONFIRMED_RSVP, veio %d %s", code, raw)
	}
}

func TestPG_RBACCrossTeamENonMember(t *testing.T) {
	e := newPgEnv(t)
	ctx := t.Context()
	gameID := e.insertGame(ctx, t, e.teamA, 20000)
	e.insertGuestRSVP(ctx, t, gameID, "Jogadora A", "confirmed")
	path := "/api/teams/" + e.teamA + "/games/" + gameID + "/charges"
	code, raw := e.do("treasA", http.MethodPost, path, nil)
	if code != http.StatusOK {
		t.Fatalf("rateio base falhou: %d %s", code, raw)
	}
	var res ChargesResponse
	decodeInto(t, raw, &res)
	cid := res.Charges[0].ID

	for _, u := range []string{"presA", "membA"} {
		if c, _ := e.do(u, http.MethodPost, path, nil); c != http.StatusForbidden {
			t.Fatalf("POST charges por %s deveria ser 403", u)
		}
		if c, _ := e.do(u, http.MethodPost, "/api/teams/"+e.teamA+"/charges/"+cid+"/settle", nil); c != http.StatusForbidden {
			t.Fatalf("settle por %s deveria ser 403", u)
		}
		if c, _ := e.do(u, http.MethodPost, "/api/teams/"+e.teamA+"/charges/"+cid+"/reverse", nil); c != http.StatusForbidden {
			t.Fatalf("reverse por %s deveria ser 403", u)
		}
		if c, _ := e.do(u, http.MethodGet, path, nil); c != http.StatusOK {
			t.Fatalf("GET charges por %s deveria ser 200", u)
		}
	}
	if c, _ := e.do("outA", http.MethodGet, path, nil); c != http.StatusForbidden {
		t.Fatalf("outA GET charges deveria ser 403")
	}
	if c, _ := e.do("outA", http.MethodGet, "/api/teams/"+e.teamA+"/ledger", nil); c != http.StatusForbidden {
		t.Fatalf("outA GET ledger deveria ser 403")
	}
	// treasA também é membra de teamB: sub-recurso de A sob path de B retorna 404 sem alterar A
	crossPath := "/api/teams/" + e.teamB + "/charges/" + cid
	if c, _ := e.do("treasA", http.MethodPost, crossPath+"/settle", nil); c != http.StatusNotFound {
		t.Fatalf("settle cross-team deveria ser 404")
	}
	if c, _ := e.do("treasA", http.MethodPost, crossPath+"/reverse", nil); c != http.StatusNotFound {
		t.Fatalf("reverse cross-team deveria ser 404")
	}
	if c, _ := e.do("treasA", http.MethodPost, "/api/teams/"+e.teamB+"/games/"+gameID+"/charges", nil); c != http.StatusNotFound {
		t.Fatalf("POST charges cross-game deveria ser 404")
	}
}

func TestPG_SettleConcorrenteEReverse(t *testing.T) {
	e := newPgEnv(t)
	ctx := t.Context()
	gameID := e.insertGame(ctx, t, e.teamA, 15000)
	e.insertGuestRSVP(ctx, t, gameID, "Convidada Pix", "confirmed")
	e.insertGuestRSVP(ctx, t, gameID, "Segunda Convidada", "confirmed")
	code, raw := e.do("treasA", http.MethodPost, "/api/teams/"+e.teamA+"/games/"+gameID+"/charges", nil)
	if code != http.StatusOK {
		t.Fatalf("rateio falhou: %d %s", code, raw)
	}
	var res ChargesResponse
	decodeInto(t, raw, &res)
	cid := res.Charges[0].ID
	cid2 := res.Charges[1].ID
	settlePath := "/api/teams/" + e.teamA + "/charges/" + cid + "/settle"

	var wg sync.WaitGroup
	statuses := make([]int, 10)
	for i := range 10 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			statuses[i], _ = e.do("treasA", http.MethodPost, settlePath, nil)
		}(i)
	}
	wg.Wait()
	for i, s := range statuses {
		if s != http.StatusOK {
			t.Fatalf("settle concorrente %d = %d", i, s)
		}
	}
	var payCount int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM ledger_entries WHERE charge_id = $1 AND kind = 'charge_payment'`, cid).Scan(&payCount); err != nil || payCount != 1 {
		t.Fatalf("esperado exatamente 1 charge_payment no banco, count=%d err=%v", payCount, err)
	}
	if c, raw := e.do("treasA", http.MethodPost, settlePath, nil); c != http.StatusOK {
		t.Fatalf("baixa sequencial repetida deveria ser 200, veio %d %s", c, raw)
	}
	var ledgerRes LedgerResponse
	_, raw = e.do("membA", http.MethodGet, "/api/teams/"+e.teamA+"/ledger", nil)
	decodeInto(t, raw, &ledgerRes)
	if ledgerRes.BalanceCents != res.Charges[0].AmountCents || len(ledgerRes.Entries) != 1 || ledgerRes.Entries[0].DisplayName != res.Charges[0].DisplayName {
		t.Fatalf("ledger após baixa incorreto: %+v", ledgerRes)
	}

	assertPGReverseAndConflicts(t, e, cid, cid2, res.Charges[0].AmountCents)
}

func assertPGReverseAndConflicts(t *testing.T, e *pgEnv, cid, cid2 string, amount int64) {
	t.Helper()
	ctx := t.Context()
	revBody := `{"note":"Pix devolvido"}`
	code, raw := e.do("treasA", http.MethodPost, "/api/teams/"+e.teamA+"/charges/"+cid+"/reverse", &revBody)
	if code != http.StatusOK {
		t.Fatalf("reverse falhou: %d %s", code, raw)
	}
	var revCharge Charge
	decodeInto(t, raw, &revCharge)
	if revCharge.Status != StatusVoid {
		t.Fatalf("status esperado VOID, veio %s", revCharge.Status)
	}

	var origID string
	var origAmt, revAmt int64
	var revReverses string
	err := e.pool.QueryRow(ctx, `SELECT id, signed_amount_cents FROM ledger_entries WHERE charge_id = $1 AND kind = 'charge_payment'`, cid).Scan(&origID, &origAmt)
	if err != nil {
		t.Fatalf("buscar original: %v", err)
	}
	err = e.pool.QueryRow(ctx, `SELECT reverses_entry_id, signed_amount_cents FROM ledger_entries WHERE charge_id = $1 AND kind = 'reversal'`, cid).Scan(&revReverses, &revAmt)
	if err != nil {
		t.Fatalf("buscar reversal no SQL: %v", err)
	}
	if revReverses != origID || revAmt != -origAmt || origAmt != amount {
		t.Fatalf("reversal inconsistente: orig=%d rev=%d reverses=%s origID=%s", origAmt, revAmt, revReverses, origID)
	}

	if code, raw := e.do("treasA", http.MethodPost, "/api/teams/"+e.teamA+"/charges/"+cid+"/reverse", nil); code != http.StatusConflict || errorCode(t, raw) != "ALREADY_REVERSED" {
		t.Fatalf("duplo reverse esperado 409 ALREADY_REVERSED, veio %d %s", code, raw)
	}
	if code, raw := e.do("treasA", http.MethodPost, "/api/teams/"+e.teamA+"/charges/"+cid+"/settle", nil); code != http.StatusConflict || errorCode(t, raw) != "CHARGE_VOID" {
		t.Fatalf("settle em VOID esperado 409 CHARGE_VOID, veio %d %s", code, raw)
	}
	if code, raw := e.do("treasA", http.MethodPost, "/api/teams/"+e.teamA+"/charges/"+cid2+"/reverse", nil); code != http.StatusConflict || errorCode(t, raw) != "CHARGE_NOT_PAID" {
		t.Fatalf("reverse em PENDING esperado 409 CHARGE_NOT_PAID, veio %d %s", code, raw)
	}

	_, raw = e.do("membA", http.MethodGet, "/api/teams/"+e.teamA+"/ledger?limit=1", nil)
	var limited LedgerResponse
	decodeInto(t, raw, &limited)
	if limited.BalanceCents != 0 || len(limited.Entries) != 1 {
		t.Fatalf("saldo/limit incorretos: %+v", limited)
	}
}
