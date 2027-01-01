package team

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"futebas/gateway/internal/auth"
)

func TestLote5Migration004IntegracaoPostgres(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL não definido: pulando integração SQL da migration 004")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		t.Fatalf("ParseConfig: %v", err)
	}
	schema := fmt.Sprintf("fut19_test_%d", time.Now().UnixNano())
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

	for _, m := range []struct{ name, ddl string }{{"auth", auth.MigrationSQL}, {"002", MigrationSQL}, {"003", PaymentMigrationSQL}} {
		if _, err := pool.Exec(ctx, m.ddl); err != nil {
			t.Fatalf("aplicar %s pré-004: %v", m.name, err)
		}
	}

	var userID, otherUserID, teamID string
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	if err := pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, name, provider) VALUES ($1, 'hash', 'Legacy User', 'email') RETURNING id`, "legacy-"+suffix+"@example.com").Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, name, provider) VALUES ($1, 'hash', 'Second User', 'email') RETURNING id`, "second-"+suffix+"@example.com").Scan(&otherUserID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO teams (name, kind, invite_code, created_by, rent_amount_cents) VALUES ('Legacy Racha', 'coletivo', $1, $2, 40000) RETURNING id`, "leg-"+suffix, userID).Scan(&teamID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, 'presidente'), ($1, $3, 'membro')`, teamID, userID, otherUserID); err != nil {
		t.Fatal(err)
	}
	paidAt := time.Date(2027, 1, 5, 18, 30, 0, 0, time.UTC)
	if _, err := pool.Exec(ctx, `INSERT INTO monthly_fees (team_id, reference_month, user_id, amount_cents, status, paid_at) VALUES ($1, DATE '2027-01-01', $2, 20000, 'PAID', $3)`, teamID, userID, paidAt); err != nil {
		t.Fatal(err)
	}

	// A migration 004 deve executar duas vezes seguidas sem erro nem objetos duplicados.
	for run := 1; run <= 2; run++ {
		if _, err := pool.Exec(ctx, Lote5MigrationSQL); err != nil {
			t.Fatalf("executar 004 rodada %d: %v", run, err)
		}
	}

	var valorAvulso int
	var holderUser, holderExternal *string
	if err := pool.QueryRow(ctx, `SELECT valor_avulso_cents, ball_holder_user_id::text, ball_holder_external_id::text FROM teams WHERE id = $1`, teamID).Scan(&valorAvulso, &holderUser, &holderExternal); err != nil {
		t.Fatal(err)
	}
	if valorAvulso != 0 || holderUser != nil || holderExternal != nil {
		t.Fatalf("defaults do racha antigo incorretos: %d %v %v", valorAvulso, holderUser, holderExternal)
	}
	var storedPaidAt time.Time
	if err := pool.QueryRow(ctx, `SELECT paid_at FROM monthly_fees WHERE team_id = $1 AND user_id = $2`, teamID, userID).Scan(&storedPaidAt); err != nil || !storedPaidAt.Equal(paidAt) {
		t.Fatalf("paid_at legado alterado: %v err=%v", storedPaidAt, err)
	}

	// Duplicidade de apelido case-insensitive vale apenas para externos ativos do mesmo racha.
	var extID, otherExtID, otherTeamID string
	if err := pool.QueryRow(ctx, `INSERT INTO team_externals (team_id, nickname, created_by) VALUES ($1, 'Zé da Bola', $2) RETURNING id`, teamID, userID).Scan(&extID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO team_externals (team_id, nickname) VALUES ($1, 'zé DA bola')`, teamID); err == nil {
		t.Error("apelido ativo duplicado case-insensitive deveria falhar")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO team_externals (team_id, nickname, active) VALUES ($1, 'Zé da Bola', false)`, teamID); err != nil {
		t.Fatalf("externo inativo com mesmo apelido deveria permitir: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO teams (name, kind, invite_code, created_by) VALUES ('Outro', 'coletivo', $1, $2) RETURNING id`, "oth-"+suffix, userID).Scan(&otherTeamID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO team_externals (team_id, nickname) VALUES ($1, 'zé da bola') RETURNING id`, otherTeamID).Scan(&otherExtID); err != nil {
		t.Fatalf("mesmo apelido em outro time deveria permitir: %v", err)
	}

	// CHECK de no máximo um responsável pela bola e FK do externo.
	if _, err := pool.Exec(ctx, `UPDATE teams SET ball_holder_user_id = $2 WHERE id = $1`, teamID, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE teams SET ball_holder_external_id = $2 WHERE id = $1`, teamID, extID); err == nil {
		t.Error("dois ball holders simultâneos deveriam falhar")
	}
	if _, err := pool.Exec(ctx, `UPDATE teams SET ball_holder_user_id = NULL, ball_holder_external_id = $2 WHERE id = $1`, teamID, extID); err != nil {
		t.Fatal(err)
	}

	// CRUD/repositório Go: todas as leituras e o PATCH hidratam valorAvulsoCents e ballHolder.
	for _, m := range []struct{ name, ddl string }{{"005", LedgerBaixasMigrationSQL}, {"007", MensalConfigAuditMigrationSQL}, {"008", Lote7UxMigrationSQL}} {
		if _, err := pool.Exec(ctx, m.ddl); err != nil {
			t.Fatalf("executar %s: %v", m.name, err)
		}
	}
	repo := NewPgRepository(pool)
	svc := NewService(repo)
	memberFee := int64(10000)
	created, err := svc.Create(ctx, userID, CreateTeamInput{Name: "Mensal Novo", Kind: KindRachaAncora, RentAmountCents: 80000, PaymentFrequency: PaymentFrequencyMensal, PaymentDueDay: ptrInt(10), MemberMonthlyFeeCents: &memberFee, ExpectedMembers: ptrInt(8), ValorAvulsoCents: 2500})
	if err != nil || created.ValorAvulsoCents != 2500 || created.BallHolder != nil {
		t.Fatalf("CreateTeam repo valorAvulso: %+v err=%v", created, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO team_externals (team_id, nickname) VALUES ($1, 'Externo Ativo') ON CONFLICT DO NOTHING`, created.ID); err != nil {
		t.Fatal(err)
	}
	var createdExtID string
	if err := pool.QueryRow(ctx, `SELECT id FROM team_externals WHERE team_id = $1 AND nickname = 'Externo Ativo'`, created.ID).Scan(&createdExtID); err != nil {
		t.Fatal(err)
	}
	updated, err := svc.SetBallHolder(ctx, created.ID, userID, nil, &createdExtID)
	if err != nil || updated.BallHolder == nil || updated.BallHolder.ID != createdExtID || updated.BallHolder.Kind != "external" || updated.BallHolder.Name != "Externo Ativo" || updated.Role != RolePresidente {
		t.Fatalf("SetBallHolder repo externo: %+v err=%v", updated, err)
	}
	byInvite, err := repo.FindByInviteCode(ctx, created.InviteCode)
	if err != nil || byInvite.BallHolder == nil || byInvite.BallHolder.ID != createdExtID || byInvite.ValorAvulsoCents != 2500 {
		t.Fatalf("FindByInviteCode scan: %+v err=%v", byInvite, err)
	}
	listed, err := repo.ListByUser(ctx, userID)
	if err != nil || len(listed) != 2 {
		t.Fatalf("ListByUser scan: n=%d err=%v", len(listed), err)
	}
	foundListed := false
	for _, tm := range listed {
		if tm.ID == created.ID {
			foundListed = tm.BallHolder != nil && tm.ValorAvulsoCents == 2500
		}
	}
	if !foundListed {
		t.Fatalf("ListByUser não hidratou campos novos: %+v", listed)
	}
	// Externo inativo deixa de ser elegível na escrita, mas o nome histórico continua legível.
	if _, err := pool.Exec(ctx, `UPDATE team_externals SET active = false WHERE id = $1`, createdExtID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetBallHolder(ctx, created.ID, userID, nil, &createdExtID); err == nil || !strings.Contains(err.Error(), "BALL_HOLDER_NOT_IN_TEAM") {
		t.Fatalf("externo inativo deveria dar 422 no service: %v", err)
	}
	got, err := svc.GetForMember(ctx, created.ID, userID)
	if err != nil || got.BallHolder == nil || got.BallHolder.Name != "Externo Ativo" {
		t.Fatalf("leitura histórica de externo inativo: %+v err=%v", got, err)
	}
	// Service Join também devolve os campos novos.
	thirdUserID := insertTestUser(t, ctx, pool, "third-"+suffix+"@example.com")
	joined, err := svc.Join(ctx, thirdUserID, teamIDInvite(t, ctx, pool, teamID))
	if err != nil || joined.BallHolder == nil || joined.BallHolder.ID == "" || joined.BallHolder.Kind == "" || joined.BallHolder.Name == "" {
		t.Fatalf("Join hidratação: %+v err=%v", joined, err)
	}

	// game_rsvps: mantém o CHECK antigo e adiciona unicidade por external_participant_id.
	var gameID string
	if err := pool.QueryRow(ctx, `INSERT INTO game_sessions (team_id, starts_at, closes_at, rent_amount_cents, created_by) VALUES ($1, now() + interval '3 days', now() + interval '1 day', 10000, $2) RETURNING id`, teamID, userID).Scan(&gameID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO game_rsvps (game_id, user_id, guest_name, status, external_participant_id) VALUES ($1, NULL, 'Zé da Bola', 'confirmed', $2)`, gameID, extID); err != nil {
		t.Fatalf("RSVP de externo compatível com CHECK antigo: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO game_rsvps (game_id, user_id, guest_name, status, external_participant_id) VALUES ($1, NULL, 'Zé Outro', 'confirmed', $2)`, gameID, extID); err == nil {
		t.Error("RSVP duplicado do mesmo external_participant_id deveria falhar")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO game_rsvps (game_id, user_id, guest_name, status) VALUES ($1, NULL, NULL, 'confirmed')`, gameID); err == nil {
		t.Error("CHECK antigo de RSVP foi alterado")
	}

	// monthly_fees XOR, índice único parcial e preservação de linhas antigas.
	if _, err := pool.Exec(ctx, `INSERT INTO monthly_fees (team_id, reference_month, external_id, amount_cents) VALUES ($1, DATE '2027-01-01', $2, 20000)`, teamID, extID); err != nil {
		t.Fatalf("mensalidade de externo: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO monthly_fees (team_id, reference_month, external_id, amount_cents) VALUES ($1, DATE '2027-01-01', $2, 100)`, teamID, extID); err == nil {
		t.Error("mensalidade duplicada do externo deveria falhar")
	}
	monthlyInvalid := []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO monthly_fees (team_id, reference_month, user_id, external_id, amount_cents) VALUES ($1, DATE '2027-02-01', $2, $3, 100)`, []any{teamID, userID, extID}},
		{`INSERT INTO monthly_fees (team_id, reference_month, user_id, external_id, amount_cents) VALUES ($1, DATE '2027-02-01', NULL, NULL, 100)`, []any{teamID}},
	}
	for _, tc := range monthlyInvalid {
		if _, err := pool.Exec(ctx, tc.sql, tc.args...); err == nil {
			t.Errorf("XOR de monthly_fees não barrou: %s", tc.sql)
		}
	}
	// O mesmo external_id pode ter mensalidade em outro time sem colidir no índice composto por team_id.
	if _, err := pool.Exec(ctx, `INSERT INTO monthly_fees (team_id, reference_month, external_id, amount_cents, status, paid_at) VALUES ($1, DATE '2027-01-01', $2, 20000, 'PAID', now())`, otherTeamID, otherExtID); err != nil {
		t.Fatalf("mensalidade de externo em outro time não deveria colidir: %v", err)
	}
	// paid_at da linha PAID antiga continua intacto após novas operações.
	if err := pool.QueryRow(ctx, `SELECT paid_at FROM monthly_fees WHERE team_id = $1 AND user_id = $2`, teamID, userID).Scan(&storedPaidAt); err != nil || !storedPaidAt.Equal(paidAt) {
		t.Fatalf("paid_at final diferente do original: %v err=%v", storedPaidAt, err)
	}

	// game_avulsos: defaults, CHECKs e unicidade case-insensitive por jogo.
	if _, err := pool.Exec(ctx, `INSERT INTO game_avulsos (game_id, name, amount_cents, created_by) VALUES ($1, 'Convidado A', 2500, $2)`, gameID, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO game_avulsos (game_id, name, amount_cents, created_by) VALUES ($1, 'convidado a', 0, $2)`, gameID, userID); err == nil {
		t.Error("game_avulsos duplicado lower(name) deveria falhar")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO game_avulsos (game_id, name, amount_cents, status, created_by) VALUES ($1, 'Negativo', -1, 'PENDING', $2)`, gameID, userID); err == nil {
		t.Error("game_avulsos amount negativo deveria falhar")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO game_avulsos (game_id, name, amount_cents, status, created_by) VALUES ($1, 'Status ruim', 1, 'VOID', $2)`, gameID, userID); err == nil {
		t.Error("game_avulsos status inválido deveria falhar")
	}

	// payment_task_settlements: XOR de período/alvo e 4 unicidades parciais.
	validTask := `INSERT INTO payment_task_settlements (team_id, reference_month, game_id, target_user_id, target_external_id, task_key, task_label, confirmed_by) VALUES `
	if _, err := pool.Exec(ctx, validTask+`($1, DATE '2027-01-01', NULL, $2, NULL, 'lavar_coletes', 'Lavar coletes', $2)`, teamID, userID); err != nil {
		t.Fatal(err)
	}
	invalidTasks := []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO payment_task_settlements (team_id, target_user_id, task_key, task_label, confirmed_by) VALUES ($1, $2, 'lavar_coletes', 'x', $2)`, []any{teamID, userID}},
		{`INSERT INTO payment_task_settlements (team_id, reference_month, game_id, target_user_id, task_key, task_label, confirmed_by) VALUES ($1, DATE '2027-01-01', $3, $2, 'lavar_coletes', 'x', $2)`, []any{teamID, userID, gameID}},
		{`INSERT INTO payment_task_settlements (team_id, reference_month, task_key, task_label, confirmed_by) VALUES ($1, DATE '2027-01-01', 'lavar_coletes', 'x', $2)`, []any{teamID, userID}},
		{`INSERT INTO payment_task_settlements (team_id, reference_month, target_user_id, target_external_id, task_key, task_label, confirmed_by) VALUES ($1, DATE '2027-01-01', $2, $3, 'lavar_coletes', 'x', $2)`, []any{teamID, userID, extID}},
		{`INSERT INTO payment_task_settlements (team_id, reference_month, target_user_id, task_key, task_label, confirmed_by) VALUES ($1, DATE '2027-02-01', $2, 'tarefa_invalida', 'x', $2)`, []any{teamID, userID}},
	}
	for _, tc := range invalidTasks {
		if _, err := pool.Exec(ctx, tc.sql, tc.args...); err == nil {
			t.Errorf("payment_task_settlements inválido não barrou: %s", tc.sql)
		}
	}
	if _, err := pool.Exec(ctx, validTask+`($1, DATE '2027-01-01', NULL, $2, NULL, 'levar_bola', 'Levar bola', $2)`, teamID, userID); err == nil {
		t.Error("upsert único deveria impedir segunda linha no mesmo alvo+mês")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO payment_task_settlements (team_id, game_id, target_external_id, task_key, task_label, confirmed_by) VALUES ($1, $2, $3, 'sumula_caixa', 'Súmula', $4)`, teamID, gameID, extID, userID); err != nil {
		t.Fatalf("tarefa por jogo e externo válida: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO payment_task_settlements (team_id, game_id, target_external_id, task_key, task_label, confirmed_by) VALUES ($1, $2, $3, 'levar_bola', 'Bola', $4)`, teamID, gameID, extID, userID); err == nil {
		t.Error("segunda linha no mesmo alvo+jogo deveria falhar")
	}

	// Todos os CHECKs nomeados principais existem uma única vez.
	var dupConstraints int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM (SELECT conname FROM pg_constraint WHERE conrelid IN ('teams'::regclass, 'monthly_fees'::regclass, 'payment_task_settlements'::regclass) GROUP BY conname, conrelid HAVING count(*) > 1) d`).Scan(&dupConstraints); err != nil || dupConstraints != 0 {
		t.Fatalf("constraints duplicadas: %d err=%v", dupConstraints, err)
	}

	// valor_avulso_cents negativo em teams também é barrado.
	if _, err := pool.Exec(ctx, `UPDATE teams SET valor_avulso_cents = -1 WHERE id = $1`, teamID); err == nil {
		t.Error("teams.valor_avulso_cents negativo deveria falhar")
	}
}

func ptrInt(v int) *int { return &v }

func insertTestUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool, email string) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, name, provider) VALUES ($1, 'hash', 'Third', 'email') RETURNING id`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func teamIDInvite(t *testing.T, ctx context.Context, pool *pgxpool.Pool, teamID string) string {
	t.Helper()
	var code string
	if err := pool.QueryRow(ctx, `SELECT invite_code FROM teams WHERE id = $1`, teamID).Scan(&code); err != nil {
		t.Fatal(err)
	}
	return code
}
