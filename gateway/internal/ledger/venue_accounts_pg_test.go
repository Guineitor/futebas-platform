package ledger

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

func venueBasePath(teamID string) string { return "/api/teams/" + teamID + "/venue-accounts" }

func getVenueState(t *testing.T, e *pgEnv, userKey, teamID, accountID, action string, body *string) (int, VenueAccountStateResponse, []byte) {
	t.Helper()
	path := fmt.Sprintf("%s/%s/%s", venueBasePath(teamID), accountID, action)
	code, raw := e.do(userKey, http.MethodPost, path, body)
	var res VenueAccountStateResponse
	if code == http.StatusOK {
		decodeInto(t, raw, &res)
	}
	return code, res, raw
}

func TestPG_VenueAccountsDiariaVazioERBAC(t *testing.T) {
	e := newPgEnv(t)
	path := venueBasePath(e.teamA)

	code, raw := e.do("outA", http.MethodGet, path, nil)
	if code != http.StatusForbidden || errorCode(t, raw) != "FORBIDDEN" {
		t.Fatalf("não membro deveria receber 403 FORBIDDEN, veio %d %s", code, raw)
	}
	code, raw = e.do("membA", http.MethodGet, path, nil)
	if code != http.StatusOK {
		t.Fatalf("membro GET venue-accounts = %d %s", code, raw)
	}
	var res VenueAccountsResponse
	decodeInto(t, raw, &res)
	if res.Accounts == nil || len(res.Accounts) != 0 || res.Highlight != nil || res.OverdueCount != 0 {
		t.Fatalf("resposta diária inesperada: %+v raw=%s", res, raw)
	}
	var count int
	if err := e.pool.QueryRow(t.Context(), `SELECT count(*) FROM venue_monthly_accounts WHERE team_id = $1`, e.teamA).Scan(&count); err != nil || count != 0 {
		t.Fatalf("não deveria gerar contas em diária: count=%d err=%v", count, err)
	}
}

