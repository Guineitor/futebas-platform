package ledger

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
)

func TestSettleSequencialEConcorrenteExatamenteUmaEntrada(t *testing.T) {
	e := newTestEnv(t)
	setupConfirmedRSVPs(e.repo, "game-a", 1)
	res, _ := e.svc.GenerateCharges(t.Context(), teamA, "game-a", uTreasA)
	cid := res.Charges[0].ID
	path := "/api/teams/" + teamA + "/charges/" + cid + "/settle"

	code, raw := e.request(http.MethodPost, path, uTreasA, nil)
	e.mustCode(t, code, http.StatusOK, raw)
	// baixa sequencial repetida
	code, raw = e.request(http.MethodPost, path, uTreasA, nil)
	e.mustCode(t, code, http.StatusOK, raw)

	// baixa concorrente (16 goroutines)
	var wg sync.WaitGroup
	codes := make([]int, 16)
	for i := range 16 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i], _ = e.request(http.MethodPost, path, uTreasA, nil)
		}(i)
	}
	wg.Wait()
	for i, c := range codes {
		if c != http.StatusOK {
			t.Fatalf("goroutine %d retornou %d, esperado 200", i, c)
		}
	}

	ledger, err := e.svc.GetLedger(t.Context(), teamA, uTreasA, 50)
	if err != nil {
		t.Fatal(err)
	}
	payments := 0
	for _, en := range ledger.Entries {
		if en.Kind == KindChargePayment {
			payments++
			if en.SignedAmountCents != res.Charges[0].AmountCents {
				t.Fatalf("valor da entrada difere da cobrança: %d", en.SignedAmountCents)
			}
		}
	}
	if payments != 1 || len(ledger.Entries) != 1 || ledger.BalanceCents != res.Charges[0].AmountCents {
		t.Fatalf("esperado 1 charge_payment: entries=%d, balance=%d", payments, ledger.BalanceCents)
	}
}

func TestReverseFluxoCompletoEDuploEstorno(t *testing.T) {
	e := newTestEnv(t)
	setupConfirmedRSVPs(e.repo, "game-a", 2)
	res, _ := e.svc.GenerateCharges(t.Context(), teamA, "game-a", uTreasA)
	c1 := res.Charges[0].ID
	c2 := res.Charges[1].ID

	// reverse em PENDING -> 409 CHARGE_NOT_PAID
	code, raw := e.request(http.MethodPost, "/api/teams/"+teamA+"/charges/"+c1+"/reverse", uTreasA, nil)
	e.mustCode(t, code, http.StatusConflict, raw)
	if errorCode(t, raw) != "CHARGE_NOT_PAID" {
		t.Fatalf("esperado CHARGE_NOT_PAID, veio %s", string(raw))
	}

	// saldo anterior a baixa de c1: baixa c2 para ter saldo > 0
	_, _ = e.request(http.MethodPost, "/api/teams/"+teamA+"/charges/"+c2+"/settle", uTreasA, nil)
	l0, _ := e.svc.GetLedger(t.Context(), teamA, uMemA, 50)
	balanceAntes := l0.BalanceCents

	// baixa c1 e estorna sem body (note default)
	_, _ = e.request(http.MethodPost, "/api/teams/"+teamA+"/charges/"+c1+"/settle", uTreasA, nil)
	code, raw = e.request(http.MethodPost, "/api/teams/"+teamA+"/charges/"+c1+"/reverse", uTreasA, nil)
	e.mustCode(t, code, http.StatusOK, raw)
	var reversed Charge
	decodeInto(t, raw, &reversed)
	if reversed.Status != StatusVoid {
		t.Fatalf("status esperado VOID, veio %s", reversed.Status)
	}

	l1, _ := e.svc.GetLedger(t.Context(), teamA, uMemA, 50)
	if l1.BalanceCents != balanceAntes {
		t.Fatalf("saldo não voltou ao anterior: antes=%d, depois=%d", balanceAntes, l1.BalanceCents)
	}
	if len(l1.Entries) != 3 {
		t.Fatalf("esperado 3 entradas, veio %d", len(l1.Entries))
	}
	rev := l1.Entries[0]
	if rev.Kind != KindReversal || rev.SignedAmountCents >= 0 || rev.ReversesEntryID == nil {
		t.Fatalf("linha reversal malformada: %+v", rev)
	}
	if rev.Note != DefaultReversalNote {
		t.Fatalf("note default esperado %q, veio %q", DefaultReversalNote, rev.Note)
	}
	foundOriginal := false
	for _, en := range l1.Entries {
		if en.ID == *rev.ReversesEntryID {
			foundOriginal = true
			if en.Kind != KindChargePayment || en.SignedAmountCents != -rev.SignedAmountCents {
				t.Fatalf("entrada original alterada ou incompatível: %+v", en)
			}
		}
	}
	if !foundOriginal {
		t.Fatalf("reversesEntryId não aponta para entrada original existente")
	}

	// duplo reverse: 409 ALREADY_REVERSED sem nova linha
	code, raw = e.request(http.MethodPost, "/api/teams/"+teamA+"/charges/"+c1+"/reverse", uTreasA, strPtr(`{"note":"outro"}`))
	e.mustCode(t, code, http.StatusConflict, raw)
	if errorCode(t, raw) != "ALREADY_REVERSED" {
		t.Fatalf("esperado ALREADY_REVERSED, veio %s", string(raw))
	}
	// settle em VOID: 409 CHARGE_VOID
	code, raw = e.request(http.MethodPost, "/api/teams/"+teamA+"/charges/"+c1+"/settle", uTreasA, nil)
	e.mustCode(t, code, http.StatusConflict, raw)
	if errorCode(t, raw) != "CHARGE_VOID" {
		t.Fatalf("esperado CHARGE_VOID, veio %s", string(raw))
	}
	l2, _ := e.svc.GetLedger(t.Context(), teamA, uMemA, 50)
	if len(l2.Entries) != 3 || l2.BalanceCents != balanceAntes {
		t.Fatalf("operações rejeitadas alteraram o ledger: %+v", l2)
	}
}

