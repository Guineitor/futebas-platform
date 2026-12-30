package avulsos

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"
)

type fakeTeam struct {
	frequency       string
	valorAvulso     int64
	rentAmountCents int64
	members         map[string]string
}

type fakeGame struct {
	teamID          string
	closesAt        time.Time
	rentAmountCents int64
}

// fakeRepo modela apenas memberships, teams, game_sessions e game_avulsos.
// Não possui estado nem métodos para monthly_fees, charges, ledger_entries ou game_rsvps.
type fakeRepo struct {
	mu      sync.Mutex
	teams   map[string]*fakeTeam
	games   map[string]fakeGame
	avulsos []*GameAvulso
	nextSeq int
	touched []string
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{teams: map[string]*fakeTeam{}, games: map[string]fakeGame{}}
}

func (r *fakeRepo) track(table string) { r.touched = append(r.touched, table) }

func (r *fakeRepo) MemberRole(_ context.Context, teamID, userID string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.track("memberships")
	t, ok := r.teams[teamID]
	if !ok {
		return "", nil
	}
	return t.members[userID], nil
}

func (r *fakeRepo) GameInfo(_ context.Context, teamID, gameID string) (*GameInfo, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.track("game_sessions")
	r.track("teams")
	g, ok := r.games[gameID]
	t := r.teams[teamID]
	if !ok || g.teamID != teamID || t == nil {
		return nil, ErrNotFound
	}
	return &GameInfo{PaymentFrequency: t.frequency, ValorAvulsoCents: t.valorAvulso, ClosesAt: g.closesAt}, nil
}

func (r *fakeRepo) ListByGame(_ context.Context, gameID string) ([]GameAvulso, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.track("game_avulsos")
	out := make([]GameAvulso, 0)
	for _, a := range r.avulsos {
		if a.GameID == gameID {
			cp := *a
			out = append(out, cp)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (r *fakeRepo) Create(_ context.Context, gameID, name string, isFirstTime bool, amountCents int64, createdBy string, now time.Time) (*GameAvulso, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.track("game_avulsos")
	for _, a := range r.avulsos {
		if a.GameID == gameID && strings.EqualFold(a.Name, name) {
			return nil, ErrDuplicateName
		}
	}
	r.nextSeq++
	a := &GameAvulso{
		ID:          uuidFromSeq(r.nextSeq),
		GameID:      gameID,
		Name:        name,
		IsFirstTime: isFirstTime,
		AmountCents: amountCents,
		Status:      StatusPending,
		CreatedAt:   now,
	}
	r.avulsos = append(r.avulsos, a)
	cp := *a
	return &cp, nil
}

func (r *fakeRepo) Settle(_ context.Context, teamID, avulsoID, userID string, now time.Time) (*GameAvulso, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.track("game_avulsos")
	for _, a := range r.avulsos {
		if a.ID != avulsoID {
			continue
		}
		g, ok := r.games[a.GameID]
		if !ok || g.teamID != teamID {
			return nil, ErrNotFound
		}
		if a.PaidAt == nil {
			ts := now
			a.PaidAt = &ts
		}
		a.Status = StatusPaid
		cp := *a
		return &cp, nil
	}
	return nil, ErrNotFound
}

func uuidFromSeq(seq int) string {
	const hexDigits = "0123456789abcdef"
	buf := []byte("00000000-0000-0000-0000-000000000000")
	for i := 0; i < 12 && seq > 0; i++ {
		buf[len(buf)-1-i] = hexDigits[seq%16]
		seq /= 16
	}
	return string(buf)
}
