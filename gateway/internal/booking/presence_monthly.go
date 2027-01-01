package booking

import (
	"context"
	"strings"
)

type monthlyImplicitPerson struct {
	userID *string
	name   string
}

// projectMonthlyConfirmed aplica presença implícita somente quando o time é mensal.
// Reutiliza games[i].Confirmed (RSVPs explícitos já carregados) e busca a base sem
// N+1: 1 query batch com game_id = ANY($1) para todos os jogos da página.
func projectMonthlyConfirmed(ctx context.Context, q querier, teamID string, games []Game) error {
	if len(games) == 0 {
		return nil
	}
	var frequency string
	if err := q.QueryRow(ctx, `SELECT payment_frequency FROM teams WHERE id = $1`, teamID).Scan(&frequency); err != nil {
		return err
	}
	if frequency != "mensal" {
		return nil
	}

	ids := make([]string, len(games))
	for i, g := range games {
		ids[i] = g.ID
	}
	rows, err := q.Query(ctx,
		`SELECT gs.id::text, b.user_id::text, b.name
		 FROM game_sessions gs
		 CROSS JOIN LATERAL (
		     SELECT m.user_id AS user_id, NULL::uuid AS ext_id,
		            COALESCE(NULLIF(u.name, ''), u.email, '') AS name, m.created_at
		     FROM memberships m
		     JOIN users u ON u.id = m.user_id
		     WHERE m.team_id = gs.team_id
		     UNION ALL
		     SELECT NULL::uuid, te.id, te.nickname, te.created_at
		     FROM team_externals te
		     WHERE te.team_id = gs.team_id AND te.active = true
		 ) b
		 WHERE gs.id = ANY($1::uuid[])
		   AND NOT EXISTS (
		       SELECT 1 FROM game_rsvps r
		       WHERE r.game_id = gs.id AND r.status = 'declined'
		         AND ((b.user_id IS NOT NULL AND r.user_id = b.user_id)
		           OR (b.ext_id IS NOT NULL AND r.external_participant_id = b.ext_id))
		   )
		 ORDER BY gs.id, b.created_at ASC, b.name ASC`,
		ids,
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	byGame := make(map[string][]monthlyImplicitPerson, len(games))
	for rows.Next() {
		var gameID string
		var p monthlyImplicitPerson
		if err := rows.Scan(&gameID, &p.userID, &p.name); err != nil {
			return err
		}
		byGame[gameID] = append(byGame[gameID], p)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range games {
		games[i].Confirmed = mergeMonthlyConfirmed(games[i].Confirmed, byGame[games[i].ID])
	}
	return nil
}

func mergeMonthlyConfirmed(explicit []ConfirmedPerson, implicit []monthlyImplicitPerson) []ConfirmedPerson {
	out := make([]ConfirmedPerson, 0, len(explicit)+len(implicit))
	seen := make(map[string]bool, len(explicit)+len(implicit))
	for _, p := range explicit {
		k := personDedupKey(p.UserID, p.Name)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, p)
	}
	for _, im := range implicit {
		k := personDedupKey(im.userID, im.name)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, ConfirmedPerson{RsvpID: "", UserID: im.userID, Name: im.name, IsFirstTime: false})
	}
	return out
}

func personDedupKey(userID *string, name string) string {
	if userID != nil {
		return "u:" + *userID
	}
	return "g:" + strings.ToLower(strings.TrimSpace(name))
}
