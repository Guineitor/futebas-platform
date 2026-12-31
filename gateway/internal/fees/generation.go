package fees

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type participant struct {
	id         string
	isExternal bool
}

// loadParticipants devolve U na ordem fixa (membros por user_id ASC e externos ativos
// por external_id ASC) usada apenas no rateio legado com resto de centavos.
func loadParticipants(ctx context.Context, tx pgx.Tx, teamID string) ([]participant, error) {
	rows, err := tx.Query(ctx, `SELECT sort_group, participant_id FROM (
    SELECT 0 AS sort_group, m.user_id::text AS participant_id
    FROM memberships m WHERE m.team_id = $1
    UNION ALL
    SELECT 1 AS sort_group, te.id::text AS participant_id
    FROM team_externals te WHERE te.team_id = $1 AND te.active = true
) u ORDER BY sort_group ASC, participant_id ASC`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	parts := make([]participant, 0)
	for rows.Next() {
		var group int
		var id string
		if err := rows.Scan(&group, &id); err != nil {
			return nil, err
		}
		parts = append(parts, participant{id: id, isExternal: group == 1})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return parts, nil
}

func countUniverse(ctx context.Context, tx pgx.Tx, teamID string) (int64, error) {
	var n int64
	err := tx.QueryRow(ctx, `SELECT
    (SELECT COUNT(*) FROM memberships WHERE team_id = $1) +
    (SELECT COUNT(*) FROM team_externals WHERE team_id = $1 AND active = true)`, teamID).Scan(&n)
	return n, err
}

// ensureMonthFees insere apenas linhas ausentes, sem reescrever existentes.
// Com memberFee configurado usa valor individual fixo; nulo cai no rateio legado com resto.
// O lock advisory transacional serializa a geração por (team_id, reference_month).
func ensureMonthFees(ctx context.Context, tx pgx.Tx, teamID string, ref time.Time, target int64, memberFee *int64) error {
	lockKey := teamID + ":" + ref.Format("2006-01")
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, lockKey); err != nil {
		return err
	}
	if memberFee != nil && *memberFee > 0 {
		_, err := tx.Exec(ctx, `INSERT INTO monthly_fees (team_id, reference_month, user_id, external_id, amount_cents)
SELECT $1, $2, p.user_id, p.external_id, $3 FROM (
    SELECT m.user_id, NULL::uuid AS external_id FROM memberships m WHERE m.team_id = $1
    UNION ALL
    SELECT NULL::uuid, te.id FROM team_externals te WHERE te.team_id = $1 AND te.active = true
) p
ON CONFLICT DO NOTHING`, teamID, ref, *memberFee)
		return err
	}
	if target <= 0 {
		return nil
	}
	parts, err := loadParticipants(ctx, tx, teamID)
	if err != nil {
		return err
	}
	n := len(parts)
	if n == 0 {
		return nil
	}
	var existing int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM monthly_fees
WHERE team_id = $1 AND reference_month = $2`, teamID, ref).Scan(&existing); err != nil {
		return err
	}
	base, rem := target/int64(n), target%int64(n)
	for i, p := range parts {
		amount := base
		if existing == 0 && int64(i) < rem {
			amount++
		}
		if p.isExternal {
			_, err = tx.Exec(ctx, `INSERT INTO monthly_fees (team_id, reference_month, external_id, amount_cents)
VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`, teamID, ref, p.id, amount)
		} else {
			_, err = tx.Exec(ctx, `INSERT INTO monthly_fees (team_id, reference_month, user_id, amount_cents)
VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`, teamID, ref, p.id, amount)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
