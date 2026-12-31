package booking

import (
	"net/http"
	"testing"
	"time"
)

func TestNextDueDateClamp31(t *testing.T) {
	cases := []struct {
		name   string
		dueDay int
		now    time.Time
		want   time.Time
	}{
		{"31_em_abril_clampa_30", 31, time.Date(2027, 4, 10, 12, 0, 0, 0, bahiaLoc), time.Date(2027, 4, 30, 0, 0, 0, 0, bahiaLoc)},
		{"31_em_fevereiro_nao_bissexto_clampa_28", 31, time.Date(2027, 2, 1, 12, 0, 0, 0, bahiaLoc), time.Date(2027, 2, 28, 0, 0, 0, 0, bahiaLoc)},
		{"29_em_fevereiro_nao_bissexto_clampa_28", 29, time.Date(2027, 2, 10, 12, 0, 0, 0, bahiaLoc), time.Date(2027, 2, 28, 0, 0, 0, 0, bahiaLoc)},
		{"29_em_fevereiro_bissexto", 29, time.Date(2028, 2, 10, 12, 0, 0, 0, bahiaLoc), time.Date(2028, 2, 29, 0, 0, 0, 0, bahiaLoc)},
		{"30_em_abril", 30, time.Date(2027, 4, 1, 12, 0, 0, 0, bahiaLoc), time.Date(2027, 4, 30, 0, 0, 0, 0, bahiaLoc)},
		{"31_em_marco", 31, time.Date(2027, 3, 1, 12, 0, 0, 0, bahiaLoc), time.Date(2027, 3, 31, 0, 0, 0, 0, bahiaLoc)},
		{"32_invalido_cai_no_dia_1", 32, time.Date(2027, 4, 10, 12, 0, 0, 0, bahiaLoc), time.Date(2027, 5, 1, 0, 0, 0, 0, bahiaLoc)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := nextDueDate(intPtr(tc.dueDay), tc.now)
			if !got.Equal(tc.want) {
				t.Fatalf("nextDueDate(%d) = %v, quer %v", tc.dueDay, got, tc.want)
			}
		})
	}
}

func TestMonthlyWindowTargetsMultiMultiplosDias(t *testing.T) {
	// segunda 04/01/2027 09:00 Bahia; vencimento dia 15 → 15/01 00:00 Bahia
	now := time.Date(2027, 1, 4, 12, 0, 0, 0, time.UTC)
	got := monthlyWindowTargetsMulti([]string{"terça-feira", "quinta-feira"}, "", "20:00", intPtr(15), now)
	windowEnd := nextDueDate(intPtr(15), now)
	if len(got) != 4 {
		t.Fatalf("esperado 4 datas (ter 5, qui 7, ter 12, qui 14), veio %d: %v", len(got), got)
	}
	wantDays := map[time.Weekday]bool{time.Tuesday: false, time.Thursday: false}
	seen := map[time.Time]bool{}
	for i, ts := range got {
		local := ts.In(bahiaLoc)
		if !ts.After(now) || !ts.Before(windowEnd) {
			t.Fatalf("data fora da janela (%v..%v): %v", now, windowEnd, ts)
		}
		if _, ok := wantDays[local.Weekday()]; !ok {
			t.Fatalf("weekday inesperado %v em %v", local.Weekday(), local)
		}
		wantDays[local.Weekday()] = true
		if local.Hour() != 20 || local.Minute() != 0 {
			t.Fatalf("horário inesperado: %v", local)
		}
		if seen[ts] {
			t.Fatalf("data duplicada: %v", ts)
		}
		seen[ts] = true
		if i > 0 && !ts.After(got[i-1]) {
			t.Fatalf("ordem não crescente: %v", got)
		}
	}
	for wd, found := range wantDays {
		if !found {
			t.Fatalf("weekday %v ausente no resultado", wd)
		}
	}
}

