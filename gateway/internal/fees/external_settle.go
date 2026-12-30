package fees

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

func (r *PgRepository) SettleExternal(ctx context.Context, teamID, externalID, actorUserID string, refMonth time.Time, paidAt time.Time) (*ExternalSettleResponse, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var isActiveExternal bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM team_externals
WHERE team_id = $1 AND id = $2 AND active = true)`, teamID, externalID).Scan(&isActiveExternal); err != nil {
		return nil, err
	}
	if !isActiveExternal {
		return nil, feeNotFoundError()
	}
	cfg, err := loadTeamConfig(ctx, tx, teamID)
	if err != nil {
		return nil, err
	}
	if cfg.frequency != "mensal" || cfg.rentCents <= 0 {
		return nil, feeNotFoundError()
	}
	if _, err := ensureMonthFees(ctx, tx, teamID, refMonth, cfg.rentCents); err != nil {
		return nil, err
	}

	out := &ExternalSettleResponse{ExternalID: externalID, Month: refMonth.Format("2006-01")}
	err = tx.QueryRow(ctx, `UPDATE monthly_fees
SET status = 'PAID', paid_at = COALESCE(paid_at, $4), paid_by = $5
WHERE team_id = $1 AND external_id = $2 AND reference_month = $3 AND status = 'PENDING'
RETURNING amount_cents, status, paid_at`, teamID, externalID, refMonth, paidAt, actorUserID).Scan(&out.AmountCents, &out.Status, &out.PaidAt)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `SELECT amount_cents, status, paid_at FROM monthly_fees
WHERE team_id = $1 AND external_id = $2 AND reference_month = $3`,
			teamID, externalID, refMonth).Scan(&out.AmountCents, &out.Status, &out.PaidAt)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, feeNotFoundError()
	}
	if err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}
