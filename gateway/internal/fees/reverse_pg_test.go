package fees

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func setPgMemberFee(t *testing.T, e *pgFeeEnv, teamID string, cents int64) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), `UPDATE teams SET member_monthly_fee_cents = $1 WHERE id = $2`, cents, teamID); err != nil {
		t.Fatalf("definir member_monthly_fee_cents: %v", err)
	}
}

func (e *pgFeeEnv) ledgerBalance(t *testing.T, teamID string) int64 {
	t.Helper()
	var sum int64
	if err := e.pool.QueryRow(context.Background(), `SELECT COALESCE(SUM(signed_amount_cents), 0) FROM ledger_entries WHERE team_id = $1`, teamID).Scan(&sum); err != nil {
		t.Fatalf("consultar saldo: %v", err)
	}
	return sum
}

func TestPgValorFixoComExternoValorVigenteEDueDateClamp(t *testing.T) {
	e := newPgFeeEnv(t)
	day31 := 31
	teamID := e.newTeam(t, "mensal", "sábado", 99999, &day31, map[string]string{
		"pres": "presidente", "treas": "tesoureira", "mem1": "membro",
	})
	setPgMemberFee(t, e, teamID, 25000)
	e.newExternal(t, teamID, "Externo Fixo", true)
	ctx := context.Background()

	_, body := e.do(t, e.handlerAt(time.Date(2027, 2, 10, 12, 0, 0, 0, time.UTC)), "GET",
		"/api/teams/"+teamID+"/monthly-fees?month=2027-02", "mem1", "")
	var res MonthlyFeesResponse
	if err := json.Unmarshal(body, &res); err != nil {
		t.Fatal(err)
	}
	if res.DueDate == nil || *res.DueDate != "2027-02-28" || res.BaseAmountCents != 25000 ||
		res.MonthlyTargetCents != 4*25000 || len(res.Fees) != 4 {
		t.Fatalf("resumo fixo/clamp incorreto: %+v", res)
	}
	var distinctAmounts int
	var sum int64
	_ = e.pool.QueryRow(ctx, `SELECT COUNT(DISTINCT amount_cents), COALESCE(SUM(amount_cents),0) FROM monthly_fees
WHERE team_id = $1 AND reference_month = '2027-02-01'`, teamID).Scan(&distinctAmounts, &sum)
	if distinctAmounts != 1 || sum != 100000 {
		t.Fatalf("esperado 25000 idêntico para membro e externo: distinct=%d sum=%d", distinctAmounts, sum)
	}

	// Novo participante após mudança do valor configurado recebe valor vigente; linhas antigas intactas.
	setPgMemberFee(t, e, teamID, 30000)
	newUID := e.newUser(t, "late")
	if _, err := e.pool.Exec(ctx, `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, 'membro')`, teamID, newUID); err != nil {
		t.Fatal(err)
	}
	_, body = e.do(t, e.handlerAt(time.Date(2027, 2, 11, 12, 0, 0, 0, time.UTC)), "GET",
		"/api/teams/"+teamID+"/monthly-fees?month=2027-02", "mem1", "")
	_ = json.Unmarshal(body, &res)
	if res.BaseAmountCents != 30000 || res.MonthlyTargetCents != 5*30000 || len(res.Fees) != 5 {
		t.Fatalf("meta/base com valor vigente incorretas: %+v", res)
	}
	var newAmt, oldMemberSum, oldExtSum int64
	_ = e.pool.QueryRow(ctx, `SELECT amount_cents FROM monthly_fees WHERE team_id=$1 AND user_id=$2 AND reference_month='2027-02-01'`, teamID, newUID).Scan(&newAmt)
	_ = e.pool.QueryRow(ctx, `SELECT COALESCE(SUM(amount_cents),0) FROM monthly_fees WHERE team_id=$1 AND reference_month='2027-02-01' AND user_id IS NOT NULL AND user_id <> $2`, teamID, newUID).Scan(&oldMemberSum)
	_ = e.pool.QueryRow(ctx, `SELECT COALESCE(SUM(amount_cents),0) FROM monthly_fees WHERE team_id=$1 AND reference_month='2027-02-01' AND external_id IS NOT NULL`, teamID).Scan(&oldExtSum)
	if newAmt != 30000 || oldMemberSum != 75000 || oldExtSum != 25000 {
		t.Fatalf("valores vigente/antigos incorretos: new=%d oldMembers=%d oldExt=%d", newAmt, oldMemberSum, oldExtSum)
	}
}

