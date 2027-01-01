package booking

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"futebas/gateway/internal/auth"
	"futebas/gateway/internal/team"
	"futebas/gateway/internal/token"
)

func TestSchedulePostgresIntegration(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL não definido: pulando teste SQL de schedule de booking")
	}
	ctx := context.Background()

	admin, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("conectar admin: %v", err)
	}
	defer admin.Close(ctx)

	schema := "booking_sched_" + strings.ReplaceAll(newUUID(), "-", "")[:16]
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("criar schema: %v", err)
	}
	defer func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	}()

	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		t.Fatalf("parse pool config: %v", err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	defer pool.Close()

	if _, err := pool.Exec(ctx, auth.MigrationSQL+sliceTablesDDL+team.PaymentMigrationSQL+team.Lote5MigrationSQL+team.LedgerBaixasMigrationSQL+team.MensalCutoffMigrationSQL+team.MensalConfigAuditMigrationSQL+team.Lote7UxMigrationSQL); err != nil {
		t.Fatalf("migrations no schema isolado: %v", err)
	}

	uPres := insertUser(t, ctx, pool, "pres@sched.test", "Pres")
	uMem := insertUser(t, ctx, pool, "mem@sched.test", "Mem")
	uOut := insertUser(t, ctx, pool, "out@sched.test", "Out")

	teamM, teamD := newUUID(), newUUID()
	insertTeam(t, ctx, pool, teamM, uPres, "Quadra Mensal PG")
	insertTeam(t, ctx, pool, teamD, uPres, "Arena Diaria PG")
	if _, err := pool.Exec(ctx,
		`UPDATE teams SET payment_frequency='mensal', payment_due_day=28, weekday='quarta-feira', start_time='20:00', rent_amount_cents=25000 WHERE id=$1`,
		teamM,
	); err != nil {
		t.Fatalf("update team mensal: %v", err)
	}
	insertMember(t, ctx, pool, teamM, uPres, "presidente")
	insertMember(t, ctx, pool, teamM, uMem, "membro")
	insertMember(t, ctx, pool, teamD, uPres, "presidente")
	insertMember(t, ctx, pool, teamD, uMem, "membro")

	var ext1 string
	if err := pool.QueryRow(ctx,
		`INSERT INTO team_externals (team_id, nickname, active) VALUES ($1, 'Externa Um', true) RETURNING id`, teamM,
	).Scan(&ext1); err != nil {
		t.Fatal(err)
	}

	mgr, err := token.NewManager("01234567890123456789012345678901", "futebas-gateway", "futebas-app")
	if err != nil {
		t.Fatal(err)
	}
	fixedNow := time.Date(2027, 1, 11, 10, 0, 0, 0, time.UTC) // segunda 07:00 Bahia
	h := NewHandler(NewPgRepository(pool), WithClock(func() time.Time { return fixedNow }))
	mux := http.NewServeMux()
	RegisterRoutes(mux, h)
	srv := auth.NewHandler(nil, mgr, "").AuthMiddleware(mux)

	call := func(uid, path, body string) (int, []byte) {
		tok, err := mgr.IssuePair(uid, "x@pg.test", "X")
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		if uid != "" {
			req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec.Code, rec.Body.Bytes()
	}

	// pré-existente na 2ª quarta com aluguel customizado
	targets := NextOccurrences("quarta-feira", "20:00", 3, fixedNow)
	customRent := int64(77777)
	_, err = pool.Exec(ctx,
		`INSERT INTO game_sessions (id, team_id, starts_at, closes_at, venue_name, rent_amount_cents, created_by)
		 VALUES ($1, $2, $3, $4, 'Quadra Custom PG', $5, $6)`,
		newUUID(), teamM, targets[1].UTC(), targets[1].UTC().Add(-72*time.Hour), customRent, uPres,
	)
	if err != nil {
		t.Fatal(err)
	}

	// 2 goroutines simultâneas chamando ensure-next (1 como membro, 1 como presidente)
	ensurePath := fmt.Sprintf("/api/teams/%s/games/ensure-next", teamM)
	var wg sync.WaitGroup
	codes := make([]int, 2)
	bodies := make([][]byte, 2)
	users := []string{uMem, uPres}
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			codes[idx], bodies[idx] = call(users[idx], ensurePath, `{}`)
		}(i)
	}
	wg.Wait()

	var ids []string
	for i := 0; i < 2; i++ {
		if codes[i] != http.StatusOK {
			t.Fatalf("concorrente[%d] status=%d body=%s", i, codes[i], bodies[i])
		}
		var resp struct {
			Games []Game `json:"games"`
		}
		if err := json.Unmarshal(bodies[i], &resp); err != nil || len(resp.Games) != 3 {
			t.Fatalf("resposta concorrente inválida: %v %s", err, bodies[i])
		}
		if i == 0 {
			for _, g := range resp.Games {
				ids = append(ids, g.ID)
			}
		} else {
			for j, g := range resp.Games {
				if g.ID != ids[j] {
					t.Fatalf("IDs divergentes entre concorrentes: %v vs %v", ids, resp.Games)
				}
			}
		}
		if resp.Games[1].RentAmountCents != customRent || !resp.Games[1].ClosesAt.Equal(targets[1].UTC().Add(-72*time.Hour)) {
			t.Fatalf("jogo pré-existente alterado: %+v", resp.Games[1])
		}
		if !resp.Games[0].ClosesAt.Equal(resp.Games[0].StartsAt) || !resp.Games[2].ClosesAt.Equal(resp.Games[2].StartsAt) {
			t.Fatalf("jogos mensais novos deveriam ter closesAt == startsAt: %+v", resp.Games)
		}
	}

	var totalRows, distinctStarts int
	if err := pool.QueryRow(ctx,
		`SELECT count(*), count(DISTINCT starts_at) FROM game_sessions WHERE team_id=$1`, teamM,
	).Scan(&totalRows, &distinctStarts); err != nil {
		t.Fatal(err)
	}
	if totalRows != 3 || distinctStarts != 3 {
		t.Fatalf("esperado exatamente 3 game_sessions distintas, veio total=%d distinct=%d", totalRows, distinctStarts)
	}

	// novo externo adicionado depois + externo inativo: garantia aditiva sem duplicar na 3a chamada
	if _, err := pool.Exec(ctx,
		`INSERT INTO team_externals (team_id, nickname, active) VALUES ($1, 'Externa Dois', true), ($1, 'Externa Inativa', false)`, teamM,
	); err != nil {
		t.Fatal(err)
	}
	code, body := call(uMem, ensurePath, `{}`)
	if code != http.StatusOK {
		t.Fatalf("3a ensure-next: %d %s", code, body)
	}
	var third struct {
		Games []Game `json:"games"`
	}
	if err := json.Unmarshal(body, &third); err != nil {
		t.Fatal(err)
	}
	for _, g := range third.Games {
		if g.ConfirmedCount != 4 {
			t.Fatalf("esperado 2 externos ativos + 2 membros mensais implícitos no jogo %s: %+v", g.ID, g.Confirmed)
		}
	}
	code, _ = call(uMem, ensurePath, `{}`)
	if code != http.StatusOK {
		t.Fatalf("4a ensure-next: %d", code)
	}
	var dupExt int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM game_rsvps r JOIN game_sessions g ON g.id = r.game_id WHERE g.team_id=$1 AND r.external_participant_id IS NOT NULL`,
		teamM,
	).Scan(&dupExt); err != nil {
		t.Fatal(err)
	}
	if dupExt != 6 { // 3 jogos x 2 externos ativos
		t.Fatalf("RSVPs de externos duplicados: %d, quer 6", dupExt)
	}

	// diaria: não persiste nada
	diariaPath := fmt.Sprintf("/api/teams/%s/games/ensure-next", teamD)
	code, body = call(uMem, diariaPath, `{}`)
	var diariaResp struct {
		Games []Game `json:"games"`
	}
	if code != http.StatusOK || json.Unmarshal(body, &diariaResp) != nil || diariaResp.Games == nil || len(diariaResp.Games) != 0 {
		t.Fatalf("ensure-next diária inesperado: %d %s", code, body)
	}
	var diariaCount int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM game_sessions WHERE team_id=$1`, teamD).Scan(&diariaCount)
	if diariaCount != 0 {
		t.Fatalf("diária gravou %d jogos", diariaCount)
	}

	// confirm-date: RBAC, validação e idempotência concorrente
	cdPath := fmt.Sprintf("/api/teams/%s/games/confirm-date", teamM)
	cdBody := fmt.Sprintf(`{"startsAt":%q}`, fixedNow.Add(10*24*time.Hour).UTC().Truncate(time.Second).Format(time.RFC3339))
	code, body = call(uMem, cdPath, cdBody)
	if code != http.StatusForbidden || !strings.Contains(string(body), "FORBIDDEN_ROLE") {
		t.Fatalf("membro confirm-date: %d %s", code, body)
	}
	code, _ = call(uOut, cdPath, cdBody)
	if code != http.StatusForbidden {
		t.Fatalf("outsider confirm-date: %d", code)
	}
	code, _ = call(uPres, cdPath, `{"startsAt":"invalido"}`)
	if code != http.StatusBadRequest {
		t.Fatalf("confirm-date inválido: %d", code)
	}
	code, _ = call(uPres, cdPath, `{"startsAt":"2026-01-01T10:00:00Z"}`)
	if code != http.StatusBadRequest {
		t.Fatalf("confirm-date passado: %d", code)
	}

	var cdIDs [2]string
	codes = make([]int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			codes[idx], bodies[idx] = call(uPres, cdPath, cdBody)
		}(i)
	}
	wg.Wait()
	for i := 0; i < 2; i++ {
		if codes[i] != http.StatusOK {
			t.Fatalf("confirm-date concorrente[%d]: %d %s", i, codes[i], bodies[i])
		}
		var g Game
		if err := json.Unmarshal(bodies[i], &g); err != nil {
			t.Fatal(err)
		}
		cdIDs[i] = g.ID
		if g.ConfirmedCount != 4 {
			t.Fatalf("confirm-date esperado 2 externos ativos + 2 membros mensais implícitos: %+v", g)
		}
	}
	if cdIDs[0] != cdIDs[1] {
		t.Fatalf("confirm-date retornou IDs diferentes: %v", cdIDs)
	}
	// repetido sequencialmente mantém mesmo id
	_, body = call(uPres, cdPath, cdBody)
	var repeated Game
	_ = json.Unmarshal(body, &repeated)
	if repeated.ID != cdIDs[0] {
		t.Fatalf("confirm-date repetido mudou id: %s vs %s", repeated.ID, cdIDs[0])
	}
}

