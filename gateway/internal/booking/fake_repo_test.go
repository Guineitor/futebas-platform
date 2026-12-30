package booking

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	teamA     = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	teamB     = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	userOwner = "11111111-1111-4111-8111-111111111111"
	userMem   = "22222222-2222-4222-8222-222222222222"
	userOut   = "33333333-3333-4333-8333-333333333333"
	teamAVen  = "Quadra Central"
)

type fakeRow struct {
	id          string
	gameID      string
	userID      *string
	guestName   *string
	externalID  *string
	status      string
	isFirstTime bool
	createdAt   time.Time
}

type fakeExternal struct {
	id       string
	nickname string
	active   bool
}

type fakeRepo struct {
	mu          sync.Mutex
	roles       map[string]map[string]string
	venus       map[string]string
	schedules   map[string]TeamSchedule
	externals   map[string][]fakeExternal
	games       map[string]Game
	rows        map[string]map[string]*fakeRow
	seq         int
	insertCount int
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		roles: map[string]map[string]string{
			teamA: {userOwner: "presidente", userMem: "membro"},
			teamB: {userOut: "presidente"},
		},
		venus: map[string]string{teamA: teamAVen, teamB: "Arena B"},
		schedules: map[string]TeamSchedule{
			teamA: {PaymentFrequency: "mensal", Weekday: "quarta-feira", StartTime: "20:00", VenueName: teamAVen, RentAmountCents: 20000},
			teamB: {PaymentFrequency: "diaria", Weekday: "", StartTime: "", VenueName: "Arena B", RentAmountCents: 10000},
		},
		externals: map[string][]fakeExternal{},
		games:     make(map[string]Game),
		rows:      make(map[string]map[string]*fakeRow),
	}
}

func (f *fakeRepo) TeamSchedule(_ context.Context, teamID string) (TeamSchedule, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.schedules[teamID]
	if !ok {
		return TeamSchedule{}, ErrTeamNotFound
	}
	return s, nil
}

func (f *fakeRepo) EnsureGames(ctx context.Context, teamID, userID string, starts []time.Time, sched TeamSchedule) ([]Game, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]Game, 0, len(starts))
	for _, st := range starts {
		g := f.ensureGameLocked(teamID, userID, st, sched.VenueName, sched.RentAmountCents)
		out = append(out, *g)
	}
	return out, nil
}

func (f *fakeRepo) ConfirmGameDate(_ context.Context, teamID, userID string, startsAt time.Time) (*Game, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sched, ok := f.schedules[teamID]
	if !ok {
		return nil, ErrTeamNotFound
	}
	return f.ensureGameLocked(teamID, userID, startsAt, sched.VenueName, sched.RentAmountCents), nil
}

func (f *fakeRepo) ensureGameLocked(teamID, userID string, startsAt time.Time, venue string, rent int64) *Game {
	startsAt = startsAt.UTC().Truncate(time.Second)
	var found *Game
	for id, g := range f.games {
		if g.TeamID == teamID && g.StartsAt.Equal(startsAt) {
			gCopy := g
			found = &gCopy
			found.ID = id
			break
		}
	}
	if found == nil {
		f.insertCount++
		g := Game{
			ID: newUUID(), TeamID: teamID, StartsAt: startsAt,
			ClosesAt: closesAtForFrequency(startsAt, f.schedules[teamID].PaymentFrequency), VenueName: venue, RentAmountCents: rent,
			CreatedBy: userID, CreatedAt: startsAt,
		}
		f.games[g.ID] = g
		gCopy := g
		found = &gCopy
	}
	f.ensureExternalRSVPsLocked(found.ID, teamID)
	return f.getGameLocked(teamID, found.ID)
}

func (f *fakeRepo) ensureExternalRSVPsLocked(gameID, teamID string) {
	if f.rows[gameID] == nil {
		f.rows[gameID] = make(map[string]*fakeRow)
	}
	for _, ext := range f.externals[teamID] {
		if !ext.active {
			continue
		}
		extID := ext.id
		exists := false
		for _, r := range f.rows[gameID] {
			if r.externalID != nil && *r.externalID == extID {
				r.status = StatusConfirmed
				exists = true
				break
			}
		}
		if exists {
			continue
		}
		guestFound := false
		for _, r := range f.rows[gameID] {
			if r.userID != nil || r.guestName == nil || !strings.EqualFold(*r.guestName, ext.nickname) {
				continue
			}
			guestFound = true
			if r.externalID == nil || f.externalInactiveLocked(*r.externalID) {
				r.externalID, r.status = &extID, StatusConfirmed
			}
			break
		}
		if guestFound { // UPDATE aplicado ou INSERT barrado por ON CONFLICT (game_id, lower(guest_name))
			continue
		}
		f.seq++
		name := ext.nickname
		key := "e:" + extID
		f.rows[gameID][key] = &fakeRow{
			id: newTestUUID(f.seq), gameID: gameID, guestName: &name, externalID: &extID,
			status: StatusConfirmed, createdAt: time.Unix(int64(f.seq), 0),
		}
	}
}

