package fees

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (r *PgRepository) Reverse(ctx context.Context, teamID, targetUserID, actorUserID string, refMonth time.Time, reason string, now time.Time) (*ReverseResponse, error) {
	return r.reverseFee(ctx, teamID, targetUserID, actorUserID, refMonth, reason, false)
}

func (r *PgRepository) ReverseExternal(ctx context.Context, teamID, externalID, actorUserID string, refMonth time.Time, reason string, now time.Time) (*ReverseResponse, error) {
	return r.reverseFee(ctx, teamID, externalID, actorUserID, refMonth, reason, true)
}

func findOriginalPaymentEntry(ctx context.Context, tx pgx.Tx, feeID string, paymentEntryID *string) (string, error) {
	if paymentEntryID != nil && *paymentEntryID != "" {
		return *paymentEntryID, nil
	}
	var id string
	err := tx.QueryRow(ctx, `SELECT id FROM ledger_entries WHERE monthly_fee_id = $1 AND kind = 'monthly_fee_payment'
  AND id NOT IN (SELECT reverses_entry_id FROM ledger_entries WHERE kind = 'reversal' AND reverses_entry_id IS NOT NULL)
ORDER BY created_at DESC, id DESC LIMIT 1`, feeID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `SELECT id FROM ledger_entries WHERE monthly_fee_id = $1 AND kind = 'monthly_fee_payment'
ORDER BY created_at DESC, id DESC LIMIT 1`, feeID).Scan(&id)
	}
	return id, err
}

func (r *PgRepository) reverseFee(ctx context.Context, teamID, targetID, actorUserID string, refMonth time.Time, reason string, isExternal bool) (*ReverseResponse, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var lockedAt *time.Time
	err = tx.QueryRow(ctx, `SELECT locked_at FROM teams WHERE id = $1 FOR UPDATE`, teamID).Scan(&lockedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domainError(404, "NOT_FOUND", "Racha não encontrado.")
	}
	if err != nil {
		return nil, err
	}
	if lockedAt != nil {
		return nil, domainError(409, "TEAM_LOCKED", "Racha encerrado não permite alterações.")
	}

	col := "user_id"
	if isExternal {
		col = "external_id"
	}
	var feeID string
	var amount int64
	var status string
	var paymentEntryID *string
	err = tx.QueryRow(ctx, `SELECT id, amount_cents, status, payment_entry_id FROM monthly_fees
WHERE team_id = $1 AND reference_month = $2 AND `+col+` = $3 FOR UPDATE`,
		teamID, refMonth, targetID).Scan(&feeID, &amount, &status, &paymentEntryID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, feeNotFoundError()
	}
	if err != nil {
		return nil, err
	}
	if status != StatusPaid {
		return nil, domainError(409, "MONTHLY_FEE_NOT_PAID", "Mensalidade ainda não está paga.")
	}

	origID, err := findOriginalPaymentEntry(ctx, tx, feeID, paymentEntryID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if origID == "" {
		return nil, domainError(409, "ALREADY_REVERSED", "Lançamento original não encontrado para estorno.")
	}

	note := effectiveReverseReason(reason)
	if _, err := tx.Exec(ctx, `INSERT INTO ledger_entries (id, team_id, kind, signed_amount_cents, note, created_by, monthly_fee_id, reverses_entry_id)
VALUES (gen_random_uuid(), $1, 'reversal', $2, $3, $4, $5, $6)`,
		teamID, -amount, note, actorUserID, feeID, origID); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, domainError(409, "ALREADY_REVERSED", "Baixa já estornada.")
		}
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE monthly_fees SET status = 'PENDING', paid_at = NULL, paid_by = NULL, payment_entry_id = NULL WHERE id = $1`,
		feeID); err != nil {
		return nil, err
	}
	_, actionReverse, field := feeFieldAndActions(isExternal)
	if err := insertFinanceLog(ctx, tx, financeLogEntry{
		teamID: teamID, actorID: actorUserID, action: actionReverse, field: field,
		oldValue: StatusPaid, newValue: StatusPending, month: refMonth.Format("2006-01"), note: note,
	}); err != nil {
		return nil, err
	}

	out := &ReverseResponse{IsExternal: isExternal, Month: refMonth.Format("2006-01"), AmountCents: amount, Status: StatusPending}
	if isExternal {
		id := targetID
		out.ExternalID = &id
	} else {
		id := targetID
		out.UserID = &id
	}
	return out, tx.Commit(ctx)
}
