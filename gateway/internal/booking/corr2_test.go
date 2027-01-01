package booking

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"futebas/gateway/internal/auth"
	"futebas/gateway/internal/team"
)

func intPtr(v int) *int { return &v }

func TestMonthlyWindowTargetsCicloEVariosCenarios(t *testing.T) {
	wed2030UTC := time.Date(2027, 1, 27, 20, 0, 0, 0, bahiaLoc).UTC() // quarta 20:00 Bahia

	t.Run("dois_jogos_restantes_antes_vencimento_10", func(t *testing.T) {
		// quarta 27/01/2027 09:00 Bahia; próximo vencimento = 10/02 00:00 Bahia → 27/01 e 03/02
		now := time.Date(2027, 1, 27, 12, 0, 0, 0, time.UTC)
		got := monthlyWindowTargets("quarta-feira", "20:00", intPtr(10), now)
		want0 := wed2030UTC
		if len(got) != 2 || !got[0].Equal(want0) || !got[1].Equal(want0.AddDate(0, 0, 7)) {
			t.Fatalf("2 jogos esperados [27/01, 03/02], veio %v", got)
		}
	})

	t.Run("cinco_jogos_restantes_janela_larga", func(t *testing.T) {
		// segunda 28/12/2026 09:00 Bahia (após vencimento 28/12); próximo = 28/01 → 30/12, 06, 13, 20, 27/01
		now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
		got := monthlyWindowTargets("quarta-feira", "20:00", intPtr(28), now)
		if len(got) != 5 || !got[0].Equal(time.Date(2026, 12, 30, 23, 0, 0, 0, time.UTC)) ||
			!got[4].Equal(time.Date(2027, 1, 27, 23, 0, 0, 0, time.UTC)) {
			t.Fatalf("5 jogos esperados até 27/01 (< 28/01), veio %v", got)
		}
	})

	t.Run("zero_restantes_fallback_primeira_futura", func(t *testing.T) {
		// quarta 06/01/2027 20:30 Bahia (jogo das 20:00 já passou); vencimento 10/01 → fallback 13/01
		now := time.Date(2027, 1, 6, 23, 30, 0, 0, time.UTC)
		got := monthlyWindowTargets("quarta-feira", "20:00", intPtr(10), now)
		want := time.Date(2027, 1, 13, 23, 0, 0, 0, time.UTC)
		if len(got) != 1 || !got[0].Equal(want) {
			t.Fatalf("fallback da 1ª futura falhou: %v", got)
		}
	})

	t.Run("dueDay_nil_usa_dia_1_e_now_antes_do_vencimento", func(t *testing.T) {
		// terça 05/01/2027 12:00 Bahia com dueDay=1: ciclo atual vai até 01/02 (terças 05, 12, 19, 26)
		now := time.Date(2027, 1, 5, 15, 0, 0, 0, time.UTC)
		got := monthlyWindowTargets("terça", "20:00", nil, now)
		if len(got) != 4 || !got[3].Equal(time.Date(2027, 1, 26, 23, 0, 0, 0, time.UTC)) {
			t.Fatalf("nil dueDay deveria usar 1 e incluir terças até 26/01: %v", got)
		}
		// antes do vencimento do mês corrente: dueDay=10 em 05/01 → proximoVencimento = 10/01 00:00 Bahia
		end := nextDueDate(intPtr(10), now)
		if !end.Equal(time.Date(2027, 1, 10, 3, 0, 0, 0, time.UTC)) {
			t.Fatalf("nextDueDate antes do dia = %v", end)
		}
	})

	t.Run("exclui_jogo_exatamente_no_horario_now", func(t *testing.T) {
		now := time.Date(2027, 1, 27, 23, 0, 0, 0, time.UTC) // 27/01 20:00 Bahia em ponto
		got := monthlyWindowTargets("quarta-feira", "20:00", intPtr(10), now)
		if len(got) != 1 || !got[0].Equal(time.Date(2027, 2, 3, 23, 0, 0, 0, time.UTC)) {
			t.Fatalf("starts_at == now deve ser excluído: %v", got)
		}
	})
}

