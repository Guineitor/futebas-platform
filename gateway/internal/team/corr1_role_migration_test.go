package team

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"futebas/gateway/internal/auth"
)

func TestUpdateRoleUltimoPresidenteGuardaUnit(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newUser("Ana")
	other := env.newUser("Bia")

	team := createTeamViaAPI(t, env, owner.token, "Time Guarda")
	joinBody := fmt.Sprintf(`{"inviteCode":%q}`, team.InviteCode)
	if rec := env.do(http.MethodPost, "/api/teams/join", other.token, joinBody); rec.Code != http.StatusOK {
		t.Fatalf("join: %d %s", rec.Code, rec.Body.String())
	}
	ownerID := "user-1"
	otherID := "user-2"
	ownerPath := "/api/teams/" + team.ID + "/members/" + ownerID + "/role"
	otherPath := "/api/teams/" + team.ID + "/members/" + otherID + "/role"

	for _, newRole := range []string{"membro", "tesoureira"} {
		rec := env.do(http.MethodPatch, ownerPath, owner.token, fmt.Sprintf(`{"role":%q}`, newRole))
		if rec.Code != http.StatusConflict || errorCode(rec.Body.String()) != "LAST_PRESIDENT_REQUIRED" {
			t.Fatalf("rebaixar último presidente (%s) esperado 409 LAST_PRESIDENT_REQUIRED, veio %d %s", newRole, rec.Code, rec.Body.String())
		}
	}

	// Promove outro a presidente e então rebaixa o primeiro com sucesso.
	if rec := env.do(http.MethodPatch, otherPath, owner.token, `{"role":"presidente"}`); rec.Code != http.StatusOK {
		t.Fatalf("promover outro a presidente: %d %s", rec.Code, rec.Body.String())
	}
	rec := env.do(http.MethodPatch, ownerPath, other.token, `{"role":"membro"}`)
	if rec.Code != http.StatusOK || decodeMember(t, rec.Body.String()).Role != RoleMembro {
		t.Fatalf("rebaixar com outro presidente deveria dar 200, veio %d %s", rec.Code, rec.Body.String())
	}
}

func TestCorr1Migration005ELastPresidentSQL(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL não definido: pulando integração SQL da migration 005")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("corr1_test_%d", time.Now().UnixNano())
	cfg.ConnConfig.RuntimeParams["search_path"] = schema

	bootstrap, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer bootstrap.Close()
	if _, err := bootstrap.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = bootstrap.Exec(context.Background(), `DROP SCHEMA `+schema+` CASCADE`) }()

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	for _, m := range []string{auth.MigrationSQL, MigrationSQL, PaymentMigrationSQL, Lote5MigrationSQL} {
		if _, err := pool.Exec(ctx, m); err != nil {
			t.Fatalf("migration pré-005: %v", err)
		}
	}

	presID := insertTestUser(t, ctx, pool, "pres-corr1@example.com")
	otherID := insertTestUser(t, ctx, pool, "other-corr1@example.com")
	var teamID string
	if err := pool.QueryRow(ctx, `INSERT INTO teams (name, kind, invite_code, created_by) VALUES ('Racha CORR1', 'coletivo', 'corr1-invite-1', $1) RETURNING id`, presID).Scan(&teamID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, 'presidente'), ($1, $3, 'membro')`, teamID, presID, otherID); err != nil {
		t.Fatal(err)
	}

	// Ledger pré-existente antes da 005: deve ser preservado.
	var oldEntryID string
	if err := pool.QueryRow(ctx, `INSERT INTO ledger_entries (team_id, kind, signed_amount_cents, note, created_by)
