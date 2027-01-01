package booking

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"futebas/gateway/internal/auth"
	"futebas/gateway/internal/team"
)

func setupPresenceEnsurePool(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL não definido: pulando teste SQL de presença mensal ensure")
	}
	ctx := context.Background()

	admin, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("conectar admin: %v", err)
	}
	defer admin.Close(ctx)

	schema := "booking_pme_" + strings.ReplaceAll(newUUID(), "-", "")[:16]
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("criar schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	})

	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		t.Fatalf("parse pool config: %v", err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)

	if _, err := pool.Exec(ctx, auth.MigrationSQL+sliceTablesDDL+team.PaymentMigrationSQL+team.Lote5MigrationSQL+team.LedgerBaixasMigrationSQL+team.MensalCutoffMigrationSQL+team.MensalConfigAuditMigrationSQL+team.Lote7UxMigrationSQL); err != nil {
		t.Fatalf("migrations no schema isolado: %v", err)
	}
	return ctx, pool
}

func confirmedUserIDs(g Game) map[string]bool {
	out := make(map[string]bool, len(g.Confirmed))
	for _, p := range g.Confirmed {
		if p.UserID != nil {
			out[*p.UserID] = true
		}
	}
	return out
}

func assertPresence(t *testing.T, label string, g Game, want, notWant []string) {
	t.Helper()
	ids := confirmedUserIDs(g)
	for _, uid := range want {
		if !ids[uid] {
			t.Fatalf("%s: usuário %s deveria estar em Confirmed: %+v", label, uid, g.Confirmed)
		}
	}
	for _, uid := range notWant {
		if ids[uid] {
			t.Fatalf("%s: usuário %s NÃO deveria estar em Confirmed: %+v", label, uid, g.Confirmed)
		}
	}
}

func TestPgMonthlyPresenceEnsureUpsertConfirm(t *testing.T) {
	ctx, pool := setupPresenceEnsurePool(t)
	repo := NewPgRepository(pool)

	uPres := insertUser(t, ctx, pool, "pres@pme.test", "Pres")
	uImp := insertUser(t, ctx, pool, "imp@pme.test", "Implicita")
	uDec := insertUser(t, ctx, pool, "dec@pme.test", "Declinada")
	uThird := insertUser(t, ctx, pool, "third@pme.test", "Terceira")

	teamID := newUUID()
	insertTeam(t, ctx, pool, teamID, uPres, "Quadra Mensal PME")
	if _, err := pool.Exec(ctx, `UPDATE teams SET payment_frequency = 'mensal', payment_due_day = 28 WHERE id = $1`, teamID); err != nil {
		t.Fatalf("update mensal: %v", err)
	}
	for _, uid := range []string{uPres, uImp, uDec, uThird} {
		insertMember(t, ctx, pool, teamID, uid, "membro")
	}

	sched, err := repo.TeamSchedule(ctx, teamID)
	if err != nil {
		t.Fatalf("TeamSchedule: %v", err)
	}
	starts := []time.Time{time.Date(2027, 2, 3, 20, 0, 0, 0, time.UTC)}
	now := starts[0].Add(-24 * time.Hour)

	// 1. EnsureGames sem RSVPs: todos os 4 membros mensais entram por presença implícita.
	games, err := repo.EnsureGames(ctx, teamID, uPres, starts, sched)
	if err != nil {
		t.Fatalf("EnsureGames inicial: %v", err)
	}
	if len(games) != 1 {
		t.Fatalf("EnsureGames len = %d, esperado 1", len(games))
	}
	assertPresence(t, "EnsureGames sem RSVP", games[0], []string{uPres, uImp, uDec, uThird}, nil)
	gameID := games[0].ID

	// 2. uDec declina: sai do Confirmed do retorno de UpsertRSVP; uImp permanece implícita.
	g, err := repo.UpsertRSVP(ctx, teamID, gameID, uDec, RSVPInput{Status: StatusDeclined}, now)
	if err != nil {
		t.Fatalf("UpsertRSVP declined uDec: %v", err)
	}
	assertPresence(t, "UpsertRSVP uDec declined", *g, []string{uPres, uImp, uThird}, []string{uDec})

	// 3. uThird confirma explicitamente: retorno mantém uImp implícita e não traz uDec.
	g, err = repo.UpsertRSVP(ctx, teamID, gameID, uThird, RSVPInput{Status: StatusConfirmed}, now)
	if err != nil {
		t.Fatalf("UpsertRSVP confirmed uThird: %v", err)
	}
	assertPresence(t, "UpsertRSVP uThird confirmed", *g, []string{uPres, uImp, uThird}, []string{uDec})

	// 4. ConfirmGameDate reutilizando o jogo: mesma projeção.
	g, err = repo.ConfirmGameDate(ctx, teamID, uPres, starts[0])
	if err != nil {
		t.Fatalf("ConfirmGameDate existente: %v", err)
	}
	assertPresence(t, "ConfirmGameDate existente", *g, []string{uPres, uImp, uThird}, []string{uDec})

	// 5. EnsureGames novamente (jogo já existente) e data nova via ConfirmGameDate.
	games, err = repo.EnsureGames(ctx, teamID, uPres, starts, sched)
	if err != nil {
		t.Fatalf("EnsureGames existente: %v", err)
	}
	assertPresence(t, "EnsureGames existente", games[0], []string{uPres, uImp, uThird}, []string{uDec})

	start2 := starts[0].AddDate(0, 0, 7)
	g, err = repo.ConfirmGameDate(ctx, teamID, uPres, start2)
	if err != nil {
		t.Fatalf("ConfirmGameDate novo: %v", err)
	}
	assertPresence(t, "ConfirmGameDate novo (declined é por jogo)", *g, []string{uPres, uImp, uDec, uThird}, nil)

	// 6. Implícito que declina em seguida não pode continuar aparecendo em Confirmed.
	g, err = repo.UpsertRSVP(ctx, teamID, gameID, uImp, RSVPInput{Status: StatusDeclined}, now)
	if err != nil {
		t.Fatalf("UpsertRSVP declined uImp: %v", err)
	}
	assertPresence(t, "UpsertRSVP uImp declined após implícita", *g, []string{uPres, uThird}, []string{uDec, uImp})
}

