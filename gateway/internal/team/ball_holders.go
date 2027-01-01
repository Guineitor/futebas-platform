package team

import (
	"context"
	"errors"
	"net/http"
	"strings"
)

// ErrBallHolderFlagTargetNotInTeam sinaliza alvo inexistente, inativo ou de outro racha.
var ErrBallHolderFlagTargetNotInTeam = errors.New("alvo da bola não pertence ao time")

// BallHolderFlagInput representa o body de PUT /api/teams/{teamId}/ball-holders.
type BallHolderFlagInput struct {
	TargetType string `json:"targetType"`
	TargetID   string `json:"targetId"`
	HasBall    bool   `json:"hasBall"`
}

// BallHolderFlagResult é a resposta 200 da marcação individual de bola.
type BallHolderFlagResult struct {
	TargetType string `json:"targetType"`
	TargetID   string `json:"targetId"`
	HasBall    bool   `json:"hasBall"`
}

// SetBallHolderFlag marca ou desmarca um membro/externo sem alterar os demais nem o portador único legado.
func (s *Service) SetBallHolderFlag(ctx context.Context, teamID, actorID string, in BallHolderFlagInput) (*BallHolderFlagResult, error) {
	actorTeam, err := s.GetForMember(ctx, teamID, actorID)
	if err != nil {
		return nil, err
	}
	if actorTeam.Role != RolePresidente && actorTeam.Role != RoleTesoureira {
		return nil, &Error{Status: http.StatusForbidden, Code: "FORBIDDEN_ROLE", Message: "Somente presidente ou tesoureira podem marcar portadores da bola."}
	}
	if actorTeam.LockedAt != nil {
		return nil, teamLockedError()
	}
	if (in.TargetType != "member" && in.TargetType != "external") || strings.TrimSpace(in.TargetID) == "" {
		return nil, validationError("targetType deve ser member ou external e targetId deve ser um UUID não vazio.")
	}
	in.TargetID = strings.TrimSpace(in.TargetID)
	if err := s.repo.SetBallHolderFlag(ctx, teamID, in); err != nil {
		if errors.Is(err, ErrBallHolderFlagTargetNotInTeam) {
			return nil, &Error{Status: http.StatusUnprocessableEntity, Code: "TARGET_NOT_IN_TEAM", Message: "O alvo deve ser um membro ou externo ativo deste time."}
		}
		return nil, err
	}
	return &BallHolderFlagResult{TargetType: in.TargetType, TargetID: in.TargetID, HasBall: in.HasBall}, nil
}

func (r *PgRepository) SetBallHolderFlag(ctx context.Context, teamID string, in BallHolderFlagInput) error {
	query := `UPDATE memberships SET has_ball = $3 WHERE team_id = $1 AND user_id = $2`
	if in.TargetType == "external" {
		query = `UPDATE team_externals SET has_ball = $3 WHERE team_id = $1 AND id = $2 AND active = true`
	}
	tag, err := r.pool.Exec(ctx, query, teamID, in.TargetID, in.HasBall)
	if isPgCode(err, "22P02") {
		return ErrBallHolderFlagTargetNotInTeam
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrBallHolderFlagTargetNotInTeam
	}
	return nil
}

func (h *Handler) setBallHolderFlag(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	var body BallHolderFlagInput
	if !decodeBody(w, r, &body) {
		return
	}
	res, err := h.svc.SetBallHolderFlag(r.Context(), r.PathValue("teamId"), userID, body)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