func TestMonthlyWindowTargetsMultiJanelaCurtaMinimoTres(t *testing.T) {
	// qui 14/01/2027 12:00 Bahia, vencimento 15/01 → janela vazia; completa 3 futuras de ter/qui
	now := time.Date(2027, 1, 14, 15, 0, 0, 0, time.UTC)
	got := monthlyWindowTargetsMulti([]string{"terça-feira", "quinta-feira"}, "", "20:00", intPtr(15), now)
	if len(got) != 3 {
		t.Fatalf("esperado mínimo 3 datas, veio %d: %v", len(got), got)
	}
	allowed := map[time.Weekday]bool{time.Tuesday: true, time.Thursday: true}
	for i, ts := range got {
		if !ts.After(now) || !allowed[ts.In(bahiaLoc).Weekday()] {
			t.Fatalf("data inválida no complemento: %v", ts.In(bahiaLoc))
		}
		if i > 0 && !ts.After(got[i-1]) {
			t.Fatalf("não ordenado: %v", got)
		}
	}

	// caso com 1 ocorrência na janela (quarta 13/01 antes das 20h, vencimento 15/01, dias qua+sex)
	now2 := time.Date(2027, 1, 13, 11, 0, 0, 0, time.UTC)
	got2 := monthlyWindowTargetsMulti([]string{"quarta-feira", "sexta-feira"}, "", "20:00", intPtr(15), now2)
	if len(got2) != 3 || !got2[0].Equal(time.Date(2027, 1, 13, 20, 0, 0, 0, bahiaLoc)) {
		t.Fatalf("esperado jogo da janela preservado + complemento até 3: %v", got2)
	}
}

func TestMonthlyWindowTargetsMultiFallbackLegadoEInvalidos(t *testing.T) {
	now := time.Date(2027, 1, 4, 12, 0, 0, 0, time.UTC)
	legacy := monthlyWindowTargets("quarta-feira", "20:00", intPtr(15), now)
	for _, got := range [][]time.Time{
		monthlyWindowTargetsMulti(nil, "quarta-feira", "20:00", intPtr(15), now),
		monthlyWindowTargetsMulti([]string{"inválido"}, "quarta-feira", "20:00", intPtr(15), now),
		monthlyWindowTargetsMulti([]string{"quarta-feira"}, "terça-feira", "20:00", intPtr(15), now),
	} {
		if len(got) != len(legacy) || (len(got) > 0 && !got[0].Equal(legacy[0])) {
			t.Fatalf("single-day/fallback divergiu do legado: %v vs %v", got, legacy)
		}
	}
	if got := monthlyWindowTargetsMulti([]string{"terça-feira"}, "", "99:99", intPtr(15), now); len(got) != 0 {
		t.Fatalf("startTime inválido deveria retornar vazio: %v", got)
	}
	if got := monthlyWindowTargetsMulti(nil, "", "20:00", intPtr(15), now); len(got) != 0 {
		t.Fatalf("weekdays e legacy vazios deveria retornar vazio: %v", got)
	}
}

func TestTeamLockedBloqueiaMutacoesMasNaoLeituraNemRSVP(t *testing.T) {
	env := newTestEnv(t)
	env.now = time.Date(2027, 1, 11, 10, 0, 0, 0, time.UTC)
	created := env.createGame(t, teamA, env.now.Add(72*time.Hour), "", 20000)
	lockedAt := env.now.Add(-time.Hour)
	s := env.repo.schedules[teamA]
	s.LockedAt = &lockedAt
	env.repo.schedules[teamA] = s

	for _, tc := range []struct {
		path string
		body any
	}{
		{"/api/teams/" + teamA + "/games/ensure-next", nil},
		{"/api/teams/" + teamA + "/games", map[string]any{"startsAt": env.now.Add(96 * time.Hour).Format(time.RFC3339), "rentAmountCents": 20000}},
		{"/api/teams/" + teamA + "/games/confirm-date", map[string]any{"startsAt": env.now.Add(120 * time.Hour).Format(time.RFC3339)}},
	} {
		rec, m := env.do(t, userOwner, http.MethodPost, tc.path, tc.body)
		if rec.Code != http.StatusConflict || errCode(m) != "TEAM_LOCKED" {
			t.Fatalf("mutação em racha travado %s deveria dar 409 TEAM_LOCKED: %d %s", tc.path, rec.Code, rec.Body.String())
		}
	}

	rec, _ := env.do(t, userMem, http.MethodGet, "/api/teams/"+teamA+"/games", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /games em racha travado deveria ser 200: %d", rec.Code)
	}
	rec, _ = env.do(t, userMem, http.MethodPost, "/api/teams/"+teamA+"/games/"+created.ID+"/rsvp", map[string]any{"status": "confirmed"})
	if rec.Code != http.StatusOK {
		t.Fatalf("RSVP em racha travado deveria continuar permitido: %d", rec.Code)
	}
}
