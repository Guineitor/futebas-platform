package booking

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"futebas/gateway/internal/auth"
	"futebas/gateway/internal/token"
)

type testEnv struct {
	srv  http.Handler
	repo *fakeRepo
	mgr  *token.Manager
	now  time.Time
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	env := &testEnv{repo: newFakeRepo(), now: time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)}
	mgr, err := token.NewManager("01234567890123456789012345678901", "futebas-gateway", "futebas-app")
	if err != nil {
		t.Fatalf("token manager: %v", err)
	}
	env.mgr = mgr
	h := NewHandler(env.repo, WithClock(func() time.Time { return env.now }))
	mux := http.NewServeMux()
	RegisterRoutes(mux, h)
	env.srv = auth.NewHandler(nil, mgr, "").AuthMiddleware(mux)
	return env
}

func (e *testEnv) token(t *testing.T, userID string) string {
	t.Helper()
	pair, err := e.mgr.IssuePair(userID, "u@futebas.test", "Usuária")
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	return pair.AccessToken
}

func (e *testEnv) do(t *testing.T, userID, method, path string, body any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var raw []byte
	if body != nil {
		var err error
		raw, err = json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	if userID != "" {
		req.Header.Set("Authorization", "Bearer "+e.token(t, userID))
	}
	rec := httptest.NewRecorder()
	e.srv.ServeHTTP(rec, req)
	var parsed map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &parsed)
	return rec, parsed
}

func (e *testEnv) createGame(t *testing.T, teamID string, startsAt time.Time, venue string, rent int64) Game {
	t.Helper()
	body := map[string]any{"startsAt": startsAt.Format(time.RFC3339), "rentAmountCents": rent}
	if venue != "" {
		body["venueName"] = venue
	}
	rec, m := e.do(t, userOwner, http.MethodPost, "/api/teams/"+teamID+"/games", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("createGame status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var g Game
	b, _ := json.Marshal(m)
	if err := json.Unmarshal(b, &g); err != nil {
		t.Fatalf("decode game: %v", err)
	}
	return g
}
