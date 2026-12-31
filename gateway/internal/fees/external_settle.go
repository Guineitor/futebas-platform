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
	var feeID string
	var storedPaidAt *time.Time
	err = tx.QueryRow(ctx, `SELECT id, amount_cents, status, paid_at FROM monthly_fees
WHERE team_id = $1 AND external_id = $2 AND reference_month = $3 FOR UPDATE`,
		teamID, externalID, refMonth).Scan(&feeID, &out.AmountCents, &out.Status, &storedPaidAt)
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
		return out, tx.Commit(ctx)
	}
	if _, err := tx.Exec(ctx, `UPDATE monthly_fees SET status = 'PAID', paid_at = $2, paid_by = $3 WHERE id = $1`,
		feeID, paidAt, actorUserID); err != nil {
		return nil, err
	}
	if out.AmountCents > 0 {
		if _, err := tx.Exec(ctx, `INSERT INTO ledger_entries (id, team_id, kind, signed_amount_cents, note, created_by, monthly_fee_id)
VALUES (gen_random_uuid(), $1, 'monthly_fee_payment', $2, 'Baixa de mensalidade (externo)', $3, $4)`,
			teamID, out.AmountCents, actorUserID, feeID); err != nil {
			return nil, err
		}
	}
	out.Status = "PAID"
	out.PaidAt = paidAt
	return out, tx.Commit(ctx)
}
