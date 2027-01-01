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

func TestScheduleMultiDayELockedPostgres(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL não definido: pulando teste SQL multi-dia/locked de booking")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("conectar admin: %v", err)
	}
	defer admin.Close(ctx)

	schema := "booking_multi_" + strings.ReplaceAll(newUUID(), "-", "")[:16]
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

	u := insertUser(t, ctx, pool, "multi@pg.test", "Multi")
	teamMulti, teamLocked, teamDiaria, teamLegacy := newUUID(), newUUID(), newUUID(), newUUID()
	for _, id := range []string{teamMulti, teamLocked, teamDiaria, teamLegacy} {
		insertTeam(t, ctx, pool, id, u, "Quadra "+id[:8])
		insertMember(t, ctx, pool, id, u, "presidente")
	}
	if _, err := pool.Exec(ctx,
		`UPDATE teams SET payment_frequency='mensal', payment_due_day=15, weekday='terça-feira',
		        weekdays='{"terça-feira","sábado"}', start_time='20:00', rent_amount_cents=25000
		 WHERE id=$1`, teamMulti); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`UPDATE teams SET payment_frequency='mensal', payment_due_day=15, weekday='terça-feira',
		        start_time='20:00', rent_amount_cents=25000, locked_at=now()
		 WHERE id=$1`, teamLocked); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`UPDATE teams SET payment_frequency='mensal', payment_due_day=15, weekday='quarta-feira',
		        weekdays='{}', start_time='19:30', rent_amount_cents=18000
		 WHERE id=$1`, teamLegacy); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`UPDATE teams SET payment_frequency='diaria', weekday='terça-feira', start_time='20:00' WHERE id=$1`,
		teamDiaria); err != nil {
		t.Fatal(err)
	}
	// jogo pré-existente em racha travado com aluguel customizado
	lockedStart := time.Date(2027, 1, 20, 23, 0, 0, 0, time.UTC)
	if _, err := pool.Exec(ctx,
		`INSERT INTO game_sessions (id, team_id, starts_at, closes_at, venue_name, rent_amount_cents, created_by)
		 VALUES ($1, $2, $3, $3, 'Quadra Antiga', 12345, $4)`,
		newUUID(), teamLocked, lockedStart, u); err != nil {
		t.Fatal(err)
	}

	mgr, err := token.NewManager("01234567890123456789012345678901", "futebas-gateway", "futebas-app")
	if err != nil {
		t.Fatal(err)
	}
	fixedNow := time.Date(2027, 1, 4, 12, 0, 0, 0, time.UTC) // segunda 09:00 Bahia
	h := NewHandler(NewPgRepository(pool), WithClock(func() time.Time { return fixedNow }))
	mux := http.NewServeMux()
	RegisterRoutes(mux, h)
	srv := auth.NewHandler(nil, mgr, "").AuthMiddleware(mux)

	call := func(method, path, body string) (int, map[string]any) {
		tok, err := mgr.IssuePair(u, "multi@pg.test", "Multi")
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		var m map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &m)
		return rec.Code, m
	}

	t.Run("mensal_multi_dia_idempotente", func(t *testing.T) {
		path := "/api/teams/" + teamMulti + "/games/ensure-next"
		code, m := call(http.MethodPost, path, `{}`)
		if code != http.StatusOK {
			t.Fatalf("1o ensure-next: %d %v", code, m)
		}
		g1 := decodeGames(t, m)
		if len(g1) < 3 {
			t.Fatalf("esperado ao menos 3 jogos, veio %d", len(g1))
		}
		weekdays := map[time.Weekday]bool{}
		for _, g := range g1 {
			local := g.StartsAt.In(bahiaLoc)
			weekdays[local.Weekday()] = true
			if local.Hour() != 20 || g.RentAmountCents != 25000 {
				t.Fatalf("horário ou aluguel fora do esperado: %+v", g)
			}
		}
		if !weekdays[time.Tuesday] || !weekdays[time.Saturday] {
			t.Fatalf("deveria gerar terça e sábado: %v", weekdays)
		}
		code, m2 := call(http.MethodPost, path, `{}`)
		g2 := decodeGames(t, m2)
		if code != http.StatusOK || len(g2) != len(g1) {
			t.Fatalf("2o ensure-next mudou quantidade: %d %d", len(g1), len(g2))
		}
		for i := range g1 {
			if g1[i].ID != g2[i].ID || !g1[i].StartsAt.Equal(g2[i].StartsAt) {
				t.Fatalf("não idempotente em [%d]: %+v vs %+v", i, g1[i], g2[i])
			}
		}
		var count int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM game_sessions WHERE team_id=$1`, teamMulti).Scan(&count); err != nil || count != len(g1) {
			t.Fatalf("game_sessions count=%d err=%v", count, err)
		}
	})

	t.Run("fallback_weekdays_vazio_usa_weekday_legado", func(t *testing.T) {
		sched, err := NewPgRepository(pool).TeamSchedule(ctx, teamLegacy)
		if err != nil || len(sched.Weekdays) != 1 || sched.Weekdays[0] != "quarta-feira" {
			t.Fatalf("fallback de TeamSchedule.Weekdays: %+v err=%v", sched, err)
		}
		code, m := call(http.MethodPost, "/api/teams/"+teamLegacy+"/games/ensure-next", `{}`)
		games := decodeGames(t, m)
		if code != http.StatusOK || len(games) == 0 {
			t.Fatalf("ensure-next legado falhou: %d", code)
		}
		for _, g := range games {
			local := g.StartsAt.In(bahiaLoc)
			if local.Weekday() != time.Wednesday || local.Hour() != 19 || local.Minute() != 30 {
				t.Fatalf("esperado apenas quartas 19:30, veio %v", local)
			}
		}
	})

	t.Run("locked_bloqueia_mutacoes_e_permite_get", func(t *testing.T) {
		base := "/api/teams/" + teamLocked + "/games"
		for _, tc := range []struct{ method, path, body string }{
			{http.MethodPost, base + "/ensure-next", `{}`},
			{http.MethodPost, base, `{"startsAt":"2027-01-25T23:00:00Z","rentAmountCents":25000}`},
			{http.MethodPost, base + "/confirm-date", `{"startsAt":"2027-01-26T23:00:00Z"}`},
		} {
			code, m := call(tc.method, tc.path, tc.body)
			if code != http.StatusConflict || errCode(m) != "TEAM_LOCKED" {
				t.Fatalf("%s %s: esperado 409 TEAM_LOCKED, veio %d %v", tc.method, tc.path, code, m)
			}
		}
		code, m := call(http.MethodGet, base, "")
		if code != http.StatusOK {
			t.Fatalf("GET jogos em travado: %d %v", code, m)
		}
		games := decodeGames(t, m)
		if len(games) != 1 || games[0].RentAmountCents != 12345 {
			t.Fatalf("jogos persistidos foram alterados: %+v", games)
		}
		code, _ = call(http.MethodPost, base+"/"+games[0].ID+"/rsvp", `{"status":"confirmed"}`)
		if code != http.StatusOK {
			t.Fatalf("RSVP em travado deveria ser 200, veio %d", code)
		}
	})

	t.Run("diaria_ensure_next_retorna_vazio", func(t *testing.T) {
		code, m := call(http.MethodPost, "/api/teams/"+teamDiaria+"/games/ensure-next", `{}`)
		games := decodeGames(t, m)
		if code != http.StatusOK || games == nil || len(games) != 0 {
			t.Fatalf("diaria ensure-next: %d %v", code, m)
		}
	})
}
