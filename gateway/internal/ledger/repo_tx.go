package ledger

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (r *PgRepository) lockCharge(ctx context.Context, tx pgx.Tx, teamID, chargeID string) (*Charge, error) {
	row := tx.QueryRow(ctx, `SELECT `+chargeSelectCols+` `+chargeFromJoin+`
WHERE c.id = $1 AND c.team_id = $2
FOR UPDATE OF c`, chargeID, teamID)
	c, err := scanCharge(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, chargeNotFoundError()
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *PgRepository) Settle(ctx context.Context, teamID, chargeID, userID string) (*Charge, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	c, err := r.lockCharge(ctx, tx, teamID, chargeID)
	if err != nil {
		return nil, err
	}
	if err := ensureTeamNotLocked(ctx, tx, teamID); err != nil {
		return nil, err
	}
	if c.Status == StatusPaid {
		return c, tx.Commit(ctx)
	}
	if c.Status == StatusVoid {
		return nil, domainError(http.StatusConflict, "CHARGE_VOID", "Cobrança estornada não pode ser baixada.")
	}

	_, err = tx.Exec(ctx, `INSERT INTO ledger_entries (id, team_id, charge_id, kind, signed_amount_cents, note, created_by)
VALUES (gen_random_uuid(), $1, $2, 'charge_payment', $3, 'Baixa manual Pix', $4)`, teamID, chargeID, c.AmountCents, userID)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE charges SET status = 'PAID' WHERE id = $1 AND team_id = $2`, chargeID, teamID); err != nil {
		return nil, err
	}
	c.Status = StatusPaid
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

func (r *PgRepository) Reverse(ctx context.Context, teamID, chargeID, userID, note string) (*Charge, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	c, err := r.lockCharge(ctx, tx, teamID, chargeID)
	if err != nil {
		return nil, err
	}
	if err := ensureTeamNotLocked(ctx, tx, teamID); err != nil {
		return nil, err
	}
	if c.Status == StatusVoid {
		return nil, domainError(http.StatusConflict, "ALREADY_REVERSED", "Cobrança já estornada.")
	}
	if c.Status != StatusPaid {
		return nil, domainError(http.StatusConflict, "CHARGE_NOT_PAID", "Cobrança ainda não foi paga.")
	}

	var paymentID string
	var paidCents int64
	err = tx.QueryRow(ctx, `SELECT id, signed_amount_cents FROM ledger_entries
WHERE team_id = $1 AND charge_id = $2 AND kind = 'charge_payment'`, teamID, chargeID).Scan(&paymentID, &paidCents)
	if err != nil {
		return nil, err
	}

	_, err = tx.Exec(ctx, `INSERT INTO ledger_entries (id, team_id, charge_id, reverses_entry_id, kind, signed_amount_cents, note, created_by)
VALUES (gen_random_uuid(), $1, $2, $3, 'reversal', $4, $5, $6)`, teamID, chargeID, paymentID, -paidCents, note, userID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, domainError(http.StatusConflict, "ALREADY_REVERSED", "Cobrança já estornada.")
		}
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE charges SET status = 'VOID' WHERE id = $1 AND team_id = $2`, chargeID, teamID); err != nil {
		return nil, err
	}
	c.Status = StatusVoid
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

func (r *PgRepository) GetLedgerPage(ctx context.Context, teamID string, limit, offset int) (*LedgerResponse, error) {
	var balance int64
	err := r.pool.QueryRow(ctx, `SELECT COALESCE(SUM(signed_amount_cents), 0) FROM ledger_entries WHERE team_id = $1`, teamID).Scan(&balance)
	if err != nil {
		return nil, err
	}

	rows, err := r.pool.Query(ctx, `SELECT e.id, e.team_id, e.charge_id, e.reverses_entry_id, e.kind, e.signed_amount_cents, e.note, e.created_by, e.created_at,
       COALESCE(CASE WHEN r.guest_name IS NOT NULL AND r.guest_name <> '' THEN r.guest_name
                     ELSE COALESCE(NULLIF(u.name, ''), u.email, '') END, '')
FROM ledger_entries e
LEFT JOIN charges c ON c.id = e.charge_id AND c.team_id = e.team_id
LEFT JOIN game_rsvps r ON r.id = c.rsvp_id
LEFT JOIN users u ON u.id = r.user_id
WHERE e.team_id = $1
ORDER BY e.created_at DESC, e.id DESC
LIMIT $2 OFFSET $3`, teamID, limit+1, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := make([]LedgerEntry, 0)
	for rows.Next() {
		var e LedgerEntry
		if err := rows.Scan(&e.ID, &e.TeamID, &e.ChargeID, &e.ReversesEntryID, &e.Kind, &e.SignedAmountCents, &e.Note, &e.CreatedBy, &e.CreatedAt, &e.DisplayName); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	hasMore := len(entries) > limit
	if hasMore {
		entries = entries[:limit]
	}
	return &LedgerResponse{BalanceCents: balance, Entries: entries, HasMore: hasMore}, nil
}
