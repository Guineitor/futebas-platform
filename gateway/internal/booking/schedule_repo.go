package booking

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// TeamSchedule lê payment_frequency, weekday, start_time, venue_name e rent_amount_cents de teams.
func (r *PgRepository) TeamSchedule(ctx context.Context, teamID string) (TeamSchedule, error) {
	var s TeamSchedule
	var rawSlots string
	err := r.pool.QueryRow(ctx,
		`SELECT payment_frequency, payment_due_day, weekday, start_time, venue_name, rent_amount_cents,
		        COALESCE(weekdays, '{}'), locked_at, COALESCE(schedule_slots, '[]'::jsonb)::text
		 FROM teams WHERE id = $1`,
		teamID,
	).Scan(&s.PaymentFrequency, &s.PaymentDueDay, &s.Weekday, &s.StartTime, &s.VenueName, &s.RentAmountCents, &s.Weekdays, &s.LockedAt, &rawSlots)
	if errors.Is(err, pgx.ErrNoRows) {
		return TeamSchedule{}, ErrTeamNotFound
	}
	if err != nil {
		return TeamSchedule{}, err
	}
	if rawSlots != "" && rawSlots != "null" {
		_ = json.Unmarshal([]byte(rawSlots), &s.ScheduleSlots)
	}
	if len(s.Weekdays) == 0 && s.Weekday != "" {
		s.Weekdays = []string{s.Weekday}
	}
	return s, nil
}

// EnsureGames garante atomicamente os jogos nas datas alvo (reutiliza existentes sem sobrescrever).
func (r *PgRepository) EnsureGames(ctx context.Context, teamID, userID string, starts []time.Time, sched TeamSchedule) ([]Game, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockTeamScheduleTx(ctx, tx, teamID); err != nil {
		return nil, err
	}
	games := make([]Game, 0, len(starts))
	for _, start := range starts {
		g, err := ensureGameDateTx(ctx, tx, teamID, userID, start, sched.VenueName, sched.RentAmountCents, sched.PaymentFrequency)
		if err != nil {
			return nil, err
		}
		games = append(games, *g)
	}
	if err := projectMonthlyConfirmed(ctx, tx, teamID, games); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return games, nil
}

// ConfirmGameDate cria ou reutiliza o jogo exato em startsAt (serializado por team_id).
func (r *PgRepository) ConfirmGameDate(ctx context.Context, teamID, userID string, startsAt time.Time) (*Game, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockTeamScheduleTx(ctx, tx, teamID); err != nil {
		return nil, err
	}
	var venue, frequency string
	var rent int64
	if err := tx.QueryRow(ctx,
		`SELECT venue_name, rent_amount_cents, payment_frequency FROM teams WHERE id = $1`, teamID,
	).Scan(&venue, &rent, &frequency); err != nil {
		return nil, err
	}
	g, err := ensureGameDateTx(ctx, tx, teamID, userID, startsAt, venue, rent, frequency)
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

func lockTeamScheduleTx(ctx context.Context, tx pgx.Tx, teamID string) error {
	var locked string
	return tx.QueryRow(ctx,
		`SELECT pg_advisory_xact_lock(hashtextextended($1, 0))::text`, teamID,
	).Scan(&locked)
}

func ensureGameDateTx(ctx context.Context, tx pgx.Tx, teamID, userID string, startsAt time.Time, venue string, rent int64, frequency string) (*Game, error) {
	startsAt = startsAt.UTC().Truncate(time.Second)
	closesAt := closesAtForFrequency(startsAt, frequency)
	var id string
	err := tx.QueryRow(ctx,
		`SELECT id FROM game_sessions WHERE team_id = $1 AND starts_at = $2::timestamptz`,
		teamID, startsAt,
	).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		id = newUUID()
		_, err = tx.Exec(ctx,
			`INSERT INTO game_sessions (id, team_id, starts_at, closes_at, venue_name, rent_amount_cents, created_by)
			 VALUES ($1, $2, $3::timestamptz, $4::timestamptz, $5, $6, $7)`,
			id, teamID, startsAt, closesAt, venue, rent, userID,
		)
	}
	if err != nil {
		return nil, err
	}
	if err := ensureExternalRSVPsTx(ctx, tx, teamID, id); err != nil {
		return nil, err
	}
	return getGame(ctx, tx, teamID, id)
}

// ensureExternalRSVPsTx garante RSVP confirmado dos externos ativos sem duplicar nem tocar RSVP de usuário.
func ensureExternalRSVPsTx(ctx context.Context, tx pgx.Tx, teamID, gameID string) error {
	rows, err := tx.Query(ctx,
		`SELECT id, nickname FROM team_externals WHERE team_id = $1 AND active = true ORDER BY created_at ASC, id ASC`,
		teamID,
	)
	if err != nil {
		return err
	}
	type external struct{ id, nickname string }
	externals := make([]external, 0)
	for rows.Next() {
		var e external
		if err := rows.Scan(&e.id, &e.nickname); err != nil {
			rows.Close()
			return err
		}
		externals = append(externals, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	for _, e := range externals {
		tag, err := tx.Exec(ctx,
			`UPDATE game_rsvps SET status = 'confirmed'
			 WHERE game_id = $1 AND external_participant_id = $2`,
			gameID, e.id,
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() > 0 {
			continue
		}
		tag, err = tx.Exec(ctx,
			`UPDATE game_rsvps r SET external_participant_id = $3, status = 'confirmed'
			 WHERE r.game_id = $1 AND lower(r.guest_name) = lower($2)
			   AND r.user_id IS NULL
			   AND (r.external_participant_id IS NULL
			        OR EXISTS (SELECT 1 FROM team_externals te WHERE te.id = r.external_participant_id AND te.active = false))`,
			gameID, e.nickname, e.id,
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() > 0 {
			continue
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO game_rsvps (id, game_id, user_id, guest_name, external_participant_id, status, is_first_time)
			 VALUES ($1, $2, NULL, $3, $4, 'confirmed', false)
			 ON CONFLICT DO NOTHING`,
			newUUID(), gameID, e.nickname, e.id,
		); err != nil {
			return err
		}
	}
	return nil
}