func TestPgDiariaPresenceEnsureUpsertSemImplicita(t *testing.T) {
	ctx, pool := setupPresenceEnsurePool(t)
	repo := NewPgRepository(pool)

	uPres := insertUser(t, ctx, pool, "pres@diaria.test", "Pres")
	uImp := insertUser(t, ctx, pool, "imp@diaria.test", "SemRSVP")
	uConf := insertUser(t, ctx, pool, "conf@diaria.test", "Confirmada")

	teamID := newUUID()
	insertTeam(t, ctx, pool, teamID, uPres, "Quadra Diaria PME")
	if _, err := pool.Exec(ctx, `UPDATE teams SET payment_frequency = 'diaria' WHERE id = $1`, teamID); err != nil {
		t.Fatalf("update diaria: %v", err)
	}
	for _, uid := range []string{uPres, uImp, uConf} {
		insertMember(t, ctx, pool, teamID, uid, "membro")
	}

	sched, err := repo.TeamSchedule(ctx, teamID)
	if err != nil {
		t.Fatalf("TeamSchedule: %v", err)
	}
	starts := []time.Time{time.Date(2027, 2, 4, 20, 0, 0, 0, time.UTC)}
	now := starts[0].Add(-72 * time.Hour)

	games, err := repo.EnsureGames(ctx, teamID, uPres, starts, sched)
	if err != nil {
		t.Fatalf("EnsureGames diaria: %v", err)
	}
	assertPresence(t, "EnsureGames diaria sem RSVP", games[0], nil, []string{uPres, uImp, uConf})
	if len(games[0].Confirmed) != 0 {
		t.Fatalf("EnsureGames diaria não deveria projetar implícitos: %+v", games[0].Confirmed)
	}

	g, err := repo.UpsertRSVP(ctx, teamID, games[0].ID, uConf, RSVPInput{Status: StatusConfirmed}, now)
	if err != nil {
		t.Fatalf("UpsertRSVP diaria confirmed: %v", err)
	}
	assertPresence(t, "UpsertRSVP diaria", *g, []string{uConf}, []string{uPres, uImp})
	if len(g.Confirmed) != 1 {
		t.Fatalf("UpsertRSVP diaria Confirmed len = %d, esperado 1: %+v", len(g.Confirmed), g.Confirmed)
	}

	g, err = repo.ConfirmGameDate(ctx, teamID, uPres, starts[0])
	if err != nil {
		t.Fatalf("ConfirmGameDate diaria: %v", err)
	}
	assertPresence(t, "ConfirmGameDate diaria", *g, []string{uConf}, []string{uPres, uImp})
}
