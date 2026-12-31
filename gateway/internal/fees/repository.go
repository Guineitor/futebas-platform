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
	memberFee *int64
	lockedAt  *time.Time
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
	err := q.QueryRow(ctx, `SELECT payment_frequency, rent_amount_cents, payment_due_day, member_monthly_fee_cents, locked_at
FROM teams WHERE id = $1`, teamID).Scan(&cfg.frequency, &cfg.rentCents, &cfg.dueDay, &cfg.memberFee, &cfg.lockedAt)
	return cfg, err
}

func monthDueDate(refMonth time.Time, dueDay *int) *string {
	if dueDay == nil {
		return nil
	}
	lastDay := time.Date(refMonth.Year(), refMonth.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	d := time.Date(refMonth.Year(), refMonth.Month(), min(*dueDay, lastDay), 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	return &d
}

func listMonthFees(ctx context.Context, tx pgx.Tx, teamID string, refMonth time.Time, res *MonthlyFeesResponse) error {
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
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var item FeeItem
		if err := rows.Scan(&item.UserID, &item.ExternalID, &item.IsExternal, &item.Name, &item.Role,
			&item.AmountCents, &item.Status, &item.PaidAt); err != nil {
			return err
		}
		res.Fees = append(res.Fees, item)
	}
	return rows.Err()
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
	if cfg.frequency == "mensal" {
		res.DueDate = monthDueDate(refMonth, cfg.dueDay)
	}
	fixedFee := cfg.memberFee != nil && *cfg.memberFee > 0
	if cfg.frequency != "mensal" || (!fixedFee && cfg.rentCents <= 0) {
		return res, tx.Commit(ctx)
	}
	// Racha travado (locked_at) nunca gera linhas novas: apenas lista o que já existe.
	if cfg.lockedAt == nil {
		if err := ensureMonthFees(ctx, tx, teamID, refMonth, cfg.rentCents, cfg.memberFee); err != nil {
			return nil, err
		}
	}
	if err := listMonthFees(ctx, tx, teamID, refMonth, res); err != nil {
		return nil, err
	}
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount_cents), 0)::bigint FROM monthly_fees
WHERE team_id = $1 AND reference_month = $2 AND status = 'PAID'`, teamID, refMonth).Scan(&res.PaidCents); err != nil {
		return nil, err
	}
	n, err := countUniverse(ctx, tx, teamID)
	if err != nil {
		return nil, err
	}
	if fixedFee {
		res.BaseAmountCents = *cfg.memberFee
		res.MonthlyTargetCents = n * *cfg.memberFee
	} else if n > 0 {
		res.MonthlyTargetCents = cfg.rentCents
		res.BaseAmountCents = cfg.rentCents / n
	}
	res.RemainingCents = max(0, res.MonthlyTargetCents-res.PaidCents)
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
	if cfg.frequency != "mensal" || (cfg.memberFee == nil && cfg.rentCents <= 0) {
		return nil, feeNotFoundError()
	}
	if cfg.lockedAt == nil {
		if err := ensureMonthFees(ctx, tx, teamID, refMonth, cfg.rentCents, cfg.memberFee); err != nil {
			return nil, err
		}
	}

	out := SettleResponse{UserID: targetUserID, Month: refMonth.Format("2006-01")}
	var feeID string
	var storedPaidAt *time.Time
	err = tx.QueryRow(ctx, `SELECT id, amount_cents, status, paid_at FROM monthly_fees
WHERE team_id = $1 AND user_id = $2 AND reference_month = $3 FOR UPDATE`,
		teamID, targetUserID, refMonth).Scan(&feeID, &out.AmountCents, &out.Status, &storedPaidAt)
	if errors.Is(err, pgx.ErrNoRows) {
		if cfg.lockedAt != nil {
			return nil, domainError(409, "TEAM_LOCKED", "Racha encerrado não permite alterações.")
		}
		return nil, feeNotFoundError()
	}
	if err != nil {
		return nil, err
	}
	if out.Status == StatusPaid {
		if storedPaidAt != nil {
			out.PaidAt = storedPaidAt.UTC()
		}
		return &out, tx.Commit(ctx)
	}
	if cfg.lockedAt != nil {
		return nil, domainError(409, "TEAM_LOCKED", "Racha encerrado não permite alterações.")
	}
	var name string
	_ = tx.QueryRow(ctx, `SELECT COALESCE(name, '') FROM users WHERE id = $1`, targetUserID).Scan(&name)
	if err := applyFeeSettleTx(ctx, tx, feeID, teamID, targetUserID, actorUserID, "Baixa de mensalidade", name, out.AmountCents, refMonth, paidAt, false); err != nil {
		return nil, err
	}
	out.Status, out.PaidAt = StatusPaid, paidAt
	return &out, tx.Commit(ctx)
}
