package team

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"futebas/gateway/internal/auth"
)

func TestMensalConfigAuditMigration007IntegracaoPostgres(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL não definido: pulando integração SQL da migration 007")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		t.Fatalf("ParseConfig: %v", err)
	}
	schema := fmt.Sprintf("fut37_test_%d", time.Now().UnixNano())
	cfg.ConnConfig.RuntimeParams["search_path"] = schema

	bootstrap, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatalf("pool bootstrap: %v", err)
	}
	defer bootstrap.Close()
	if _, err := bootstrap.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatalf("criar schema isolado: %v", err)
	}
	defer func() {
		_, _ = bootstrap.Exec(context.Background(), `DROP SCHEMA `+schema+` CASCADE`)
	}()

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("pool isolado: %v", err)
	}
	defer pool.Close()

	pre := []struct{ name, ddl string }{
		{"auth", auth.MigrationSQL}, {"002", MigrationSQL}, {"003", PaymentMigrationSQL},
		{"004", Lote5MigrationSQL}, {"005", LedgerBaixasMigrationSQL}, {"006", MensalCutoffMigrationSQL},
	}
	for _, m := range pre {
		if _, err := pool.Exec(ctx, m.ddl); err != nil {
			t.Fatalf("aplicar %s pré-007: %v", m.name, err)
		}
	}

	userID := insertTestUser(t, ctx, pool, "fut37-"+fmt.Sprint(time.Now().UnixNano())+"@example.com")
	var teamID, team2ID, feeID, entryID string
	if err := pool.QueryRow(ctx, `INSERT INTO teams (name, kind, invite_code, created_by, payment_frequency, payment_due_day) VALUES ('Mensal Legacy', 'coletivo', 'fut37-leg-1', $1, 'mensal', 28) RETURNING id`, userID).Scan(&teamID); err != nil {
		t.Fatalf("insert team legacy: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO teams (name, kind, invite_code, created_by) VALUES ('Outro', 'coletivo', 'fut37-leg-2', $1) RETURNING id`, userID).Scan(&team2ID); err != nil {
		t.Fatalf("insert team2: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $3, 'presidente'), ($2, $3, 'presidente')`, teamID, team2ID, userID); err != nil {
		t.Fatalf("insert memberships legacy: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO monthly_fees (team_id, reference_month, user_id, amount_cents, status) VALUES ($1, DATE '2027-01-01', $2, 5000, 'PAID') RETURNING id`, teamID, userID).Scan(&feeID); err != nil {
		t.Fatalf("insert fee legacy: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO ledger_entries (team_id, kind, signed_amount_cents, monthly_fee_id, created_by) VALUES ($1, 'monthly_fee_payment', 5000, $2, $3) RETURNING id`, teamID, feeID, userID).Scan(&entryID); err != nil {
		t.Fatalf("insert ledger legacy: %v", err)
	}

	for run := 1; run <= 2; run++ {
		if _, err := pool.Exec(ctx, MensalConfigAuditMigrationSQL); err != nil {
			t.Fatalf("executar 007 rodada %d: %v", run, err)
		}
	}
	if _, err := pool.Exec(ctx, Lote7UxMigrationSQL); err != nil {
		t.Fatalf("executar 008 pós-007: %v", err)
	}

	var backfilled *string
	if err := pool.QueryRow(ctx, `SELECT payment_entry_id::text FROM monthly_fees WHERE id = $1`, feeID).Scan(&backfilled); err != nil || backfilled == nil || *backfilled != entryID {
		t.Fatalf("backfill payment_entry_id falhou: %v err=%v", backfilled, err)
	}

	if _, err := pool.Exec(ctx, `UPDATE teams SET payment_due_day = 31 WHERE id = $1`, teamID); err != nil {
		t.Fatalf("payment_due_day=31 deveria ser aceito: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE teams SET payment_due_day = 32 WHERE id = $1`, teamID); err == nil {
		t.Fatal("payment_due_day=32 deveria falhar no CHECK")
	}
	if _, err := pool.Exec(ctx, `UPDATE teams SET origin_team_id = $2 WHERE id = $1`, team2ID, teamID); err != nil {
		t.Fatalf("origin_team_id válido: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE teams SET origin_team_id = $2 WHERE id = $1`, teamID, teamID); err == nil {
		t.Fatal("origin_team_id duplicado deveria violar índice único parcial")
	}

	for _, tbl := range []string{"venue_monthly_accounts", "team_finance_logs"} {
		var exists bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = $1)`, tbl).Scan(&exists); err != nil || !exists {
			t.Fatalf("tabela %s ausente: err=%v", tbl, err)
		}
	}
	for _, col := range []struct{ tbl, col string }{
		{"teams", "member_monthly_fee_cents"}, {"teams", "expected_members"}, {"teams", "modality"},
		{"teams", "weekdays"}, {"teams", "origin_team_id"}, {"teams", "locked_at"},
		{"monthly_fees", "payment_entry_id"}, {"ledger_entries", "venue_monthly_account_id"},
	} {
		var exists bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = $1 AND column_name = $2)`, col.tbl, col.col).Scan(&exists); err != nil || !exists {
			t.Errorf("coluna %s.%s ausente: err=%v", col.tbl, col.col, err)
		}
	}
	var oldIdxCount, newIdxCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_indexes WHERE schemaname = current_schema() AND indexname = 'ledger_entries_monthly_fee_payment_idx'`).Scan(&oldIdxCount); err != nil || oldIdxCount != 0 {
		t.Fatalf("índice ledger_entries_monthly_fee_payment_idx deveria ter sido removido: count=%d err=%v", oldIdxCount, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_indexes WHERE schemaname = current_schema() AND indexname = 'teams_origin_team_id_unique_idx'`).Scan(&newIdxCount); err != nil || newIdxCount != 1 {
		t.Fatalf("índice teams_origin_team_id_unique_idx ausente: count=%d err=%v", newIdxCount, err)
	}

	var venueID string
	if err := pool.QueryRow(ctx, `INSERT INTO venue_monthly_accounts (team_id, reference_month, amount_cents, due_date) VALUES ($1, DATE '2027-01-01', 30000, DATE '2027-01-05') RETURNING id`, teamID).Scan(&venueID); err != nil {
		t.Fatalf("insert venue_monthly_account: %v", err)
	}
	kinds := []struct {
		kind string
		amt  int64
	}{
		{"charge_payment", 100}, {"reversal", -100}, {"monthly_fee_payment", 100},
		{"avulso_payment", 100}, {"venue_payment", -30000}, {"transfer_in", 200}, {"transfer_out", -200},
	}
	for _, k := range kinds {
		if _, err := pool.Exec(ctx, `INSERT INTO ledger_entries (team_id, kind, signed_amount_cents, venue_monthly_account_id, created_by) VALUES ($1, $2, $3, $4, $5)`, teamID, k.kind, k.amt, venueID, userID); err != nil {
			t.Errorf("kind %s deveria ser aceito pela 007: %v", k.kind, err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO ledger_entries (team_id, kind, signed_amount_cents, created_by) VALUES ($1, 'kind_invalido', 100, $2)`, teamID, userID); err == nil {
		t.Error("kind inválido deveria ser barrado após 007")
	}

	// Repositório real hidrata os 6 campos novos e mantém defaults em linhas SQL legadas.
	repo := NewPgRepository(pool)
	svc := NewService(repo)
	fee := int64(6500)
	created, err := svc.Create(ctx, userID, CreateTeamInput{
		Name: "Mensal Repo 007", Kind: KindColetivo, RentAmountCents: 39000,
		PaymentFrequency: PaymentFrequencyMensal, PaymentDueDay: ptrInt(31),
		Modality: "futsal", Weekdays: []string{"sábado", "quinta-feira"},
		MemberMonthlyFeeCents: &fee, ExpectedMembers: ptrInt(6),
	})
	if err != nil {
		t.Fatalf("svc.Create mensal 007: %v", err)
	}
	got, err := repo.GetForMember(ctx, created.ID, userID)
	if err != nil || got.MemberMonthlyFeeCents == nil || *got.MemberMonthlyFeeCents != 6500 || got.ExpectedMembers == nil || *got.ExpectedMembers != 6 {
		t.Fatalf("GetForMember campos mensais: %+v err=%v", got, err)
	}
	if got.Modality != "futsal" || len(got.Weekdays) != 2 || got.Weekdays[0] != "quinta-feira" || got.Weekday != "quinta-feira" || got.OriginTeamID != nil || got.LockedAt != nil {
		t.Fatalf("GetForMember modality/weekdays/origin/locked: %+v", got)
	}
	listed, err := repo.ListByUser(ctx, userID)
	if err != nil || len(listed) != 3 {
		t.Fatalf("ListByUser: n=%d err=%v", len(listed), err)
	}
	for _, tm := range listed {
		if tm.ID == team2ID && (tm.Modality != "society" || tm.Weekdays == nil || len(tm.Weekdays) != 0 || tm.MemberMonthlyFeeCents != nil) {
			t.Fatalf("team legado SQL com defaults inesperados: %+v", tm)
		}
	}
}