func (f *fakeRepo) MembershipRole(_ context.Context, teamID, userID string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	role, ok := f.roles[teamID][userID]
	if !ok {
		return "", ErrNotMember
	}
	return role, nil
}

func (f *fakeRepo) TeamVenueName(_ context.Context, teamID string) (string, error) {
	v, ok := f.venus[teamID]
	if !ok {
		return "", ErrTeamNotFound
	}
	return v, nil
}

func (f *fakeRepo) CreateGame(_ context.Context, g Game) (*Game, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	g.ClosesAt = closesAtForFrequency(g.StartsAt, f.schedules[g.TeamID].PaymentFrequency)
	f.games[g.ID] = g
	cp := g
	return &cp, nil
}

func (f *fakeRepo) ListGames(_ context.Context, teamID string, upcoming bool, now time.Time) ([]Game, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]Game, 0)
	for _, g := range f.games {
		if g.TeamID != teamID || (upcoming && g.StartsAt.Before(now)) {
			continue
		}
		cp := g
		cp.Confirmed = f.confirmedLocked(g.ID)
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartsAt.Before(out[j].StartsAt) })
	return out, nil
}

func (f *fakeRepo) GetGame(_ context.Context, teamID, gameID string) (*Game, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	g := f.getGameLocked(teamID, gameID)
	if g == nil {
		return nil, ErrGameNotFound
	}
	return g, nil
}

func (f *fakeRepo) UpsertRSVP(_ context.Context, teamID, gameID, userID string, in RSVPInput, now time.Time) (*Game, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	g, ok := f.games[gameID]
	if !ok || g.TeamID != teamID {
		return nil, ErrGameNotFound
	}
	if in.Status == StatusConfirmed && !now.Before(g.ClosesAt) {
		return nil, ErrListClosed
	}
	if f.rows[gameID] == nil {
		f.rows[gameID] = make(map[string]*fakeRow)
	}
	key := "u:" + userID
	uid := &userID
	gname := (*string)(nil)
	if in.GuestName != nil {
		key = "g:" + strings.ToLower(*in.GuestName)
		uid = nil
		gname = in.GuestName
	}
	row, exists := f.rows[gameID][key]
	if in.GuestName != nil && !exists {
		for k, r := range f.rows[gameID] {
			if r.guestName != nil && strings.EqualFold(*r.guestName, *in.GuestName) {
				key, row, exists = k, r, true
				break
			}
		}
	}
	if !exists {
		f.seq++
		row = &fakeRow{id: newTestUUID(f.seq), gameID: gameID, createdAt: now.Add(time.Duration(f.seq))}
		f.rows[gameID][key] = row
	}
	row.userID, row.guestName = uid, gname
	row.status, row.isFirstTime = in.Status, in.IsFirstTime
	return f.getGameLocked(teamID, gameID), nil
}

func (f *fakeRepo) externalInactiveLocked(externalID string) bool {
	for _, exts := range f.externals {
		for _, ext := range exts {
			if ext.id == externalID {
				return !ext.active
			}
		}
	}
	return false
}

func (f *fakeRepo) getGameLocked(teamID, gameID string) *Game {
	g, ok := f.games[gameID]
	if !ok || g.TeamID != teamID {
		return nil
	}
	g.Confirmed = f.confirmedLocked(gameID)
	return &g
}

func (f *fakeRepo) confirmedLocked(gameID string) []ConfirmedPerson {
	rows := make([]*fakeRow, 0)
	for _, r := range f.rows[gameID] {
		if r.status == StatusConfirmed {
			rows = append(rows, r)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].createdAt.Before(rows[j].createdAt) })
	out := make([]ConfirmedPerson, 0, len(rows))
	for _, r := range rows {
		name := ""
		if r.guestName != nil {
			name = *r.guestName
		} else if *r.userID == userOwner {
			name = "Ana Dona"
		} else {
			name = "Bia Membra"
		}
		out = append(out, ConfirmedPerson{RsvpID: r.id, UserID: r.userID, Name: name, IsFirstTime: r.isFirstTime})
	}
	return out
}

func newTestUUID(n int) string {
	var b [16]byte
	for i := range 8 {
		b[15-i] = byte(n >> (8 * i))
	}
	b[6] = 0x40
	b[8] = 0x80
	h := make([]byte, 32)
	const hexChars = "0123456789abcdef"
	for i, v := range b {
		h[2*i], h[2*i+1] = hexChars[v>>4], hexChars[v&0xf]
	}
	s := string(h)
	return s[0:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:32]
}
