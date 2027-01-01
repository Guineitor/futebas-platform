package booking

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"futebas/gateway/internal/auth"
	"futebas/gateway/internal/team"
	"futebas/gateway/internal/token"
)

func TestMonthlyWindowTargetsSlotsHorariosPorSlot(t *testing.T) {
	now := time.Date(2027, 1, 4, 12, 0, 0, 0, time.UTC) // segunda 09:00 Bahia
	slots := []ScheduleSlot{
		{Weekday: "terça-feira", StartTime: "10:00"},
		{Weekday: "quinta-feira", StartTime: "22:00"},
	}
	got := monthlyWindowTargetsSlots(slots, nil, "", "20:00", intPtr(28), now)
	if len(got) < 3 {
		t.Fatalf("esperado >= 3 datas, veio %d: %v", len(got), got)
	}
	for i, ts := range got {
		local := ts.In(bahiaLoc)
		if local.Weekday() == time.Tuesday && local.Hour() == 10 && local.Minute() == 0 {
			continue
		}
		if local.Weekday() == time.Thursday && local.Hour() == 22 && local.Minute() == 0 {
			continue
		}
		t.Fatalf("timestamp %d fora dos slots (ter 10:00 / qui 22:00 Bahia): %v", i, local)
	}
	for i := 1; i < len(got); i++ {
		if !got[i].After(got[i-1]) {
			t.Fatalf("datas duplicadas ou fora de ordem: %v", got)
		}
	}

	// Terça 10:00 e quinta 22:00 específicos da 1ª semana devem existir.
	wantTue := time.Date(2027, 1, 5, 10, 0, 0, 0, bahiaLoc)
	wantThu := time.Date(2027, 1, 7, 22, 0, 0, 0, bahiaLoc)
	if !got[0].Equal(wantTue) || !got[1].Equal(wantThu) {
		t.Fatalf("primeiras datas = %v, quer [%v, %v]", got[:2], wantTue, wantThu)
	}
}

func TestMonthlyWindowTargetsSlotsMinimo3DedupEFallback(t *testing.T) {
	now := time.Date(2027, 1, 14, 15, 0, 0, 0, time.UTC) // quinta 12:00 Bahia, vencimento 15/01
	slots := []ScheduleSlot{
		{Weekday: "terça-feira", StartTime: "10:00"},
		{Weekday: "terca", StartTime: "20:00"}, // weekday repetido -> ignorado
		{Weekday: "inexistente", StartTime: "10:00"},
		{Weekday: "quinta-feira", StartTime: "99:99"}, // horário inválido -> ignorado
		{Weekday: "quinta", StartTime: "22:00"},
	}
	got := monthlyWindowTargetsSlots(slots, nil, "", "20:00", intPtr(15), now)
	if len(got) < 3 {
		t.Fatalf("esperado mínimo 3 mesmo com janela curta e slots inválidos: %v", got)
	}
	for i, ts := range got {
		local := ts.In(bahiaLoc)
		if local.Weekday() != time.Tuesday && local.Weekday() != time.Thursday {
			t.Fatalf("weekday não permitido: %v", local)
		}
		if i > 0 && !ts.After(got[i-1]) {
			t.Fatalf("não ordenado ou duplicado: %v", got)
		}
	}

	// 1 único slot preserva exatamente monthlyWindowTargets (inclusive janela de 1 data).
	single := monthlyWindowTargetsSlots([]ScheduleSlot{{Weekday: "terça", StartTime: "10:00"}}, nil, "", "20:00", intPtr(10), now)
	wantSingle := monthlyWindowTargets("terça", "10:00", intPtr(10), now)
	if len(single) != len(wantSingle) || (len(single) > 0 && !single[0].Equal(wantSingle[0])) {
		t.Fatalf("1 slot divergiu de monthlyWindowTargets: %v vs %v", single, wantSingle)
	}

	// Fallback legado de weekdays com startTime único = monthlyWindowTargetsMulti.
	legacyGot := monthlyWindowTargetsSlots(nil, []string{"terça-feira", "quinta-feira"}, "", "20:00", intPtr(15), now)
	legacyWant := monthlyWindowTargetsMulti([]string{"terça-feira", "quinta-feira"}, "", "20:00", intPtr(15), now)
	if len(legacyGot) != len(legacyWant) {
		t.Fatalf("fallback legado tamanho %d != %d", len(legacyGot), len(legacyWant))
	}
	for i := range legacyGot {
		if !legacyGot[i].Equal(legacyWant[i]) {
			t.Fatalf("fallback legado divergiu em [%d]", i)
		}
	}
	if empty := monthlyWindowTargetsSlots([]ScheduleSlot{{Weekday: "x", StartTime: "bad"}}, nil, "", "20:00", nil, now); len(empty) != 0 {
		t.Fatalf("todos slots inválidos deveria retornar vazio: %v", empty)
	}
	if nilDue := monthlyWindowTargetsSlots(slots[:1], nil, "", "", nil, now); len(nilDue) == 0 {
		t.Fatalf("dueDay nil com 1 slot não deveria panicar nem ficar vazio")
	}
}

