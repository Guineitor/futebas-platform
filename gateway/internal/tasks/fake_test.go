package tasks

import (
	"context"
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

const (
	teamA   = "00000000-0000-4000-8000-000000000001"
	teamB   = "00000000-0000-4000-8000-000000000002"
	gameA   = "00000000-0000-4000-8000-000000000011"
	gameB   = "00000000-0000-4000-8000-000000000012"
	presA   = "00000000-0000-4000-8000-000000000101"
	treasA  = "00000000-0000-4000-8000-000000000102"
	memberA = "00000000-0000-4000-8000-000000000103"
	userB   = "00000000-0000-4000-8000-000000000104"
	outside = "00000000-0000-4000-8000-000000000105"
	noNameA = "00000000-0000-4000-8000-000000000106"
)

type fakeUser struct {
	name  string
	email string
}

type fakeGame struct {
	teamID  string
	startsA time.Time
}

type fakeRepo struct {
	mu          sync.Mutex
	users       map[string]fakeUser
	memberships map[string]map[string]string
	games       map[string]fakeGame
	tasks       map[string]*Task
	seq         int
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		users: map[string]fakeUser{
			presA:   {name: "Ana Presidente", email: "ana@example.com"},
			treasA:  {name: "Tânia Tesoureira", email: "tania@example.com"},
			memberA: {name: "Bia Membra", email: "bia@example.com"},
			userB:   {name: "Caio Time B", email: "caio@example.com"},
			outside: {name: "Fora do Racha", email: "fora@example.com"},
			noNameA: {name: "", email: "semnome@example.com"},
		},
		memberships: map[string]map[string]string{
			teamA: {presA: "presidente", treasA: "tesoureira", memberA: "membro", noNameA: "membro"},
			teamB: {userB: "presidente"},
		},
		games: map[string]fakeGame{
			gameA: {teamID: teamA, startsA: time.Date(2026, 12, 31, 23, 30, 0, 0, time.FixedZone("BRT", -3*3600))},
			gameB: {teamID: teamB, startsA: time.Date(2027, 1, 5, 20, 0, 0, 0, time.UTC)},
		},
		tasks: make(map[string]*Task),
	}
}

func (r *fakeRepo) MembershipRole(_ context.Context, teamID, userID string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	role, ok := r.memberships[teamID][userID]
	if !ok {
		return "", ErrNotMember
	}
	return role, nil
}

func (r *fakeRepo) GameExists(_ context.Context, teamID, gameID string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	g, ok := r.games[gameID]
	return ok && g.teamID == teamID, nil
}

func (r *fakeRepo) EnsureDefaultTasks(_ context.Context, teamID, gameID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	g, ok := r.games[gameID]
	if !ok || g.teamID != teamID {
		return ErrGameNotFound
	}
	for _, kind := range defaultKinds {
		if r.findByKindLocked(gameID, kind) != nil {
			continue
		}
		r.seq++
		t := &Task{
			ID: testUUID(1000 + r.seq), TeamID: teamID, GameID: gameID, Kind: kind,
			Status: StatusOpen, DueDate: g.startsA.UTC().Format("2006-01-02"),
			UpdatedAt: time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC).Add(time.Duration(r.seq) * time.Second).Format(time.RFC3339),
		}
		r.tasks[t.ID] = t
	}
	return nil
}

func (r *fakeRepo) ListTasks(_ context.Context, teamID, gameID string) ([]Task, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Task, 0)
	for _, t := range r.tasks {
		if t.TeamID == teamID && t.GameID == gameID {
			out = append(out, r.cloneTaskLocked(t))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out, nil
}

func (r *fakeRepo) GetTask(_ context.Context, teamID, taskID string) (*Task, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.tasks[taskID]
	if !ok || t.TeamID != teamID {
		return nil, ErrTaskNotFound
	}
	out := r.cloneTaskLocked(t)
	return &out, nil
}

func (r *fakeRepo) UpdateTask(_ context.Context, teamID, taskID string, assigneeID *string, status string) (*Task, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.tasks[taskID]
	if !ok || t.TeamID != teamID {
		return nil, ErrTaskNotFound
	}
	r.seq++
	t.AssigneeID = cloneString(assigneeID)
	t.Status = status
	t.UpdatedAt = time.Date(2026, 12, 28, 13, 0, 0, 0, time.UTC).Add(time.Duration(r.seq) * time.Second).Format(time.RFC3339)
	out := r.cloneTaskLocked(t)
	return &out, nil
}

func (r *fakeRepo) findByKindLocked(gameID, kind string) *Task {
	for _, t := range r.tasks {
		if t.GameID == gameID && t.Kind == kind {
			return t
		}
	}
	return nil
}

func (r *fakeRepo) cloneTaskLocked(t *Task) Task {
	out := *t
	out.AssigneeID = cloneString(t.AssigneeID)
	out.AssigneeName = nil
	if t.AssigneeID != nil {
		u := r.users[*t.AssigneeID]
		name := u.name
		if name == "" {
			name = u.email
		}
		out.AssigneeName = &name
	}
	return out
}

func testUUID(n int) string {
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", n)
}

type testEnv struct {
	repo    *fakeRepo
	handler http.Handler
	tokens  map[string]string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	tm, err := token.NewManager("segredo-de-teste-com-32-caracteres-ou-mais", "test-iss", "test-aud")
	if err != nil {
		t.Fatal(err)
	}
	tokens := make(map[string]string)
	for key, id := range map[string]string{"pres": presA, "treas": treasA, "member": memberA, "userB": userB, "outside": outside, "noName": noNameA} {
		pair, err := tm.IssuePair(id, key+"@example.com", key)
		if err != nil {
			t.Fatal(err)
		}
		tokens[key] = pair.AccessToken
	}
	h := NewHandler(newFakeRepo())
	mux := http.NewServeMux()
	RegisterRoutes(mux, h)
	repo := h.svc.repo.(*fakeRepo)
	return &testEnv{repo: repo, handler: auth.NewHandler(nil, tm, "").AuthMiddleware(mux), tokens: tokens}
}

func (e *testEnv) do(user, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if tok, ok := e.tokens[user]; ok {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}
