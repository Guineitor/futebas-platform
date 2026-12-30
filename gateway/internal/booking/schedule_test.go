package booking

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestParseRachaWeekday(t *testing.T) {
	cases := []struct {
		in   string
		want time.Weekday
		ok   bool
	}{
		{"segunda-feira", time.Monday, true},
		{"terça-feira", time.Tuesday, true},
		{"terca-feira", time.Tuesday, true},
		{"quarta-feira", time.Wednesday, true},
		{"quinta-feira", time.Thursday, true},
		{"sexta-feira", time.Friday, true},
		{"sábado", time.Saturday, true},
		{"sabado", time.Saturday, true},
		{"domingo", time.Sunday, true},
		{" Segunda ", time.Monday, true},
		{"terça", time.Tuesday, true},
		{"terca", time.Tuesday, true},
		{"QUARTA", time.Wednesday, true},
		{"quinta", time.Thursday, true},
		{"sexta", time.Friday, true},
		{"", 0, false},
		{"   ", 0, false},
		{"seg", 0, false},
		{"domingo-feira", 0, false},
	}
	for _, tc := range cases {
		got, ok := ParseRachaWeekday(tc.in)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Fatalf("ParseRachaWeekday(%q) = (%v, %v), quer (%v, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestParseStartTimeHM(t *testing.T) {
	valid := []struct {
		in       string
		hour, mn int
	}{
		{"20:00", 20, 0},
		{"9:30", 9, 30},
		{" 09:05 ", 9, 5},
		{"00:00", 0, 0},
		{"23:59", 23, 59},
		{"20:00:00", 20, 0},
	}
	for _, tc := range valid {
		h, m, ok := ParseStartTimeHM(tc.in)
		if !ok || h != tc.hour || m != tc.mn {
			t.Fatalf("ParseStartTimeHM(%q) = (%d, %d, %v)", tc.in, h, m, ok)
		}
	}
	for _, bad := range []string{"", "24:00", "20:60", "20:0", "200:00", "abc", "20:00:99", "20-00", "-1:00"} {
		if _, _, ok := ParseStartTimeHM(bad); ok {
			t.Fatalf("ParseStartTimeHM(%q) deveria falhar", bad)
		}
	}
}

func TestNextOccurrencesBahia(t *testing.T) {
	// 2027-01-11 é segunda-feira; 20:00 America/Bahia = 23:00 UTC (sem horário de verão).
	mon := time.Date(2027, 1, 11, 20, 0, 0, 0, bahiaLoc)
	if mon.Weekday() != time.Monday {
		t.Fatalf("premissa de calendário: %v não é segunda", mon)
	}
	before := NextOccurrences("segunda-feira", "20:00", 3, time.Date(2027, 1, 11, 10, 0, 0, 0, time.UTC))
	wantFirst := time.Date(2027, 1, 11, 23, 0, 0, 0, time.UTC)
	if len(before) != 3 || !before[0].Equal(wantFirst) || !before[1].Equal(wantFirst.AddDate(0, 0, 7)) || !before[2].Equal(wantFirst.AddDate(0, 0, 14)) {
		t.Fatalf("antes do horário: %+v", before)
	}
	after := NextOccurrences("segunda", "20:00", 3, time.Date(2027, 1, 11, 23, 30, 0, 0, time.UTC))
	wantAfter := wantFirst.AddDate(0, 0, 7)
	if len(after) != 3 || !after[0].Equal(wantAfter) || !after[2].Equal(wantAfter.AddDate(0, 0, 14)) {
		t.Fatalf("depois do horário: %+v", after)
	}
	exact := NextOccurrences("segunda", "20:00", 1, wantFirst)
	if len(exact) != 1 || !exact[0].Equal(wantAfter) {
		t.Fatalf("no horário exato deve pular para semana seguinte (futuro estrito): %+v", exact)
	}
	if got := NextOccurrences("", "20:00", 3, mon); len(got) != 0 {
		t.Fatalf("weekday vazio: %+v", got)
	}
	if got := NextOccurrences("segunda", "99:00", 3, mon); len(got) != 0 {
		t.Fatalf("startTime inválido: %+v", got)
	}
}

func decodeSingleGame(t *testing.T, m map[string]any) Game {
	t.Helper()
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var g Game
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatalf("decode game: %v", err)
	}
	return g
}

func TestEnsureNextMensalIdempotente(t *testing.T) {
	env := newTestEnv(t)
	env.now = time.Date(2027, 1, 11, 10, 0, 0, 0, time.UTC) // segunda 07:00 Bahia
	targets := NextOccurrences("quarta-feira", "20:00", 3, env.now)
	custom := env.createGame(t, teamA, targets[1], "Quadra Custom", 33333)

	// membro pode chamar ensure-next
	rec, m := env.do(t, userMem, http.MethodPost, "/api/teams/"+teamA+"/games/ensure-next", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("ensure-next membro status=%d body=%s", rec.Code, rec.Body.String())
	}
	games := decodeGames(t, m)
	if len(games) != 3 {
		t.Fatalf("esperado 3 games, veio %d", len(games))
	}
	for i, g := range games {
		wantStart := targets[i].UTC()
		if !g.StartsAt.Equal(wantStart) || g.StartsAt.In(bahiaLoc).Weekday() != time.Wednesday {
			t.Fatalf("game[%d] startsAt=%v quer %v", i, g.StartsAt, wantStart)
		}
		if !g.ClosesAt.Equal(wantStart.Add(-48*time.Hour)) || g.ListClosed || g.Confirmed == nil {
			t.Fatalf("game[%d] closes/listClosed inválido: %+v", i, g)
		}
	}
	if games[1].ID != custom.ID || games[1].RentAmountCents != 33333 || games[1].VenueName != "Quadra Custom" {
		t.Fatalf("jogo pré-existente sobrescrito: %+v vs %+v", games[1], custom)
	}
	if games[0].RentAmountCents != 20000 || games[0].VenueName != teamAVen {
		t.Fatalf("defaults do time não aplicados: %+v", games[0])
	}

	rec2, m2 := env.do(t, userOwner, http.MethodPost, "/api/teams/"+teamA+"/games/ensure-next", map[string]any{})
	if rec2.Code != http.StatusOK {
		t.Fatalf("2a chamada status=%d", rec2.Code)
	}
	games2 := decodeGames(t, m2)
	for i := range games2 {
		if games2[i].ID != games[i].ID {
			t.Fatalf("id mudou na 2a chamada em [%d]: %s vs %s", i, games2[i].ID, games[i].ID)
		}
	}
	if len(env.repo.games) != 3 || env.repo.insertCount != 2 {
		t.Fatalf("duplicou jogos: total=%d inserts=%d", len(env.repo.games), env.repo.insertCount)
	}
}

func TestEnsureNextDiariaInvalidaCrossTeamEExternos(t *testing.T) {
	env := newTestEnv(t)
	env.now = time.Date(2027, 1, 11, 10, 0, 0, 0, time.UTC)

	rec, m := env.do(t, userOut, http.MethodPost, "/api/teams/"+teamB+"/games/ensure-next", nil)
	if rec.Code != http.StatusOK || len(decodeGames(t, m)) != 0 || len(env.repo.games) != 0 {
		t.Fatalf("diaria deveria retornar vazio sem gravar: %d %s", rec.Code, rec.Body.String())
	}
	// cross-team: membro de B tentando ensure-next em A
	rec, m = env.do(t, userOut, http.MethodPost, "/api/teams/"+teamA+"/games/ensure-next", nil)
	if rec.Code != http.StatusForbidden || errCode(m) != "FORBIDDEN" {
		t.Fatalf("cross-team ensure-next: %d %s", rec.Code, rec.Body.String())
	}
	rec, _ = env.do(t, "", http.MethodPost, "/api/teams/"+teamA+"/games/ensure-next", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("sem bearer ensure-next: %d", rec.Code)
	}

	s := env.repo.schedules[teamA]
	s.Weekday = ""
	env.repo.schedules[teamA] = s
	rec, m = env.do(t, userMem, http.MethodPost, "/api/teams/"+teamA+"/games/ensure-next", nil)
	if rec.Code != http.StatusOK || len(decodeGames(t, m)) != 0 || len(env.repo.games) != 0 {
		t.Fatalf("weekday vazio mensal: %d %s", rec.Code, rec.Body.String())
	}
	s.Weekday, s.StartTime = "quarta-feira", "99:99"
	env.repo.schedules[teamA] = s
	rec, m = env.do(t, userMem, http.MethodPost, "/api/teams/"+teamA+"/games/ensure-next", nil)
	if rec.Code != http.StatusOK || len(decodeGames(t, m)) != 0 || len(env.repo.games) != 0 {
		t.Fatalf("startTime inválido mensal: %d %s", rec.Code, rec.Body.String())
	}
}

func TestEnsureNextGaranteExternosSemDuplicar(t *testing.T) {
	env := newTestEnv(t)
	env.now = time.Date(2027, 1, 11, 10, 0, 0, 0, time.UTC)
	env.repo.externals[teamA] = []fakeExternal{
		{id: "ext-1", nickname: "Bia Externa", active: true},
		{id: "ext-2", nickname: "Cris Inativa", active: false},
	}
	targets := NextOccurrences("quarta-feira", "20:00", 3, env.now)
	// jogo pré-existente com convidada de mesmo nome (não vinculada) e membro declined
	pre, err := env.repo.CreateGame(t.Context(), Game{
		ID: newUUID(), TeamID: teamA, StartsAt: targets[0].UTC(), ClosesAt: targets[0].UTC().Add(-48 * time.Hour),
		VenueName: teamAVen, RentAmountCents: 20000, CreatedBy: userOwner,
	})
	if err != nil {
		t.Fatal(err)
	}
	guest := "bia externa"
	if _, err := env.repo.UpsertRSVP(t.Context(), teamA, pre.ID, "", RSVPInput{Status: StatusDeclined, GuestName: &guest}, env.now); err != nil {
		t.Fatal(err)
	}
	if _, err := env.repo.UpsertRSVP(t.Context(), teamA, pre.ID, userMem, RSVPInput{Status: StatusDeclined}, env.now); err != nil {
		t.Fatal(err)
	}

	rec, m := env.do(t, userOwner, http.MethodPost, "/api/teams/"+teamA+"/games/ensure-next", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	g0 := decodeGames(t, m)[0]
	if g0.ID != pre.ID || len(g0.Confirmed) != 1 || g0.Confirmed[0].Name != "bia externa" || g0.Confirmed[0].UserID != nil {
		t.Fatalf("externo vinculado incorretamente: %+v", g0)
	}
	// adiciona novo externo depois: chamada seguinte deve ser aditiva e sem duplicar
	env.repo.externals[teamA] = append(env.repo.externals[teamA], fakeExternal{id: "ext-3", nickname: "Duda Nova", active: true})
	_, m = env.do(t, userOwner, http.MethodPost, "/api/teams/"+teamA+"/games/ensure-next", nil)
	g0 = decodeGames(t, m)[0]
	if len(g0.Confirmed) != 2 || g0.ConfirmedCount != 2 {
		t.Fatalf("garantia aditiva de externos falhou: %+v", g0)
	}
	for _, r := range env.repo.rows[pre.ID] {
		if r.userID != nil && (r.status != StatusDeclined || *r.userID != userMem) {
			t.Fatalf("RSVP de membro foi alterado: %+v", r)
		}
	}
}

func TestConfirmDateRBACValidacaoEIdempotencia(t *testing.T) {
	env := newTestEnv(t)
	env.now = time.Date(2027, 1, 11, 10, 0, 0, 0, time.UTC)
	path := "/api/teams/" + teamA + "/games/confirm-date"
	future := time.Date(2027, 2, 10, 20, 0, 0, 0, time.FixedZone("BRT", -3*3600))

	rec, m := env.do(t, userMem, http.MethodPost, path, map[string]any{"startsAt": future.Format(time.RFC3339)})
	if rec.Code != http.StatusForbidden || errCode(m) != "FORBIDDEN_ROLE" {
		t.Fatalf("membro confirm-date: %d %s", rec.Code, rec.Body.String())
	}
	rec, _ = env.do(t, userOut, http.MethodPost, path, map[string]any{"startsAt": future.Format(time.RFC3339)})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-team confirm-date: %d", rec.Code)
	}
	rec, _ = env.do(t, "", http.MethodPost, path, map[string]any{"startsAt": future.Format(time.RFC3339)})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("sem bearer confirm-date: %d", rec.Code)
	}
	for _, bad := range []string{"", "amanha", env.now.Add(-time.Hour).Format(time.RFC3339), env.now.Format(time.RFC3339)} {
		rec, m = env.do(t, userOwner, http.MethodPost, path, map[string]any{"startsAt": bad})
		if rec.Code != http.StatusBadRequest || errCode(m) != "VALIDATION_ERROR" {
			t.Fatalf("data inválida %q: %d %s", bad, rec.Code, rec.Body.String())
		}
	}

	env.repo.externals[teamA] = []fakeExternal{{id: "ext-9", nickname: "Nina Externa", active: true}}
	// userOut passa a tesoureira de A para validar papel tesoureira
	env.repo.roles[teamA][userOut] = "tesoureira"
	rec, m = env.do(t, userOwner, http.MethodPost, path, map[string]any{"startsAt": future.Format(time.RFC3339)})
	if rec.Code != http.StatusOK {
		t.Fatalf("presidente confirm-date: %d %s", rec.Code, rec.Body.String())
	}
	g := decodeSingleGame(t, m)
	wantStart := future.UTC().Truncate(time.Second)
	if g.ID == "" || !g.StartsAt.Equal(wantStart) || !g.ClosesAt.Equal(wantStart.Add(-48*time.Hour)) || g.RentAmountCents != 20000 || g.VenueName != teamAVen {
		t.Fatalf("game confirm-date inválido: %+v", g)
	}
	if g.ConfirmedCount != 1 || g.Confirmed[0].Name != "Nina Externa" {
		t.Fatalf("externo não garantido no confirm-date: %+v", g)
	}

	// tesoureira repete o mesmo instante com offset diferente: mesmo id e sem sobrescrever aluguel
	env.repo.schedules[teamA] = TeamSchedule{PaymentFrequency: "mensal", VenueName: "Outra Quadra", RentAmountCents: 99999}
	rec, m = env.do(t, userOut, http.MethodPost, path, map[string]any{"startsAt": future.UTC().Format(time.RFC3339)})
	g2 := decodeSingleGame(t, m)
	if rec.Code != http.StatusOK || g2.ID != g.ID || g2.RentAmountCents != 20000 || g2.VenueName != teamAVen {
		t.Fatalf("confirm-date repetido deveria reutilizar sem sobrescrever: %d %+v", rec.Code, g2)
	}
	if len(env.repo.games) != 1 {
		t.Fatalf("confirm-date duplicou jogo: %d", len(env.repo.games))
	}
}

