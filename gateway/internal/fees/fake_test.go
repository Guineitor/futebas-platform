package fees

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"
)

type fakeMember struct {
	name string
	role string
}

type fakeExternal struct {
	nickname string
	active   bool
}

type fakeTeam struct {
	frequency        string
	rent             int64
	memberMonthlyFee *int64
	dueDay           *int
	weekday          string
	lockedAt         *time.Time
	members          map[string]fakeMember
	externals        map[string]fakeExternal
}

type fakeFee struct {
	amount         int64
	status         string
	paidAt         *time.Time
	paidBy         string
	paymentEntryID string
	external       bool
	storedName     string
}

type fakeLedgerEntry struct {
	id         string
	teamID     string
	feeKey     string
	kind       string
	amount     int64
	note       string
	reversesID string
}

type fakeFinanceLog struct {
	teamID        string
	actorUsername string
	action        string
	field         string
	oldValue      string
	newValue      string
	month         string
	note          string
}

type fakeTask struct {
	id          string
	targetType  string
	targetID    string
	targetName  string
	taskKey     string
	taskLabel   string
	note        string
	confirmedBy string
	createdAt   time.Time
}

type fakeRepo struct {
	mu        sync.Mutex
	teams     map[string]*fakeTeam
	fees      map[string]map[string]map[string]*fakeFee
	tasks     map[string]map[string]*fakeTask
	ledger    []fakeLedgerEntry
	logs      []fakeFinanceLog
	userNames map[string]string
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		teams:     map[string]*fakeTeam{},
		fees:      map[string]map[string]map[string]*fakeFee{},
		tasks:     map[string]map[string]*fakeTask{},
		userNames: map[string]string{},
	}
}

func taskMapKey(month, targetID string) string { return month + "/" + targetID }

func int64Ptr(v int64) *int64 { return &v }

func (r *fakeRepo) MemberRole(_ context.Context, teamID, userID string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.teams[teamID]
	if !ok {
		return "", nil
	}
	return t.members[userID].role, nil
}

func (r *fakeRepo) monthFeesLocked(teamID, month string) map[string]*fakeFee {
	if r.fees[teamID] == nil {
		r.fees[teamID] = map[string]map[string]*fakeFee{}
	}
	if r.fees[teamID][month] == nil {
		r.fees[teamID][month] = map[string]*fakeFee{}
	}
	return r.fees[teamID][month]
}

func fakeParticipants(t *fakeTeam) []participant {
	ids := make([]string, 0, len(t.members))
	for id := range t.members {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	parts := make([]participant, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, participant{id: id})
	}
	extIDs := make([]string, 0, len(t.externals))
	for id, ext := range t.externals {
		if ext.active {
			extIDs = append(extIDs, id)
		}
	}
	sort.Strings(extIDs)
	for _, id := range extIDs {
		parts = append(parts, participant{id: id, isExternal: true})
	}
	return parts
}

func ensureFakeFees(t *fakeTeam, monthFees map[string]*fakeFee, target int64) {
	parts := fakeParticipants(t)
	n := len(parts)
	if n == 0 || (t.memberMonthlyFee == nil && target <= 0) {
		return
	}
	base, rem := target/int64(n), target%int64(n)
	initial := len(monthFees) == 0
	for i, p := range parts {
		if _, ok := monthFees[p.id]; ok {
			continue
		}
		amount := base
		if t.memberMonthlyFee != nil && *t.memberMonthlyFee > 0 {
			amount = *t.memberMonthlyFee
		} else if initial && int64(i) < rem {
			amount++
		}
		name := t.members[p.id].name
		if p.isExternal {
			name = t.externals[p.id].nickname
		}
		monthFees[p.id] = &fakeFee{amount: amount, status: StatusPending, external: p.isExternal, storedName: name}
	}
}

func dueDateFor(cfg *fakeTeam, ref time.Time) *string {
	if cfg.frequency != "mensal" {
		return nil
	}
	return monthDueDate(ref, cfg.dueDay)
}