func TestScheduleSlotsEnsureNextEPresencaPostgres(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL não definido: pulando teste SQL de slots e presença mensal")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("conectar admin: %v", err)
	}
	defer admin.Close(ctx)

	schema := "booking_slots_" + strings.ReplaceAll(newUUID(), "-", "")[:16]
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("criar schema: %v", err)
	}
	defer func() { _, _ = admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE") }()

	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	if _, err := pool.Exec(ctx, auth.MigrationSQL+sliceTablesDDL+team.PaymentMigrationSQL+team.Lote5MigrationSQL+team.LedgerBaixasMigrationSQL+team.MensalCutoffMigrationSQL+team.MensalConfigAuditMigrationSQL+team.Lote7UxMigrationSQL); err != nil {
		t.Fatalf("migrations: %v", err)
	}

	uPres := insertUser(t, ctx, pool, "pres@slots.test", "Ana Pres")
	uMem := insertUser(t, ctx, pool, "mem@slots.test", "Bia Mem")
	uOut := insertUser(t, ctx, pool, "out@slots.test", "Fora")
	teamM, teamD := newUUID(), newUUID()
	insertTeam(t, ctx, pool, teamM, uPres, "Quadra Slots")
	insertTeam(t, ctx, pool, teamD, uPres, "Quadra Diaria")
	insertMember(t, ctx, pool, teamM, uPres, "presidente")
	insertMember(t, ctx, pool, teamM, uMem, "membro")
	insertMember(t, ctx, pool, teamD, uPres, "presidente")
	insertMember(t, ctx, pool, teamD, uMem, "membro")

	if _, err := pool.Exec(ctx,
		`UPDATE teams SET payment_frequency='mensal', payment_due_day=28, weekday='terça-feira',
		        start_time='20:00', weekdays='{"terça-feira","quinta-feira"}',
		        schedule_slots=$2::jsonb
		 WHERE id=$1`, teamM,
		`[{"weekday":"terça-feira","startTime":"10:00"},{"weekday":"quinta-feira","startTime":"22:00"}]`); err != nil {
		t.Fatalf("update teamM slots: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`UPDATE teams SET payment_frequency='diaria', weekday='quarta-feira', start_time='19:30' WHERE id=$1`, teamD); err != nil {
		t.Fatal(err)
	}

	sched, err := NewPgRepository(pool).TeamSchedule(ctx, teamM)
	if err != nil || len(sched.ScheduleSlots) != 2 || sched.ScheduleSlots[1].StartTime != "22:00" {
		t.Fatalf("TeamSchedule.ScheduleSlots = %+v err=%v", sched.ScheduleSlots, err)
	}

	mgr, err := token.NewManager("01234567890123456789012345678901", "futebas-gateway", "futebas-app")
	if err != nil {
		t.Fatal(err)
	}
	fixedNow := time.Date(2027, 1, 4, 12, 0, 0, 0, time.UTC) // segunda 09:00 Bahia
	srv := auth.NewHandler(nil, mgr, "").AuthMiddleware(bookingRoutesWithClock(pool, fixedNow))

	call := func(uid, method, path, body string) (int, map[string]any) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if uid != "" {
			tok, err := mgr.IssuePair(uid, "x@slots.test", "X")
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		var m map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &m)
		return rec.Code, m
	}

	t.Run("ensure_next_slots_distintos_idempotente", func(t *testing.T) {
		path := "/api/teams/" + teamM + "/games/ensure-next"
		code, m := call(uPres, http.MethodPost, path, `{}`)
		if code != http.StatusOK {
			t.Fatalf("ensure-next: %d %v", code, m)
		}
		g1 := decodeGames(t, m)
		if len(g1) < 3 {
			t.Fatalf("esperado >=3 jogos, veio %d", len(g1))
		}
		seenStart := map[time.Time]bool{}
		for i, g := range g1 {
			local := g.StartsAt.In(bahiaLoc)
			tue := local.Weekday() == time.Tuesday && local.Hour() == 10 && local.Minute() == 0
			thu := local.Weekday() == time.Thursday && local.Hour() == 22 && local.Minute() == 0
			if !tue && !thu {
				t.Fatalf("jogo em horário fora dos slots: %v", local)
			}
			if seenStart[g.StartsAt] {
				t.Fatalf("starts_at duplicado: %v", g.StartsAt)
			}
			seenStart[g.StartsAt] = true
			if i > 0 && !g.StartsAt.After(g1[i-1].StartsAt) {
				t.Fatalf("jogos fora de ordem: %v", g1)
			}
			if !g.ClosesAt.Equal(g.StartsAt) {
				t.Fatalf("mensal closes_at deveria ser starts_at: %+v", g)
			}
		}
		code, m2 := call(uMem, http.MethodPost, path, `{}`)
		g2 := decodeGames(t, m2)
		if code != http.StatusOK || len(g2) != len(g1) {
			t.Fatalf("2o ensure-next não idempotente: %d len=%d vs %d", code, len(g2), len(g1))
		}
		for i := range g1 {
			if g1[i].ID != g2[i].ID {
				t.Fatalf("ID mudou no 2o ensure-next [%d]", i)
			}
		}
	})

	t.Run("presenca_implicita_mensal_e_explicita_diaria", func(t *testing.T) {
		var extActive, extDeclined, extInactive string
		if err := pool.QueryRow(ctx, `INSERT INTO team_externals (team_id, nickname, active) VALUES ($1, 'Ext Ativa', true) RETURNING id`, teamM).Scan(&extActive); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO team_externals (team_id, nickname, active) VALUES ($1, 'Ext Declinada', true) RETURNING id`, teamM).Scan(&extDeclined); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO team_externals (team_id, nickname, active) VALUES ($1, 'Ext Inativa', false) RETURNING id`, teamM).Scan(&extInactive); err != nil {
			t.Fatal(err)
		}

		startsM := fixedNow.Add(5 * 24 * time.Hour).UTC().Truncate(time.Second)
		gM := newUUID()
		if _, err := pool.Exec(ctx,
			`INSERT INTO game_sessions (id, team_id, starts_at, closes_at, venue_name, rent_amount_cents, created_by)
			 VALUES ($1, $2, $3, $3, 'Q', 1000, $4)`, gM, teamM, startsM, uPres); err != nil {
			t.Fatal(err)
		}

		countRSVPs := func() int {
			var n int
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM game_rsvps WHERE game_id=$1`, gM).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		if n := countRSVPs(); n != 0 {
			t.Fatalf("pré-condição: esperado 0 RSVPs, veio %d", n)
		}

		// GET lista e detalhe incluem implícitos sem gravar game_rsvps.
		code, lm := call(uPres, http.MethodGet, "/api/teams/"+teamM+"/games", "")
		if code != http.StatusOK {
			t.Fatalf("GET /games: %d %v", code, lm)
		}
		listed := findGameByID(decodeGames(t, lm), gM)
		if listed == nil || listed.ConfirmedCount != 4 || len(listed.Confirmed) != 4 {
			t.Fatalf("esperado 4 confirmados implícitos (2 membros + 2 ext ativos), veio %+v", listed)
		}
		code, dm := call(uMem, http.MethodGet, "/api/teams/"+teamM+"/games/"+gM, "")
		if code != http.StatusOK {
			t.Fatalf("GET /games/{id}: %d", code)
		}
		detail := decodeSingleGame(t, dm)
		if detail.ConfirmedCount != 4 || len(detail.Confirmed) != 4 ||
			!hasImplicitUser(detail, uPres) || !hasImplicitUser(detail, uMem) || !hasImplicitGuest(detail, "Ext Ativa") || !hasImplicitGuest(detail, "Ext Declinada") {
			t.Fatalf("presença implícita inicial incorreta: %+v", detail)
		}
		if n := countRSVPs(); n != 0 {
			t.Fatalf("projeção gravou %d RSVPs no banco", n)
		}

		// Membro declined some da lista/contagem e volta ao marcar confirmed com RSVP real.
		pathRSVP := "/api/teams/" + teamM + "/games/" + gM + "/rsvp"
		if code, m := call(uMem, http.MethodPost, pathRSVP, `{"status":"declined"}`); code != http.StatusOK {
			t.Fatalf("RSVP declined: %d %v", code, m)
		}
		_, dm = call(uMem, http.MethodGet, "/api/teams/"+teamM+"/games/"+gM, "")
		detail = decodeSingleGame(t, dm)
		if detail.ConfirmedCount != 3 || hasConfirmedUser(detail, uMem) {
			t.Fatalf("membro declined ainda aparece: %+v", detail)
		}
		if code, m := call(uMem, http.MethodPost, pathRSVP, `{"status":"confirmed","isFirstTime":true}`); code != http.StatusOK {
			t.Fatalf("RSVP confirmed: %d %v", code, m)
		}
		_, lm = call(uPres, http.MethodGet, "/api/teams/"+teamM+"/games?upcoming=true", "")
		listed = findGameByID(decodeGames(t, lm), gM)
		if listed == nil || listed.ConfirmedCount != 4 {
			t.Fatalf("membro confirmed deveria voltar uma vez: %+v", listed)
		}
		seenMem := 0
		for _, p := range listed.Confirmed {
			if p.UserID != nil && *p.UserID == uMem {
				seenMem++
				if p.RsvpID == "" || !p.IsFirstTime {
					t.Fatalf("RSVP real de membro perdeu rsvpId/isFirstTime: %+v", p)
				}
			}
		}
		if seenMem != 1 {
			t.Fatalf("membro duplicado na lista: %d", seenMem)
		}

		// Externo declined por external_participant_id não aparece; convidado explícito preservado.
		if _, err := pool.Exec(ctx,
			`INSERT INTO game_rsvps (id, game_id, user_id, guest_name, external_participant_id, status, is_first_time)
			 VALUES ($1, $2, NULL, 'Ext Declinada', $3, 'declined', false)`, newUUID(), gM, extDeclined); err != nil {
			t.Fatal(err)
		}
		guest := "Convidado Extra"
		if _, err := pool.Exec(ctx,
			`INSERT INTO game_rsvps (id, game_id, user_id, guest_name, status, is_first_time)
			 VALUES ($1, $2, NULL, $3, 'confirmed', true)`, newUUID(), gM, guest); err != nil {
			t.Fatal(err)
		}
		_, dm = call(uPres, http.MethodGet, "/api/teams/"+teamM+"/games/"+gM, "")
		detail = decodeSingleGame(t, dm)
		for _, p := range detail.Confirmed {
			if strings.EqualFold(p.Name, "Ext Declinada") || strings.EqualFold(p.Name, "Ext Inativa") {
				t.Fatalf("externo declinado/inativo apareceu: %+v", p)
			}
		}
		foundGuest := false
		for _, p := range detail.Confirmed {
			if p.Name == guest {
				foundGuest = p.UserID == nil && p.IsFirstTime && p.RsvpID != ""
			}
		}
		if !foundGuest {
			t.Fatalf("convidado explícito não preservado: %+v", detail.Confirmed)
		}
		// Esperado: uPres, uMem, extActive (3 implícitos/resto) + convidado = 4.
		if detail.ConfirmedCount != 4 || len(detail.Confirmed) != 4 {
			t.Fatalf("confirmedCount mensal incoerente: %+v", detail)
		}

		// Cross-team e sem token em GET /games e GET /games/{id}.
		if code, _ := call(uOut, http.MethodGet, "/api/teams/"+teamM+"/games", ""); code != http.StatusForbidden {
			t.Fatalf("cross-team GET /games esperado 403, veio %d", code)
		}
		if code, _ := call(uOut, http.MethodGet, "/api/teams/"+teamM+"/games/"+gM, ""); code != http.StatusForbidden {
			t.Fatalf("cross-team GET /games/{id} esperado 403, veio %d", code)
		}
		if code, _ := call("", http.MethodGet, "/api/teams/"+teamM+"/games/"+gM, ""); code != http.StatusUnauthorized {
			t.Fatalf("sem token GET esperado 401, veio %d", code)
		}

		// Diária: closes_at = starts_at - 48h e confirmed SOMENTE de RSVPs explícitos.
		startsD := fixedNow.Add(10 * 24 * time.Hour).UTC().Truncate(time.Second)
		gD := newUUID()
		closesD := startsD.Add(-48 * time.Hour)
		if _, err := pool.Exec(ctx,
			`INSERT INTO game_sessions (id, team_id, starts_at, closes_at, venue_name, rent_amount_cents, created_by)
			 VALUES ($1, $2, $3, $4, 'QD', 1000, $5)`, gD, teamD, startsD, closesD, uPres); err != nil {
			t.Fatal(err)
		}
		_, dmD := call(uPres, http.MethodGet, "/api/teams/"+teamD+"/games/"+gD, "")
		gd := decodeSingleGame(t, dmD)
		if !gd.ClosesAt.Equal(closesD) || gd.ConfirmedCount != 0 || len(gd.Confirmed) != 0 {
			t.Fatalf("diária deveria ter confirmed vazio sem RSVP explícito: %+v", gd)
		}
		_, listD := call(uPres, http.MethodGet, "/api/teams/"+teamD+"/games", "")
		if ld := findGameByID(decodeGames(t, listD), gD); ld == nil || ld.ConfirmedCount != 0 {
			t.Fatalf("diária lista com confirmados implícitos: %+v", ld)
		}
		codeD, _ := call(uOut, http.MethodPost, "/api/teams/"+teamD+"/games/ensure-next", `{}`)
		if codeD != http.StatusForbidden {
			t.Fatalf("ensure-next diária cross-team: %d", codeD)
		}
		codeD, mD := call(uPres, http.MethodPost, "/api/teams/"+teamD+"/games/ensure-next", `{}`)
		if codeD != http.StatusOK || len(decodeGames(t, mD)) != 0 {
			t.Fatalf("ensure-next diária deveria retornar []: %d %v", codeD, mD)
		}
	})
}

func bookingRoutesWithClock(pool *pgxpool.Pool, now time.Time) http.Handler {
	h := NewHandler(NewPgRepository(pool), WithClock(func() time.Time { return now }))
	mux := http.NewServeMux()
	RegisterRoutes(mux, h)
	return mux
}

func findGameByID(games []Game, id string) *Game {
	for i := range games {
		if games[i].ID == id {
			return &games[i]
		}
	}
	return nil
}

func hasConfirmedUser(g Game, uid string) bool {
	for _, p := range g.Confirmed {
		if p.UserID != nil && *p.UserID == uid {
			return true
		}
	}
	return false
}

func hasImplicitUser(g Game, uid string) bool {
	for _, p := range g.Confirmed {
		if p.UserID != nil && *p.UserID == uid {
			return p.RsvpID == "" && !p.IsFirstTime
		}
	}
	return false
}

func hasImplicitGuest(g Game, name string) bool {
	for _, p := range g.Confirmed {
		if p.UserID == nil && p.Name == name {
			return p.RsvpID == "" && !p.IsFirstTime
		}
	}
	return false
}
