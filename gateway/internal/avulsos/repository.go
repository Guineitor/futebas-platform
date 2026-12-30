package avulsos

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PgRepository struct {
	pool *pgxpool.Pool
}

func NewPgRepository(pool *pgxpool.Pool) *PgRepository {
	return &PgRepository{pool: pool}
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

func (r *PgRepository) GameInfo(ctx context.Context, teamID, gameID string) (*GameInfo, error) {
	var info GameInfo
	err := r.pool.QueryRow(ctx, `SELECT t.payment_frequency, t.valor_avulso_cents, gs.closes_at
FROM game_sessions gs
JOIN teams t ON t.id = gs.team_id
WHERE gs.id = $1 AND gs.team_id = $2`, gameID, teamID).Scan(&info.PaymentFrequency, &info.ValorAvulsoCents, &info.ClosesAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &info, nil
}

const avulsoColumns = `id, game_id, name, is_first_time, amount_cents, status, paid_at, created_at`

func scanAvulso(row pgx.Row) (*GameAvulso, error) {
	var a GameAvulso
	if err := row.Scan(&a.ID, &a.GameID, &a.Name, &a.IsFirstTime, &a.AmountCents, &a.Status, &a.PaidAt, &a.CreatedAt); err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *PgRepository) ListByGame(ctx context.Context, gameID string) ([]GameAvulso, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+avulsoColumns+` FROM game_avulsos
WHERE game_id = $1 ORDER BY created_at ASC, id ASC`, gameID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]GameAvulso, 0)
	for rows.Next() {
		a, err := scanAvulso(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *PgRepository) Create(ctx context.Context, gameID, name string, isFirstTime bool, amountCents int64, createdBy string, now time.Time) (*GameAvulso, error) {
	a, err := scanAvulso(r.pool.QueryRow(ctx, `INSERT INTO game_avulsos
    (game_id, name, is_first_time, amount_cents, status, paid_at, paid_by, created_by, created_at)
VALUES ($1, $2, $3, $4, 'PENDING', NULL, NULL, $5, $6)
RETURNING `+avulsoColumns, gameID, name, isFirstTime, amountCents, createdBy, now))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrDuplicateName
		}
		return nil, err
	}
	return a, nil
}

// Settle atualiza game_avulsos e credita ledger_entries na mesma transação; COALESCE preserva paid_at/paid_by da primeira baixa.
func (r *PgRepository) Settle(ctx context.Context, teamID, avulsoID, userID string, now time.Time) (*GameAvulso, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	a, err := scanAvulso(tx.QueryRow(ctx, `WITH updated AS (
    UPDATE game_avulsos ga
    SET status = 'PAID', paid_at = COALESCE(ga.paid_at, $3), paid_by = COALESCE(ga.paid_by, $4)
    FROM game_sessions gs
    WHERE ga.id = $1 AND gs.id = ga.game_id AND gs.team_id = $2
    RETURNING ga.id, ga.game_id, ga.name, ga.is_first_time, ga.amount_cents, ga.status, ga.paid_at, ga.created_at
), ledger_insert AS (
    INSERT INTO ledger_entries (id, team_id, kind, signed_amount_cents, note, created_by, game_avulso_id)
    SELECT gen_random_uuid(), $2, 'avulso_payment', amount_cents, 'Baixa de avulso: ' || name, $4, id
    FROM updated
    WHERE amount_cents > 0
    ON CONFLICT DO NOTHING
)
SELECT id, game_id, name, is_first_time, amount_cents, status, paid_at, created_at FROM updated`,
		avulsoID, teamID, now, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return a, nil
}