func TestPG_VenueAccountsGeracaoIdempotenteClampHighlightEOverdue(t *testing.T) {
	e := newPgEnv(t)
	ctx := t.Context()
	if _, err := e.pool.Exec(ctx, `UPDATE teams SET payment_frequency = 'mensal', rent_amount_cents = 80000, payment_due_day = 31 WHERE id = $1`, e.teamA); err != nil {
		t.Fatal(err)
	}
	// 2026-02-15 15:00 UTC = 12:00 em America/Bahia; fevereiro de 2026 tem 28 dias.
	now := time.Date(2026, 2, 15, 15, 0, 0, 0, time.UTC)
	svc := NewService(NewPgRepository(e.pool)).WithClock(func() time.Time { return now })

	res, err := svc.GetVenueAccounts(ctx, e.teamA, e.users["membA"])
	if err != nil {
		t.Fatalf("GetVenueAccounts: %v", err)
	}
	if len(res.Accounts) != 1 || res.Accounts[0].ReferenceMonth != "2026-02" || res.Accounts[0].DueDate != "2026-02-28" || res.Accounts[0].AmountCents != 80000 {
		t.Fatalf("conta corrente com clamp incorreta: %+v", res)
	}
	if res.Highlight == nil || res.Highlight.ID != res.Accounts[0].ID || res.OverdueCount != 0 {
		t.Fatalf("highlight inicial deveria ser a conta corrente: %+v", res)
	}
	// 2ª geração com mesmo relógio não duplica a competência.
	res2, err := svc.GetVenueAccounts(ctx, e.teamA, e.users["presA"])
	if err != nil || len(res2.Accounts) != 1 || res2.Accounts[0].ID != res.Accounts[0].ID {
		t.Fatalf("geração não foi idempotente: %+v err=%v", res2, err)
	}

	// Insere duas vencidas (nov/2025 e dez/2025), uma futura (mar/2026) e uma PAID antiga (out/2025).
	insert := func(ref, due, status string, amount int64) string {
		var id string
		if err := e.pool.QueryRow(ctx, `INSERT INTO venue_monthly_accounts (team_id, reference_month, amount_cents, due_date, status)
VALUES ($1, $2, $3, $4, $5) RETURNING id`, e.teamA, ref, amount, due, status).Scan(&id); err != nil {
			t.Fatalf("insert account %s: %v", ref, err)
		}
		return id
	}
	novID := insert("2025-11-01", "2025-11-30", "PENDING", 70000)
	insert("2025-12-01", "2025-12-10", "PENDING", 75000)
	insert("2026-03-01", "2026-03-10", "PENDING", 80000)
	outID := insert("2025-10-01", "2025-10-31", "PAID", 60000)

	res, err = svc.GetVenueAccounts(ctx, e.teamA, e.users["membA"])
	if err != nil {
		t.Fatal(err)
	}
	if res.OverdueCount != 2 || res.Highlight == nil || res.Highlight.ID != novID {
		t.Fatalf("esperado 2 vencidas e highlight nov/2025: overdue=%d highlight=%+v", res.OverdueCount, res.Highlight)
	}
	byRef := map[string]VenueMonthlyAccount{}
	for _, a := range res.Accounts {
		byRef[a.ReferenceMonth] = a
	}
	if !byRef["2025-11"].IsOverdue || !byRef["2025-12"].IsOverdue || byRef["2026-02"].IsOverdue || byRef["2026-03"].IsOverdue || byRef["2025-10"].IsOverdue {
		t.Fatalf("isOverdue incorreto: %+v", byRef)
	}

	// Sem PENDING, highlight deve ser a última PAID (maior due_date, não a mais antiga PAID).
	for _, ref := range []string{"2025-11-01", "2025-12-01", "2026-02-01", "2026-03-01"} {
		if _, err := e.pool.Exec(ctx, `UPDATE venue_monthly_accounts SET status = 'PAID', paid_at = now() WHERE team_id = $1 AND reference_month = $2`, e.teamA, ref); err != nil {
			t.Fatal(err)
		}
	}
	insert("2025-09-01", "2026-04-30", "PAID", 65000) // due_date maior que a de fev/2026
	res, err = svc.GetVenueAccounts(ctx, e.teamA, e.users["membA"])
	if err != nil {
		t.Fatal(err)
	}
	if res.OverdueCount != 0 || res.Highlight == nil || res.Highlight.Status != StatusPaid || res.Highlight.ReferenceMonth != "2025-09" || res.Highlight.DueDate != "2026-04-30" || res.Highlight.ID == outID {
		t.Fatalf("highlight de última PAID por due_date incorreto: %+v", res)
	}
}

