package paymenttasks

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository interface {
	GetMembershipRole(ctx context.Context, teamID, userID string) (string, error)
	GameInTeam(ctx context.Context, teamID, gameID string) (bool, error)
	TargetInTeam(ctx context.Context, teamID, targetType, targetID string) (string, bool, error)
	List(ctx context.Context, teamID string, month *time.Time, gameID *string) ([]PaymentTaskItem, error)
	Upsert(ctx context.Context, in UpsertInput) (PaymentTaskItem, error)
	Delete(ctx context.Context, teamID, paymentTaskID string) error
}

type PgRepository struct {
	pool *pgxpool.Pool
}

func NewPgRepository(pool *pgxpool.Pool) *PgRepository {
	return &PgRepository{pool: pool}
}

func (r *PgRepository) GetMembershipRole(ctx context.Context, teamID, userID string) (string, error) {
	var role string
	err := r.pool.QueryRow(ctx,
		`SELECT role FROM memberships WHERE team_id = $1 AND user_id = $2`, teamID, userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("consultar papel no time: %w", err)
	}
	return role, nil
}

func (r *PgRepository) GameInTeam(ctx context.Context, teamID, gameID string) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM game_sessions WHERE id = $1 AND team_id = $2)`,
		gameID, teamID).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("consultar jogo do time: %w", err)
	}
	return ok, nil
}

func (r *PgRepository) TargetInTeam(ctx context.Context, teamID, targetType, targetID string) (string, bool, error) {
	var query string
	if targetType == TargetMember {
		query = `SELECT u.name FROM memberships m JOIN users u ON u.id = m.user_id
WHERE m.team_id = $1 AND m.user_id = $2`
	} else {
		query = `SELECT nickname FROM team_externals WHERE team_id = $1 AND id = $2 AND active = true`
	}
	var name string
	err := r.pool.QueryRow(ctx, query, teamID, targetID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("consultar alvo da quitação: %w", err)
	}
	return name, true, nil
}

const selectItemCols = `
       pts.id::text AS id,
       CASE WHEN pts.target_user_id IS NOT NULL THEN 'member' ELSE 'external' END AS target_type,
       COALESCE(pts.target_user_id, pts.target_external_id)::text AS target_id,
       COALESCE(u.name, te.nickname, '') AS target_name,
       pts.task_key, pts.task_label, pts.note, pts.confirmed_by::text, pts.created_at
FROM payment_task_settlements pts
LEFT JOIN users u ON u.id = pts.target_user_id
LEFT JOIN team_externals te ON te.id = pts.target_external_id`

func (r *PgRepository) List(ctx context.Context, teamID string, month *time.Time, gameID *string) ([]PaymentTaskItem, error) {
	var (
		rows pgx.Rows
		err  error
	)
	if month != nil {
		rows, err = r.pool.Query(ctx, `SELECT`+selectItemCols+`
WHERE pts.team_id = $1 AND pts.reference_month = $2
ORDER BY target_name ASC, pts.id ASC`, teamID, *month)
	} else {
		rows, err = r.pool.Query(ctx, `SELECT`+selectItemCols+`
WHERE pts.team_id = $1 AND pts.game_id = $2
ORDER BY target_name ASC, pts.id ASC`, teamID, *gameID)
	}
	if err != nil {
		return nil, fmt.Errorf("listar quitações por tarefa: %w", err)
	}
	defer rows.Close()

	items := make([]PaymentTaskItem, 0)
	for rows.Next() {
		var it PaymentTaskItem
		if err := rows.Scan(&it.ID, &it.TargetType, &it.TargetID, &it.TargetName,
			&it.TaskKey, &it.TaskLabel, &it.Note, &it.ConfirmedBy, &it.CreatedAt); err != nil {
			return nil, fmt.Errorf("ler quitação por tarefa: %w", err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterar quitações por tarefa: %w", err)
	}
	return items, nil
}

func (r *PgRepository) Upsert(ctx context.Context, in UpsertInput) (PaymentTaskItem, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return PaymentTaskItem{}, fmt.Errorf("iniciar transação de upsert: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var monthArg, gameArg, userArg, externalArg any
	monthKey, gameKey := "", ""
	if in.ReferenceMonth != nil {
		monthArg = *in.ReferenceMonth
		monthKey = in.ReferenceMonth.Format("2006-01-02")
	}
	if in.GameID != nil {
		gameArg = *in.GameID
		gameKey = *in.GameID
	}
	if in.TargetType == TargetMember {
		userArg = in.TargetID
	} else {
		externalArg = in.TargetID
	}
	lockKey := fmt.Sprintf("payment_task:%s|%s|%s|%s", in.TeamID, monthKey, gameKey, in.TargetID)

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, lockKey); err != nil {
		return PaymentTaskItem{}, fmt.Errorf("adquirir lock da quitação: %w", err)
	}
	if in.GameID == nil && in.ReferenceMonth != nil {
		if err := revertTaskSettledFeeTx(ctx, tx, in.TeamID, *in.ReferenceMonth, userArg, externalArg, in.ConfirmedBy); err != nil {
			return PaymentTaskItem{}, err
		}
	}
	if _, err := tx.Exec(ctx, `
