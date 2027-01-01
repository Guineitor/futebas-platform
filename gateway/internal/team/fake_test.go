package team

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"futebas/gateway/internal/auth"
	"futebas/gateway/internal/token"
)

type fakeUser struct {
	name  string
	email string
	token string
}

type fakeMembership struct {
	role     string
	joinedAt time.Time
	hasBall  bool
}

type fakeExternal struct {
	teamID    string
	nickname  string
	active    bool
	createdAt time.Time
	hasBall   bool
}

type fakeFinanceLog struct {
	actorUserID    string
	field          string
	oldValue       *string
	newValue       string
	referenceMonth *string
	appliedCurrent bool
}

type fakeRepo struct {
	mu          sync.Mutex
	seq         int
	extSeq      int
	teams       map[string]*Team
	users       map[string]fakeUser
	memberships map[string]map[string]fakeMembership
	externals   map[string]fakeExternal
	financeLogs []fakeFinanceLog
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		teams:       make(map[string]*Team),
		users:       make(map[string]fakeUser),
		memberships: make(map[string]map[string]fakeMembership),
		externals:   make(map[string]fakeExternal),
	}
}

func (r *fakeRepo) CreateTeam(_ context.Context, t *Team) (*Team, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.teams {
		if existing.InviteCode == t.InviteCode {
			return nil, ErrInviteCodeTaken
		}
	}
	r.seq++
	created := *t
	created.ID = fmt.Sprintf("team-%d", r.seq)
	created.CreatedAt = time.Now().UTC().Add(time.Duration(r.seq) * time.Nanosecond)
	created.Role = RolePresidente
	r.teams[created.ID] = &created
	r.memberships[created.ID] = map[string]fakeMembership{
		t.CreatedBy: {role: RolePresidente, joinedAt: created.CreatedAt},
	}
	out := created
	return &out, nil
}

func (r *fakeRepo) ListByUser(_ context.Context, userID string) ([]Team, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []Team{}
	for id, m := range r.memberships {
		if mem, ok := m[userID]; ok {
			t := *r.teams[id]
			t.Role = mem.role
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}

func (r *fakeRepo) GetForMember(_ context.Context, teamID, userID string) (*Team, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.teams[teamID]
	mem, isMember := r.memberships[teamID][userID]
	if !ok || !isMember {
		return nil, nil
	}
	out := *t
	out.Role = mem.role
	return &out, nil
}

func (r *fakeRepo) FindByInviteCode(_ context.Context, code string) (*Team, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, t := range r.teams {
		if t.InviteCode == code {
			out := *t
			return &out, nil
		}
	}
	return nil, nil
}

func (r *fakeRepo) Join(_ context.Context, teamID, userID string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.teams[teamID]; !ok {
		return "", errors.New("time não encontrado")
	}
	if r.memberships[teamID] == nil {
		r.memberships[teamID] = make(map[string]fakeMembership)
	}
	mem, exists := r.memberships[teamID][userID]
	if !exists {
		mem = fakeMembership{role: RoleMembro, joinedAt: time.Now().UTC()}
		r.memberships[teamID][userID] = mem
	}
	return mem.role, nil
}

func (r *fakeRepo) member(teamID, userID string, mem fakeMembership) Member {
	u := r.users[userID]
	return Member{UserID: userID, Name: u.name, Email: u.email, Role: mem.role, JoinedAt: mem.joinedAt, HasBall: mem.hasBall}
}

func (r *fakeRepo) ListMembers(_ context.Context, teamID string) ([]Member, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []Member{}
	for userID, mem := range r.memberships[teamID] {
		out = append(out, r.member(teamID, userID, mem))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].JoinedAt.Equal(out[j].JoinedAt) {
			return out[i].UserID < out[j].UserID
		}
		return out[i].JoinedAt.Before(out[j].JoinedAt)
	})
	return out, nil
}

func (r *fakeRepo) UpdateMemberRole(_ context.Context, teamID, userID, role string) (*Member, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	mem, ok := r.memberships[teamID][userID]
	if !ok {
		return nil, nil
	}
	if mem.role == RolePresidente && role != RolePresidente {
		presidents := 0
		for _, m := range r.memberships[teamID] {
			if m.role == RolePresidente {
				presidents++
			}
		}
		if presidents <= 1 {
			return nil, ErrLastPresidentRequired
		}
	}
	mem.role = role
	r.memberships[teamID][userID] = mem
	m := r.member(teamID, userID, mem)
	return &m, nil
}