func TestPG_VenueSettleReverseCicloSaldoELogs(t *testing.T) {
	e := newPgEnv(t)
	ctx := t.Context()
	if _, err := e.pool.Exec(ctx, `UPDATE teams SET payment_frequency = 'mensal', rent_amount_cents = 80000, payment_due_day = 5 WHERE id = $1`, e.teamA); err != nil {
		t.Fatal(err)
	}
	// Saldo inicial B via transfer_in e transfer_out (também valida kinds no extrato).
	if _, err := e.pool.Exec(ctx, `INSERT INTO ledger_entries (team_id, kind, signed_amount_cents, note, created_by)
VALUES ($1, 'transfer_in', 100000, 'Aporte', $2), ($1, 'transfer_out', -20000, 'Repasse', $2)`, e.teamA, e.users["treasA"]); err != nil {
		t.Fatal(err)
	}

	var initial LedgerResponse
	code, raw := e.do("membA", http.MethodGet, "/api/teams/"+e.teamA+"/ledger", nil)
	decodeInto(t, raw, &initial)
	balanceB := initial.BalanceCents
	if code != http.StatusOK || balanceB != 80000 || len(initial.Entries) != 2 {
		t.Fatalf("saldo inicial/kinds base incorretos: %+v", initial)
	}

	code, raw = e.do("treasA", http.MethodGet, venueBasePath(e.teamA), nil)
	if code != http.StatusOK {
		t.Fatalf("list venue = %d %s", code, raw)
	}
	var list VenueAccountsResponse
	decodeInto(t, raw, &list)
	accID := list.Accounts[0].ID
	settlePath := venueBasePath(e.teamA) + "/" + accID + "/settle"
	reversePath := venueBasePath(e.teamA) + "/" + accID + "/reverse"

	// RBAC: membro -> FORBIDDEN_ROLE; não membro -> FORBIDDEN.
	for _, p := range []string{settlePath, reversePath} {
		code, raw := e.do("membA", http.MethodPost, p, nil)
		if code != http.StatusForbidden || errorCode(t, raw) != "FORBIDDEN_ROLE" {
			t.Fatalf("membro deveria receber 403 FORBIDDEN_ROLE, veio %d %s", code, raw)
		}
		code, raw = e.do("outA", http.MethodPost, p, nil)
		if code != http.StatusForbidden || errorCode(t, raw) != "FORBIDDEN" {
			t.Fatalf("outA deveria receber 403 FORBIDDEN, veio %d %s", code, raw)
		}
	}
	// Reverse em PENDING -> 409 VENUE_ACCOUNT_NOT_PAID.
	code, raw = e.do("treasA", http.MethodPost, reversePath, nil)
	if code != http.StatusConflict || errorCode(t, raw) != "VENUE_ACCOUNT_NOT_PAID" {
		t.Fatalf("reverse em PENDING deveria ser 409 VENUE_ACCOUNT_NOT_PAID, veio %d %s", code, raw)
	}
	// Validação de reason > 200.
	longStr := `{"reason":"` + repeatA(201) + `"}`
	if code, raw := e.do("treasA", http.MethodPost, settlePath, &longStr); code != http.StatusBadRequest || errorCode(t, raw) != "VALIDATION_ERROR" {
		t.Fatalf("reason > 200 deveria ser 400 VALIDATION_ERROR, veio %d %s", code, raw)
	}

	// Settle 1 -> saldo B - V.
	body := `{"reason":"Paguei no Pix"}`
	code, settled, raw := getVenueState(t, e, "presA", e.teamA, accID, "settle", &body)
	if code != http.StatusOK || settled.Account.Status != StatusPaid || settled.Account.PaidAt == nil || settled.Account.IsOverdue {
		t.Fatalf("settle falhou: %d %+v %s", code, settled, raw)
	}
	var l LedgerResponse
	_, raw = e.do("membA", http.MethodGet, "/api/teams/"+e.teamA+"/ledger", nil)
	decodeInto(t, raw, &l)
	if l.BalanceCents != balanceB-80000 || l.Entries[0].Kind != KindVenuePayment || l.Entries[0].SignedAmountCents != -80000 || l.Entries[0].Note != "Paguei no Pix" {
		t.Fatalf("extrato após settle incorreto: %+v", l)
	}
	paidAtFirst := *settled.Account.PaidAt

	// Settle repetido idempotente.
	code, again, _ := getVenueState(t, e, "treasA", e.teamA, accID, "settle", nil)
	if code != http.StatusOK || !again.Account.PaidAt.Equal(paidAtFirst) {
		t.Fatalf("settle repetido alterou paidAt: %+v", again)
	}
	_, raw = e.do("membA", http.MethodGet, "/api/teams/"+e.teamA+"/ledger", nil)
	decodeInto(t, raw, &l)
	if l.BalanceCents != balanceB-80000 {
		t.Fatalf("settle repetido alterou saldo: %d", l.BalanceCents)
	}

	assertVenueFinanceLogs(t, e, balanceB, accID)
}

func repeatA(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = 'a'
	}
	return string(b)
}

