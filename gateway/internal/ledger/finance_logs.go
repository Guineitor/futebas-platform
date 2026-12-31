package ledger

import (
	"context"
	"net/http"
	"time"
)

type FinanceLogEntry struct {
	ID                       string    `json:"id"`
	ActorUserID              *string   `json:"actorUserId"`
	ActorUsername            string    `json:"actorUsername"`
	Action                   string    `json:"action"`
	Field                    string    `json:"field"`
	OldValue                 *string   `json:"oldValue"`
	NewValue                 *string   `json:"newValue"`
	ReferenceMonth           *string   `json:"referenceMonth"`
	AppliedCurrentCompetence bool      `json:"appliedCurrentCompetence"`
	Note                     *string   `json:"note"`
	CreatedAt                time.Time `json:"createdAt"`
}

type FinanceLogsResponse struct {
	Logs []FinanceLogEntry `json:"logs"`
}

type financeLogsRepository interface {
	ListFinanceLogs(ctx context.Context, teamID string) (*FinanceLogsResponse, error)
}

func (s *Service) ListFinanceLogs(ctx context.Context, teamID, userID string) (*FinanceLogsResponse, error) {
	if err := s.requireMember(ctx, teamID, userID); err != nil {
		return nil, err
	}
	repo, ok := s.repo.(financeLogsRepository)
	if !ok {
		return nil, domainError(http.StatusInternalServerError, "INTERNAL_ERROR", "Repositório sem suporte a logs financeiros.")
	}
	return repo.ListFinanceLogs(ctx, teamID)
}

func (r *PgRepository) ListFinanceLogs(ctx context.Context, teamID string) (*FinanceLogsResponse, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, actor_user_id, actor_username, action, field, old_value, new_value, reference_month, applied_current_competence, note, created_at
FROM team_finance_logs WHERE team_id = $1 ORDER BY created_at DESC, id DESC LIMIT 50`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	logs := make([]FinanceLogEntry, 0)
	for rows.Next() {
		var l FinanceLogEntry
		if err := rows.Scan(&l.ID, &l.ActorUserID, &l.ActorUsername, &l.Action, &l.Field, &l.OldValue, &l.NewValue,
			&l.ReferenceMonth, &l.AppliedCurrentCompetence, &l.Note, &l.CreatedAt); err != nil {
			return nil, err
		}
		logs = append(logs, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &FinanceLogsResponse{Logs: logs}, nil
}
