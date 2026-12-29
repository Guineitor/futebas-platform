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
	weekday   string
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
	err := q.QueryRow(ctx, `SELECT payment_frequency, rent_amount_cents, payment_due_day, weekday
FROM teams WHERE id = $1`, teamID).Scan(&cfg.frequency, &cfg.rentCents, &cfg.dueDay, &cfg.weekday)
	return cfg, err
}

// ensureMonthFees gera o lote completo com resto por user_id ASC apenas quando o mês ainda
// não tem linhas; em gerações seguintes insere só ausentes com a parcela base, sem reescrever existentes.
func ensureMonthFees(ctx context.Context, tx pgx.Tx, teamID string, ref time.Time, target int64, n int) error {
	if n <= 0 || target <= 0 {
		return nil
	}
	var existing int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM monthly_fees
WHERE team_id = $1 AND reference_month = $2`, teamID, ref).Scan(&existing); err != nil {
		return err
	}
	base, rem := target/int64(n), target%int64(n)
	if existing == 0 {
		_, err := tx.Exec(ctx, `WITH ordered AS (
    SELECT user_id, ROW_NUMBER() OVER (ORDER BY user_id ASC) - 1 AS pos
    FROM memberships WHERE team_id = $1
)
INSERT INTO monthly_fees (team_id, reference_month, user_id, amount_cents)
SELECT $1, $2, user_id, $3::integer + CASE WHEN pos < $4 THEN 1 ELSE 0 END
FROM ordered
ON CONFLICT (team_id, reference_month, user_id) DO NOTHING`, teamID, ref, base, rem)
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO monthly_fees (team_id, reference_month, user_id, amount_cents)
SELECT $1, $2, m.user_id, $3::integer
FROM memberships m WHERE m.team_id = $1
ON CONFLICT (team_id, reference_month, user_id) DO NOTHING`, teamID, ref, base)
	return err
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
	var n int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM memberships WHERE team_id = $1`, teamID).Scan(&n); err != nil {
		return nil, err
	}
	if cfg.frequency != "mensal" || cfg.rentCents <= 0 || n <= 0 {
		return res, tx.Commit(ctx)
	}

	target := cfg.rentCents * int64(GamesInMonth(cfg.weekday, refMonth.Year(), refMonth.Month()))
	if err := ensureMonthFees(ctx, tx, teamID, refMonth, target, n); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT m.user_id, u.name, m.role,
       COALESCE(f.amount_cents, 0)::bigint, COALESCE(f.status, 'PENDING'), f.paid_at
FROM memberships m
JOIN users u ON u.id = m.user_id
LEFT JOIN monthly_fees f ON f.team_id = m.team_id AND f.user_id = m.user_id AND f.reference_month = $2
WHERE m.team_id = $1
ORDER BY u.name ASC, m.user_id ASC`, teamID, refMonth)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var item FeeItem
		if err := rows.Scan(&item.UserID, &item.Name, &item.Role, &item.AmountCents, &item.Status, &item.PaidAt); err != nil {
			return nil, err
		}
		res.Fees = append(res.Fees, item)
		if item.Status == StatusPaid {
			res.PaidCents += item.AmountCents
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	res.MonthlyTargetCents = target
	res.BaseAmountCents = target / int64(n)
	res.RemainingCents = max(0, target-res.PaidCents)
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
		var n int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM memberships WHERE team_id = $1`, teamID).Scan(&n); err != nil {
			return nil, err
		}
		target := cfg.rentCents * int64(GamesInMonth(cfg.weekday, refMonth.Year(), refMonth.Month()))
		if err := ensureMonthFees(ctx, tx, teamID, refMonth, target, n); err != nil {
			return nil, err
		}
	}

	var out SettleResponse
	out.UserID, out.Month = targetUserID, refMonth.Format("2006-01")
	err = tx.QueryRow(ctx, `UPDATE monthly_fees
SET status = 'PAID', paid_at = COALESCE(paid_at, $4), paid_by = COALESCE(paid_by, $5)
WHERE team_id = $1 AND user_id = $2 AND reference_month = $3
RETURNING amount_cents, status, paid_at`, teamID, targetUserID, refMonth, paidAt, actorUserID).Scan(&out.AmountCents, &out.Status, &out.PaidAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, feeNotFoundError()
	}
	if err != nil {
		return nil, err
	}
	return &out, tx.Commit(ctx)
}
