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

	var nickname string
	if err := tx.QueryRow(ctx, `SELECT COALESCE(nickname, '') FROM team_externals
WHERE team_id = $1 AND id = $2 AND active = true`, teamID, externalID).Scan(&nickname); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, feeNotFoundError()
		}
		return nil, err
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

	out := &ExternalSettleResponse{ExternalID: externalID, Month: refMonth.Format("2006-01")}
	var feeID string
	var storedPaidAt *time.Time
	err = tx.QueryRow(ctx, `SELECT id, amount_cents, status, paid_at FROM monthly_fees
WHERE team_id = $1 AND external_id = $2 AND reference_month = $3 FOR UPDATE`,
		teamID, externalID, refMonth).Scan(&feeID, &out.AmountCents, &out.Status, &storedPaidAt)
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
		return out, tx.Commit(ctx)
	}
	if cfg.lockedAt != nil {
		return nil, domainError(409, "TEAM_LOCKED", "Racha encerrado não permite alterações.")
	}
	if err := applyFeeSettleTx(ctx, tx, feeID, teamID, externalID, actorUserID, "Baixa de mensalidade (externo)", nickname, out.AmountCents, refMonth, paidAt, true); err != nil {
		return nil, err
	}
	out.Status, out.PaidAt = StatusPaid, paidAt
	return out, tx.Commit(ctx)
}
