package ledger

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func lockVenueTeamTx(ctx context.Context, tx pgx.Tx, teamID string) error {
	var lockedAt *time.Time
	err := tx.QueryRow(ctx, `SELECT locked_at FROM teams WHERE id = $1 FOR UPDATE`, teamID).Scan(&lockedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domainError(http.StatusNotFound, "NOT_FOUND", "Racha não encontrado.")
	}
	if err != nil {
		return err
	}
	if lockedAt != nil {
		return domainError(http.StatusConflict, "TEAM_LOCKED", "Racha está travado para alterações financeiras.")
	}
	return nil
}

func lockVenueAccountTx(ctx context.Context, tx pgx.Tx, teamID, accountID, today string) (VenueMonthlyAccount, *string, error) {
	row := tx.QueryRow(ctx, `SELECT `+venueAccountCols+`, payment_entry_id FROM venue_monthly_accounts
WHERE id = $1 AND team_id = $2 FOR UPDATE`, accountID, teamID)
	var a VenueMonthlyAccount
	var paymentEntryID *string
	var refMonth, dueDate time.Time
	err := row.Scan(&a.ID, &a.TeamID, &refMonth, &a.AmountCents, &dueDate, &a.Status, &a.PaidAt, &paymentEntryID)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, nil, domainError(http.StatusNotFound, "NOT_FOUND", "Conta mensal da quadra não encontrada.")
	}
	if err != nil {
		return a, nil, err
	}
	a.ReferenceMonth = refMonth.Format("2006-01")
	a.DueDate = dueDate.Format("2006-01-02")
	a.IsOverdue = a.Status == StatusPending && a.DueDate < today
	return a, paymentEntryID, nil
}

func insertVenueFinanceLog(ctx context.Context, tx pgx.Tx, teamID, actorID, action, oldVal, newVal, refMonth, note string) error {
	_, err := tx.Exec(ctx, `INSERT INTO team_finance_logs
(team_id, actor_user_id, actor_username, action, field, old_value, new_value, reference_month, applied_current_competence, note)
VALUES ($1, $2, COALESCE((SELECT COALESCE(NULLIF(u.name, ''), u.email) FROM users u WHERE u.id = $2), ''), $3, 'venueMonthlyAccount', $4, $5, $6, false, $7)`,
		teamID, actorID, action, oldVal, newVal, refMonth, note)
	return err
}

func (r *PgRepository) SettleVenueAccount(ctx context.Context, teamID, accountID, userID, reason string, now time.Time) (*VenueAccountStateResponse, error) {
	today := now.In(bahiaLocation()).Format("2006-01-02")
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if err := lockVenueTeamTx(ctx, tx, teamID); err != nil {
		return nil, err
	}
	a, _, err := lockVenueAccountTx(ctx, tx, teamID, accountID, today)
	if err != nil {
		return nil, err
	}
	if a.Status != StatusPaid {
		entryNote := reason
		if entryNote == "" {
			entryNote = "Pagamento mensal da quadra (" + a.ReferenceMonth + ")"
		}
		var entryID string
		err = tx.QueryRow(ctx, `INSERT INTO ledger_entries (id, team_id, kind, signed_amount_cents, venue_monthly_account_id, note, created_by)
VALUES (gen_random_uuid(), $1, 'venue_payment', $2, $3, $4, $5) RETURNING id`,
			teamID, -a.AmountCents, a.ID, entryNote, userID).Scan(&entryID)
		if err != nil {
			return nil, err
		}
		paidAt := now.UTC().Truncate(time.Microsecond)
		if _, err := tx.Exec(ctx, `UPDATE venue_monthly_accounts SET status = 'PAID', paid_at = $1, paid_by = $2, payment_entry_id = $3
WHERE id = $4 AND team_id = $5`, paidAt, userID, entryID, a.ID, teamID); err != nil {
			return nil, err
		}
		logNote := "Pagamento da quadra " + formatBRL(a.AmountCents)
		if reason != "" {
			logNote = reason + " - " + logNote
		}
		if err := insertVenueFinanceLog(ctx, tx, teamID, userID, "venue.settle", StatusPending, StatusPaid, a.ReferenceMonth, logNote); err != nil {
			return nil, err
		}
		a.Status, a.PaidAt, a.IsOverdue = StatusPaid, &paidAt, false
	}

	overdue, err := venueOverdueCount(ctx, tx, teamID, today)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &VenueAccountStateResponse{Account: a, OverdueCount: overdue}, nil
}

func findVenuePaymentEntryID(ctx context.Context, tx pgx.Tx, accountID string, paymentEntryID *string) (string, error) {
	if paymentEntryID != nil {
		return *paymentEntryID, nil
	}
	var id string
	err := tx.QueryRow(ctx, `SELECT le.id FROM ledger_entries le
WHERE le.venue_monthly_account_id = $1 AND le.kind = 'venue_payment'
  AND NOT EXISTS (SELECT 1 FROM ledger_entries rev WHERE rev.reverses_entry_id = le.id AND rev.kind = 'reversal')
ORDER BY le.created_at DESC, le.id DESC LIMIT 1`, accountID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domainError(http.StatusNotFound, "NOT_FOUND", "Lançamento de pagamento da quadra não encontrado.")
	}
	return id, err
}

func (r *PgRepository) ReverseVenueAccount(ctx context.Context, teamID, accountID, userID, reason string, now time.Time) (*VenueAccountStateResponse, error) {
	today := now.In(bahiaLocation()).Format("2006-01-02")
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if err := lockVenueTeamTx(ctx, tx, teamID); err != nil {
		return nil, err
	}
	a, paymentEntryID, err := lockVenueAccountTx(ctx, tx, teamID, accountID, today)
	if err != nil {
		return nil, err
	}
	if a.Status != StatusPaid {
		return nil, domainError(http.StatusConflict, "VENUE_ACCOUNT_NOT_PAID", "Conta mensal da quadra ainda não foi paga.")
	}
	origID, err := findVenuePaymentEntryID(ctx, tx, a.ID, paymentEntryID)
	if err != nil {
		return nil, err
	}
	note := reason
	if note == "" {
		note = "Estorno do pagamento da quadra"
	}
	_, err = tx.Exec(ctx, `INSERT INTO ledger_entries (id, team_id, kind, reverses_entry_id, signed_amount_cents, venue_monthly_account_id, note, created_by)
VALUES (gen_random_uuid(), $1, 'reversal', $2, $3, $4, $5, $6)`, teamID, origID, a.AmountCents, a.ID, note, userID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, domainError(http.StatusConflict, "ALREADY_REVERSED", "Pagamento da quadra já estornado.")
		}
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE venue_monthly_accounts SET status = 'PENDING', paid_at = NULL, paid_by = NULL, payment_entry_id = NULL
WHERE id = $1 AND team_id = $2`, a.ID, teamID); err != nil {
		return nil, err
	}
	if err := insertVenueFinanceLog(ctx, tx, teamID, userID, "venue.reverse", StatusPaid, StatusPending, a.ReferenceMonth, note); err != nil {
		return nil, err
	}
	a.Status, a.PaidAt = StatusPending, nil
	a.IsOverdue = a.DueDate < today
	overdue, err := venueOverdueCount(ctx, tx, teamID, today)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &VenueAccountStateResponse{Account: a, OverdueCount: overdue}, nil
}