func TestEnsureNextReconciliaExternoDeclinadoPorConvidada(t *testing.T) {
	env := newTestEnv(t)
	env.now = time.Date(2027, 1, 11, 10, 0, 0, 0, time.UTC)
	const extID = "ext-p1-bia"
	env.repo.externals[teamA] = []fakeExternal{{id: extID, nickname: "Bia", active: true}}
	path := "/api/teams/" + teamA + "/games/ensure-next"

	rec, m := env.do(t, userOwner, http.MethodPost, path, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("1o ensure-next: %d %s", rec.Code, rec.Body.String())
	}
	gameID := decodeGames(t, m)[0].ID

	nick := "bia"
	if _, err := env.repo.UpsertRSVP(t.Context(), teamA, gameID, "", RSVPInput{Status: StatusDeclined, GuestName: &nick}, env.now); err != nil {
		t.Fatalf("upsert guest declined: %v", err)
	}
	if len(env.repo.rows[gameID]) != 1 {
		t.Fatalf("upsert de convidada deveria reutilizar linha do externo: %+v", env.repo.rows[gameID])
	}

	rec, m = env.do(t, userOwner, http.MethodPost, path, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("2o ensure-next: %d %s", rec.Code, rec.Body.String())
	}
	g := decodeGames(t, m)[0]
	if len(env.repo.rows[gameID]) != 1 || g.ConfirmedCount != 1 {
		t.Fatalf("esperado 1 RSVP confirmado apos reconciliacao: rows=%d game=%+v", len(env.repo.rows[gameID]), g)
	}
	for _, r := range env.repo.rows[gameID] {
		if r.externalID == nil || *r.externalID != extID || r.userID != nil || r.status != StatusConfirmed {
			t.Fatalf("RSVP do externo nao reconciliado: %+v", r)
		}
	}
}