func fakeFeeItem(cfg *fakeTeam, key string, f *fakeFee) FeeItem {
	item := FeeItem{AmountCents: f.amount, Status: f.status, PaidAt: f.paidAt}
	_, stillExternal := cfg.externals[key]
	if f.external || stillExternal {
		id, name := key, f.storedName
		if ext, ok := cfg.externals[key]; ok {
			name = ext.nickname
		}
		item.ExternalID, item.IsExternal, item.Name = &id, true, name
		return item
	}
	id, name, role := key, f.storedName, "membro"
	if m, ok := cfg.members[key]; ok {
		name, role = m.name, m.role
	}
	item.UserID, item.Name, item.Role = &id, name, &role
	return item
}

func (r *fakeRepo) MonthlySummary(_ context.Context, teamID string, ref time.Time) (*MonthlyFeesResponse, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cfg, ok := r.teams[teamID]
	if !ok {
		return nil, domainError(404, "NOT_FOUND", "Racha não encontrado.")
	}
	month := ref.Format("2006-01")
	res := &MonthlyFeesResponse{
		Month: month, PaymentFrequency: cfg.frequency, DueDay: cfg.dueDay,
		DueDate: dueDateFor(cfg, ref), Fees: make([]FeeItem, 0),
	}
	fixedFee := cfg.memberMonthlyFee != nil && *cfg.memberMonthlyFee > 0
	if cfg.frequency != "mensal" || (!fixedFee && cfg.rent <= 0) {
		return res, nil
	}
	monthFees := r.monthFeesLocked(teamID, month)
	if cfg.lockedAt == nil {
		ensureFakeFees(cfg, monthFees, cfg.rent)
	}
	for key, f := range monthFees {
		res.Fees = append(res.Fees, fakeFeeItem(cfg, key, f))
		if f.status == StatusPaid {
			res.PaidCents += f.amount
		}
	}
	sort.Slice(res.Fees, func(i, j int) bool {
		if res.Fees[i].Name != res.Fees[j].Name {
			return res.Fees[i].Name < res.Fees[j].Name
		}
		return itemSortID(res.Fees[i]) < itemSortID(res.Fees[j])
	})
	n := len(fakeParticipants(cfg))
	if fixedFee {
		res.BaseAmountCents = *cfg.memberMonthlyFee
		res.MonthlyTargetCents = int64(n) * *cfg.memberMonthlyFee
	} else if n > 0 {
		res.MonthlyTargetCents = cfg.rent
		res.BaseAmountCents = cfg.rent / int64(n)
	}
	res.RemainingCents = max(0, res.MonthlyTargetCents-res.PaidCents)
	return res, nil
}

func itemSortID(f FeeItem) string {
	if f.IsExternal {
		return *f.ExternalID
	}
	return *f.UserID
}

func (r *fakeRepo) actorUsernameLocked(teamID, actorID string) string {
	if name, ok := r.userNames[actorID]; ok && name != "" {
		return name
	}
	if m, ok := r.teams[teamID].members[actorID]; ok && m.name != "" {
		return m.name
	}
	return actorID + "@test.local"
}

func (r *fakeRepo) settleFake(teamID, targetID, actorID string, ref time.Time, paidAt time.Time, isExternal bool) (int64, string, error) {
	cfg, ok := r.teams[teamID]
	if !ok {
		return 0, "", feeNotFoundError()
	}
	name := cfg.members[targetID].name
	if isExternal {
		ext, exists := cfg.externals[targetID]
		if !exists || !ext.active {
			return 0, "", feeNotFoundError()
		}
		name = ext.nickname
	} else if _, member := cfg.members[targetID]; !member {
		return 0, "", feeNotFoundError()
	}
	if cfg.frequency != "mensal" || (cfg.memberMonthlyFee == nil && cfg.rent <= 0) {
		return 0, "", feeNotFoundError()
	}
	month := ref.Format("2006-01")
	monthFees := r.monthFeesLocked(teamID, month)
	if cfg.lockedAt == nil {
		ensureFakeFees(cfg, monthFees, cfg.rent)
	}
	f, ok := monthFees[targetID]
	if !ok {
		if cfg.lockedAt != nil {
			return 0, "", domainError(409, "TEAM_LOCKED", "Racha travado.")
		}
		return 0, "", feeNotFoundError()
	}
	if f.status != StatusPaid {
		if cfg.lockedAt != nil {
			return 0, "", domainError(409, "TEAM_LOCKED", "Racha travado.")
		}
		t := paidAt
		f.status, f.paidAt, f.paidBy = StatusPaid, &t, actorID
		entryID := fmt.Sprintf("entry-%d", len(r.ledger)+1)
		f.paymentEntryID = entryID
		action, _, field := feeFieldAndActions(isExternal)
		r.ledger = append(r.ledger, fakeLedgerEntry{id: entryID, teamID: teamID, feeKey: targetID, kind: "monthly_fee_payment", amount: f.amount, note: "Baixa de mensalidade"})
		r.logs = append(r.logs, fakeFinanceLog{teamID: teamID, actorUsername: r.actorUsernameLocked(teamID, actorID), action: action, field: field,
			oldValue: StatusPending, newValue: StatusPaid, month: month, note: "Baixa mensalidade de " + name})
	}
	return f.amount, f.status, nil
}