func TestReverseNoteCustomizadaEValidacao(t *testing.T) {
	e := newTestEnv(t)
	setupConfirmedRSVPs(e.repo, "game-a", 1)
	res, _ := e.svc.GenerateCharges(t.Context(), teamA, "game-a", uTreasA)
	cid := res.Charges[0].ID
	_, _ = e.request(http.MethodPost, "/api/teams/"+teamA+"/charges/"+cid+"/settle", uTreasA, nil)

	code, raw := e.request(http.MethodPost, "/api/teams/"+teamA+"/charges/"+cid+"/reverse", uTreasA, strPtr(`{"note":"Pix devolvido no jogo"}`))
	e.mustCode(t, code, http.StatusOK, raw)
	l, _ := e.svc.GetLedger(t.Context(), teamA, uMemA, 50)
	if l.Entries[0].Note != "Pix devolvido no jogo" {
		t.Fatalf("note customizado não salvo: %q", l.Entries[0].Note)
	}
	longNote, _ := json.Marshal(map[string]string{"note": strings.Repeat("a", 201)})
	code, _ = e.request(http.MethodPost, "/api/teams/"+teamA+"/charges/"+cid+"/reverse", uTreasA, strPtr(string(longNote)))
	if code != http.StatusBadRequest {
		t.Fatalf("note > 200 chars deveria ser 400, veio %d", code)
	}
	code, _ = e.request(http.MethodPost, "/api/teams/"+teamA+"/charges/"+cid+"/reverse", uTreasA, strPtr(`{invalid`))
	if code != http.StatusBadRequest {
		t.Fatalf("JSON inválido no reverse deveria ser 400, veio %d", code)
	}
}

func TestLedgerOrdenacaoELimitEIsolamentoPorTime(t *testing.T) {
	e := newTestEnv(t)
	setupConfirmedRSVPs(e.repo, "game-a", 1)
	res, _ := e.svc.GenerateCharges(t.Context(), teamA, "game-a", uTreasA)
	for i := 0; i < 3; i++ {
		cid := res.Charges[0].ID
		_, _ = e.request(http.MethodPost, "/api/teams/"+teamA+"/charges/"+cid+"/settle", uTreasA, nil)
		_, _ = e.request(http.MethodPost, "/api/teams/"+teamA+"/charges/"+cid+"/reverse", uTreasA, nil)
	}
	// insere 3 entradas no time B e confere isolamento
	e.repo.entries = append(e.repo.entries,
		LedgerEntry{ID: "b1", TeamID: teamB, Kind: KindChargePayment, SignedAmountCents: 99999},
	)
	code, raw := e.request(http.MethodGet, "/api/teams/"+teamA+"/ledger?limit=2", uMemA, nil)
	e.mustCode(t, code, http.StatusOK, raw)
	var resp LedgerResponse
	decodeInto(t, raw, &resp)
	if len(resp.Entries) != 2 || resp.BalanceCents != 0 {
		t.Fatalf("limit/balance incorretos: %+v", resp)
	}
	if resp.Entries[0].CreatedAt.Before(resp.Entries[1].CreatedAt) {
		t.Fatalf("entries não estão em createdAt DESC")
	}
}