func TestPgSettleEReverseCicloCompletoIdempotenciaELogs(t *testing.T) {
	e := newPgFeeEnv(t)
	day := 10
	teamID := e.newTeam(t, "mensal", "sábado", 120000, &day, map[string]string{
		"pres": "presidente", "treas": "tesoureira", "mem1": "membro", "mem2": "membro",
	})
	setPgMemberFee(t, e, teamID, 25000)
	extID := e.newExternal(t, teamID, "Externo Ciclo", true)
	ctx := context.Background()
	h := e.handlerAt(time.Date(2027, 5, 15, 12, 0, 0, 0, time.UTC))

	base := "/api/teams/" + teamID + "/monthly-fees"
	memSettle := base + "/" + e.users["mem1"] + "/settle"
	memRev := base + "/" + e.users["mem1"] + "/reverse"

	// Settle RBAC e idempotência sem duplicar ledger nem logs.
	if st, b := e.do(t, h, "POST", memSettle, "mem2", `{"month":"2027-05"}`); st != 403 || errorCodeFromBody(t, b) != "FORBIDDEN_ROLE" {
		t.Fatalf("settle membro esperado 403 FORBIDDEN_ROLE: %d %s", st, b)
	}
	if st, b := e.do(t, h, "POST", memSettle, "pres", `{"month":"2027-05"}`); st != 200 {
		t.Fatalf("settle pres: %d %s", st, b)
	}
	var feeID, origPaymentID string
	if err := e.pool.QueryRow(ctx, `SELECT id, payment_entry_id FROM monthly_fees WHERE team_id=$1 AND user_id=$2 AND reference_month='2027-05-01'`,
		teamID, e.users["mem1"]).Scan(&feeID, &origPaymentID); err != nil || origPaymentID == "" {
		t.Fatalf("payment_entry_id não preenchido: err=%v", err)
	}
	for i := 0; i < 3; i++ {
		if st, _ := e.do(t, h, "POST", memSettle, "treas", `{"month":"2027-05"}`); st != 200 {
			t.Fatalf("settle idempotente treas retornou %d", st)
		}
	}
	var logSettle int
	_ = e.pool.QueryRow(ctx, `SELECT COUNT(*) FROM team_finance_logs WHERE team_id=$1 AND action='fee.settle'`, teamID).Scan(&logSettle)
	if e.ledgerBalance(t, teamID) != 25000 || logSettle != 1 {
		t.Fatalf("idempotência de settle falhou: saldo=%d logsSettle=%d", e.ledgerBalance(t, teamID), logSettle)
	}
	var logActor, logOld, logNew, logField string
	if err := e.pool.QueryRow(ctx, `SELECT actor_username, old_value, new_value, field FROM team_finance_logs WHERE team_id=$1 AND action='fee.settle'`, teamID).
		Scan(&logActor, &logOld, &logNew, &logField); err != nil || logActor != "pres" || logOld != "PENDING" || logNew != "PAID" || logField != "monthlyFeePayment" {
		t.Fatalf("log de settle incorreto: actor=%s old=%s new=%s field=%s err=%v", logActor, logOld, logNew, logField, err)
	}

	// 1º reverse por tesoureira: 200, JSON exato, saldo volta a 0, reverses_entry_id correto e log com actorUsername.
	st, body := e.do(t, h, "POST", memRev, "treas", `{"month":"2027-05","reason":"  Baixa equivocada  "}`)
	if st != 200 {
		t.Fatalf("1º reverse tesoureira: %d %s", st, body)
	}
	var rev ReverseResponse
	if err := json.Unmarshal(body, &rev); err != nil || rev.UserID == nil || *rev.UserID != e.users["mem1"] ||
		rev.ExternalID != nil || rev.IsExternal || rev.Status != StatusPending || rev.PaidAt != nil || rev.AmountCents != 25000 || rev.Month != "2027-05" {
		t.Fatalf("ReverseResponse membro inválido: %+v err=%v", rev, err)
	}
	if e.ledgerBalance(t, teamID) != 0 {
		t.Fatalf("saldo após estorno deveria ser 0, veio %d", e.ledgerBalance(t, teamID))
	}
	var status string
	var paidAt *time.Time
	var payEntry *string
	if err := e.pool.QueryRow(ctx, `SELECT status, paid_at, payment_entry_id FROM monthly_fees WHERE id=$1`, feeID).Scan(&status, &paidAt, &payEntry); err != nil {
		t.Fatal(err)
	}
	var revSigned int64
	var origReversed, revNote, revLogActor, revLogNote string
	if err := e.pool.QueryRow(ctx, `SELECT l.signed_amount_cents, COALESCE(l.reverses_entry_id::text,''), l.note,
    (SELECT COALESCE(l2.actor_username,'') FROM team_finance_logs l2 WHERE l2.action='fee.reverse' AND l2.team_id=$2 ORDER BY l2.created_at DESC LIMIT 1),
    (SELECT COALESCE(l2.note,'') FROM team_finance_logs l2 WHERE l2.action='fee.reverse' AND l2.team_id=$2 ORDER BY l2.created_at DESC LIMIT 1)
FROM ledger_entries l WHERE l.monthly_fee_id=$1 AND l.kind='reversal'`, feeID, teamID).
		Scan(&revSigned, &origReversed, &revNote, &revLogActor, &revLogNote); err != nil {
		t.Fatal(err)
	}
	if status != StatusPending || paidAt != nil || payEntry != nil || revSigned != -25000 || origReversed != origPaymentID ||
		revNote != "Baixa equivocada" || revLogActor != "treas" || revLogNote != "Baixa equivocada" {
		t.Fatalf("estado após reverse divergente: st=%s rev=%d orig=%s note=%q actor=%q logNote=%q", status, revSigned, origReversed, revNote, revLogActor, revLogNote)
	}

	// Duplo estorno seguido: 409 MONTHLY_FEE_NOT_PAID exato, saldo não muda.
	st, body = e.do(t, h, "POST", memRev, "pres", `{"month":"2027-05"}`)
	if st != 409 || errorCodeFromBody(t, body) != "MONTHLY_FEE_NOT_PAID" {
		t.Fatalf("duplo estorno esperado 409 MONTHLY_FEE_NOT_PAID, veio %d %s", st, body)
	}
	if e.ledgerBalance(t, teamID) != 0 {
		t.Fatal("duplo estorno alterou saldo")
	}

	// Ciclo exato settle -> reverse -> settle: re-baixa após estorno funciona (índice antigo removido) e extrato tem +A, -A, +A.
	if st, b := e.do(t, h, "POST", memSettle, "pres", `{"month":"2027-05"}`); st != 200 {
		t.Fatalf("re-baixa após estorno falhou: %d %s", st, b)
	}
	var totalRows, payRows, revRows int
	var totalSum, paySum int64
	_ = e.pool.QueryRow(ctx, `SELECT COUNT(*), COALESCE(SUM(signed_amount_cents),0),
    COUNT(*) FILTER (WHERE kind='monthly_fee_payment'), COALESCE(SUM(signed_amount_cents) FILTER (WHERE kind='monthly_fee_payment'),0),
    COUNT(*) FILTER (WHERE kind='reversal')
FROM ledger_entries WHERE monthly_fee_id=$1`, feeID).Scan(&totalRows, &totalSum, &payRows, &paySum, &revRows)
	if totalRows != 3 || totalSum != 25000 || payRows != 2 || paySum != 50000 || revRows != 1 || e.ledgerBalance(t, teamID) != 25000 {
		t.Fatalf("extrato do ciclo incorreto: total=%d sum=%d pay=%d paySum=%d rev=%d", totalRows, totalSum, payRows, paySum, revRows)
	}

	// Estorno externo: membro 403, outsider 403, presidente/tesoureira 200 e JSON isExternal=true.
	extSettle := base + "/externals/" + extID + "/settle"
	extRev := base + "/externals/" + extID + "/reverse"
	if st, _ := e.do(t, h, "POST", extSettle, "pres", `{"month":"2027-05"}`); st != 200 {
		t.Fatalf("settle externo falhou: %d", st)
	}
	if st, b := e.do(t, h, "POST", extRev, "mem2", `{"month":"2027-05"}`); st != 403 || errorCodeFromBody(t, b) != "FORBIDDEN_ROLE" {
		t.Fatalf("reverse externo membro esperado 403 FORBIDDEN_ROLE: %d %s", st, b)
	}
	if st, b := e.do(t, h, "POST", extRev, "out", `{"month":"2027-05"}`); st != 403 || errorCodeFromBody(t, b) != "FORBIDDEN" {
		t.Fatalf("reverse externo outsider esperado 403 FORBIDDEN: %d %s", st, b)
	}
	st, body = e.do(t, h, "POST", extRev, "treas", `{"month":"2027-05"}`)
	if st != 200 {
		t.Fatalf("reverse externo tesoureira falhou: %d %s", st, body)
	}
	var raw map[string]any
	_ = json.Unmarshal(body, &raw)
	if raw["userId"] != nil || raw["externalId"] != extID || raw["isExternal"] != true || raw["status"] != StatusPending || raw["paidAt"] != nil {
		t.Fatalf("JSON reverse externo inválido: %s", body)
	}
	var extRevLog, extField string
	_ = e.pool.QueryRow(ctx, `SELECT action, field FROM team_finance_logs WHERE team_id=$1 AND action='fee.reverse_external'`, teamID).Scan(&extRevLog, &extField)
	if extField != "externalMonthlyFeePayment" {
		t.Fatalf("campo do log de estorno externo incorreto: %s", extField)
	}

	// Validações 400 / 404 e fallback quando payment_entry_id é NULL (linha de mem2).
	for _, bodyStr := range []string{`{"month":"2027-13"}`, `{bad`, `{"reason":"` + strings.Repeat("x", 201) + `"}`} {
		if st, b := e.do(t, h, "POST", memRev, "pres", bodyStr); st != 400 || errorCodeFromBody(t, b) != "VALIDATION_ERROR" {
			t.Fatalf("validação %s esperado 400 VALIDATION_ERROR, veio %d %s", bodyStr, st, b)
		}
	}
	if st, b := e.do(t, h, "POST", base+"/"+e.users["mem2"]+"/reverse", "pres", `{"month":"2027-05"}`); st != 409 || errorCodeFromBody(t, b) != "MONTHLY_FEE_NOT_PAID" {
		t.Fatalf("reverse não paga esperado 409 MONTHLY_FEE_NOT_PAID, veio %d %s", st, b)
	}
}