func TestScheduleEnsureExternalRSVPsRegressionPostgres(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL não definido: pulando teste SQL de regressão de schedule")
	}
	ctx := context.Background()

	admin, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("conectar admin: %v", err)
	}
	defer admin.Close(ctx)

	schema := "booking_reg_" + strings.ReplaceAll(newUUID(), "-", "")[:16]
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("criar schema: %v", err)
	}
	defer func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	}()

	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		t.Fatalf("parse pool config: %v", err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	defer pool.Close()

	if _, err := pool.Exec(ctx, auth.MigrationSQL+sliceTablesDDL+team.PaymentMigrationSQL+team.Lote5MigrationSQL+team.LedgerBaixasMigrationSQL+team.MensalCutoffMigrationSQL+team.MensalConfigAuditMigrationSQL+team.Lote7UxMigrationSQL); err != nil {
		t.Fatalf("migrations no schema isolado: %v", err)
	}

	uOwner := insertUser(t, ctx, pool, "owner@reg.test", "Owner")
	teamID := newUUID()
	insertTeam(t, ctx, pool, teamID, uOwner, "Racha Regressao")
	repo := NewPgRepository(pool)
	startsAt := time.Date(2027, 3, 10, 23, 0, 0, 0, time.UTC)

	t.Run("P2_1_externo_declinado_via_guest_volta_para_confirmed", func(t *testing.T) {
		var extID string
		if err := pool.QueryRow(ctx,
			`INSERT INTO team_externals (team_id, nickname, active) VALUES ($1, 'Bia P1', true) RETURNING id`, teamID,
		).Scan(&extID); err != nil {
			t.Fatal(err)
		}
		g, err := repo.ConfirmGameDate(ctx, teamID, uOwner, startsAt)
		if err != nil {
			t.Fatalf("ConfirmGameDate inicial: %v", err)
		}
		guest := "bia p1"
		if _, err := repo.UpsertRSVP(ctx, teamID, g.ID, "", RSVPInput{Status: StatusDeclined, GuestName: &guest}, time.Now()); err != nil {
			t.Fatalf("UpsertRSVP guest declined: %v", err)
		}
		var status string
		if err := pool.QueryRow(ctx,
			`SELECT status FROM game_rsvps WHERE game_id=$1 AND external_participant_id=$2`, g.ID, extID,
		).Scan(&status); err != nil || status != StatusDeclined {
			t.Fatalf("pre-condicao do repro falhou: status=%q err=%v", status, err)
		}

		if _, err := repo.ConfirmGameDate(ctx, teamID, uOwner, startsAt); err != nil {
			t.Fatalf("ConfirmGameDate apos decline: %v", err)
		}
		var extRSVP, userID *string
		if err := pool.QueryRow(ctx,
			`SELECT external_participant_id::text, user_id::text, status FROM game_rsvps WHERE game_id=$1 AND external_participant_id IS NOT NULL`, g.ID,
		).Scan(&extRSVP, &userID, &status); err != nil {
			t.Fatalf("consulta RSVP reconciliado: %v", err)
		}
		if extRSVP == nil || *extRSVP != extID || userID != nil || status != StatusConfirmed {
			t.Fatalf("externo nao reconciliado: ext=%v user=%v status=%s", extRSVP, userID, status)
		}
	})

	t.Run("P2_2_nickname_reutilizado_por_externo_ativo_reconcilia_linha_antiga", func(t *testing.T) {
		var e1 string
		if err := pool.QueryRow(ctx,
			`INSERT INTO team_externals (team_id, nickname, active) VALUES ($1, 'Bia P2', true) RETURNING id`, teamID,
		).Scan(&e1); err != nil {
			t.Fatal(err)
		}
		starts2 := startsAt.Add(7 * 24 * time.Hour)
		g, err := repo.ConfirmGameDate(ctx, teamID, uOwner, starts2)
		if err != nil {
			t.Fatalf("ConfirmGameDate inicial E1: %v", err)
		}
		if _, err := pool.Exec(ctx, `UPDATE team_externals SET active=false WHERE id=$1`, e1); err != nil {
			t.Fatal(err)
		}
		var e2 string
		if err := pool.QueryRow(ctx,
			`INSERT INTO team_externals (team_id, nickname, active) VALUES ($1, 'Bia P2', true) RETURNING id`, teamID,
		).Scan(&e2); err != nil {
			t.Fatalf("inserir E2 com mesmo nickname: %v", err)
		}

		if _, err := repo.ConfirmGameDate(ctx, teamID, uOwner, starts2); err != nil {
			t.Fatalf("ConfirmGameDate apos troca E1->E2: %v", err)
		}
		var total int
		var extRSVP, status string
		if err := pool.QueryRow(ctx,
			`SELECT count(*), max(external_participant_id::text), max(status) FROM game_rsvps WHERE game_id=$1 AND lower(guest_name)=lower('Bia P2')`, g.ID,
		).Scan(&total, &extRSVP, &status); err != nil {
			t.Fatal(err)
		}
		if total != 1 || extRSVP != e2 || status != StatusConfirmed {
			t.Fatalf("linha nao reconciliada para E2: total=%d ext=%s (quer %s) status=%s", total, extRSVP, e2, status)
		}
	})
}