func assertVenueFinanceLogs(t *testing.T, e *pgEnv, balanceB int64, accID string) {
	t.Helper()
	ctx := t.Context()
	path := "/api/teams/" + e.teamA + "/finance-logs"
	code, raw := e.do("membA", http.MethodGet, path, nil)
	if code != http.StatusOK {
		t.Fatalf("GET finance-logs = %d %s", code, raw)
	}
	var logs FinanceLogsResponse
	decodeInto(t, raw, &logs)
	if len(logs.Logs) != 1 || logs.Logs[0].Action != "venue.settle" || logs.Logs[0].OldValue == nil || *logs.Logs[0].OldValue != "PENDING" ||
		logs.Logs[0].NewValue == nil || *logs.Logs[0].NewValue != "PAID" || logs.Logs[0].ReferenceMonth == nil ||
		logs.Logs[0].ActorUserID == nil || *logs.Logs[0].ActorUserID != e.users["presA"] || logs.Logs[0].ActorUsername == "" {
		t.Fatalf("log de settle incompleto: %+v", logs)
	}
	if logs.Logs[0].AppliedCurrentCompetence || logs.Logs[0].Note == nil {
		t.Fatalf("campos booleanos/nota do log incorretos: %+v", logs.Logs[0])
	}

	// Reverse 1 -> saldo volta para B.
	reversePath := venueBasePath(e.teamA) + "/" + accID + "/reverse"
	code, rev, raw := getVenueState(t, e, "treasA", e.teamA, accID, "reverse", nil)
	if code != http.StatusOK || rev.Account.Status != StatusPending || rev.Account.PaidAt != nil {
		t.Fatalf("reverse falhou: %d %+v %s", code, rev, raw)
	}
	var l LedgerResponse
	_, raw = e.do("membA", http.MethodGet, "/api/teams/"+e.teamA+"/ledger", nil)
	decodeInto(t, raw, &l)
	if l.BalanceCents != balanceB || l.Entries[0].Kind != KindReversal || l.Entries[0].SignedAmountCents != 80000 || l.Entries[0].ReversesEntryID == nil {
		t.Fatalf("reversal não devolveu saldo/valor correto: %+v", l)
	}
	var origAmt int64
	if err := e.pool.QueryRow(ctx, `SELECT signed_amount_cents FROM ledger_entries WHERE id = $1 AND kind = 'venue_payment'`, *l.Entries[0].ReversesEntryID).Scan(&origAmt); err != nil || origAmt != -80000 {
		t.Fatalf("reverses_entry_id não aponta para venue_payment original: amt=%d err=%v", origAmt, err)
	}

	// Ciclo repetido: reverse em PENDING (409), settle de novo -> B-V, reverse de novo -> B.
	if code, raw := e.do("treasA", http.MethodPost, reversePath, nil); code != http.StatusConflict || errorCode(t, raw) != "VENUE_ACCOUNT_NOT_PAID" {
		t.Fatalf("segundo reverse em PENDING deveria ser VENUE_ACCOUNT_NOT_PAID, veio %d %s", code, raw)
	}
	code, _, raw = getVenueState(t, e, "presA", e.teamA, accID, "settle", nil)
	if code != http.StatusOK {
		t.Fatalf("re-settle falhou: %d %s", code, raw)
	}
	_, raw = e.do("membA", http.MethodGet, "/api/teams/"+e.teamA+"/ledger", nil)
	decodeInto(t, raw, &l)
	if l.BalanceCents != balanceB-80000 {
		t.Fatalf("saldo após 2º settle incorreto: %d esperado %d", l.BalanceCents, balanceB-80000)
	}
	code, _, raw = getVenueState(t, e, "treasA", e.teamA, accID, "reverse", nil)
	if code != http.StatusOK {
		t.Fatalf("2º reverse falhou: %d %s", code, raw)
	}
	_, raw = e.do("membA", http.MethodGet, "/api/teams/"+e.teamA+"/ledger", nil)
	decodeInto(t, raw, &l)
	if l.BalanceCents != balanceB {
		t.Fatalf("saldo após ciclo completo não voltou a B: %d esperado %d", l.BalanceCents, balanceB)
	}

	code, raw = e.do("treasA", http.MethodGet, "/api/teams/"+e.teamA+"/finance-logs", nil)
	decodeInto(t, raw, &logs)
	if code != http.StatusOK || len(logs.Logs) != 4 || logs.Logs[0].Action != "venue.reverse" {
		t.Fatalf("logs após ciclo incorretos: len=%d", len(logs.Logs))
	}
}