func TestEnsureNextMensalCorteInicioJogoERsvpNoDia(t *testing.T) {
	env := newTestEnv(t)
	// quarta 06/01/2027 08:40 em America/Bahia, vencimento dia 10
	env.now = time.Date(2027, 1, 6, 8, 40, 0, 0, bahiaLoc)
	s := env.repo.schedules[teamA]
	s.PaymentDueDay = intPtr(10)
	env.repo.schedules[teamA] = s

	rec, m := env.do(t, userMem, http.MethodPost, "/api/teams/"+teamA+"/games/ensure-next", nil)
	games := decodeGames(t, m)
	wantStart := time.Date(2027, 1, 6, 20, 0, 0, 0, bahiaLoc)
	if rec.Code != http.StatusOK || len(games) != 1 || !games[0].StartsAt.Equal(wantStart) {
		t.Fatalf("ensure-next deveria incluir hoje 20:00: %d %s", rec.Code, rec.Body.String())
	}
	g0 := games[0]
	if !g0.ClosesAt.Equal(g0.StartsAt) || g0.ListClosed {
		t.Fatalf("mensal closesAt deve ser startsAt e lista aberta: %+v", g0)
	}

	// menos de 48h antes (no próprio dia 19:00 Bahia), RSVP confirmed retorna 200
	env.now = time.Date(2027, 1, 6, 19, 0, 0, 0, bahiaLoc)
	rec, m = env.do(t, userMem, http.MethodPost, "/api/teams/"+teamA+"/games/"+g0.ID+"/rsvp", map[string]any{"status": "confirmed"})
	if rec.Code != http.StatusOK || m["listClosed"] != false {
		t.Fatalf("RSVP no dia do jogo mensal deveria ser 200 listClosed=false: %d %s", rec.Code, rec.Body.String())
	}

	// 2ª chamada a ensure-next devolve exatamente os mesmos IDs
	_, m2 := env.do(t, userMem, http.MethodPost, "/api/teams/"+teamA+"/games/ensure-next", nil)
	games2 := decodeGames(t, m2)
	if len(games2) != 1 || games2[0].ID != g0.ID {
		t.Fatalf("ensure-next não idempotente: %v vs %s", games2, g0.ID)
	}

	// limite exato now == startsAt → listClosed = true e 409 LIST_CLOSED com mensagem neutra
	env.now = wantStart
	rec, m = env.do(t, userOut, http.MethodPost, "/api/teams/"+teamA+"/games/"+g0.ID+"/rsvp", map[string]any{"status": "confirmed"})
	if rec.Code != http.StatusForbidden { // userOut não é membra de A
		t.Fatalf("esperado 403 para não membra, veio %d", rec.Code)
	}
	rec, m = env.do(t, userOwner, http.MethodPost, "/api/teams/"+teamA+"/games/"+g0.ID+"/rsvp", map[string]any{"status": "confirmed"})
	if rec.Code != http.StatusConflict || errCode(m) != "LIST_CLOSED" {
		t.Fatalf("em now == startsAt deveria dar 409 LIST_CLOSED: %d %s", rec.Code, rec.Body.String())
	}
	errObj, _ := m["error"].(map[string]any)
	if msg, _ := errObj["message"].(string); msg != "A lista de presença está fechada para este jogo." {
		t.Fatalf("mensagem LIST_CLOSED inesperada: %q", msg)
	}
	rec, m = env.do(t, userMem, http.MethodGet, "/api/teams/"+teamA+"/games/"+g0.ID, nil)
	if rec.Code != http.StatusOK || m["listClosed"] != true {
		t.Fatalf("GET em now == startsAt deveria ter listClosed=true: %d %v", rec.Code, m["listClosed"])
	}
}

