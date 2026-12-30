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

type fakeExternal struct {
	nickname string
	active   bool
}

type fakeTeam struct {
	frequency string
	rent      int64
	dueDay    *int
	weekday   string
	members   map[string]fakeMember
	externals map[string]fakeExternal
}

type fakeFee struct {
	amount     int64
	status     string
	paidAt     *time.Time
	paidBy     string
	external   bool
	storedName string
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
	if n == 0 {
		return
	}
	base, rem := target/int64(n), target%int64(n)
	initial := len(monthFees) == 0
	for i, p := range parts {
		if _, ok := monthFees[p.id]; ok {
			continue
		}
		amount := base
		if initial && int64(i) < rem {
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
	if cfg.frequency != "mensal" || cfg.dueDay == nil {
		return nil
	}
	d := time.Date(ref.Year(), ref.Month(), *cfg.dueDay, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	return &d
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
	n := len(fakeParticipants(cfg))
	if cfg.frequency != "mensal" || cfg.rent <= 0 || n == 0 {
		return res, nil
	}
	target := cfg.rent
	monthFees := r.monthFeesLocked(teamID, month)
	ensureFakeFees(cfg, monthFees, target)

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
	res.MonthlyTargetCents = target
	res.BaseAmountCents = target / int64(n)
	res.RemainingCents = max(0, target-res.PaidCents)
	return res, nil
}

func itemSortID(f FeeItem) string {
	if f.IsExternal {
		return *f.ExternalID
	}
	return *f.UserID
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
	if cfg.frequency == "mensal" && cfg.rent > 0 {
		ensureFakeFees(cfg, monthFees, cfg.rent)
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

func (r *fakeRepo) SettleExternal(_ context.Context, teamID, externalID, actorUserID string, ref time.Time, paidAt time.Time) (*ExternalSettleResponse, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cfg, ok := r.teams[teamID]
	if !ok {
		return nil, feeNotFoundError()
	}
	ext, exists := cfg.externals[externalID]
	if !exists || !ext.active || cfg.frequency != "mensal" || cfg.rent <= 0 {
		return nil, feeNotFoundError()
	}
	monthFees := r.monthFeesLocked(teamID, ref.Format("2006-01"))
	ensureFakeFees(cfg, monthFees, cfg.rent)
	f, ok := monthFees[externalID]
	if !ok {
		return nil, feeNotFoundError()
	}
	if f.status != StatusPaid {
		t := paidAt
		f.status, f.paidAt, f.paidBy = StatusPaid, &t, actorUserID
	}
	return &ExternalSettleResponse{ExternalID: externalID, Month: ref.Format("2006-01"),
		AmountCents: f.amount, Status: f.status, PaidAt: *f.paidAt}, nil
}
