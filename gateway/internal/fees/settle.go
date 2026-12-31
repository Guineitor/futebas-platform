package fees

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// applyFeeSettleTx grava o crédito no extrato, vincula payment_entry_id e audita a baixa.
func applyFeeSettleTx(ctx context.Context, tx pgx.Tx, feeID, teamID, targetID, actorID, ledgerNote, name string, amount int64, refMonth time.Time, paidAt time.Time, isExternal bool) error {
	var entryID *string
	if amount > 0 {
		var id string
		if err := tx.QueryRow(ctx, `INSERT INTO ledger_entries (id, team_id, kind, signed_amount_cents, note, created_by, monthly_fee_id)
VALUES (gen_random_uuid(), $1, 'monthly_fee_payment', $2, $3, $4, $5) RETURNING id`,
			teamID, amount, ledgerNote, actorID, feeID).Scan(&id); err != nil {
			return err
		}
		entryID = &id
	}
	if _, err := tx.Exec(ctx, `UPDATE monthly_fees SET status = 'PAID', paid_at = $2, paid_by = $3, payment_entry_id = $4 WHERE id = $1`,
		feeID, paidAt, actorID, entryID); err != nil {
		return err
	}
	actionSettle, _, field := feeFieldAndActions(isExternal)
	return insertFinanceLog(ctx, tx, financeLogEntry{
		teamID: teamID, actorID: actorID, action: actionSettle, field: field,
		oldValue: StatusPending, newValue: StatusPaid, month: refMonth.Format("2006-01"),
		note: "Baixa mensalidade de " + name,
	})
}
