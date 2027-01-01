package team

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func conflictError(code, msg string) *Error {
	return &Error{Status: http.StatusConflict, Code: code, Message: msg}
}

func (r *PgRepository) SwitchFrequency(ctx context.Context, teamID, actorUserID string, b *Team, newNameA string, now time.Time) (*Team, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	oldName, oldFreq, balance, err := lockSwitchOrigin(ctx, tx, teamID, actorUserID)
	if err != nil {
		return nil, err
	}
	created, err := insertDerivedTeam(ctx, tx, teamID, actorUserID, b)
	if err != nil {
		return nil, err
	}
	if err := copyTeamMembersAndExternals(ctx, tx, teamID, created.ID); err != nil {
		return nil, err
	}
	if err := transferTeamBalance(ctx, tx, teamID, created.ID, b.Name, actorUserID, balance); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE teams SET name = $2, locked_at = $3 WHERE id = $1`, teamID, newNameA, now.UTC()); err != nil {
		return nil, err
	}
	if err := insertSwitchLogs(ctx, tx, teamID, created.ID, actorUserID, oldName, b.Name, oldFreq, b.PaymentFrequency, balance, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	created.Role = RolePresidente
	return created, nil
}

func lockSwitchOrigin(ctx context.Context, tx pgx.Tx, teamID, actorUserID string) (string, string, int64, error) {
	var role string
	err := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE team_id = $1 AND user_id = $2`, teamID, actorUserID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", 0, &Error{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "Você não é membro deste racha."}
	}
	if err != nil {
		return "", "", 0, err
	}
	if role != RolePresidente {
		return "", "", 0, forbiddenRoleError("Somente a presidente pode mudar a periodicidade do racha.")
	}

	var name, freq string
	var originID *string
	var lockedAt *time.Time
	err = tx.QueryRow(ctx, `SELECT name, payment_frequency, origin_team_id, locked_at FROM teams WHERE id = $1 FOR UPDATE`, teamID).Scan(&name, &freq, &originID, &lockedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", 0, &Error{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Racha não encontrado."}
	}
	if err != nil {
		return "", "", 0, err
	}
	if originID != nil {
		return "", "", 0, conflictError("TEAM_IS_DERIVED", "Este racha já é derivado de outro racha e não pode ser derivado novamente.")
	}
	if lockedAt != nil {
		return "", "", 0, teamLockedError()
	}
	var alreadyDerived bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM teams WHERE origin_team_id = $1)`, teamID).Scan(&alreadyDerived); err != nil {
		return "", "", 0, err
	}
	if alreadyDerived {
		return "", "", 0, conflictError("TEAM_ALREADY_DERIVED", "Este racha já possui um racha derivado.")
	}
	var balance int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(signed_amount_cents), 0)::bigint FROM ledger_entries WHERE team_id = $1`, teamID).Scan(&balance); err != nil {
		return "", "", 0, err
	}
	return name, freq, balance, nil
}

func insertDerivedTeam(ctx context.Context, tx pgx.Tx, teamID, actorUserID string, b *Team) (*Team, error) {
	const insert = `INSERT INTO teams (name, kind, weekday, start_time, venue_name, rent_amount_cents, welcome_text, invite_code, created_by, payment_frequency, payment_due_day, valor_avulso_cents, modality, weekdays, member_monthly_fee_cents, expected_members, origin_team_id, locked_at, schedule_slots)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, NULL, $18)
		RETURNING id, name, kind, weekday, start_time, venue_name, rent_amount_cents, welcome_text, invite_code, created_by, created_at, payment_frequency, payment_due_day, valor_avulso_cents, modality, weekdays, member_monthly_fee_cents, expected_members, origin_team_id, locked_at, NULL::text, NULL::text, NULL::text, schedule_slots`
	created, err := scanTeam(tx.QueryRow(ctx, insert,
		b.Name, b.Kind, b.Weekday, b.StartTime, b.VenueName, b.RentAmountCents, b.WelcomeText, b.InviteCode, actorUserID,
		b.PaymentFrequency, b.PaymentDueDay, b.ValorAvulsoCents, b.Modality, b.Weekdays, b.MemberMonthlyFeeCents, b.ExpectedMembers, teamID, encodeScheduleSlots(b.ScheduleSlots)))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if pgErr.ConstraintName == "teams_origin_team_id_unique_idx" {
				return nil, conflictError("TEAM_ALREADY_DERIVED", "Este racha já possui um racha derivado.")
			}
			return nil, ErrInviteCodeTaken
		}
		return nil, err
	}
	return created, nil
}

func copyTeamMembersAndExternals(ctx context.Context, tx pgx.Tx, srcID, dstID string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO memberships (team_id, user_id, role) SELECT $1, user_id, role FROM memberships WHERE team_id = $2 ON CONFLICT DO NOTHING`, dstID, srcID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO team_externals (team_id, nickname, active, created_by) SELECT $1, nickname, true, created_by FROM team_externals WHERE team_id = $2 AND active = true ON CONFLICT DO NOTHING`, dstID, srcID)
	return err
}

func transferTeamBalance(ctx context.Context, tx pgx.Tx, aID, bID, newNameB, actorID string, balance int64) error {
	if balance == 0 {
		return nil
	}
	const insert = `INSERT INTO ledger_entries (team_id, kind, signed_amount_cents, note, created_by) VALUES ($1, $2, $3, $4, $5)`
	if _, err := tx.Exec(ctx, insert, aID, "transfer_out", -balance, "Transferência de saldo para racha derivado "+newNameB, actorID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, insert, bID, "transfer_in", balance, "Saldo recebido do racha anterior", actorID)
	return err
}

func insertSwitchLogs(ctx context.Context, tx pgx.Tx, aID, bID, actorID, oldNameA, newNameB, oldFreq, newFreq string, balance int64, now time.Time) error {
	const insertLog = `INSERT INTO team_finance_logs
		(team_id, actor_user_id, actor_username, action, field, old_value, new_value, reference_month, applied_current_competence, note)
		VALUES ($1, $2, (SELECT COALESCE(NULLIF(u.name, ''), u.email) FROM users u WHERE u.id = $2), $3, 'paymentFrequency', $4, $5, $6, false, $7)`
	refMonth := now.UTC().Format("2006-01")
	noteB := "Derivado de " + oldNameA + "; saldo transferido (centavos): " + strconv.FormatInt(balance, 10)
	if _, err := tx.Exec(ctx, insertLog, bID, actorID, "team.switch_created", oldFreq, newFreq, refMonth, noteB); err != nil {
		return err
	}
	noteA := "Substituído por " + newNameB + "; saldo transferido para novo racha"
	_, err := tx.Exec(ctx, insertLog, aID, actorID, "team.locked_by_switch", oldFreq, newFreq, refMonth, noteA)
	return err
}