func TestDiariaMantemCorte48hEmCreateConfirmDateERSVP(t *testing.T) {
	env := newTestEnv(t)
	env.now = time.Date(2027, 1, 5, 12, 0, 0, 0, time.UTC)
	s := env.repo.schedules[teamA]
	s.PaymentFrequency = "diaria"
	env.repo.schedules[teamA] = s

	starts := env.now.Add(24 * time.Hour) // amanhã, dentro das 48h
	gCreate := env.createGame(t, teamA, starts, "", 15000)
	if !gCreate.ClosesAt.Equal(gCreate.StartsAt.Add(-48 * time.Hour)) {
		t.Fatalf("CreateGame diária closesAt = %v, quer -48h", gCreate.ClosesAt)
	}

	confirmStart := env.now.Add(20 * time.Hour)
	rec, m := env.do(t, userOwner, http.MethodPost, "/api/teams/"+teamA+"/games/confirm-date", map[string]any{"startsAt": confirmStart.Format(time.RFC3339)})
	gConfirm := decodeSingleGame(t, m)
	if rec.Code != http.StatusOK || !gConfirm.ClosesAt.Equal(gConfirm.StartsAt.Add(-48*time.Hour)) {
		t.Fatalf("ConfirmDate diária closesAt inválido: %d %+v", rec.Code, gConfirm)
	}

	// ConfirmDate mensal também usa starts_at
	s.PaymentFrequency = "mensal"
	env.repo.schedules[teamA] = s
	confirmStart2 := env.now.Add(30 * time.Hour)
	rec, m = env.do(t, userOwner, http.MethodPost, "/api/teams/"+teamA+"/games/confirm-date", map[string]any{"startsAt": confirmStart2.Format(time.RFC3339)})
	gConfirmM := decodeSingleGame(t, m)
	if rec.Code != http.StatusOK || !gConfirmM.ClosesAt.Equal(gConfirmM.StartsAt) {
		t.Fatalf("ConfirmDate mensal closesAt deveria ser startsAt: %d %+v", rec.Code, gConfirmM)
	}

	// diária: RSVP 409 exatamente em closesAt
	env.now = gCreate.ClosesAt
	rec, m = env.do(t, userMem, http.MethodPost, "/api/teams/"+teamA+"/games/"+gCreate.ID+"/rsvp", map[string]any{"status": "confirmed"})
	if rec.Code != http.StatusConflict || errCode(m) != "LIST_CLOSED" {
		t.Fatalf("diária RSVP em closesAt deveria dar 409: %d %s", rec.Code, rec.Body.String())
	}
}

