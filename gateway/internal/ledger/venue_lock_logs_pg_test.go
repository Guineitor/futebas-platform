package ledger

import (
	"fmt"
	"net/http"
	"testing"
)

func TestPG_VenueLockedAtEBloqueioMutacoesDeCharge(t *testing.T) {
	e := newPgEnv(t)
	ctx := t.Context()
	// Diária: prepara rateio normal antes do lock.
	gameID := e.insertGame(ctx, t, e.teamA, 12000)
	e.insertGuestRSVP(ctx, t, gameID, "Convidada Lock", "confirmed")
	gamePath := "/api/teams/" + e.teamA + "/games/" + gameID + "/charges"
	code, raw := e.do("presA", http.MethodPost, gamePath, nil)
	if code != http.StatusOK {
		t.Fatalf("gerar charges antes do lock: %d %s", code, raw)
	}
	var chRes ChargesResponse
	decodeInto(t, raw, &chRes)
	cid := chRes.Charges[0].ID
	settlePath := "/api/teams/" + e.teamA + "/charges/" + cid + "/settle"
	reversePath := "/api/teams/" + e.teamA + "/charges/" + cid + "/reverse"

	// Trava o racha e confere 409 TEAM_LOCKED nas mutações de charge e venue, leituras 200.
	if _, err := e.pool.Exec(ctx, `UPDATE teams SET locked_at = now() WHERE id = $1`, e.teamA); err != nil {
		t.Fatal(err)
	}
	if code, raw := e.do("presA", http.MethodPost, gamePath, nil); code != http.StatusConflict || errorCode(t, raw) != "TEAM_LOCKED" {
		t.Fatalf("generateCharges locked = %d %s", code, raw)
	}
	if code, raw := e.do("presA", http.MethodPost, settlePath, nil); code != http.StatusConflict || errorCode(t, raw) != "TEAM_LOCKED" {
		t.Fatalf("settle charge locked = %d %s", code, raw)
	}
	if code, raw := e.do("presA", http.MethodPost, reversePath, nil); code != http.StatusConflict || errorCode(t, raw) != "TEAM_LOCKED" {
		t.Fatalf("reverse charge locked = %d %s", code, raw)
	}
	if code, _ := e.do("membA", http.MethodGet, "/api/teams/"+e.teamA+"/ledger", nil); code != http.StatusOK {
		t.Fatalf("GET ledger locked deveria ser 200, veio %d", code)
	}

	// Venue settle/reverse com lock (conta inserida diretamente, já que GET não gera com lock).
	if _, err := e.pool.Exec(ctx, `UPDATE teams SET payment_frequency = 'mensal', rent_amount_cents = 50000, payment_due_day = 5 WHERE id = $1`, e.teamA); err != nil {
		t.Fatal(err)
	}
	code, raw = e.do("membA", http.MethodGet, venueBasePath(e.teamA), nil)
	if code != http.StatusOK {
		t.Fatalf("GET venue locked deveria ser 200: %d %s", code, raw)
	}
	var vres VenueAccountsResponse
	decodeInto(t, raw, &vres)
	if len(vres.Accounts) != 0 {
		t.Fatalf("racha travado não deveria gerar nova conta: %+v", vres)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO venue_monthly_accounts (team_id, reference_month, amount_cents, due_date) VALUES ($1, '2026-01-01', 50000, '2026-01-05')`, e.teamA); err != nil {
		t.Fatal(err)
	}
	code, raw = e.do("membA", http.MethodGet, venueBasePath(e.teamA), nil)
	decodeInto(t, raw, &vres)
	accID := vres.Accounts[0].ID
	if code, raw := e.do("presA", http.MethodPost, venueBasePath(e.teamA)+"/"+accID+"/settle", nil); code != http.StatusConflict || errorCode(t, raw) != "TEAM_LOCKED" {
		t.Fatalf("settle venue locked = %d %s", code, raw)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE venue_monthly_accounts SET status = 'PAID', paid_at = now() WHERE id = $1`, accID); err != nil {
		t.Fatal(err)
	}
	if code, raw := e.do("presA", http.MethodPost, venueBasePath(e.teamA)+"/"+accID+"/reverse", nil); code != http.StatusConflict || errorCode(t, raw) != "TEAM_LOCKED" {
		t.Fatalf("reverse venue locked = %d %s", code, raw)
	}
	if code, _ := e.do("outA", http.MethodGet, "/api/teams/"+e.teamA+"/finance-logs", nil); code != http.StatusForbidden {
		t.Fatalf("não membro em finance-logs deveria ser 403, veio %d", code)
	}
	if code, _ := e.do("membA", http.MethodGet, "/api/teams/"+e.teamA+"/finance-logs", nil); code != http.StatusOK {
		t.Fatalf("leitura finance-logs com racha travado deveria ser 200")
	}
}

