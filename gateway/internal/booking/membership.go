package booking

import (
	"context"
	"encoding/hex"
	"strings"

	"github.com/jackc/pgx/v5"
)

// MembershipRole consulta memberships localmente (regra dos 2 usos; sem pacote shared).
func (r *PgRepository) MembershipRole(ctx context.Context, teamID, userID string) (string, error) {
	var role string
	err := r.pool.QueryRow(ctx,
		`SELECT role FROM memberships WHERE team_id = $1 AND user_id = $2`,
		teamID, userID,
	).Scan(&role)
	if err == pgx.ErrNoRows {
		return "", ErrNotMember
	}
	return role, err
}

func (r *PgRepository) TeamVenueName(ctx context.Context, teamID string) (string, error) {
	var venue string
	err := r.pool.QueryRow(ctx,
		`SELECT venue_name FROM teams WHERE id = $1`,
		teamID,
	).Scan(&venue)
	if err == pgx.ErrNoRows {
		return "", ErrTeamNotFound
	}
	return venue, err
}

func isUUID(s string) bool {
	if len(s) != 36 || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
		return false
	}
	raw := strings.ReplaceAll(s, "-", "")
	_, err := hex.DecodeString(raw)
	return err == nil
}