VALUES ($1, 'charge_payment', 5000, 'anterior', $2) RETURNING id`, teamID, presID).Scan(&oldEntryID); err != nil {
		t.Fatal(err)
	}

	// Migration 005 roda duas vezes seguidas sem erro.
	for run := 1; run <= 2; run++ {
		if _, err := pool.Exec(ctx, LedgerBaixasMigrationSQL); err != nil {
			t.Fatalf("executar 005 rodada %d: %v", run, err)
		}
	}
	var oldAmount int64
	if err := pool.QueryRow(ctx, `SELECT signed_amount_cents FROM ledger_entries WHERE id = $1`, oldEntryID).Scan(&oldAmount); err != nil || oldAmount != 5000 {
		t.Fatalf("ledger pré-existente alterado: %d err=%v", oldAmount, err)
	}
	// Novos kinds aceitos e kind inválido rejeitado.
	for _, kind := range []string{"monthly_fee_payment", "avulso_payment"} {
		var amt int64 = 100
		if _, err := pool.Exec(ctx, `INSERT INTO ledger_entries (team_id, kind, signed_amount_cents, note, created_by) VALUES ($1, $2, $3, 'teste', $4)`, teamID, kind, amt, presID); err != nil {
			t.Fatalf("kind %s deveria ser aceito: %v", kind, err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO ledger_entries (team_id, kind, signed_amount_cents, created_by) VALUES ($1, 'kind_invalido', 10, $2)`, teamID, presID); err == nil {
		t.Fatal("CHECK de kind deveria rejeitar kind inválido")
	}
	// Limpar os lançamentos manuais de teste de CHECK para não interferir no restante.
	if _, err := pool.Exec(ctx, `DELETE FROM ledger_entries WHERE id <> $1 AND team_id = $2`, oldEntryID, teamID); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, MensalConfigAuditMigrationSQL); err != nil {
		t.Fatalf("executar 007: %v", err)
	}
	if _, err := pool.Exec(ctx, Lote7UxMigrationSQL); err != nil {
		t.Fatalf("executar 008: %v", err)
	}
	svc := NewService(NewPgRepository(pool))
	// Rebaixar o único presidente retorna 409 LAST_PRESIDENT_REQUIRED e não altera papel.
	_, err = svc.UpdateRole(ctx, presID, teamID, presID, RoleTesoureira)
	var de *Error
	if !errors.As(err, &de) || de.Status != http.StatusConflict || de.Code != "LAST_PRESIDENT_REQUIRED" {
		t.Fatalf("esperado 409 LAST_PRESIDENT_REQUIRED, veio %v", err)
	}

	// Concorrência: 8 tentativas simultâneas de rebaixar o único presidente — nenhuma passa.
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range 8 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = svc.UpdateRole(ctx, presID, teamID, presID, RoleMembro)
		}(i)
	}
	wg.Wait()
	for i, e := range errs {
		if !errors.As(e, &de) || de.Code != "LAST_PRESIDENT_REQUIRED" {
			t.Fatalf("goroutine %d esperava LAST_PRESIDENT_REQUIRED, veio %v", i, e)
		}
	}
	var role string
	if err := pool.QueryRow(ctx, `SELECT role FROM memberships WHERE team_id = $1 AND user_id = $2`, teamID, presID).Scan(&role); err != nil || role != RolePresidente {
		t.Fatalf("papel do presidente mudou indevidamente: %s err=%v", role, err)
	}

	// Com dois presidentes, rebaixamentos cruzados simultâneos deixam pelo menos 1.
	if _, err := svc.UpdateRole(ctx, presID, teamID, otherID, RolePresidente); err != nil {
		t.Fatalf("promover segundo presidente: %v", err)
	}
	for round := 0; round < 5; round++ {
		// Garante 2 presidentes no início de cada rodada.
		if _, err := pool.Exec(ctx, `UPDATE memberships SET role = 'presidente' WHERE team_id = $1 AND user_id IN ($2, $3)`, teamID, presID, otherID); err != nil {
			t.Fatal(err)
		}
		wg = sync.WaitGroup{}
		wg.Add(2)
		go func() { defer wg.Done(); _, _ = svc.UpdateRole(ctx, presID, teamID, otherID, RoleMembro) }()
		go func() { defer wg.Done(); _, _ = svc.UpdateRole(ctx, otherID, teamID, presID, RoleMembro) }()
		wg.Wait()
		var presidents int
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM memberships WHERE team_id = $1 AND role = 'presidente'`, teamID).Scan(&presidents); err != nil || presidents < 1 {
			t.Fatalf("rodada %d: presidentes restantes = %d (err=%v)", round, presidents, err)
		}
	}
}