func TestPG_ChargeMutacoesLiberadasAposUnlockEMensalPreservado(t *testing.T) {
	e := newPgEnv(t)
	ctx := t.Context()
	if _, err := e.pool.Exec(ctx, `UPDATE teams SET locked_at = now() WHERE id = $1`, e.teamA); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE teams SET locked_at = NULL WHERE id = $1`, e.teamA); err != nil {
		t.Fatal(err)
	}
	gameID := e.insertGame(ctx, t, e.teamA, 9000)
	e.insertGuestRSVP(ctx, t, gameID, "Confirmada", "confirmed")
	path := "/api/teams/" + e.teamA + "/games/" + gameID + "/charges"
	code, raw := e.do("presA", http.MethodPost, path, nil)
	if code != http.StatusOK {
		t.Fatalf("racha destravado deveria gerar rateio: %d %s", code, raw)
	}
	var ch ChargesResponse
	decodeInto(t, raw, &ch)
	cid := ch.Charges[0].ID
	if c, _ := e.do("presA", http.MethodPost, "/api/teams/"+e.teamA+"/charges/"+cid+"/settle", nil); c != http.StatusOK {
		t.Fatalf("settle destravado deveria ser 200")
	}
	// Re-trava para checar reverse de charge paga.
	if _, err := e.pool.Exec(ctx, `UPDATE teams SET locked_at = now() WHERE id = $1`, e.teamA); err != nil {
		t.Fatal(err)
	}
	if c, raw := e.do("presA", http.MethodPost, "/api/teams/"+e.teamA+"/charges/"+cid+"/reverse", nil); c != http.StatusConflict || errorCode(t, raw) != "TEAM_LOCKED" {
		t.Fatalf("reverse charge em racha travado = %d %s", c, raw)
	}
}

func TestPG_VenueCrossTeamNotFoundAlreadyReversedEKindsNoExtrato(t *testing.T) {
	e := newPgEnv(t)
	ctx := t.Context()
	// treasA é membra de teamB (tesoureira) e de teamA: conta de A sob path de B -> 404.
	if _, err := e.pool.Exec(ctx, `UPDATE teams SET payment_frequency = 'mensal', payment_due_day = 5 WHERE id = $1`, e.teamA); err != nil {
		t.Fatal(err)
	}
	_, raw := e.do("treasA", http.MethodGet, venueBasePath(e.teamA), nil)
	var list VenueAccountsResponse
	decodeInto(t, raw, &list)
	accID := list.Accounts[0].ID
	if code, _ := e.do("treasA", http.MethodPost, venueBasePath(e.teamB)+"/"+accID+"/settle", nil); code != http.StatusNotFound {
		t.Fatalf("settle cross-team deveria ser 404, veio %d", code)
	}
	if code, _ := e.do("treasA", http.MethodPost, venueBasePath(e.teamA)+"/00000000-0000-0000-0000-000000000000/settle", nil); code != http.StatusNotFound {
		t.Fatalf("settle conta inexistente deveria ser 404, veio %d", code)
	}

	// Força 23505: conta PAID apontando para payment_entry_id que já possui reversal.
	settlePath := venueBasePath(e.teamA) + "/" + accID + "/settle"
	if code, raw := e.do("treasA", http.MethodPost, settlePath, nil); code != http.StatusOK {
		t.Fatalf("settle base: %d %s", code, raw)
	}
	var origID string
	if err := e.pool.QueryRow(ctx, `SELECT payment_entry_id FROM venue_monthly_accounts WHERE id = $1`, accID).Scan(&origID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO ledger_entries (team_id, kind, reverses_entry_id, signed_amount_cents, created_by)
VALUES ($1, 'reversal', $2, 1, $3)`, e.teamA, origID, e.users["treasA"]); err != nil {
		t.Fatal(err)
	}
	code, raw := e.do("treasA", http.MethodPost, venueBasePath(e.teamA)+"/"+accID+"/reverse", nil)
	if code != http.StatusConflict || errorCode(t, raw) != "ALREADY_REVERSED" {
		t.Fatalf("esperado 409 ALREADY_REVERSED na violação 23505, veio %d %s", code, raw)
	}

	// Extrato inclui todos os kinds sem filtro de kind.
	if _, err := e.pool.Exec(ctx, `INSERT INTO ledger_entries (team_id, kind, signed_amount_cents, note, created_by)
VALUES ($1, 'monthly_fee_payment', 1000, 'm', $2), ($1, 'avulso_payment', 2000, 'a', $2)`, e.teamA, e.users["treasA"]); err != nil {
		t.Fatal(err)
	}
	_, raw = e.do("membA", http.MethodGet, "/api/teams/"+e.teamA+"/ledger?limit=50", nil)
	var led LedgerResponse
	decodeInto(t, raw, &led)
	kinds := map[string]bool{}
	var sum int64
	for _, en := range led.Entries {
		kinds[en.Kind] = true
		sum += en.SignedAmountCents
	}
	for _, k := range []string{"venue_payment", "reversal", "monthly_fee_payment", "avulso_payment"} {
		if !kinds[k] {
			t.Fatalf("kind %s ausente no extrato: %+v", k, kinds)
		}
	}
	if led.BalanceCents != sum {
		t.Fatalf("balanceCents deveria ser SUM completo: got=%d sum=%d", led.BalanceCents, sum)
	}
}

