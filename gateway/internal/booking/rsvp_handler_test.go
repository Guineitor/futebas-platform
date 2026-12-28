package booking

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func decodeGameBody(t *testing.T, body []byte) Game {
	t.Helper()
	var g Game
	if err := json.Unmarshal(body, &g); err != nil {
		t.Fatalf("decode game: %v", err)
	}
	return g
}

func TestListClosedExact48hBoundary(t *testing.T) {
	env := newTestEnv(t)
	g := env.createGame(t, teamA, env.now.Add(72*time.Hour), "", 20000)

	env.now = g.ClosesAt.Add(-time.Second) // 48h+1s antes do início: ainda aberta
	rec, m := env.do(t, userMem, http.MethodGet, "/api/teams/"+teamA+"/games/"+g.ID, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d", rec.Code)
	}
	b, _ := json.Marshal(m)
	if got := decodeGameBody(t, b); got.ListClosed {
		t.Fatalf("em closesAt-1s listClosed deveria ser false")
	}
	rec, _ = env.do(t, userMem, http.MethodPost, "/api/teams/"+teamA+"/games/"+g.ID+"/rsvp", map[string]any{"status": "confirmed"})
	if rec.Code != http.StatusOK {
		t.Fatalf("confirmar em closesAt-1s deveria passar: %d %s", rec.Code, rec.Body.String())
	}

	env.now = g.ClosesAt // exatamente 48h antes do início: fechada
	rec, _ = env.do(t, userMem, http.MethodGet, "/api/teams/"+teamA+"/games/"+g.ID, nil)
	got := decodeGameBody(t, rec.Body.Bytes())
	if !got.ListClosed || got.ConfirmedCount != 1 {
		t.Fatalf("em closesAt exato listClosed deveria ser true: %+v", got)
	}
	rec, m = env.do(t, userOwner, http.MethodPost, "/api/teams/"+teamA+"/games/"+g.ID+"/rsvp", map[string]any{"status": "confirmed"})
	if rec.Code != http.StatusConflict || errCode(m) != "LIST_CLOSED" {
		t.Fatalf("confirmar em closesAt: status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestClosedListBlocksConfirmButAllowsDecline(t *testing.T) {
	env := newTestEnv(t)
	g := env.createGame(t, teamA, env.now.Add(72*time.Hour), "", 20000)
	rsvpPath := "/api/teams/" + teamA + "/games/" + g.ID + "/rsvp"

	rec, _ := env.do(t, userMem, http.MethodPost, rsvpPath, map[string]any{"status": "confirmed"})
	if rec.Code != http.StatusOK {
		t.Fatalf("setup RSVP mem: %d", rec.Code)
	}
	rec, _ = env.do(t, userOwner, http.MethodPost, rsvpPath, map[string]any{"status": "declined"})
	if rec.Code != http.StatusOK {
		t.Fatalf("setup RSVP owner: %d", rec.Code)
	}

	env.now = g.ClosesAt.Add(time.Minute) // após fechamento
	before := decodeGameBody(t, mustGetGame(t, env, g.ID))

	rec, m := env.do(t, userOwner, http.MethodPost, rsvpPath, map[string]any{"status": "confirmed"})
	if rec.Code != http.StatusConflict || errCode(m) != "LIST_CLOSED" {
		t.Fatalf("declined -> confirmed após fechamento: status = %d body = %s", rec.Code, rec.Body.String())
	}
	rec, m = env.do(t, userMem, http.MethodPost, rsvpPath, map[string]any{"status": "confirmed", "isFirstTime": true})
	if rec.Code != http.StatusConflict || errCode(m) != "LIST_CLOSED" {
		t.Fatalf("re-confirmar já confirmado após fechamento: status = %d", rec.Code)
	}
	after := decodeGameBody(t, mustGetGame(t, env, g.ID))
	if after.ConfirmedCount != before.ConfirmedCount || after.FirstTimeCount != before.FirstTimeCount ||
		len(after.Confirmed) != 1 || after.Confirmed[0].RsvpID != before.Confirmed[0].RsvpID {
		t.Fatalf("409 LIST_CLOSED alterou linha: antes=%+v depois=%+v", before, after)
	}

	rec, m = env.do(t, userMem, http.MethodPost, rsvpPath, map[string]any{"status": "cancelado"})
	if rec.Code != http.StatusBadRequest || errCode(m) != "VALIDATION_ERROR" {
		t.Fatalf("status inválido deveria dar 400: %d", rec.Code)
	}

	rec, _ = env.do(t, userMem, http.MethodPost, rsvpPath, map[string]any{"status": "declined"})
	if rec.Code != http.StatusOK {
		t.Fatalf("declined após fechamento deveria dar 200: %d %s", rec.Code, rec.Body.String())
	}
	declined := decodeGameBody(t, rec.Body.Bytes())
	if declined.ConfirmedCount != 0 || len(declined.Confirmed) != 0 || declined.FirstTimeCount != 0 {
		t.Fatalf("declined após fechamento deveria zerar confirmadas: %+v", declined)
	}
}

func TestOwnRSVPUpsertNoDuplicate(t *testing.T) {
	env := newTestEnv(t)
	g := env.createGame(t, teamA, env.now.Add(72*time.Hour), "", 20000)
	rsvpPath := "/api/teams/" + teamA + "/games/" + g.ID + "/rsvp"

	_, _ = env.do(t, userMem, http.MethodPost, rsvpPath, map[string]any{"status": "confirmed"})
	rec, _ := env.do(t, userMem, http.MethodPost, rsvpPath, map[string]any{"status": "confirmed", "isFirstTime": true})
	got := decodeGameBody(t, rec.Body.Bytes())
	if got.ConfirmedCount != 1 || got.FirstTimeCount != 1 || len(got.Confirmed) != 1 {
		t.Fatalf("upsert duplicou contador: %+v", got)
	}
	if got.Confirmed[0].UserID == nil || *got.Confirmed[0].UserID != userMem || got.Confirmed[0].Name != "Bia Membra" || !got.Confirmed[0].IsFirstTime {
		t.Fatalf("ConfirmedPerson da usuária incorreto: %+v", got.Confirmed[0])
	}
	firstRsvpID := got.Confirmed[0].RsvpID

	_, _ = env.do(t, userMem, http.MethodPost, rsvpPath, map[string]any{"status": "declined"})
	_, _ = env.do(t, userMem, http.MethodPost, rsvpPath, map[string]any{"status": "confirmed"})
	_, _ = env.do(t, userOwner, http.MethodPost, rsvpPath, map[string]any{"status": "confirmed"})
	rec, _ = env.do(t, userMem, http.MethodGet, "/api/teams/"+teamA+"/games/"+g.ID, nil)
	got = decodeGameBody(t, rec.Body.Bytes())
	if got.ConfirmedCount != 2 || len(got.Confirmed) != 2 || got.Confirmed[0].RsvpID != firstRsvpID {
		t.Fatalf("re-upsert após declined duplicou ou trocou rsvpId: %+v", got)
	}
}

func TestGuestRSVPAndFirstTime(t *testing.T) {
	env := newTestEnv(t)
	g := env.createGame(t, teamA, env.now.Add(72*time.Hour), "", 20000)
	rsvpPath := "/api/teams/" + teamA + "/games/" + g.ID + "/rsvp"

	rec, _ := env.do(t, userMem, http.MethodPost, rsvpPath, map[string]any{
		"status": "confirmed", "guestName": "Carla Nova", "isFirstTime": true,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("criar convidada: status = %d body = %s", rec.Code, rec.Body.String())
	}
	got := decodeGameBody(t, rec.Body.Bytes())
	if got.ConfirmedCount != 1 || got.FirstTimeCount != 1 || len(got.Confirmed) != 1 {
		t.Fatalf("contagem convidada: %+v", got)
	}
	p := got.Confirmed[0]
	if p.UserID != nil || p.Name != "Carla Nova" || !p.IsFirstTime || p.RsvpID == "" {
		t.Fatalf("convidada deveria ter userId null e isFirstTime true: %+v", p)
	}

	rec, _ = env.do(t, userOwner, http.MethodPost, rsvpPath, map[string]any{
		"status": "confirmed", "guestName": "  carla NOVA ", "isFirstTime": false,
	})
	got = decodeGameBody(t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || got.ConfirmedCount != 1 || got.FirstTimeCount != 0 || got.Confirmed[0].RsvpID != p.RsvpID {
		t.Fatalf("unicidade case-insensitive de convidada falhou: status=%d %+v", rec.Code, got)
	}

	invalidNames := []string{"", "A", "   ", strings.Repeat("x", 81)}
	for _, name := range invalidNames {
		rec, m := env.do(t, userMem, http.MethodPost, rsvpPath, map[string]any{"status": "confirmed", "guestName": name})
		if rec.Code != http.StatusBadRequest || errCode(m) != "VALIDATION_ERROR" {
			t.Fatalf("guestName %q deveria dar 400, veio %d", name, rec.Code)
		}
	}
	for _, name := range []string{"Li", strings.Repeat("x", 80)} {
		rec, _ = env.do(t, userMem, http.MethodPost, rsvpPath, map[string]any{"status": "confirmed", "guestName": name})
		if rec.Code != http.StatusOK {
			t.Fatalf("guestName limite %q deveria dar 200, veio %d", name, rec.Code)
		}
	}
}

func mustGetGame(t *testing.T, env *testEnv, gameID string) []byte {
	t.Helper()
	rec, _ := env.do(t, userMem, http.MethodGet, "/api/teams/"+teamA+"/games/"+gameID, nil)
	return rec.Body.Bytes()
}
