package ledger

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"time"
)

type fakeGame struct {
	teamID    string
	rentCents int64
	frequency string
}

type fakeRSVP struct {
	gameID    string
	userID    *string
	name      string
	email     string
	guestName string
	status    string
}

type fakeRepo struct {
	mu      sync.Mutex
	roles   map[string]map[string]string
	games   map[string]fakeGame
	rsvps   map[string]fakeRSVP
	charges map[string]Charge
	entries []LedgerEntry
	seq     int
	clock   time.Time
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		roles:   make(map[string]map[string]string),
		games:   make(map[string]fakeGame),
		rsvps:   make(map[string]fakeRSVP),
		charges: make(map[string]Charge),
		entries: make([]LedgerEntry, 0),
		clock:   time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC),
	}
}

func (f *fakeRepo) setRole(teamID, userID, role string) {
	if f.roles[teamID] == nil {
		f.roles[teamID] = make(map[string]string)
	}
	f.roles[teamID][userID] = role
}

func (f *fakeRepo) nextMeta() (string, time.Time) {
	f.seq++
	f.clock = f.clock.Add(time.Millisecond)
	return fmt.Sprintf("id-%06d", f.seq), f.clock
}

func displayNameOf(r fakeRSVP) string {
	if r.guestName != "" {
		return r.guestName
	}
	if r.name != "" {
		return r.name
	}
	return r.email
}

func (f *fakeRepo) gameChargesLocked(teamID, gameID string) []Charge {
	out := make([]Charge, 0)
	for _, c := range f.charges {
		if c.TeamID == teamID && c.GameID == gameID {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RSVPID < out[j].RSVPID })
	return out
}

func (f *fakeRepo) MemberRole(_ context.Context, teamID, userID string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.roles[teamID][userID], nil
}

func (f *fakeRepo) GenerateCharges(_ context.Context, teamID, gameID string) (*ChargesResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	g, ok := f.games[gameID]
	if !ok || g.teamID != teamID {
		return nil, gameNotFoundError()
	}
	if g.frequency == "mensal" {
		return nil, domainError(http.StatusUnprocessableEntity, "MONTHLY_USE_MONTHLY_FEES", "Racha mensal deve cobrar pela mensalidade mensal (monthly-fees), não por rateio de jogo.")
	}
	if existing := f.gameChargesLocked(teamID, gameID); len(existing) > 0 {
		return &ChargesResponse{GameID: gameID, RentAmountCents: g.rentCents, Charges: existing}, nil
	}
	rsvpIDs := make([]string, 0)
	for id, r := range f.rsvps {
		if r.gameID == gameID && r.status == "confirmed" {
			rsvpIDs = append(rsvpIDs, id)
		}
	}
	sort.Strings(rsvpIDs)
	if len(rsvpIDs) == 0 {
		return nil, domainError(http.StatusUnprocessableEntity, "NO_CONFIRMED_RSVP", "Sem confirmadas.")
	}
	amounts := splitAmounts(g.rentCents, len(rsvpIDs))
	for _, amt := range amounts {
		if amt <= 0 {
			return nil, domainError(http.StatusUnprocessableEntity, "INVALID_AMOUNT", "Valor inválido.")
		}
	}
	for i, rsvpID := range rsvpIDs {
		id, now := f.nextMeta()
		r := f.rsvps[rsvpID]
		f.charges[id] = Charge{
			ID: id, TeamID: teamID, GameID: gameID, RSVPID: rsvpID, UserID: r.userID,
			DisplayName: displayNameOf(r), AmountCents: amounts[i], Status: StatusPending, CreatedAt: now,
		}
	}
	return &ChargesResponse{GameID: gameID, RentAmountCents: g.rentCents, Charges: f.gameChargesLocked(teamID, gameID)}, nil
}

func (f *fakeRepo) ListCharges(_ context.Context, teamID, gameID string) (*ChargesResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	g, ok := f.games[gameID]
	if !ok || g.teamID != teamID {
		return nil, gameNotFoundError()
	}
	return &ChargesResponse{GameID: gameID, RentAmountCents: g.rentCents, Charges: f.gameChargesLocked(teamID, gameID)}, nil
}

func (f *fakeRepo) Settle(_ context.Context, teamID, chargeID, userID string) (*Charge, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.charges[chargeID]
	if !ok || c.TeamID != teamID {
		return nil, chargeNotFoundError()
	}
	if c.Status == StatusPaid {
		return &c, nil
	}
	if c.Status == StatusVoid {
		return nil, domainError(http.StatusConflict, "CHARGE_VOID", "Cobrança estornada.")
	}
	id, now := f.nextMeta()
	f.entries = append(f.entries, LedgerEntry{
		ID: id, TeamID: teamID, ChargeID: &c.ID, Kind: KindChargePayment,
		SignedAmountCents: c.AmountCents, Note: "Baixa manual Pix", DisplayName: c.DisplayName, CreatedBy: userID, CreatedAt: now,
	})
	c.Status = StatusPaid
	f.charges[chargeID] = c
	return &c, nil
}

func (f *fakeRepo) Reverse(_ context.Context, teamID, chargeID, userID, note string) (*Charge, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.charges[chargeID]
	if !ok || c.TeamID != teamID {
		return nil, chargeNotFoundError()
	}
	if c.Status == StatusVoid {
		return nil, domainError(http.StatusConflict, "ALREADY_REVERSED", "Já estornada.")
	}
	if c.Status != StatusPaid {
		return nil, domainError(http.StatusConflict, "CHARGE_NOT_PAID", "Não paga.")
	}
	var orig LedgerEntry
	for _, e := range f.entries {
		if e.ChargeID != nil && *e.ChargeID == chargeID && e.Kind == KindChargePayment {
			orig = e
			break
		}
	}
	id, now := f.nextMeta()
	origID := orig.ID
	f.entries = append(f.entries, LedgerEntry{
		ID: id, TeamID: teamID, ChargeID: &c.ID, ReversesEntryID: &origID, Kind: KindReversal,
		SignedAmountCents: -orig.SignedAmountCents, Note: note, DisplayName: c.DisplayName, CreatedBy: userID, CreatedAt: now,
	})
	c.Status = StatusVoid
	f.charges[chargeID] = c
	return &c, nil
}

func (f *fakeRepo) GetLedgerPage(_ context.Context, teamID string, limit, offset int) (*LedgerResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var balance int64
	entries := make([]LedgerEntry, 0)
	for _, e := range f.entries {
		if e.TeamID == teamID {
			balance += e.SignedAmountCents
			entries = append(entries, e)
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].CreatedAt.Equal(entries[j].CreatedAt) {
			return entries[i].ID > entries[j].ID
		}
		return entries[i].CreatedAt.After(entries[j].CreatedAt)
	})
	if offset < 0 {
		offset = 0
	}
	start := offset
	if start > len(entries) {
		start = len(entries)
	}
	end := start + limit
	if end > len(entries) {
		end = len(entries)
	}
	hasMore := end < len(entries)
	page := make([]LedgerEntry, end-start)
	copy(page, entries[start:end])
	return &LedgerResponse{BalanceCents: balance, Entries: page, HasMore: hasMore}, nil
}