func TestPG_FinanceLogsVazioLimite50EOrdem(t *testing.T) {
	e := newPgEnv(t)
	ctx := t.Context()
	// Lista vazia serializa [] (não null).
	code, raw := e.do("treasB", http.MethodGet, "/api/teams/"+e.teamB+"/finance-logs", nil)
	if code != http.StatusOK || string(raw) != "{\"logs\":[]}\n" {
		t.Fatalf("esperado {\"logs\":[]}, veio %d %s", code, raw)
	}

	for i := range 55 {
		if _, err := e.pool.Exec(ctx, `INSERT INTO team_finance_logs (team_id, actor_user_id, actor_username, action, field, note, created_at)
VALUES ($1, NULL, $2, $3, 'campo', NULL, $4)`, e.teamA, fmt.Sprintf("user%02d", i), fmt.Sprintf("action.%02d", i), fmt.Sprintf("2026-12-01T10:%02d:00Z", i)); err != nil {
			t.Fatal(err)
		}
	}
	code, raw = e.do("membA", http.MethodGet, "/api/teams/"+e.teamA+"/finance-logs", nil)
	if code != http.StatusOK {
		t.Fatalf("GET finance-logs = %d", code)
	}
	var res FinanceLogsResponse
	decodeInto(t, raw, &res)
	if len(res.Logs) != 50 || res.Logs[0].Action != "action.54" || res.Logs[49].Action != "action.05" {
		t.Fatalf("ordem/limite dos logs incorretos: len=%d first=%s last=%s", len(res.Logs), res.Logs[0].Action, res.Logs[49].Action)
	}
	first := res.Logs[0]
	if first.ActorUserID != nil || first.Note != nil || first.ReferenceMonth != nil || first.OldValue != nil {
		t.Fatalf("campos nullable deveriam vir null: %+v", first)
	}
}