func (r *fakeRepo) SetBallHolder(_ context.Context, teamID string, userID, externalID *string) (*Team, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.teams[teamID]
	if !ok {
		return nil, ErrBallHolderTargetNotInTeam
	}
	updated := *t
	updated.BallHolder = nil
	switch {
	case userID != nil:
		if _, ok := r.memberships[teamID][*userID]; !ok {
			return nil, ErrBallHolderTargetNotInTeam
		}
		updated.BallHolder = &BallHolderInfo{Kind: "member", ID: *userID, Name: r.users[*userID].name}
	case externalID != nil:
		ext, ok := r.externals[*externalID]
		if !ok || ext.teamID != teamID || !ext.active {
			return nil, ErrBallHolderTargetNotInTeam
		}
		updated.BallHolder = &BallHolderInfo{Kind: "external", ID: *externalID, Name: ext.nickname}
	}
	r.teams[teamID] = &updated
	out := updated
	return &out, nil
}

func (r *fakeRepo) SetBallHolderFlag(_ context.Context, teamID string, in BallHolderFlagInput) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.teams[teamID]; !ok {
		return ErrBallHolderFlagTargetNotInTeam
	}
	switch in.TargetType {
	case "member":
		mem, ok := r.memberships[teamID][in.TargetID]
		if !ok {
			return ErrBallHolderFlagTargetNotInTeam
		}
		mem.hasBall = in.HasBall
		r.memberships[teamID][in.TargetID] = mem
	case "external":
		ext, ok := r.externals[in.TargetID]
		if !ok || ext.teamID != teamID || !ext.active {
			return ErrBallHolderFlagTargetNotInTeam
		}
		ext.hasBall = in.HasBall
		r.externals[in.TargetID] = ext
	default:
		return ErrBallHolderFlagTargetNotInTeam
	}
	return nil
}

func (r *fakeRepo) memberCount(teamID string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.memberships[teamID])
}

type testEnv struct {
	handler http.Handler
	repo    *fakeRepo
	tokens  *token.Manager
	seq     int
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	tokens, err := token.NewManager(strings.Repeat("0123456789abcdef", 4), "test-issuer", "test-aud")
	if err != nil {
		t.Fatal(err)
	}
	repo := newFakeRepo()
	mux := http.NewServeMux()
	RegisterRoutes(mux, NewHandler(NewService(repo)))
	authHandler := auth.NewHandler(nil, tokens, "")
	return &testEnv{handler: authHandler.AuthMiddleware(mux), repo: repo, tokens: tokens}
}

func (e *testEnv) newUser(name string) fakeUser {
	e.seq++
	id := fmt.Sprintf("user-%d", e.seq)
	pair, err := e.tokens.IssuePair(id, strings.ToLower(strings.ReplaceAll(name, " ", ""))+"@example.com", name)
	if err != nil {
		panic(err)
	}
	u := fakeUser{name: name, email: strings.ToLower(strings.ReplaceAll(name, " ", "")) + "@example.com", token: pair.AccessToken}
	e.repo.mu.Lock()
	e.repo.users[id] = u
	e.repo.mu.Unlock()
	return u
}

func (e *testEnv) do(method, path, bearer, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func (r *fakeRepo) UpdateTeamConfig(_ context.Context, teamID, userID string, in UpdateTeamConfigInput, now time.Time) (*Team, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.teams[teamID]
	mem, isMember := r.memberships[teamID][userID]
	if !ok || !isMember {
		return nil, &Error{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "Você não é membra deste time."}
	}
	if t.LockedAt != nil {
		return nil, teamLockedError()
	}
	updated := *t
	updated.Role = mem.role
	changes := diffTeamConfig(t, in, now.UTC())
	for _, c := range changes {
		switch c.column {
		case "member_monthly_fee_cents":
			v := c.columnVal.(int64)
			updated.MemberMonthlyFeeCents = &v
		case "rent_amount_cents":
			updated.RentAmountCents = c.columnVal.(int64)
		case "valor_avulso_cents":
			updated.ValorAvulsoCents = c.columnVal.(int64)
		case "expected_members":
			v := c.columnVal.(int)
			updated.ExpectedMembers = &v
		case "payment_due_day":
			v := c.columnVal.(int)
			updated.PaymentDueDay = &v
		case "weekdays":
			days := append([]string(nil), c.columnVal.([]string)...)
			updated.Weekdays = days
			updated.Weekday = c.weekdaySync
		case "schedule_slots":
			updated.ScheduleSlots = decodeScheduleSlots([]byte(c.columnVal.(string)))
		case "weekday":
			updated.Weekday = c.columnVal.(string)
		case "start_time":
			updated.StartTime = c.columnVal.(string)
		case "modality":
			updated.Modality = c.columnVal.(string)
		}
		if !c.noLog && c.field != "" {
			r.financeLogs = append(r.financeLogs, fakeFinanceLog{
				actorUserID: userID, field: c.field, oldValue: c.oldValue, newValue: c.newValue,
				referenceMonth: c.refMonth, appliedCurrent: c.applyCurrent,
			})
		}
	}
	if len(changes) > 0 {
		r.teams[teamID] = &updated
	}
	out := updated
	return &out, nil
}