func TestMigration006MensalCutoffPostgres(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL não definido: pulando teste SQL da migration 006")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("conectar admin: %v", err)
	}
	defer admin.Close(ctx)

	schema := "booking_006_" + strings.ReplaceAll(newUUID(), "-", "")[:16]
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
		t.Fatalf("migrations no schema isolado: %v", err)
	}

	u := insertUser(t, ctx, pool, "m006@pg.test", "M006")
	teamMensal, teamDiaria := newUUID(), newUUID()
	insertTeam(t, ctx, pool, teamMensal, u, "Mensal 006")
	insertTeam(t, ctx, pool, teamDiaria, u, "Diaria 006")
	if _, err := pool.Exec(ctx, `UPDATE teams SET payment_frequency='mensal', payment_due_day=10 WHERE id=$1`, teamMensal); err != nil {
		t.Fatal(err)
	}
	insertMember(t, ctx, pool, teamMensal, u, "presidente")
	insertMember(t, ctx, pool, teamDiaria, u, "presidente")

	repo := NewPgRepository(pool)
	future := time.Now().Add(72 * time.Hour).UTC().Truncate(time.Second)
	past := time.Now().Add(-72 * time.Hour).UTC().Truncate(time.Second)

	// cria direto via SQL simulando dados antigos com -48h
	ids := map[string]string{}
	for key, tc := range map[string]struct {
		team   string
		starts time.Time
		closes time.Time
	}{
		"mensal_futuro":  {teamMensal, future, future.Add(-48 * time.Hour)},
		"mensal_correto": {teamMensal, future.Add(time.Hour), future.Add(time.Hour)},
		"mensal_passado": {teamMensal, past, past.Add(-48 * time.Hour)},
		"diaria_futuro":  {teamDiaria, future.Add(2 * time.Hour), future.Add(2 * time.Hour).Add(-48 * time.Hour)},
	} {
		id := newUUID()
		ids[key] = id
		if _, err := pool.Exec(ctx,
			`INSERT INTO game_sessions (id, team_id, starts_at, closes_at, venue_name, rent_amount_cents, created_by)
			 VALUES ($1, $2, $3, $4, 'Q', 1000, $5)`, id, tc.team, tc.starts, tc.closes, u); err != nil {
			t.Fatal(err)
		}
	}

	// roda migration 006 duas vezes (idempotente)
	for i := 0; i < 2; i++ {
		if _, err := pool.Exec(ctx, team.MensalCutoffMigrationSQL); err != nil {
			t.Fatalf("exec 006 vez %d: %v", i+1, err)
		}
	}

	closesOf := func(id string) time.Time {
		var ts time.Time
		if err := pool.QueryRow(ctx, `SELECT closes_at FROM game_sessions WHERE id=$1`, id).Scan(&ts); err != nil {
			t.Fatal(err)
		}
		return ts
	}
	if !closesOf(ids["mensal_futuro"]).Equal(future) {
		t.Fatalf("mensal futuro não foi corrigido: %v", closesOf(ids["mensal_futuro"]))
	}
	if !closesOf(ids["mensal_correto"]).Equal(future.Add(time.Hour)) {
		t.Fatalf("mensal correto foi alterado indevidamente")
	}
	if !closesOf(ids["mensal_passado"]).Equal(past.Add(-48 * time.Hour)) {
		t.Fatalf("mensal passado não deveria ser alterado")
	}
	if !closesOf(ids["diaria_futuro"]).Equal(future.Add(2 * time.Hour).Add(-48 * time.Hour)) {
		t.Fatalf("diária futuro não deveria ser alterado")
	}

	// também valida CreateGame e ConfirmGameDate SQL reais por payment_frequency
	gM, err := repo.CreateGame(ctx, Game{ID: newUUID(), TeamID: teamMensal, StartsAt: future.Add(4 * time.Hour), VenueName: "Q", RentAmountCents: 1000, CreatedBy: u})
	if err != nil || !gM.ClosesAt.Equal(gM.StartsAt) {
		t.Fatalf("CreateGame SQL mensal closes_at errado: %v %+v", err, gM)
	}
	gD, err := repo.CreateGame(ctx, Game{ID: newUUID(), TeamID: teamDiaria, StartsAt: future.Add(5 * time.Hour), VenueName: "Q", RentAmountCents: 1000, CreatedBy: u})
	if err != nil || !gD.ClosesAt.Equal(gD.StartsAt.Add(-48*time.Hour)) {
		t.Fatalf("CreateGame SQL diária closes_at errado: %v %+v", err, gD)
	}
	gCM, err := repo.ConfirmGameDate(ctx, teamMensal, u, future.Add(6*time.Hour))
	if err != nil || !gCM.ClosesAt.Equal(gCM.StartsAt) {
		t.Fatalf("ConfirmGameDate SQL mensal closes_at errado: %v %+v", err, gCM)
	}
	gCD, err := repo.ConfirmGameDate(ctx, teamDiaria, u, future.Add(7*time.Hour))
	if err != nil || !gCD.ClosesAt.Equal(gCD.StartsAt.Add(-48*time.Hour)) {
		t.Fatalf("ConfirmGameDate SQL diária closes_at errado: %v %+v", err, gCD)
	}
}
