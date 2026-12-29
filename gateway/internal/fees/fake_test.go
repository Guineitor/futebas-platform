package fees

import (
	"context"
	"sort"
	"sync"
	"time"
)

type fakeMember struct {
	name string
	role string
}

type fakeTeam struct {
	frequency string
	rent      int64
	dueDay    *int
	weekday   string
	members   map[string]fakeMember
}

type fakeFee struct {
	amount int64
	status string
	paidAt *time.Time
	paidBy string
}

type fakeRepo struct {
	mu    sync.Mutex
	teams map[string]*fakeTeam
	fees  map[string]map[string]map[string]*fakeFee
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		teams: map[string]*fakeTeam{},
		fees:  map[string]map[string]map[string]*fakeFee{},
	}
}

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

func ensureFakeFees(t *fakeTeam, monthFees map[string]*fakeFee, target int64, month string) {
	_ = month
	n := len(t.members)
	if n == 0 {
		return
	}
	base, rem := target/int64(n), target%int64(n)
	if len(monthFees) == 0 {
		ids := make([]string, 0, n)
		for id := range t.members {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for i, id := range ids {
			amount := base
			if int64(i) < rem {
				amount++
			}
			monthFees[id] = &fakeFee{amount: amount, status: StatusPending}
		}
		return
	}
	for id := range t.members {
		if _, ok := monthFees[id]; !ok {
			monthFees[id] = &fakeFee{amount: base, status: StatusPending}
		}
	}
}

func dueDateFor(cfg *fakeTeam, ref time.Time) *string {
	if cfg.frequency != "mensal" || cfg.dueDay == nil {
		return nil
	}
	d := time.Date(ref.Year(), ref.Month(), *cfg.dueDay, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	return &d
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
	n := len(cfg.members)
	if cfg.frequency != "mensal" || cfg.rent <= 0 || n == 0 {
		return res, nil
	}
	target := cfg.rent * int64(GamesInMonth(cfg.weekday, ref.Year(), ref.Month()))
	monthFees := r.monthFeesLocked(teamID, month)
	ensureFakeFees(cfg, monthFees, target, month)

	type row struct {
		id string
		m  fakeMember
	}
	rows := make([]row, 0, n)
	for id, m := range cfg.members {
		rows = append(rows, row{id, m})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].m.name != rows[j].m.name {
			return rows[i].m.name < rows[j].m.name
		}
		return rows[i].id < rows[j].id
	})
	for _, rw := range rows {
		f := monthFees[rw.id]
		var paidAt *time.Time
		if f.paidAt != nil {
			t := *f.paidAt
			paidAt = &t
		}
		res.Fees = append(res.Fees, FeeItem{UserID: rw.id, Name: rw.m.name, Role: rw.m.role,
			AmountCents: f.amount, Status: f.status, PaidAt: paidAt})
		if f.status == StatusPaid {
			res.PaidCents += f.amount
		}
	}
	res.MonthlyTargetCents = target
	res.BaseAmountCents = target / int64(n)
	res.RemainingCents = max(0, target-res.PaidCents)
	return res, nil
}

func (r *fakeRepo) Settle(_ context.Context, teamID, targetUserID, actorUserID string, ref time.Time, paidAt time.Time) (*SettleResponse, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cfg, ok := r.teams[teamID]
	if !ok {
		return nil, feeNotFoundError()
	}
	if _, member := cfg.members[targetUserID]; !member {
		return nil, feeNotFoundError()
	}
	monthFees := r.monthFeesLocked(teamID, ref.Format("2006-01"))
	if cfg.frequency == "mensal" && cfg.rent > 0 && len(cfg.members) > 0 {
		target := cfg.rent * int64(GamesInMonth(cfg.weekday, ref.Year(), ref.Month()))
		ensureFakeFees(cfg, monthFees, target, ref.Format("2006-01"))
	}
	f, ok := monthFees[targetUserID]
	if !ok {
		return nil, feeNotFoundError()
	}
	if f.status != StatusPaid {
		t := paidAt
		f.status, f.paidAt, f.paidBy = StatusPaid, &t, actorUserID
	}
	return &SettleResponse{UserID: targetUserID, Month: ref.Format("2006-01"),
		AmountCents: f.amount, Status: f.status, PaidAt: *f.paidAt}, nil
}