func (r *fakeRepo) Settle(_ context.Context, teamID, targetUserID, actorUserID string, ref time.Time, paidAt time.Time) (*SettleResponse, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	amount, status, err := r.settleFake(teamID, targetUserID, actorUserID, ref, paidAt, false)
	if err != nil {
		return nil, err
	}
	f := r.fees[teamID][ref.Format("2006-01")][targetUserID]
	return &SettleResponse{UserID: targetUserID, Month: ref.Format("2006-01"), AmountCents: amount, Status: status, PaidAt: *f.paidAt}, nil
}

func (r *fakeRepo) SettleExternal(_ context.Context, teamID, externalID, actorUserID string, ref time.Time, paidAt time.Time) (*ExternalSettleResponse, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	amount, status, err := r.settleFake(teamID, externalID, actorUserID, ref, paidAt, true)
	if err != nil {
		return nil, err
	}
	f := r.fees[teamID][ref.Format("2006-01")][externalID]
	return &ExternalSettleResponse{ExternalID: externalID, Month: ref.Format("2006-01"), AmountCents: amount, Status: status, PaidAt: *f.paidAt}, nil
}

func (r *fakeRepo) SettleTask(_ context.Context, teamID, actorUserID string, in TaskSettleInput, ref time.Time, paidAt time.Time) (*TaskSettleItem, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cfg, ok := r.teams[teamID]
	if !ok {
		return nil, domainError(404, "NOT_FOUND", "Racha não encontrado.")
	}
	if cfg.lockedAt != nil {
		return nil, domainError(409, "TEAM_LOCKED", "Racha encerrado não permite alterações.")
	}
	if cfg.frequency != "mensal" {
		return nil, domainError(400, "VALIDATION_ERROR", "Baixa por tarefa mensal exige racha com frequência mensal.")
	}
	isExternal := in.TargetType == "external"
	targetName := cfg.members[in.TargetID].name
	if isExternal {
		ext, exists := cfg.externals[in.TargetID]
		if !exists || !ext.active {
			return nil, domainError(422, "TARGET_NOT_IN_TEAM", "O alvo não pertence a este time.")
		}
		targetName = ext.nickname
	} else if _, exists := cfg.members[in.TargetID]; !exists {
		return nil, domainError(422, "TARGET_NOT_IN_TEAM", "O alvo não pertence a este time.")
	}
	month := ref.Format("2006-01")
	monthFees := r.monthFeesLocked(teamID, month)
	ensureFakeFees(cfg, monthFees, cfg.rent)
	f, ok := monthFees[in.TargetID]
	if !ok {
		return nil, feeNotFoundError()
	}
	if f.status == StatusPaid && f.paymentEntryID != "" {
		return nil, domainError(409, "MONTHLY_FEE_ALREADY_PAID", "Mensalidade já paga em dinheiro.")
	}
	oldStatus := f.status
	t := paidAt
	f.status, f.paidAt, f.paidBy, f.paymentEntryID = StatusPaid, &t, actorUserID, ""
	if r.tasks[teamID] == nil {
		r.tasks[teamID] = map[string]*fakeTask{}
	}
	key := taskMapKey(month, in.TargetID)
	task, exists := r.tasks[teamID][key]
	if !exists {
		task = &fakeTask{id: fmt.Sprintf("task-%d", len(r.tasks[teamID])+1), createdAt: paidAt}
		r.tasks[teamID][key] = task
	}
	task.targetType, task.targetID, task.targetName = in.TargetType, in.TargetID, targetName
	task.taskKey, task.taskLabel, task.note, task.confirmedBy = in.TaskKey, taskLabels[in.TaskKey], in.Note, actorUserID
	logNote := task.taskLabel
	if in.Note != "" {
		logNote += ": " + in.Note
	}
	r.logs = append(r.logs, fakeFinanceLog{teamID: teamID, actorUsername: r.actorUsernameLocked(teamID, actorUserID), action: "fee.settle_task", field: "monthlyFee",
		oldValue: oldStatus, newValue: StatusPaid, month: month, note: logNote})
	return &TaskSettleItem{ID: task.id, TargetType: task.targetType, TargetID: task.targetID, TargetName: task.targetName,
		TaskKey: task.taskKey, TaskLabel: task.taskLabel, Note: task.note, ConfirmedBy: task.confirmedBy, CreatedAt: task.createdAt}, nil
}

