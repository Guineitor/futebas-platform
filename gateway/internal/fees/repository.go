package fees

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PgRepository struct {
	pool *pgxpool.Pool
}

func NewPgRepository(pool *pgxpool.Pool) *PgRepository {
	return &PgRepository{pool: pool}
}

type teamConfig struct {
	frequency string
	rentCents int64
	dueDay    *int
}

func (r *PgRepository) MemberRole(ctx context.Context, teamID, userID string) (string, error) {
	var role string
	err := r.pool.QueryRow(ctx,
		`SELECT role FROM memberships WHERE team_id = $1 AND user_id = $2`, teamID, userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return role, nil
}

func loadTeamConfig(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}, teamID string) (teamConfig, error) {
	var cfg teamConfig
	err := q.QueryRow(ctx, `SELECT payment_frequency, rent_amount_cents, payment_due_day
FROM teams WHERE id = $1`, teamID).Scan(&cfg.frequency, &cfg.rentCents, &cfg.dueDay)
	return cfg, err
}

func (r *PgRepository) MonthlySummary(ctx context.Context, teamID string, refMonth time.Time) (*MonthlyFeesResponse, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	cfg, err := loadTeamConfig(ctx, tx, teamID)
	if err != nil {
		return nil, err
	}
	res := &MonthlyFeesResponse{
		Month: refMonth.Format("2006-01"), PaymentFrequency: cfg.frequency,
		DueDay: cfg.dueDay, Fees: make([]FeeItem, 0),
	}
	if cfg.frequency == "mensal" && cfg.dueDay != nil {
		d := time.Date(refMonth.Year(), refMonth.Month(), *cfg.dueDay, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
		res.DueDate = &d
	}
	if cfg.frequency != "mensal" || cfg.rentCents <= 0 {
		return res, tx.Commit(ctx)
	}
	n, err := ensureMonthFees(ctx, tx, teamID, refMonth, cfg.rentCents)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return res, tx.Commit(ctx)
	}

	rows, err := tx.Query(ctx, `SELECT mf.user_id::text, mf.external_id::text,
       (mf.external_id IS NOT NULL), COALESCE(u.name, te.nickname, ''),
       CASE WHEN mf.external_id IS NOT NULL THEN NULL ELSE COALESCE(m.role, 'membro') END,
       mf.amount_cents::bigint, mf.status, mf.paid_at
FROM monthly_fees mf
LEFT JOIN users u ON u.id = mf.user_id
LEFT JOIN memberships m ON m.team_id = mf.team_id AND m.user_id = mf.user_id
LEFT JOIN team_externals te ON te.id = mf.external_id
WHERE mf.team_id = $1 AND mf.reference_month = $2
ORDER BY 4 ASC, COALESCE(mf.user_id::text, mf.external_id::text) ASC`, teamID, refMonth)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var item FeeItem
		if err := rows.Scan(&item.UserID, &item.ExternalID, &item.IsExternal, &item.Name, &item.Role,
			&item.AmountCents, &item.Status, &item.PaidAt); err != nil {
			rows.Close()
			return nil, err
		}
		res.Fees = append(res.Fees, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount_cents), 0)::bigint FROM monthly_fees
WHERE team_id = $1 AND reference_month = $2 AND status = 'PAID'`, teamID, refMonth).Scan(&res.PaidCents); err != nil {
		return nil, err
	}
	res.MonthlyTargetCents = cfg.rentCents
	res.BaseAmountCents = cfg.rentCents / int64(n)
	res.RemainingCents = max(0, cfg.rentCents-res.PaidCents)
	return res, tx.Commit(ctx)
}

func (r *PgRepository) Settle(ctx context.Context, teamID, targetUserID, actorUserID string, refMonth time.Time, paidAt time.Time) (*SettleResponse, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var isMember bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE team_id = $1 AND user_id = $2)`,
		teamID, targetUserID).Scan(&isMember); err != nil {
		return nil, err
	}
	if !isMember {
		return nil, feeNotFoundError()
	}
	cfg, err := loadTeamConfig(ctx, tx, teamID)
	if err != nil {
		return nil, err
	}
	if cfg.frequency == "mensal" && cfg.rentCents > 0 {
		if _, err := ensureMonthFees(ctx, tx, teamID, refMonth, cfg.rentCents); err != nil {
			return nil, err
		}
	}

	var out SettleResponse
	out.UserID, out.Month = targetUserID, refMonth.Format("2006-01")
	var feeID string
	var storedPaidAt *time.Time
	err = tx.QueryRow(ctx, `SELECT id, amount_cents, status, paid_at FROM monthly_fees
WHERE team_id = $1 AND user_id = $2 AND reference_month = $3 FOR UPDATE`,
		teamID, targetUserID, refMonth).Scan(&feeID, &out.AmountCents, &out.Status, &storedPaidAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, feeNotFoundError()
	}
	if err != nil {
		return nil, err
	}
	if out.Status == "PAID" {
		if storedPaidAt != nil {
			out.PaidAt = storedPaidAt.UTC()
		}
		return &out, tx.Commit(ctx)
	}
	if _, err := tx.Exec(ctx, `UPDATE monthly_fees SET status = 'PAID', paid_at = $2, paid_by = $3 WHERE id = $1`,
		feeID, paidAt, actorUserID); err != nil {
		return nil, err
	}
	if out.AmountCents > 0 {
		if _, err := tx.Exec(ctx, `INSERT INTO ledger_entries (id, team_id, kind, signed_amount_cents, note, created_by, monthly_fee_id)
VALUES (gen_random_uuid(), $1, 'monthly_fee_payment', $2, 'Baixa de mensalidade', $3, $4)`,
			teamID, out.AmountCents, actorUserID, feeID); err != nil {
			return nil, err
		}
	}
	out.Status = "PAID"
	out.PaidAt = paidAt
	return &out, tx.Commit(ctx)
}