DELETE FROM payment_task_settlements
WHERE team_id = $1
  AND reference_month IS NOT DISTINCT FROM $2
  AND game_id IS NOT DISTINCT FROM $3
  AND target_user_id IS NOT DISTINCT FROM $4
  AND target_external_id IS NOT DISTINCT FROM $5`,
		in.TeamID, monthArg, gameArg, userArg, externalArg); err != nil {
		return PaymentTaskItem{}, fmt.Errorf("substituir quitação anterior: %w", err)
	}

	var item PaymentTaskItem
	err = tx.QueryRow(ctx, `
INSERT INTO payment_task_settlements
    (team_id, reference_month, game_id, target_user_id, target_external_id,
     task_key, task_label, note, confirmed_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id::text, created_at`,
		in.TeamID, monthArg, gameArg, userArg, externalArg,
		in.TaskKey, in.TaskLabel, in.Note, in.ConfirmedBy).Scan(&item.ID, &item.CreatedAt)
	if err != nil {
		return PaymentTaskItem{}, fmt.Errorf("inserir quitação por tarefa: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return PaymentTaskItem{}, fmt.Errorf("commit da quitação: %w", err)
	}

	item.TargetType = in.TargetType
	item.TargetID = in.TargetID
	item.TargetName = in.TargetName
	item.TaskKey = in.TaskKey
	item.TaskLabel = in.TaskLabel
	item.Note = in.Note
	item.ConfirmedBy = in.ConfirmedBy
	return item, nil
}

// revertTaskSettledFeeTx reverte para PENDING apenas mensalidade baixada por tarefa
// (PAID sem entrada vigente no ledger), na mesma transação e antes de mexer na tarefa.
func revertTaskSettledFeeTx(ctx context.Context, tx pgx.Tx, teamID string, refMonth time.Time, userArg, externalArg any, actorID string) error {
	if _, err := tx.Exec(ctx, `
WITH reverted AS (
    UPDATE monthly_fees mf
    SET status = 'PENDING', paid_at = NULL, paid_by = NULL, payment_entry_id = NULL
    WHERE mf.team_id = $1
      AND mf.reference_month = $2
      AND mf.user_id IS NOT DISTINCT FROM $3
      AND mf.external_id IS NOT DISTINCT FROM $4
      AND mf.status = 'PAID'
      AND mf.payment_entry_id IS NULL
      AND NOT EXISTS (
          SELECT 1 FROM ledger_entries le
          WHERE le.monthly_fee_id = mf.id AND le.kind = 'monthly_fee_payment'
            AND NOT EXISTS (
                SELECT 1 FROM ledger_entries r WHERE r.kind = 'reversal' AND r.reverses_entry_id = le.id
            )
      )
    RETURNING mf.external_id
)
INSERT INTO team_finance_logs
    (team_id, actor_user_id, actor_username, action, field, old_value, new_value, reference_month, applied_current_competence, note)
SELECT $1, $5::uuid,
       COALESCE((SELECT COALESCE(NULLIF(u.name, ''), u.email) FROM users u WHERE u.id = $5::uuid), ''),
       'fee.reverse_task',
       CASE WHEN r.external_id IS NOT NULL THEN 'externalMonthlyFeePayment' ELSE 'monthlyFeePayment' END,
       'PAID', 'PENDING', to_char($2::date, 'YYYY-MM'), false,
       'Baixa por tarefa removida ou substituída via payment-tasks'
FROM reverted r`, teamID, refMonth, userArg, externalArg, actorID); err != nil {
		return fmt.Errorf("reverter mensalidade da baixa por tarefa: %w", err)
	}
	return nil
}

func (r *PgRepository) Delete(ctx context.Context, teamID, paymentTaskID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("iniciar transação de remoção: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var refMonth *time.Time
	var gameID, targetUserID, targetExternalID *string
	var actorID string
	err = tx.QueryRow(ctx, `SELECT reference_month, game_id, target_user_id, target_external_id, confirmed_by::text
FROM payment_task_settlements WHERE id = $1 AND team_id = $2`, paymentTaskID, teamID).
		Scan(&refMonth, &gameID, &targetUserID, &targetExternalID, &actorID)
	if errors.Is(err, pgx.ErrNoRows) {
		return tx.Commit(ctx)
	}
	if err != nil {
		return fmt.Errorf("consultar quitação por tarefa a remover: %w", err)
	}
	if gameID == nil && refMonth != nil {
		var userArg, externalArg any
		if targetUserID != nil {
			userArg = *targetUserID
		}
		if targetExternalID != nil {
			externalArg = *targetExternalID
		}
		if err := revertTaskSettledFeeTx(ctx, tx, teamID, *refMonth, userArg, externalArg, actorID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx,
		`DELETE FROM payment_task_settlements WHERE id = $1 AND team_id = $2`,
		paymentTaskID, teamID); err != nil {
		return fmt.Errorf("remover quitação por tarefa: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit da remoção de quitação: %w", err)
	}
	return nil
}
