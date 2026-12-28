package booking

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGamesRequireBearerAuth(t *testing.T) {
	env := newTestEnv(t)
	req := httptest.NewRequest(http.MethodGet, "/api/teams/"+teamA+"/games", nil)
	rec := httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("sem Bearer: status = %d, quer 401", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/teams/"+teamA+"/games", nil)
	req.Header.Set("Authorization", "Bearer token-invalido")
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("Bearer inválido: status = %d, quer 401", rec.Code)
	}
}

func TestCreateGameRolesAndDefaults(t *testing.T) {
	env := newTestEnv(t)
	starts := env.now.Add(72 * time.Hour)

	g := env.createGame(t, teamA, starts, "", 0)
	if g.VenueName != teamAVen {
		t.Fatalf("venueName default = %q, quer %q", g.VenueName, teamAVen)
	}
	if !g.ClosesAt.Equal(g.StartsAt.Add(-48 * time.Hour)) {
		t.Fatalf("closesAt = %v, quer %v", g.ClosesAt, g.StartsAt.Add(-48*time.Hour))
	}
	if g.ListClosed || g.ConfirmedCount != 0 || g.FirstTimeCount != 0 || g.Confirmed == nil {
		t.Fatalf("Game inicial inválido: %+v", g)
	}

	env.repo.roles[teamA][userOut] = "tesoureira"
	rec, _ := env.do(t, userOut, http.MethodPost, "/api/teams/"+teamA+"/games", map[string]any{
		"startsAt": starts.Add(time.Hour).Format(time.RFC3339), "rentAmountCents": 20000,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("tesoureira criar jogo: status = %d", rec.Code)
	}
	rec, _ = env.do(t, userMem, http.MethodPost, "/api/teams/"+teamA+"/games", map[string]any{
		"startsAt": starts.Add(2 * time.Hour).Format(time.RFC3339), "rentAmountCents": 15000, "venueName": "Ginásio X",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("membro criar jogo: status = %d", rec.Code)
	}
}

func TestCreateGameValidation(t *testing.T) {
	env := newTestEnv(t)
	future := env.now.Add(72 * time.Hour).Format(time.RFC3339)
	cases := []struct {
		name string
		body map[string]any
	}{
		{"passado", map[string]any{"startsAt": env.now.Add(-time.Hour).Format(time.RFC3339), "rentAmountCents": 1000}},
		{"agora nao futuro", map[string]any{"startsAt": env.now.Format(time.RFC3339), "rentAmountCents": 1000}},
		{"aluguel negativo", map[string]any{"startsAt": future, "rentAmountCents": -1}},
		{"sem aluguel", map[string]any{"startsAt": future}},
		{"sem startsAt", map[string]any{"rentAmountCents": 1000}},
		{"startsAt invalido", map[string]any{"startsAt": "amanha", "rentAmountCents": 1000}},
		{"venue grande", map[string]any{"startsAt": future, "rentAmountCents": 1000, "venueName": strings.Repeat("a", 121)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec, m := env.do(t, userMem, http.MethodPost, "/api/teams/"+teamA+"/games", tc.body)
			if rec.Code != http.StatusBadRequest || errCode(m) != "VALIDATION_ERROR" {
				t.Fatalf("status = %d code = %q body = %s", rec.Code, errCode(m), rec.Body.String())
			}
		})
	}
}

func TestListAndGetGames(t *testing.T) {
	env := newTestEnv(t)
	gLate := env.createGame(t, teamA, env.now.Add(72*time.Hour), "Quadra 1", 20000)
	gSoon := env.createGame(t, teamA, env.now.Add(24*time.Hour), "Quadra 2", 18000)
	past := Game{
		ID: newTestUUID(99), TeamID: teamA, StartsAt: env.now.Add(-time.Hour),
		ClosesAt: env.now.Add(-49 * time.Hour), VenueName: "Antiga", RentAmountCents: 100,
		CreatedBy: userOwner, CreatedAt: env.now.Add(-72 * time.Hour),
	}
	if _, err := env.repo.CreateGame(t.Context(), past); err != nil {
		t.Fatal(err)
	}

	rec, m := env.do(t, userMem, http.MethodGet, "/api/teams/"+teamA+"/games", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d", rec.Code)
	}
	games := decodeGames(t, m)
	if len(games) != 3 || !games[0].StartsAt.Equal(past.StartsAt) || !games[1].StartsAt.Equal(gSoon.StartsAt) || !games[2].StartsAt.Equal(gLate.StartsAt) {
		t.Fatalf("ordem/lista inesperada: %+v", games)
	}
	if !strings.Contains(rec.Body.String(), `"confirmed":[]`) {
		t.Fatalf("confirmed deve ser [] e nunca null: %s", rec.Body.String())
	}

	_, m = env.do(t, userMem, http.MethodGet, "/api/teams/"+teamA+"/games?upcoming=true", nil)
	up := decodeGames(t, m)
	if len(up) != 2 || !up[0].StartsAt.Equal(gSoon.StartsAt) || !up[1].StartsAt.Equal(gLate.StartsAt) {
		t.Fatalf("upcoming=true retornou %+v", up)
	}

	rec, _ = env.do(t, userMem, http.MethodGet, "/api/teams/"+teamA+"/games/"+gSoon.ID, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("detalhe status = %d", rec.Code)
	}
	var detail Game
	_ = json.Unmarshal(rec.Body.Bytes(), &detail)
	if detail.ID != gSoon.ID || detail.TeamID != teamA || detail.VenueName != "Quadra 2" || detail.Confirmed == nil {
		t.Fatalf("detalhe inesperado: %+v", detail)
	}
}

func TestCrossTeamAccess(t *testing.T) {
	env := newTestEnv(t)
	gA := env.createGame(t, teamA, env.now.Add(72*time.Hour), "", 1000)
	rec, _ := env.do(t, userOut, http.MethodPost, "/api/teams/"+teamB+"/games", map[string]any{
		"startsAt": env.now.Add(72 * time.Hour).Format(time.RFC3339), "rentAmountCents": 1000,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup game B status = %d", rec.Code)
	}
	var gB Game
	_ = json.Unmarshal(rec.Body.Bytes(), &gB)

	collectionPaths := []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/api/teams/" + teamB + "/games", nil},
		{http.MethodPost, "/api/teams/" + teamB + "/games", map[string]any{"startsAt": env.now.Add(72 * time.Hour).Format(time.RFC3339), "rentAmountCents": 1000}},
	}
	for _, c := range collectionPaths {
		rec, m := env.do(t, userMem, c.method, c.path, c.body)
		if rec.Code != http.StatusForbidden || errCode(m) != "FORBIDDEN" {
			t.Fatalf("cross-team coleção %s %s: status = %d body = %s", c.method, c.path, rec.Code, rec.Body.String())
		}
	}

	for _, path := range []string{"/api/teams/" + teamB + "/games/" + gB.ID} {
		rec, _ := env.do(t, userMem, http.MethodGet, path, nil)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("GET em time sem membership %s: status = %d, quer 403", path, rec.Code)
		}
		rec, _ = env.do(t, userMem, http.MethodPost, path+"/rsvp", map[string]any{"status": "confirmed"})
		if rec.Code != http.StatusForbidden {
			t.Fatalf("RSVP em time sem membership %s: status = %d, quer 403", path, rec.Code)
		}
	}
	pathA := "/api/teams/" + teamA + "/games/" + gB.ID
	rec, m := env.do(t, userMem, http.MethodGet, pathA, nil)
	if rec.Code != http.StatusNotFound || errCode(m) != "NOT_FOUND" {
		t.Fatalf("GET game B sob path time A: status = %d, quer 404", rec.Code)
	}
	rec, _ = env.do(t, userMem, http.MethodPost, pathA+"/rsvp", map[string]any{"status": "confirmed"})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("RSVP game B sob path time A: status = %d, quer 404", rec.Code)
	}

	rec, _ = env.do(t, userOut, http.MethodGet, "/api/teams/"+teamB+"/games/"+gA.ID, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("dono do time B lendo jogo A pelo path de B deve dar 404, veio %d", rec.Code)
	}
}

func errCode(m map[string]any) string {
	e, _ := m["error"].(map[string]any)
	c, _ := e["code"].(string)
	return c
}

func decodeGames(t *testing.T, m map[string]any) []Game {
	t.Helper()
	raw, err := json.Marshal(m["games"])
	if err != nil {
		t.Fatal(err)
	}
	var games []Game
	if err := json.Unmarshal(bytes.TrimSpace(raw), &games); err != nil {
		t.Fatalf("decode games: %v", err)
	}
	return games
}
