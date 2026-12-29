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

func TestPaymentMigration003IntegracaoPostgres(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL não definido: pulando integração SQL da migration 003")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		t.Fatalf("ParseConfig: %v", err)
	}
	schema := fmt.Sprintf("fut13_test_%d", time.Now().UnixNano())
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

	execAll := func(label string) {
		t.Helper()
		for _, m := range []struct{ name, ddl string }{
			{"auth", auth.MigrationSQL},
			{"002", MigrationSQL},
			{"003", PaymentMigrationSQL},
		} {
			if _, err := pool.Exec(ctx, m.ddl); err != nil {
				t.Fatalf("aplicar %s (%s): %v", m.name, label, err)
			}
		}
	}

	// Aplicar auth + 002 antes da 003 para simular racha pré-existente.
	for _, m := range []struct{ name, ddl string }{
		{"auth", auth.MigrationSQL},
		{"002", MigrationSQL},
	} {
		if _, err := pool.Exec(ctx, m.ddl); err != nil {
			t.Fatalf("aplicar %s pré-003: %v", m.name, err)
		}
	}
	domainTables := `('teams','memberships','game_sessions','game_rsvps','charges','ledger_entries','task_occurrences')`
	var countBefore int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables
		WHERE table_schema = current_schema() AND table_type = 'BASE TABLE' AND table_name IN `+domainTables).Scan(&countBefore); err != nil || countBefore != 7 {
		t.Fatalf("esperado 7 tabelas de domínio antes da 003, veio %d (err=%v)", countBefore, err)
	}

	var userID, teamID string
	err = pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, name, provider) VALUES ($1, 'hash', 'Legacy', 'email') RETURNING id`,
		fmt.Sprintf("legacy-%d@example.com", time.Now().UnixNano())).Scan(&userID)
	if err != nil {
		t.Fatalf("inserir usuária legacy: %v", err)
	}
	err = pool.QueryRow(ctx, `INSERT INTO teams (name, kind, invite_code, created_by) VALUES ('Legacy Racha', 'coletivo', $1, $2) RETURNING id`,
		fmt.Sprintf("legacy-%d", time.Now().UnixNano()), userID).Scan(&teamID)
	if err != nil {
		t.Fatalf("inserir racha pré-003: %v", err)
	}

	execAll("rodada 1")
	execAll("rodada 2")

	var freq string
	var dueDay *int
	if err := pool.QueryRow(ctx, `SELECT payment_frequency, payment_due_day FROM teams WHERE id = $1`, teamID).Scan(&freq, &dueDay); err != nil {
		t.Fatalf("ler colunas migradas do racha legacy: %v", err)
	}
	if freq != "diaria" || dueDay != nil {
		t.Fatalf("racha legacy esperado diaria/null, veio %q/%v", freq, dueDay)
	}

	var tableCount int
	allDomainTables := `('teams','memberships','game_sessions','game_rsvps','charges','ledger_entries','task_occurrences','monthly_fees')`
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables
		WHERE table_schema = current_schema() AND table_type = 'BASE TABLE' AND table_name IN `+allDomainTables).Scan(&tableCount); err != nil {
		t.Fatalf("contar tabelas: %v", err)
	}
	if tableCount != 8 {
		t.Fatalf("esperado 8 tabelas de domínio após a 003 (monthly_fees única adição), encontrado %d", tableCount)
	}

	const upsert = `INSERT INTO monthly_fees (team_id, reference_month, user_id, amount_cents)
		VALUES ($1, DATE '2027-01-01', $2, 20000)
		ON CONFLICT (team_id, reference_month, user_id) DO NOTHING`
	for range 2 {
		if _, err := pool.Exec(ctx, upsert, teamID, userID); err != nil {
			t.Fatalf("upsert monthly_fees: %v", err)
		}
	}
	var feeCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM monthly_fees WHERE team_id = $1`, teamID).Scan(&feeCount); err != nil || feeCount != 1 {
		t.Fatalf("idempotência monthly_fees falhou: count=%d err=%v", feeCount, err)
	}

	for _, bad := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO monthly_fees (team_id, reference_month, user_id, amount_cents) VALUES ($1, DATE '2027-02-01', $2, -1)`, []any{teamID, userID}},
		{`INSERT INTO monthly_fees (team_id, reference_month, user_id, amount_cents, status) VALUES ($1, DATE '2027-02-01', $2, 100, 'VOID')`, []any{teamID, userID}},
		{`UPDATE teams SET payment_frequency = 'semanal' WHERE id = $1`, []any{teamID}},
		{`UPDATE teams SET payment_due_day = 29 WHERE id = $1`, []any{teamID}},
		{`UPDATE teams SET payment_frequency = 'mensal', payment_due_day = NULL WHERE id = $1`, []any{teamID}},
	} {
		if _, err := pool.Exec(ctx, bad.sql, bad.args...); err == nil {
			t.Errorf("esperava erro de constraint para SQL: %s", bad.sql)
		}
	}
}
