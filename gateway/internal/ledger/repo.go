package ledger

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PgRepository struct {
	pool *pgxpool.Pool
}

func NewPgRepository(pool *pgxpool.Pool) *PgRepository { return &PgRepository{pool: pool} }

type scanner interface {
	Scan(dest ...any) error
}

type rowQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

const chargeSelectCols = `c.id, c.team_id, c.game_id, c.rsvp_id, r.user_id, c.amount_cents, c.status, c.created_at,
       CASE WHEN r.guest_name IS NOT NULL AND r.guest_name <> '' THEN r.guest_name
            ELSE COALESCE(NULLIF(u.name, ''), u.email, '') END`

const chargeFromJoin = `FROM charges c
JOIN game_rsvps r ON r.id = c.rsvp_id
LEFT JOIN users u ON u.id = r.user_id`

func scanCharge(row scanner) (Charge, error) {
	var c Charge
	err := row.Scan(&c.ID, &c.TeamID, &c.GameID, &c.RSVPID, &c.UserID, &c.AmountCents, &c.Status, &c.CreatedAt, &c.DisplayName)
	return c, err
}

func queryCharges(ctx context.Context, q rowQuerier, teamID, gameID string) ([]Charge, error) {
	rows, err := q.Query(ctx, `SELECT `+chargeSelectCols+` `+chargeFromJoin+`
WHERE c.team_id = $1 AND c.game_id = $2
ORDER BY c.rsvp_id ASC`, teamID, gameID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Charge, 0)
	for rows.Next() {
		c, err := scanCharge(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *PgRepository) MemberRole(ctx context.Context, teamID, userID string) (string, error) {
	var role string
	err := r.pool.QueryRow(ctx, `SELECT role FROM memberships WHERE team_id = $1 AND user_id = $2`, teamID, userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return role, err
}

func (r *PgRepository) GenerateCharges(ctx context.Context, teamID, gameID string) (*ChargesResponse, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var rentCents int64
	var frequency string
	err = tx.QueryRow(ctx, `SELECT gs.rent_amount_cents, t.payment_frequency
FROM game_sessions gs
JOIN teams t ON t.id = gs.team_id
WHERE gs.id = $1 AND gs.team_id = $2
FOR UPDATE OF gs`, gameID, teamID).Scan(&rentCents, &frequency)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, gameNotFoundError()
	}
	if err != nil {
		return nil, err
	}
	if err := ensureTeamNotLocked(ctx, tx, teamID); err != nil {
		return nil, err
	}
	if frequency == "mensal" {
		return nil, domainError(http.StatusUnprocessableEntity, "MONTHLY_USE_MONTHLY_FEES", "Racha mensal deve cobrar pela mensalidade mensal (monthly-fees), não por rateio de jogo.")
	}

	existing, err := queryCharges(ctx, tx, teamID, gameID)
	if err != nil {
		return nil, err
	}
	if len(existing) > 0 {
		return &ChargesResponse{GameID: gameID, RentAmountCents: rentCents, Charges: existing}, nil
	}

	rsvpIDs, err := confirmedRSVPIDs(ctx, tx, gameID)
	if err != nil {
		return nil, err
	}
	if len(rsvpIDs) == 0 {
		return nil, domainError(http.StatusUnprocessableEntity, "NO_CONFIRMED_RSVP", "Não há presenças confirmadas para rateio.")
	}
	amounts := splitAmounts(rentCents, len(rsvpIDs))
	for _, amt := range amounts {
		if amt <= 0 {
			return nil, domainError(http.StatusUnprocessableEntity, "INVALID_AMOUNT", "Valor insuficiente para dividir entre as confirmadas.")
		}
	}
	for i, rsvpID := range rsvpIDs {
		_, err := tx.Exec(ctx, `INSERT INTO charges (id, team_id, game_id, rsvp_id, amount_cents, status)
VALUES (gen_random_uuid(), $1, $2, $3, $4, 'PENDING')
ON CONFLICT (game_id, rsvp_id) DO NOTHING`, teamID, gameID, rsvpID, amounts[i])
		if err != nil {
			return nil, err
		}
	}

	charges, err := queryCharges(ctx, tx, teamID, gameID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &ChargesResponse{GameID: gameID, RentAmountCents: rentCents, Charges: charges}, nil
}

func confirmedRSVPIDs(ctx context.Context, tx pgx.Tx, gameID string) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT id FROM game_rsvps WHERE game_id = $1 AND status = 'confirmed' ORDER BY id ASC`, gameID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func ensureTeamNotLocked(ctx context.Context, tx pgx.Tx, teamID string) error {
	var lockedAt *time.Time
	err := tx.QueryRow(ctx, `SELECT locked_at FROM teams WHERE id = $1`, teamID).Scan(&lockedAt)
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

func (r *PgRepository) ListCharges(ctx context.Context, teamID, gameID string) (*ChargesResponse, error) {
	var rentCents int64
	err := r.pool.QueryRow(ctx, `SELECT rent_amount_cents FROM game_sessions WHERE id = $1 AND team_id = $2`, gameID, teamID).Scan(&rentCents)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, gameNotFoundError()
	}
	if err != nil {
		return nil, err
	}
	charges, err := queryCharges(ctx, r.pool, teamID, gameID)
	if err != nil {
		return nil, err
	}
	return &ChargesResponse{GameID: gameID, RentAmountCents: rentCents, Charges: charges}, nil
}
