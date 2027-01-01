package booking

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const gameColumns = `id, team_id, starts_at, closes_at, venue_name, rent_amount_cents, created_by, created_at`

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// PgRepository implementa Repository com SQL parametrizado via pgxpool.
type PgRepository struct {
	pool *pgxpool.Pool
}

// NewPgRepository cria repositório Postgres a partir do pool compartilhado.
func NewPgRepository(pool *pgxpool.Pool) *PgRepository {
	return &PgRepository{pool: pool}
}

// CreateGame persiste game_sessions com closes_at conforme payment_frequency do time (mensal = starts_at, diária = -48h).
func (r *PgRepository) CreateGame(ctx context.Context, g Game) (*Game, error) {
	row := r.pool.QueryRow(ctx,
		`INSERT INTO game_sessions (id, team_id, starts_at, closes_at, venue_name, rent_amount_cents, created_by)
		 SELECT $1, $2, $3::timestamptz,
		        CASE WHEN t.payment_frequency = 'mensal' THEN $3::timestamptz ELSE $3::timestamptz - interval '48 hours' END,
		        $4, $5, $6
		 FROM teams t WHERE t.id = $2
		 RETURNING `+gameColumns,
		g.ID, g.TeamID, g.StartsAt, g.VenueName, g.RentAmountCents, g.CreatedBy,
	)
	return scanGame(row)
}

// ListGames lista jogos do time (starts_at ASC) com RSVPs confirmados.
func (r *PgRepository) ListGames(ctx context.Context, teamID string, upcoming bool, now time.Time) ([]Game, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+gameColumns+` FROM game_sessions
		 WHERE team_id = $1 AND (NOT $2 OR starts_at >= $3)
		 ORDER BY starts_at ASC, created_at ASC`,
		teamID, upcoming, now,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	games := make([]Game, 0)
	for rows.Next() {
		var g Game
		if err := scanGameFields(rows, &g); err != nil {
			return nil, err
		}
		games = append(games, g)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range games {
		conf, err := loadConfirmed(ctx, r.pool, games[i].ID)
		if err != nil {
			return nil, err
		}
		games[i].Confirmed = conf
	}
	if err := projectMonthlyConfirmed(ctx, r.pool, teamID, games); err != nil {
		return nil, err
	}
	return games, nil
}

// GetGame busca jogo filtrando por team_id (jogo de outro time retorna ErrGameNotFound).
func (r *PgRepository) GetGame(ctx context.Context, teamID, gameID string) (*Game, error) {
	g, err := getGame(ctx, r.pool, teamID, gameID)
	if err != nil {
		return nil, err
	}
	games := []Game{*g}
	if err := projectMonthlyConfirmed(ctx, r.pool, teamID, games); err != nil {
		return nil, err
	}
	g.Confirmed = games[0].Confirmed
	return g, nil
}

// UpsertRSVP executa checagem de fechamento (FOR UPDATE) + upsert + leitura recalculada em transação única.
func (r *PgRepository) UpsertRSVP(ctx context.Context, teamID, gameID, userID string, in RSVPInput, now time.Time) (*Game, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var closesAt time.Time
	err = tx.QueryRow(ctx,
		`SELECT closes_at FROM game_sessions WHERE id = $1 AND team_id = $2 FOR UPDATE`,
		gameID, teamID,
	).Scan(&closesAt)
	if err == pgx.ErrNoRows {
		return nil, ErrGameNotFound
	}
	if err != nil {
		return nil, err
	}
	if in.Status == StatusConfirmed && !now.Before(closesAt) {
		return nil, ErrListClosed
	}

	if err := upsertRSVPRow(ctx, tx, gameID, userID, in); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrGuestConflict
		}
		return nil, err
	}
	g, err := getGame(ctx, tx, teamID, gameID)
	if err != nil {
		return nil, err
	}
	games := []Game{*g}
	if err := projectMonthlyConfirmed(ctx, tx, teamID, games); err != nil {
		return nil, err
	}
	g.Confirmed = games[0].Confirmed
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return g, nil
}

func upsertRSVPRow(ctx context.Context, tx pgx.Tx, gameID, userID string, in RSVPInput) error {
	if in.GuestName != nil {
		_, err := tx.Exec(ctx,
			`INSERT INTO game_rsvps (game_id, user_id, guest_name, status, is_first_time)
			 VALUES ($1, NULL, $2, $3, $4)
			 ON CONFLICT (game_id, lower(guest_name)) WHERE guest_name IS NOT NULL
			 DO UPDATE SET status = EXCLUDED.status, is_first_time = EXCLUDED.is_first_time`,
			gameID, *in.GuestName, in.Status, in.IsFirstTime,
		)
		return err
	}
	_, err := tx.Exec(ctx,
		`INSERT INTO game_rsvps (game_id, user_id, guest_name, status, is_first_time)
		 VALUES ($1, $2, NULL, $3, $4)
		 ON CONFLICT (game_id, user_id) WHERE user_id IS NOT NULL
		 DO UPDATE SET status = EXCLUDED.status, is_first_time = EXCLUDED.is_first_time`,
		gameID, userID, in.Status, in.IsFirstTime,
	)
	return err
}

func getGame(ctx context.Context, q querier, teamID, gameID string) (*Game, error) {
	g, err := scanGame(q.QueryRow(ctx,
		`SELECT `+gameColumns+` FROM game_sessions WHERE id = $1 AND team_id = $2`,
		gameID, teamID,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrGameNotFound
		}
		return nil, err
	}
	conf, err := loadConfirmed(ctx, q, gameID)
	if err != nil {
		return nil, err
	}
	g.Confirmed = conf
	return g, nil
}

func loadConfirmed(ctx context.Context, q querier, gameID string) ([]ConfirmedPerson, error) {
	rows, err := q.Query(ctx,
		`SELECT r.id, r.user_id,
		        CASE WHEN r.guest_name IS NOT NULL THEN r.guest_name
		             ELSE COALESCE(NULLIF(u.name, ''), u.email, '') END,
		        r.is_first_time
		 FROM game_rsvps r
		 LEFT JOIN users u ON u.id = r.user_id
		 WHERE r.game_id = $1 AND r.status = 'confirmed'
		 ORDER BY r.created_at ASC, r.id ASC`,
		gameID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]ConfirmedPerson, 0)
	for rows.Next() {
		var p ConfirmedPerson
		if err := rows.Scan(&p.RsvpID, &p.UserID, &p.Name, &p.IsFirstTime); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanGame(row rowScanner) (*Game, error) {
	var g Game
	if err := scanGameFields(row, &g); err != nil {
		return nil, err
	}
	return &g, nil
}

func scanGameFields(row rowScanner, g *Game) error {
	return row.Scan(&g.ID, &g.TeamID, &g.StartsAt, &g.ClosesAt, &g.VenueName,
		&g.RentAmountCents, &g.CreatedBy, &g.CreatedAt)
}
