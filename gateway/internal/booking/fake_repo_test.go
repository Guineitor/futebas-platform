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
	status      string
	isFirstTime bool
	createdAt   time.Time
}

type fakeRepo struct {
	mu    sync.Mutex
	roles map[string]map[string]string
	venus map[string]string
	games map[string]Game
	rows  map[string]map[string]*fakeRow
	seq   int
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		roles: map[string]map[string]string{
			teamA: {userOwner: "presidente", userMem: "membro"},
			teamB: {userOut: "presidente"},
		},
		venus: map[string]string{teamA: teamAVen, teamB: "Arena B"},
		games: make(map[string]Game),
		rows:  make(map[string]map[string]*fakeRow),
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
	if !exists {
		f.seq++
		row = &fakeRow{id: newTestUUID(f.seq), gameID: gameID, createdAt: now.Add(time.Duration(f.seq))}
		f.rows[gameID][key] = row
	}
	row.userID, row.guestName = uid, gname
	row.status, row.isFirstTime = in.Status, in.IsFirstTime
	return f.getGameLocked(teamID, gameID), nil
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
