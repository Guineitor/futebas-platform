package team

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const teamColumns = `t.id, t.name, t.kind, t.weekday, t.start_time, t.venue_name, t.rent_amount_cents, t.welcome_text, t.invite_code, t.created_by, t.created_at, t.payment_frequency, t.payment_due_day`
const memberColumns = `m.user_id, u.name, u.email, m.role, m.created_at`

type scanner interface {
	Scan(dest ...any) error
}

// PgRepository implementa Repository com SQL parametrizado e pgxpool.
type PgRepository struct {
	pool *pgxpool.Pool
}

func NewPgRepository(pool *pgxpool.Pool) *PgRepository { return &PgRepository{pool: pool} }

func scanTeam(row scanner, extra ...any) (*Team, error) {
	var t Team
	dest := []any{&t.ID, &t.Name, &t.Kind, &t.Weekday, &t.StartTime, &t.VenueName, &t.RentAmountCents, &t.WelcomeText, &t.InviteCode, &t.CreatedBy, &t.CreatedAt, &t.PaymentFrequency, &t.PaymentDueDay}
	dest = append(dest, extra...)
	if err := row.Scan(dest...); err != nil {
		return nil, err
	}
	return &t, nil
}

func scanMember(row scanner) (*Member, error) {
	var m Member
	err := row.Scan(&m.UserID, &m.Name, &m.Email, &m.Role, &m.JoinedAt)
	return &m, err
}

func (r *PgRepository) CreateTeam(ctx context.Context, t *Team) (*Team, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const insert = `INSERT INTO teams (name, kind, weekday, start_time, venue_name, rent_amount_cents, welcome_text, invite_code, created_by, payment_frequency, payment_due_day)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id, name, kind, weekday, start_time, venue_name, rent_amount_cents, welcome_text, invite_code, created_by, created_at, payment_frequency, payment_due_day`
	created, err := scanTeam(tx.QueryRow(ctx, insert, t.Name, t.Kind, t.Weekday, t.StartTime, t.VenueName, t.RentAmountCents, t.WelcomeText, t.InviteCode, t.CreatedBy, t.PaymentFrequency, t.PaymentDueDay))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrInviteCodeTaken
		}
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, $3)`, created.ID, t.CreatedBy, RolePresidente); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	created.Role = RolePresidente
	return created, nil
}

func (r *PgRepository) ListByUser(ctx context.Context, userID string) ([]Team, error) {
	query := `SELECT ` + teamColumns + `, m.role FROM teams t
		JOIN memberships m ON m.team_id = t.id WHERE m.user_id = $1 ORDER BY t.created_at ASC, t.id ASC`
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	teams := []Team{}
	for rows.Next() {
		var role string
		t, err := scanTeam(rows, &role)
		if err != nil {
			return nil, err
		}
		t.Role = role
		teams = append(teams, *t)
	}
	return teams, rows.Err()
}

func (r *PgRepository) GetForMember(ctx context.Context, teamID, userID string) (*Team, error) {
	var role string
	query := `SELECT ` + teamColumns + `, m.role FROM teams t
		JOIN memberships m ON m.team_id = t.id WHERE t.id = $1 AND m.user_id = $2`
	t, err := scanTeam(r.pool.QueryRow(ctx, query, teamID, userID), &role)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	t.Role = role
	return t, nil
}

func (r *PgRepository) FindByInviteCode(ctx context.Context, code string) (*Team, error) {
	query := `SELECT ` + teamColumns + ` FROM teams t WHERE t.invite_code = $1`
	t, err := scanTeam(r.pool.QueryRow(ctx, query, code))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return t, err
}

func (r *PgRepository) Join(ctx context.Context, teamID, userID string) (string, error) {
	const insert = `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, $3)
		ON CONFLICT (team_id, user_id) DO NOTHING RETURNING role`
	var role string
	err := r.pool.QueryRow(ctx, insert, teamID, userID, RoleMembro).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		err = r.pool.QueryRow(ctx, `SELECT role FROM memberships WHERE team_id = $1 AND user_id = $2`, teamID, userID).Scan(&role)
	}
	return role, err
}

func (r *PgRepository) ListMembers(ctx context.Context, teamID string) ([]Member, error) {
	query := `SELECT ` + memberColumns + ` FROM memberships m JOIN users u ON u.id = m.user_id
		WHERE m.team_id = $1 ORDER BY m.created_at ASC, m.user_id ASC`
	rows, err := r.pool.Query(ctx, query, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	members := []Member{}
	for rows.Next() {
		m, err := scanMember(rows)
		if err != nil {
			return nil, err
		}
		members = append(members, *m)
	}
	return members, rows.Err()
}

func (r *PgRepository) UpdateMemberRole(ctx context.Context, teamID, userID, role string) (*Member, error) {
	query := `UPDATE memberships AS m SET role = $3 FROM users u
		WHERE u.id = m.user_id AND m.team_id = $1 AND m.user_id = $2
		RETURNING ` + memberColumns
	m, err := scanMember(r.pool.QueryRow(ctx, query, teamID, userID, role))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return m, nil
}