func (r *fakeRepo) reverseFake(teamID, targetID, actorID string, ref time.Time, reason string, isExternal bool) (*ReverseResponse, error) {
	cfg, ok := r.teams[teamID]
	if !ok {
		return nil, feeNotFoundError()
	}
	if cfg.lockedAt != nil {
		return nil, domainError(409, "TEAM_LOCKED", "Racha travado.")
	}
	month := ref.Format("2006-01")
	f, ok := r.fees[teamID][month][targetID]
	if !ok {
		return nil, feeNotFoundError()
	}
	if f.status != StatusPaid {
		return nil, domainError(409, "MONTHLY_FEE_NOT_PAID", "Mensalidade ainda não está paga.")
	}
	origActive := f.paymentEntryID != ""
	_, taskExists := r.tasks[teamID][taskMapKey(month, targetID)]
	if !origActive && !taskExists {
		return nil, domainError(409, "ALREADY_REVERSED", "Lançamento original não encontrado para estorno.")
	}
	note := effectiveReverseReason(reason)
	if origActive {
		r.ledger = append(r.ledger, fakeLedgerEntry{
			id: fmt.Sprintf("entry-%d", len(r.ledger)+1), teamID: teamID, feeKey: targetID,
			kind: "reversal", amount: -f.amount, note: note, reversesID: f.paymentEntryID,
		})
	}
	f.status, f.paidAt, f.paidBy, f.paymentEntryID = StatusPending, nil, "", ""
	delete(r.tasks[teamID], taskMapKey(month, targetID))
	_, actionReverse, field := feeFieldAndActions(isExternal)
	if !origActive {
		actionReverse = "fee.reverse_task"
		note += " (reversão de baixa por tarefa)"
	}
	r.logs = append(r.logs, fakeFinanceLog{teamID: teamID, actorUsername: r.actorUsernameLocked(teamID, actorID), action: actionReverse, field: field,
		oldValue: StatusPaid, newValue: StatusPending, month: month, note: note})
	out := &ReverseResponse{IsExternal: isExternal, Month: month, AmountCents: f.amount, Status: StatusPending}
	if isExternal {
		out.ExternalID = &targetID
	} else {
		out.UserID = &targetID
	}
	return out, nil
}

func (r *fakeRepo) Reverse(_ context.Context, teamID, targetUserID, actorUserID string, refMonth time.Time, reason string, _ time.Time) (*ReverseResponse, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.reverseFake(teamID, targetUserID, actorUserID, refMonth, reason, false)
}

func (r *fakeRepo) ReverseExternal(_ context.Context, teamID, externalID, actorUserID string, refMonth time.Time, reason string, _ time.Time) (*ReverseResponse, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.reverseFake(teamID, externalID, actorUserID, refMonth, reason, true)
}
