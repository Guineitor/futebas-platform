package ledger

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"futebas/gateway/internal/auth"
	"futebas/gateway/internal/token"
)

const (
	teamA   = "11111111-1111-1111-1111-111111111111"
	teamB   = "22222222-2222-2222-2222-222222222222"
	uTreasA = "u-treas-a"
	uPresA  = "u-pres-a"
	uMemA   = "u-mem-a"
	uTreasB = "u-treas-b"
)

type testEnv struct {
	repo    *fakeRepo
	svc     *Service
	h       *Handler
	handler http.Handler
	tokens  *token.Manager
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	tokens, err := token.NewManager("0123456789abcdef0123456789abcdef", "test-iss", "test-aud")
	if err != nil {
		t.Fatalf("token manager: %v", err)
	}
	repo := newFakeRepo()
	svc := NewService(repo)
	h := NewHandler(svc)
	mux := http.NewServeMux()
	RegisterRoutes(mux, h)
	authH := auth.NewHandler(nil, tokens, "")
	e := &testEnv{repo: repo, svc: svc, h: h, handler: authH.AuthMiddleware(mux), tokens: tokens}
	seedDefaultFixtures(e.repo)
	return e
}

func seedDefaultFixtures(r *fakeRepo) {
	r.setRole(teamA, uTreasA, RoleTesoureira)
	r.setRole(teamA, uPresA, RolePresidente)
	r.setRole(teamA, uMemA, RoleMembro)
	r.setRole(teamB, uTreasB, RoleTesoureira)
	r.games["game-a"] = fakeGame{teamID: teamA, rentCents: 20000}
	r.games["game-b"] = fakeGame{teamID: teamB, rentCents: 9000}
}

func (e *testEnv) request(method, path, userID string, body *string) (int, []byte) {
	var reader *strings.Reader
	if body != nil {
		reader = strings.NewReader(*body)
	} else {
		reader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if userID != "" {
		pair, err := e.tokens.IssuePair(userID, userID+"@example.com", userID)
		if err != nil {
			panic(err)
		}
		req.Header.Set("Authorization", "Bearer "+pair.AccessToken)
	}
	rr := httptest.NewRecorder()
	e.handler.ServeHTTP(rr, req)
	return rr.Code, rr.Body.Bytes()
}

func (e *testEnv) mustCode(t *testing.T, got int, want int, raw []byte) {
	t.Helper()
	if got != want {
		t.Fatalf("status = %d, esperado %d; body=%s", got, want, string(raw))
	}
}

func decodeInto(t *testing.T, raw []byte, dst any) {
	t.Helper()
	if err := json.Unmarshal(raw, dst); err != nil {
		t.Fatalf("json inválido: %v; raw=%s", err, string(raw))
	}
}

func errorCode(t *testing.T, raw []byte) string {
	t.Helper()
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	decodeInto(t, raw, &body)
	return body.Error.Code
}

func strPtr(s string) *string { return &s }
