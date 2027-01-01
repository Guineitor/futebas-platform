package fees

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const taskSettleExtID = "00000000-0000-0000-0000-0000000000e2"

func validTaskBody(targetID, taskKey, note string) map[string]string {
	return map[string]string{
		"month": "2027-02", "targetType": "member", "targetId": targetID, "taskKey": taskKey, "note": note,
	}
}

func TestUnitTaskSettleBaixaSemCaixaEEstornoRevertendoTarefa(t *testing.T) {
	e := newTestEnv(t)
	e.repo.teams[teamA].externals = map[string]fakeExternal{taskSettleExtID: {"Zeca", true}}
	path := "/api/teams/" + teamA + "/monthly-fees/task-settle"
	summaryPath := "/api/teams/" + teamA + "/monthly-fees?month=2027-02"

	before := decodeFees(t, e.call("GET", summaryPath, uPres, nil))
	ledgerBefore := len(e.repo.ledger)

	rec := e.call("POST", path, uTreas, validTaskBody(uMem1, "levar_bola", ""))
	if rec.Code != 200 {
		t.Fatalf("task-settle esperado 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	var raw map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	wantKeys := []string{"id", "targetType", "targetId", "targetName", "taskKey", "taskLabel", "note", "confirmedBy", "createdAt"}
	if len(raw) != len(wantKeys) {
		t.Fatalf("JSON deveria ter exatamente %d chaves, veio %s", len(wantKeys), rec.Body.String())
	}
	for _, k := range wantKeys {
		if _, ok := raw[k]; !ok {
			t.Fatalf("chave %q ausente em %s", k, rec.Body.String())
		}
	}
	var item TaskSettleItem
	_ = json.Unmarshal(rec.Body.Bytes(), &item)
	if item.TargetType != "member" || item.TargetID != uMem1 || item.TargetName != "Caio" ||
		item.TaskKey != "levar_bola" || item.TaskLabel != "Levar a bola" || item.ConfirmedBy != uTreas || item.CreatedAt.IsZero() {
		t.Fatalf("TaskSettleItem inesperado: %+v", item)
	}
	if len(e.repo.ledger) != ledgerBefore {
		t.Fatalf("baixa por tarefa não deveria gravar no ledger: antes=%d depois=%d", ledgerBefore, len(e.repo.ledger))
	}
	after := decodeFees(t, e.call("GET", summaryPath, uPres, nil))
	if after.RemainingCents != before.RemainingCents-20000 || after.PaidCents != before.PaidCents+20000 {
		t.Fatalf("remainingCents/paidCents não atualizados: antes=%+v depois=%+v", before, after)
	}
	lastLog := e.repo.logs[len(e.repo.logs)-1]
	if lastLog.action != "fee.settle_task" || lastLog.field != "monthlyFee" || lastLog.oldValue != StatusPending || lastLog.newValue != StatusPaid || lastLog.actorUsername != "Bia" {
		t.Fatalf("log fee.settle_task incorreto: %+v", lastLog)
	}

	// Reenvio/edição idempotente com fee já PAID por tarefa (payment_entry_id NULL).
	edit := validTaskBody(uMem1, "outros", "  Pintou a rede  ")
	rec = e.call("POST", path, uPres, edit)
	if rec.Code != 200 {
		t.Fatalf("reenvio por tarefa esperado 200: %d %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &item)
	if item.TaskKey != "outros" || item.TaskLabel != "Outros" || item.Note != "Pintou a rede" || len(e.repo.ledger) != ledgerBefore {
		t.Fatalf("edição idempotente de tarefa incorreta: %+v ledger=%d", item, len(e.repo.ledger))
	}
	if len(e.repo.tasks[teamA]) != 1 || e.repo.logs[len(e.repo.logs)-1].oldValue != StatusPaid {
		t.Fatalf("reenvio deveria fazer upsert mantendo 1 tarefa e log oldValue PAID")
	}

	// Estorno volta PENDING, apaga tarefa e grava fee.reverse_task sem débito.
	rev := e.call("POST", "/api/teams/"+teamA+"/monthly-fees/"+uMem1+"/reverse", uPres, `{"month":"2027-02","reason":"  Tarefa errada  "}`)
	if rev.Code != 200 {
		t.Fatalf("reverse de tarefa esperado 200: %d %s", rev.Code, rev.Body.String())
	}
	if len(e.repo.tasks[teamA]) != 0 || len(e.repo.ledger) != ledgerBefore {
		t.Fatalf("reverse deveria remover tarefa sem lançar no ledger: tasks=%d ledger=%d", len(e.repo.tasks[teamA]), len(e.repo.ledger))
	}
	lastLog = e.repo.logs[len(e.repo.logs)-1]
	if lastLog.action != "fee.reverse_task" || !strings.Contains(lastLog.note, "Tarefa errada") || lastLog.actorUsername != "Ana" {
		t.Fatalf("log fee.reverse_task incorreto: %+v", lastLog)
	}

	// Ciclo tarefa -> reverse -> Pix -> reverse -> tarefa.
	if r := e.call("POST", path, uTreas, validTaskBody(uMem1, "lavar_coletes", "")); r.Code != 200 {
		t.Fatalf("1ª tarefa falhou: %d", r.Code)
	}
	if r := e.call("POST", "/api/teams/"+teamA+"/monthly-fees/"+uMem1+"/reverse", uTreas, `{"month":"2027-02"}`); r.Code != 200 {
		t.Fatalf("reverse tarefa falhou: %d", r.Code)
	}
	if r := e.call("POST", "/api/teams/"+teamA+"/monthly-fees/"+uMem1+"/settle", uPres, `{"month":"2027-02"}`); r.Code != 200 {
		t.Fatalf("Pix após reverse falhou: %d", r.Code)
	}
	// Paga em dinheiro não pode virar tarefa.
	if r := e.call("POST", path, uPres, validTaskBody(uMem1, "levar_bola", "")); r.Code != 409 || errorCode(t, r) != "MONTHLY_FEE_ALREADY_PAID" {
		t.Fatalf("task-settle sobre Pix esperado 409 MONTHLY_FEE_ALREADY_PAID, veio %d %s", r.Code, r.Body.String())
	}
	if r := e.call("POST", "/api/teams/"+teamA+"/monthly-fees/"+uMem1+"/reverse", uPres, `{"month":"2027-02"}`); r.Code != 200 {
		t.Fatalf("reverse Pix falhou: %d", r.Code)
	}
	if r := e.call("POST", path, uPres, validTaskBody(uMem1, "sumula_caixa", "")); r.Code != 200 {
		t.Fatalf("tarefa após reverse Pix falhou: %d %s", r.Code, r.Body.String())
	}

	// Externo: baixa por tarefa e reverse por externalId.
	extBody := map[string]string{"month": "2027-02", "targetType": "external", "targetId": taskSettleExtID, "taskKey": "costurar_coletes", "note": ""}
	if r := e.call("POST", path, uPres, extBody); r.Code != 200 {
		t.Fatalf("task-settle externo falhou: %d %s", r.Code, r.Body.String())
	}
	revExt := e.call("POST", "/api/teams/"+teamA+"/monthly-fees/externals/"+taskSettleExtID+"/reverse", uPres, `{"month":"2027-02"}`)
	_, extTaskStillThere := e.repo.tasks[teamA][taskMapKey("2027-02", taskSettleExtID)]
	if revExt.Code != 200 || extTaskStillThere {
		t.Fatalf("reverse externo deveria remover tarefa do externo: %d %s", revExt.Code, revExt.Body.String())
	}
}

func TestUnitTaskSettleRBACValidacoesTravaDiariaEAlvoInvalido(t *testing.T) {
	e := newTestEnv(t)
	path := "/api/teams/" + teamA + "/monthly-fees/task-settle"

	if r := e.call("POST", path, "", validTaskBody(uMem1, "levar_bola", "")); r.Code != 401 {
		t.Fatalf("sem token esperado 401, veio %d", r.Code)
	}
	if r := e.call("POST", path, uMem2, validTaskBody(uMem1, "levar_bola", "")); r.Code != 403 || errorCode(t, r) != "FORBIDDEN_ROLE" {
		t.Fatalf("membro esperado 403 FORBIDDEN_ROLE, veio %d", r.Code)
	}
	if r := e.call("POST", path, uOut, validTaskBody(uMem1, "levar_bola", "")); r.Code != 403 || errorCode(t, r) != "FORBIDDEN" {
		t.Fatalf("outsider esperado 403 FORBIDDEN, veio %d", r.Code)
	}
	for _, tc := range []struct {
		body  any
		code  int
		errCD string
	}{
		{"{bad", 400, "VALIDATION_ERROR"},
		{map[string]string{"month": "2027-2", "targetType": "member", "targetId": uMem1, "taskKey": "levar_bola"}, 400, "VALIDATION_ERROR"},
		{map[string]string{"month": "2027-13", "targetType": "member", "targetId": uMem1, "taskKey": "levar_bola"}, 400, "VALIDATION_ERROR"},
		{map[string]string{"targetType": "member", "targetId": uMem1, "taskKey": "levar_bola"}, 400, "VALIDATION_ERROR"},
		{validTaskBody(uMem1, "tarefa_inexistente", ""), 400, "VALIDATION_ERROR"},
		{validTaskBody(uMem1, "outros", " ab "), 400, "VALIDATION_ERROR"},
		{validTaskBody(uMem1, "outros", ""), 400, "VALIDATION_ERROR"},
		{validTaskBody(uMem1, "levar_bola", strings.Repeat("ç", 201)), 400, "VALIDATION_ERROR"},
		{map[string]string{"month": "2027-02", "targetType": "convidado", "targetId": uMem1, "taskKey": "levar_bola"}, 400, "VALIDATION_ERROR"},
		{validTaskBody(uOut, "levar_bola", ""), 422, "TARGET_NOT_IN_TEAM"},
		{validTaskBody("nao-uuid", "levar_bola", ""), 422, "TARGET_NOT_IN_TEAM"},
		{validTaskBody("00000000-0000-0000-0000-0000000000ee", "levar_bola", ""), 422, "TARGET_NOT_IN_TEAM"},
	} {
		r := e.call("POST", path, uPres, tc.body)
		if r.Code != tc.code || errorCode(t, r) != tc.errCD {
			t.Fatalf("body %v esperado %d %s, veio %d %s", tc.body, tc.code, tc.errCD, r.Code, r.Body.String())
		}
	}

	now := time.Date(2027, 2, 20, 0, 0, 0, 0, time.UTC)
	e.repo.teams[teamA].lockedAt = &now
	if r := e.call("POST", path, uPres, validTaskBody(uMem1, "levar_bola", "")); r.Code != 409 || errorCode(t, r) != "TEAM_LOCKED" {
		t.Fatalf("travado esperado 409 TEAM_LOCKED, veio %d %s", r.Code, r.Body.String())
	}
	e.repo.teams[teamA].lockedAt = nil

	e.repo.teams["daily"] = &fakeTeam{frequency: "diaria", rent: 20000, weekday: "sábado",
		members: map[string]fakeMember{uTreas: {"Bia", "tesoureira"}, uMem1: {"Caio", "membro"}}}
	ledgerBefore := len(e.repo.ledger)
	dailyPath := "/api/teams/daily/monthly-fees/task-settle"
	if r := e.call("POST", dailyPath, uTreas, validTaskBody(uMem1, "levar_bola", "")); r.Code != 400 || errorCode(t, r) != "VALIDATION_ERROR" {
		t.Fatalf("task-settle em diária esperado 400 VALIDATION_ERROR, veio %d %s", r.Code, r.Body.String())
	}
	if len(e.repo.fees["daily"]) != 0 || len(e.repo.tasks["daily"]) != 0 || len(e.repo.ledger) != ledgerBefore {
		t.Fatalf("task-settle em diária gerou efeito colateral: %+v", e.repo.fees["daily"])
	}
}

func TestPgTaskSettleEEstornoSemCaixaCicloComPixELogs(t *testing.T) {
	e := newPgFeeEnv(t)
	day := 10
	teamID := e.newTeam(t, "mensal", "sábado", 120000, &day, map[string]string{
		"pres": "presidente", "treas": "tesoureira", "mem1": "membro", "mem2": "membro",
	})
	setPgMemberFee(t, e, teamID, 25000)
	ctx := context.Background()
	h := e.handlerAt(time.Date(2027, 5, 15, 12, 0, 0, 0, time.UTC))

	base := "/api/teams/" + teamID + "/monthly-fees"
	tsPath := base + "/task-settle"
	mem1 := e.users["mem1"]
	taskBody := func(key, note string) string {
		b, _ := json.Marshal(map[string]string{"month": "2027-05", "targetType": "member", "targetId": mem1, "taskKey": key, "note": note})
		return string(b)
	}

	balBefore := e.ledgerBalance(t, teamID)
	_, sumBody := e.do(t, h, "GET", base+"?month=2027-05", "pres", "")
	var sumBefore MonthlyFeesResponse
	_ = json.Unmarshal(sumBody, &sumBefore)

	// 1) task-settle: PAID com payment_entry_id NULL, sem ledger, summary cai, log fee.settle_task.
	st, b := e.do(t, h, "POST", tsPath, "pres", taskBody("levar_bola", "  "))
	if st != 200 {
		t.Fatalf("task-settle esperado 200: %d %s", st, b)
	}
	var item TaskSettleItem
	if err := json.Unmarshal(b, &item); err != nil || item.ID == "" || item.TargetID != mem1 || item.TargetType != "member" ||
		item.TaskKey != "levar_bola" || item.TaskLabel != "Levar a bola" || item.TargetName != "mem1" || item.ConfirmedBy != e.users["pres"] {
		t.Fatalf("item task-settle inválido: %+v err=%v", item, err)
	}
	var raw map[string]any
	_ = json.Unmarshal(b, &raw)
	if len(raw) != 9 || raw["createdAt"] == nil {
		t.Fatalf("shape PaymentTaskItem incorreto: %s", b)
	}
	var feeStatus string
	var payEntry *string
	var feeID string
	if err := e.pool.QueryRow(ctx, `SELECT id, status, payment_entry_id FROM monthly_fees WHERE team_id=$1 AND user_id=$2 AND reference_month='2027-05-01'`,
		teamID, mem1).Scan(&feeID, &feeStatus, &payEntry); err != nil || feeStatus != StatusPaid || payEntry != nil {
		t.Fatalf("monthly_fee após task-settle: status=%s payEntry=%v err=%v", feeStatus, payEntry, err)
	}
	if got := e.ledgerBalance(t, teamID); got != balBefore {
		t.Fatalf("saldo do Caixa mudou após task-settle: antes=%d depois=%d", balBefore, got)
	}
	_, sumBody = e.do(t, h, "GET", base+"?month=2027-05", "pres", "")
	var sumAfter MonthlyFeesResponse
	_ = json.Unmarshal(sumBody, &sumAfter)
	if sumAfter.RemainingCents != sumBefore.RemainingCents-25000 || sumAfter.PaidCents != sumBefore.PaidCents+25000 {
		t.Fatalf("summary após task-settle não reduziu remaining: antes=%+v depois=%+v", sumBefore, sumAfter)
	}
	var action, field, oldVal, newVal, monthRef, actorName string
	if err := e.pool.QueryRow(ctx, `SELECT action, field, old_value, new_value, reference_month, actor_username FROM team_finance_logs WHERE team_id=$1 AND action='fee.settle_task'`, teamID).
		Scan(&action, &field, &oldVal, &newVal, &monthRef, &actorName); err != nil || field != "monthlyFee" || oldVal != "PENDING" || newVal != "PAID" || monthRef != "2027-05" || actorName != "pres" {
		t.Fatalf("log fee.settle_task divergente: field=%s old=%s new=%s month=%s actor=%s err=%v", field, oldVal, newVal, monthRef, actorName, err)
	}

	// 2) Reenvio idempotente/edição de tarefa em fee PAID por tarefa.
	st, b = e.do(t, h, "POST", tsPath, "treas", taskBody("outros", "Organizou amistoso"))
	if st != 200 {
		t.Fatalf("edição task-settle esperado 200: %d %s", st, b)
	}
	var taskCount int
	_ = e.pool.QueryRow(ctx, `SELECT COUNT(*) FROM payment_task_settlements WHERE team_id=$1 AND reference_month='2027-05-01' AND game_id IS NULL`, teamID).Scan(&taskCount)
	if taskCount != 1 || e.ledgerBalance(t, teamID) != balBefore {
		t.Fatalf("upsert deveria manter 1 tarefa e saldo inalterado: count=%d saldo=%d", taskCount, e.ledgerBalance(t, teamID))
	}

	// 3) Estorno por tarefa: PENDING, apaga tarefa, sem débito no ledger, 2 tipos de log presentes (append-only).
	st, b = e.do(t, h, "POST", base+"/"+mem1+"/reverse", "treas", `{"month":"2027-05","reason":"Baixa de tarefa errada"}`)
	if st != 200 {
		t.Fatalf("reverse task esperado 200: %d %s", st, b)
	}
	var rev ReverseResponse
	_ = json.Unmarshal(b, &rev)
	if rev.Status != StatusPending || rev.PaidAt != nil || rev.AmountCents != 25000 {
		t.Fatalf("ReverseResponse inválido: %+v", rev)
	}
	_ = e.pool.QueryRow(ctx, `SELECT COUNT(*) FROM payment_task_settlements WHERE team_id=$1 AND reference_month='2027-05-01' AND game_id IS NULL`, teamID).Scan(&taskCount)
	if taskCount != 0 || e.ledgerBalance(t, teamID) != balBefore {
		t.Fatalf("reverse deveria apagar tarefa sem alterar saldo: tasks=%d saldo=%d", taskCount, e.ledgerBalance(t, teamID))
	}
	var revTaskCount int
	var revNote, revActor string
	if err := e.pool.QueryRow(ctx, `SELECT COUNT(*), MAX(note), MAX(actor_username) FROM team_finance_logs WHERE team_id=$1 AND action='fee.reverse_task'`, teamID).
		Scan(&revTaskCount, &revNote, &revActor); err != nil || revTaskCount != 1 || !strings.Contains(revNote, "Baixa de tarefa errada") || revActor != "treas" {
		t.Fatalf("log fee.reverse_task inválido: count=%d note=%q actor=%q err=%v", revTaskCount, revNote, revActor, err)
	}
	var settleTaskLogs int
	_ = e.pool.QueryRow(ctx, `SELECT COUNT(*) FROM team_finance_logs WHERE team_id=$1 AND action='fee.settle_task'`, teamID).Scan(&settleTaskLogs)
	if settleTaskLogs != 2 {
		t.Fatalf("histórico append-only deveria preservar 2 logs fee.settle_task, veio %d", settleTaskLogs)
	}
	// Duplo estorno retorna 409.
	if st, _ = e.do(t, h, "POST", base+"/"+mem1+"/reverse", "pres", `{"month":"2027-05"}`); st != 409 {
		t.Fatalf("duplo estorno esperado 409, veio %d", st)
	}

	// 4) Ciclos: tarefa -> reverse -> Pix; Pix -> reverse -> tarefa -> reverse.
	if st, _ = e.do(t, h, "POST", tsPath, "pres", taskBody("levar_bola", "")); st != 200 {
		t.Fatal("tarefa pós-ciclo falhou")
	}
	if st, _ = e.do(t, h, "POST", base+"/"+mem1+"/reverse", "pres", `{"month":"2027-05"}`); st != 200 {
		t.Fatal("reverse pós-tarefa falhou")
	}
	if st, _ = e.do(t, h, "POST", base+"/"+mem1+"/settle", "pres", `{"month":"2027-05"}`); st != 200 {
		t.Fatal("Pix após tarefa+reverse falhou")
	}
	if st, b = e.do(t, h, "POST", tsPath, "pres", taskBody("levar_bola", "")); st != 409 || errorCodeFromBody(t, b) != "MONTHLY_FEE_ALREADY_PAID" {
		t.Fatalf("Pix paga não pode virar tarefa: %d %s", st, b)
	}
	if st, _ = e.do(t, h, "POST", base+"/"+mem1+"/reverse", "pres", `{"month":"2027-05"}`); st != 200 {
		t.Fatal("reverse Pix falhou")
	}
	if st, _ = e.do(t, h, "POST", tsPath, "pres", taskBody("levar_bola", "")); st != 200 {
		t.Fatal("tarefa após Pix+reverse falhou")
	}
	if st, b = e.do(t, h, "POST", base+"/"+mem1+"/reverse", "pres", `{"month":"2027-05"}`); st != 200 {
		t.Fatalf("reverse da tarefa após ciclo Pix->reverse->tarefa falhou: %d %s", st, b)
	}
	if e.ledgerBalance(t, teamID) != balBefore {
		t.Fatalf("saldo final deveria voltar ao inicial %d, veio %d", balBefore, e.ledgerBalance(t, teamID))
	}
}

func TestPgTaskSettleExternoResidualRBACDiariaEValidacoes(t *testing.T) {
	e := newPgFeeEnv(t)
	day := 10
	teamID := e.newTeam(t, "mensal", "sábado", 120000, &day, map[string]string{
		"pres": "presidente", "treas": "tesoureira", "mem1": "membro", "mem2": "membro",
	})
	setPgMemberFee(t, e, teamID, 25000)
	extID := e.newExternal(t, teamID, "Externo Tarefa", true)
	ctx := context.Background()
	h := e.handlerAt(time.Date(2027, 5, 15, 12, 0, 0, 0, time.UTC))
	base := "/api/teams/" + teamID + "/monthly-fees"
	tsPath := base + "/task-settle"

	// Externo: task-settle + reverse remove tarefa e volta PENDING.
	extBody := `{"month":"2027-05","targetType":"external","targetId":"` + extID + `","taskKey":"lavar_coletes","note":""}`
	if st, b := e.do(t, h, "POST", tsPath, "treas", extBody); st != 200 {
		t.Fatalf("task-settle externo: %d %s", st, b)
	}
	st, b := e.do(t, h, "POST", base+"/externals/"+extID+"/reverse", "treas", `{"month":"2027-05","reason":"Erro externo"}`)
	if st != 200 {
		t.Fatalf("reverse externo de tarefa: %d %s", st, b)
	}
	var cnt int
	_ = e.pool.QueryRow(ctx, `SELECT COUNT(*) FROM payment_task_settlements WHERE team_id=$1 AND target_external_id=$2`, teamID, extID).Scan(&cnt)
	if cnt != 0 {
		t.Fatalf("reverse externo deveria remover tarefa, count=%d", cnt)
	}

	// PAID financeiro com tarefa residual: reverse gera reversal negativo e remove tarefa.
	mem2 := e.users["mem2"]
	if st, _ = e.do(t, h, "POST", base+"/"+mem2+"/settle", "pres", `{"month":"2027-05"}`); st != 200 {
		t.Fatal("setup settle Pix mem2 falhou")
	}
	balPix := e.ledgerBalance(t, teamID)
	var fee2ID string
	_ = e.pool.QueryRow(ctx, `SELECT id FROM monthly_fees WHERE team_id=$1 AND user_id=$2 AND reference_month='2027-05-01'`, teamID, mem2).Scan(&fee2ID)
	if _, err := e.pool.Exec(ctx, `INSERT INTO payment_task_settlements
(team_id, reference_month, target_user_id, task_key, task_label, note, confirmed_by)
VALUES ($1, '2027-05-01', $2, 'levar_bola', 'Levar a bola', '', $3)`, teamID, mem2, e.users["pres"]); err != nil {
		t.Fatal(err)
	}
	if st, b = e.do(t, h, "POST", base+"/"+mem2+"/reverse", "pres", `{"month":"2027-05"}`); st != 200 {
		t.Fatalf("reverse com tarefa residual falhou: %d %s", st, b)
	}
	if e.ledgerBalance(t, teamID) != balPix-25000 {
		t.Fatalf("reverse financeiro com residual deveria lançar -25000: antes=%d depois=%d", balPix, e.ledgerBalance(t, teamID))
	}
	_ = e.pool.QueryRow(ctx, `SELECT COUNT(*) FROM payment_task_settlements WHERE team_id=$1 AND target_user_id=$2`, teamID, mem2).Scan(&cnt)
	if cnt != 0 {
		t.Fatal("tarefa residual deveria ser removida no reverse financeiro")
	}

	// PAID sem payment_entry_id, sem entrada vigente e sem tarefa -> 409 ALREADY_REVERSED legado.
	if _, err := e.pool.Exec(ctx, `UPDATE monthly_fees SET status='PAID', paid_at=now(), payment_entry_id=NULL WHERE id=$1`, fee2ID); err != nil {
		t.Fatal(err)
	}
	if st, b = e.do(t, h, "POST", base+"/"+mem2+"/reverse", "pres", `{"month":"2027-05"}`); st != 409 || errorCodeFromBody(t, b) != "ALREADY_REVERSED" {
		t.Fatalf("esperado 409 ALREADY_REVERSED: %d %s", st, b)
	}
	// Para isolar ALREADY_REVERSED puro (sem reversals anteriores): insere fee PENDING, paga manual sem ledger.
	var feeManual string
	err := e.pool.QueryRow(ctx, `INSERT INTO monthly_fees (team_id, reference_month, user_id, amount_cents, status, paid_at)
VALUES ($1, '2027-06-01', $2, 25000, 'PAID', now()) RETURNING id`, teamID, e.users["mem1"]).Scan(&feeManual)
	if err != nil {
		t.Fatal(err)
	}
	if st, b = e.do(t, h, "POST", base+"/"+e.users["mem1"]+"/reverse", "pres", `{"month":"2027-06"}`); st != 409 || errorCodeFromBody(t, b) != "ALREADY_REVERSED" {
		t.Fatalf("PAID sem ledger e sem tarefa esperado 409 ALREADY_REVERSED: %d %s", st, b)
	}

	// RBAC e validações em Postgres real.
	mem1Body := `{"month":"2027-05","targetType":"member","targetId":"` + e.users["mem1"] + `","taskKey":"levar_bola"}`
	if st, b = e.do(t, h, "POST", tsPath, "mem1", mem1Body); st != 403 || errorCodeFromBody(t, b) != "FORBIDDEN_ROLE" {
		t.Fatalf("membro em PG esperado 403 FORBIDDEN_ROLE: %d %s", st, b)
	}
	if st, _ = e.do(t, h, "POST", tsPath, "out", mem1Body); st != 403 {
		t.Fatalf("outsider em PG esperado 403, veio %d", st)
	}
	if st, b = e.do(t, h, "POST", tsPath, "pres", `{"month":"2027-05","targetType":"member","targetId":"`+e.users["out"]+`","taskKey":"levar_bola"}`); st != 422 || errorCodeFromBody(t, b) != "TARGET_NOT_IN_TEAM" {
		t.Fatalf("alvo de outro time esperado 422 TARGET_NOT_IN_TEAM: %d %s", st, b)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE teams SET locked_at=now() WHERE id=$1`, teamID); err != nil {
		t.Fatal(err)
	}
	if st, b = e.do(t, h, "POST", tsPath, "pres", mem1Body); st != 409 || errorCodeFromBody(t, b) != "TEAM_LOCKED" {
		t.Fatalf("locked esperado 409 TEAM_LOCKED: %d %s", st, b)
	}

	// Diária: task-settle 400 sem tocar mensalidades, overlay legado ou charges; reverse diário inalterado (404).
	dailyID := e.newTeam(t, "diaria", "sábado", 40000, nil, map[string]string{"pres": "presidente", "mem1": "membro"})
	if _, err := e.pool.Exec(ctx, `INSERT INTO payment_task_settlements (team_id, reference_month, target_user_id, task_key, task_label, confirmed_by)
VALUES ($1, '2027-05-01', $2, 'levar_bola', 'Levar a bola', $3)`, dailyID, e.users["mem1"], e.users["pres"]); err != nil {
		t.Fatal(err)
	}
	dailyTS := `{"month":"2027-05","targetType":"member","targetId":"` + e.users["mem1"] + `","taskKey":"levar_bola"}`
	st, b = e.do(t, h, "POST", "/api/teams/"+dailyID+"/monthly-fees/task-settle", "pres", dailyTS)
	if st != 400 || errorCodeFromBody(t, b) != "VALIDATION_ERROR" {
		t.Fatalf("task-settle em diária esperado 400 VALIDATION_ERROR: %d %s", st, b)
	}
	var mfDaily, overlayDaily int
	_ = e.pool.QueryRow(ctx, `SELECT COUNT(*) FROM monthly_fees WHERE team_id=$1`, dailyID).Scan(&mfDaily)
	_ = e.pool.QueryRow(ctx, `SELECT COUNT(*) FROM payment_task_settlements WHERE team_id=$1`, dailyID).Scan(&overlayDaily)
	if mfDaily != 0 || overlayDaily != 1 {
		t.Fatalf("diária sofreu efeito indevido: monthly_fees=%d overlay=%d", mfDaily, overlayDaily)
	}
}