func TestEnsureNextReconciliaNicknameDeExternoInativo(t *testing.T) {
	env := newTestEnv(t)
	env.now = time.Date(2027, 1, 11, 10, 0, 0, 0, time.UTC)
	env.repo.externals[teamA] = []fakeExternal{{id: "ext-e1", nickname: "Bia", active: true}}
	path := "/api/teams/" + teamA + "/games/ensure-next"

	rec, m := env.do(t, userOwner, http.MethodPost, path, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("1o ensure-next: %d %s", rec.Code, rec.Body.String())
	}
	gameID := decodeGames(t, m)[0].ID

	// E1 desativa e E2 ativa reutiliza o mesmo nickname (permitido pelo indice parcial).
	env.repo.externals[teamA] = []fakeExternal{
		{id: "ext-e1", nickname: "Bia", active: false},
		{id: "ext-e2", nickname: "Bia", active: true},
	}
	rec, m = env.do(t, userOwner, http.MethodPost, path, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("2o ensure-next: %d %s", rec.Code, rec.Body.String())
	}
	g := decodeGames(t, m)[0]
	if len(env.repo.rows[gameID]) != 1 || g.ConfirmedCount != 1 {
		t.Fatalf("esperado 1 linha reconciliada para E2: rows=%d game=%+v", len(env.repo.rows[gameID]), g)
	}
	for _, r := range env.repo.rows[gameID] {
		if r.externalID == nil || *r.externalID != "ext-e2" || r.status != StatusConfirmed {
			t.Fatalf("linha nao reconciliada para E2: %+v", r)
		}
		// Nunca rouba linha vinculada a outro externo ativo (ex.: externo ativo de outro time).
		otherActive := "ext-outro-ativo"
		r.externalID = &otherActive
		r.status = StatusDeclined
	}
	env.repo.externals[teamB] = []fakeExternal{{id: "ext-outro-ativo", nickname: "Bia", active: true}}
	env.do(t, userOwner, http.MethodPost, path, nil)
	if len(env.repo.rows[gameID]) != 1 {
		t.Fatalf("duplicou linha ao proteger externo ativo: %+v", env.repo.rows[gameID])
	}
	for _, r := range env.repo.rows[gameID] {
		if r.externalID == nil || *r.externalID != "ext-outro-ativo" || r.status != StatusDeclined {
			t.Fatalf("linha de outro externo ativo foi roubada/alterada: %+v", r)
		}
	}
}
