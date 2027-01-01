package team

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type externalQuerier interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

const ensureExternalRSVPUpdateSQL = `UPDATE game_rsvps gr
	SET external_participant_id = $1, status = 'confirmed'
	FROM game_sessions g
	WHERE gr.game_id = g.id AND gr.game_id = $2 AND lower(gr.guest_name) = lower($3) AND gr.user_id IS NULL
		AND (gr.external_participant_id IS NULL OR gr.external_participant_id = $1
			OR EXISTS (SELECT 1 FROM team_externals te WHERE te.id = gr.external_participant_id AND te.active = false AND te.team_id = g.team_id))
		AND NOT EXISTS (SELECT 1 FROM game_rsvps other WHERE other.game_id = gr.game_id AND other.id <> gr.id AND other.external_participant_id = $1)`

const ensureExternalRSVPInsertSQL = `INSERT INTO game_rsvps (game_id, user_id, guest_name, external_participant_id, status, is_first_time)
	VALUES ($1, NULL, $2, $3, 'confirmed', false)
	ON CONFLICT DO NOTHING`

const linkExternalRSVPConflictSQL = `UPDATE game_rsvps gr
	SET external_participant_id = $1, status = 'confirmed'
	FROM game_sessions g
	WHERE gr.game_id = g.id AND gr.game_id = $2 AND lower(gr.guest_name) = lower($3) AND gr.user_id IS NULL
		AND (gr.external_participant_id IS NULL OR gr.external_participant_id = $1
			OR EXISTS (SELECT 1 FROM team_externals te WHERE te.id = gr.external_participant_id AND te.active = false AND te.team_id = g.team_id))
		AND NOT EXISTS (SELECT 1 FROM game_rsvps other WHERE other.game_id = gr.game_id AND other.id <> gr.id AND other.external_participant_id = $1)`

// EnsureExternalRSVP garante RSVP confirmado do externo em um jogo persistido sem sobrescrever
// vínculo de outro externo nem RSVP de membro. Jogos criados depois do cadastro do externo são
// sincronizados pelo pacote booking com SQL própria (regra A3).
func EnsureExternalRSVP(ctx context.Context, q externalQuerier, gameID, externalID, nickname string) error {
	tag, err := q.Exec(ctx, ensureExternalRSVPUpdateSQL, externalID, gameID, nickname)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	tag, err = q.Exec(ctx, ensureExternalRSVPInsertSQL, gameID, nickname, externalID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	// Conflito com convidada avulsa existente (ou corrida concorrente): vincula apenas se livre.
	_, err = q.Exec(ctx, linkExternalRSVPConflictSQL, externalID, gameID, nickname)
	return err
}

func isPgCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}

func (r *PgRepository) ListExternals(ctx context.Context, teamID string) ([]ExternalParticipant, error) {
	const query = `SELECT id, team_id, nickname, active, created_at, has_ball FROM team_externals
		WHERE team_id = $1 AND active = true ORDER BY nickname ASC, id ASC`
	rows, err := r.pool.Query(ctx, query, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	externals := make([]ExternalParticipant, 0)
	for rows.Next() {
		var e ExternalParticipant
		if err := rows.Scan(&e.ID, &e.TeamID, &e.Nickname, &e.Active, &e.CreatedAt, &e.HasBall); err != nil {
			return nil, err
		}
		externals = append(externals, e)
	}
	return externals, rows.Err()
}

func (r *PgRepository) CreateExternal(ctx context.Context, teamID, nickname, createdBy string, now time.Time) (*ExternalParticipant, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const insert = `INSERT INTO team_externals (team_id, nickname, active, created_by)
		VALUES ($1, $2, true, $3) RETURNING id, team_id, nickname, active, created_at`
	var e ExternalParticipant
	err = tx.QueryRow(ctx, insert, teamID, nickname, createdBy).Scan(&e.ID, &e.TeamID, &e.Nickname, &e.Active, &e.CreatedAt)
	if isPgCode(err, "23505") {
		return nil, ErrExternalExists
	}
	if isPgCode(err, "22P02") || isPgCode(err, "23503") {
		return nil, &Error{Status: 404, Code: "NOT_FOUND", Message: "Time não encontrado."}
	}
	if err != nil {
		return nil, err
	}

	rows, err := tx.Query(ctx, `SELECT id FROM game_sessions WHERE team_id = $1 AND starts_at > $2 ORDER BY starts_at ASC`, teamID, now)
	if err != nil {
		return nil, err
	}
	gameIDs := make([]string, 0)
	for rows.Next() {
		var gameID string
		if err := rows.Scan(&gameID); err != nil {
			rows.Close()
			return nil, err
		}
		gameIDs = append(gameIDs, gameID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for _, gameID := range gameIDs {
		if err := EnsureExternalRSVP(ctx, tx, gameID, e.ID, e.Nickname); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &e, nil
}

func (r *PgRepository) DeleteExternal(ctx context.Context, teamID, externalID string, now time.Time) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var lockedID string
	err = tx.QueryRow(ctx, `SELECT id FROM team_externals WHERE id = $1 AND team_id = $2 AND active = true FOR UPDATE`, externalID, teamID).Scan(&lockedID)
	if errors.Is(err, pgx.ErrNoRows) || isPgCode(err, "22P02") {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	if _, err := tx.Exec(ctx, `UPDATE team_externals SET active = false, removed_at = $2 WHERE id = $1`, lockedID, now); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `UPDATE game_rsvps gr SET status = 'declined'
		FROM game_sessions g
		WHERE gr.game_id = g.id AND g.team_id = $1 AND g.starts_at > $2 AND gr.external_participant_id = $3`,
		teamID, now, lockedID); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM monthly_fees WHERE team_id = $1 AND external_id = $2 AND status = 'PENDING'
		AND reference_month >= date_trunc('month', $3::timestamptz AT TIME ZONE 'America/Bahia')::date`, teamID, lockedID, now); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}