func TestPgReverseFallbackSemPaymentEntryIDDuesETrava(t *testing.T) {
	e := newPgFeeEnv(t)
	day := 10
	teamID := e.newTeam(t, "mensal", "sábado", 120000, &day, map[string]string{
		"pres": "presidente", "treas": "tesoureira", "mem1": "membro", "mem2": "membro",
	})
	setPgMemberFee(t, e, teamID, 25000)
	ctx := context.Background()
	h := e.handlerAt(time.Date(2027, 2, 15, 12, 0, 0, 0, time.UTC))
	base := "/api/teams/" + teamID + "/monthly-fees"

	// Fallback sem payment_entry_id em mem1.
	if st, _ := e.do(t, h, "POST", base+"/"+e.users["mem1"]+"/settle", "pres", `{"month":"2027-02"}`); st != 200 {
		t.Fatal("setup settle mem1 falhou")
	}
	var feeID, origEntryID string
	_ = e.pool.QueryRow(ctx, `SELECT id, payment_entry_id FROM monthly_fees WHERE team_id=$1 AND user_id=$2 AND reference_month='2027-02-01'`, teamID, e.users["mem1"]).Scan(&feeID, &origEntryID)
	if _, err := e.pool.Exec(ctx, `UPDATE monthly_fees SET payment_entry_id = NULL WHERE id = $1`, feeID); err != nil {
		t.Fatal(err)
	}
	st, b := e.do(t, h, "POST", base+"/"+e.users["mem1"]+"/reverse", "pres", `{"month":"2027-02"}`)
	if st != 200 {
		t.Fatalf("reverse com fallback deveria dar 200: %d %s", st, b)
	}
	var reversesID string
	_ = e.pool.QueryRow(ctx, `SELECT reverses_entry_id FROM ledger_entries WHERE monthly_fee_id=$1 AND kind='reversal'`, feeID).Scan(&reversesID)
	if reversesID != origEntryID {
		t.Fatalf("fallback reverses_entry_id=%s, esperado %s", reversesID, origEntryID)
	}

	// Reverse de item nunca pago (mem2 tem fee PENDING após GET) -> 409 MONTHLY_FEE_NOT_PAID; 404 para fee inexistente.
	_, _ = e.do(t, h, "GET", base+"?month=2027-02", "pres", "")
	if st, b := e.do(t, h, "POST", base+"/"+e.users["mem2"]+"/reverse", "treas", `{"month":"2027-02"}`); st != 409 || errorCodeFromBody(t, b) != "MONTHLY_FEE_NOT_PAID" {
		t.Fatalf("reverse PENDING esperado 409 MONTHLY_FEE_NOT_PAID, veio %d %s", st, b)
	}
	if st, _ := e.do(t, h, "POST", base+"/"+e.users["mem2"]+"/reverse", "treas", `{"month":"2026-12"}`); st != 404 {
		t.Fatalf("reverse mês sem linha esperado 404, veio %d", st)
	}

	// Trava o racha: settle PENDING, settle sem linha e reverse PAID devolvem 409 TEAM_LOCKED; GET não insere novas linhas.
	if st, _ := e.do(t, h, "POST", base+"/"+e.users["mem2"]+"/settle", "treas", `{"month":"2027-02"}`); st != 200 {
		t.Fatal("setup settle mem2 antes da trava falhou")
	}
	if _, err := e.pool.Exec(ctx, `UPDATE teams SET locked_at = now() WHERE id = $1`, teamID); err != nil {
		t.Fatal(err)
	}
	newUID := e.newUser(t, "depois-trava")
	_, _ = e.pool.Exec(ctx, `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, 'membro')`, teamID, newUID)
	for i := 0; i < 3; i++ {
		st, body := e.do(t, h, "GET", base+"?month=2027-02", "pres", "")
		if st != 200 {
			t.Fatalf("GET travado retornou %d", st)
		}
		var res MonthlyFeesResponse
		_ = json.Unmarshal(body, &res)
		if len(res.Fees) != 4 {
			t.Fatalf("GET em racha travado deveria listar só as 4 linhas existentes, veio %d", len(res.Fees))
		}
	}
	// mem1 foi estornada (PENDING), mem2 está PAID, 2 novos membros sem linha.
	if st, b := e.do(t, h, "POST", base+"/"+e.users["mem1"]+"/settle", "treas", `{"month":"2027-02"}`); st != 409 || errorCodeFromBody(t, b) != "TEAM_LOCKED" {
		t.Fatalf("settle travado esperado 409 TEAM_LOCKED, veio %d %s", st, b)
	}
	if st, b := e.do(t, h, "POST", base+"/"+newUID+"/settle", "treas", `{"month":"2027-02"}`); st != 409 || errorCodeFromBody(t, b) != "TEAM_LOCKED" {
		t.Fatalf("settle novo membro travado esperado 409 TEAM_LOCKED, veio %d %s", st, b)
	}
	if st, b := e.do(t, h, "POST", base+"/"+e.users["mem2"]+"/reverse", "treas", `{"month":"2027-02"}`); st != 409 || errorCodeFromBody(t, b) != "TEAM_LOCKED" {
		t.Fatalf("reverse travado esperado 409 TEAM_LOCKED, veio %d %s", st, b)
	}
}
