package tasks

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PgRepository implementa Repository com SQL parametrizado via pgxpool.
type PgRepository struct {
	pool *pgxpool.Pool
}

// NewPgRepository cria repositório Postgres a partir do pool compartilhado.
func NewPgRepository(pool *pgxpool.Pool) *PgRepository {
	return &PgRepository{pool: pool}
}

// GameExists confere existência do jogo restrita ao team_id da rota.
func (r *PgRepository) GameExists(ctx context.Context, teamID, gameID string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM game_sessions WHERE id = $1 AND team_id = $2)`,
		gameID, teamID,
	).Scan(&exists)
	return exists, err
}

// EnsureDefaultTasks cria só as ocorrências ausentes; due_date usa a data UTC de starts_at.
func (r *PgRepository) EnsureDefaultTasks(ctx context.Context, teamID, gameID string) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO task_occurrences (id, team_id, game_id, kind, status, assignee_id, due_date)
		 SELECT gen_random_uuid(), g.team_id, g.id, k.kind, 'open', NULL,
		        (g.starts_at AT TIME ZONE 'UTC')::date
		 FROM game_sessions g
		 CROSS JOIN unnest($3::text[]) AS k(kind)
		 WHERE g.id = $2 AND g.team_id = $1
		 ON CONFLICT (game_id, kind) DO NOTHING`,
		teamID, gameID, defaultKinds,
	)
	return err
}

const taskSelectColumns = `t.id, t.team_id, t.game_id, t.kind, t.assignee_id,
	CASE WHEN t.assignee_id IS NULL THEN NULL
	     ELSE COALESCE(NULLIF(u.name, ''), u.email) END AS assignee_name,
	t.status, t.due_date, t.updated_at`

// ListTasks lista as tarefas existentes ordenadas por kind ASC (ordem determinística fixa).
func (r *PgRepository) ListTasks(ctx context.Context, teamID, gameID string) ([]Task, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+taskSelectColumns+`
		 FROM task_occurrences t
		 LEFT JOIN users u ON u.id = t.assignee_id
		 WHERE t.team_id = $1 AND t.game_id = $2
		 ORDER BY t.kind ASC`,
		teamID, gameID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tasks := make([]Task, 0)
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, *task)
	}
	return tasks, rows.Err()
}

// GetTask busca tarefa sempre filtrando id e team_id (sem vazar tarefa de outro time).
func (r *PgRepository) GetTask(ctx context.Context, teamID, taskID string) (*Task, error) {
	task, err := scanTask(r.pool.QueryRow(ctx,
		`SELECT `+taskSelectColumns+`
		 FROM task_occurrences t
		 LEFT JOIN users u ON u.id = t.assignee_id
		 WHERE t.id = $1 AND t.team_id = $2`,
		taskID, teamID,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrTaskNotFound
	}
	return task, err
}

// UpdateTask grava responsável/status com team_id e devolve a linha já com assigneeName.
func (r *PgRepository) UpdateTask(ctx context.Context, teamID, taskID string, assigneeID *string, status string) (*Task, error) {
	task, err := scanTask(r.pool.QueryRow(ctx,
		`WITH updated AS (
			UPDATE task_occurrences
			SET assignee_id = $3, status = $4, updated_at = now()
			WHERE id = $1 AND team_id = $2
			RETURNING id, team_id, game_id, kind, assignee_id, status, due_date, updated_at
		)
		SELECT `+taskSelectColumns+`
		FROM updated t
		LEFT JOIN users u ON u.id = t.assignee_id`,
		taskID, teamID, assigneeID, status,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrTaskNotFound
	}
	return task, err
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTask(row rowScanner) (*Task, error) {
	var t Task
	var due, updated time.Time
	err := row.Scan(&t.ID, &t.TeamID, &t.GameID, &t.Kind, &t.AssigneeID,
		&t.AssigneeName, &t.Status, &due, &updated)
	if err != nil {
		return nil, err
	}
	t.DueDate = due.Format("2006-01-02")
	t.UpdatedAt = updated.UTC().Format(time.RFC3339)
	return &t, nil
}
