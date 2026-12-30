package paymenttasks

import (
	"context"
	"strings"
	"time"
	"uuid"
)

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	_, err := uuid.Parse(s)
	return err == nil
}

func parseMonth(raw string) (*time.Time, *Error) {
	t, err := time.Parse("2006-01", raw)
	if err != nil || t.Format("2006-01") != raw {
		return nil, newError(400, "VALIDATION_ERROR", "Informe o mês no formato YYYY-MM válido.")
	}
	firstDay := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	return &firstDay, nil
}

func parsePeriod(month, gameID string) (*time.Time, *string, *Error) {
	if (month == "") == (gameID == "") {
		return nil, nil, newError(400, "VALIDATION_ERROR", "Informe exatamente um entre mês ou jogo.")
	}
	if month != "" {
		ref, perr := parseMonth(month)
		if perr != nil {
			return nil, nil, perr
		}
		return ref, nil, nil
	}
	return nil, &gameID, nil
}

func (s *Service) memberRole(ctx context.Context, teamID, userID string) (string, *Error) {
	role, err := s.repo.GetMembershipRole(ctx, teamID, userID)
	if err != nil {
		return "", newError(500, "INTERNAL_ERROR", "Erro interno do servidor.")
	}
	if role == "" {
		return "", newError(403, "FORBIDDEN", "Você não participa deste time.")
	}
	return role, nil
}

func (s *Service) adminRole(ctx context.Context, teamID, userID string) *Error {
	role, err := s.repo.GetMembershipRole(ctx, teamID, userID)
	if err != nil {
		return newError(500, "INTERNAL_ERROR", "Erro interno do servidor.")
	}
	if role == "" {
		return newError(403, "FORBIDDEN", "Você não participa deste time.")
	}
	if role != "presidente" && role != "tesoureira" {
		return newError(403, "FORBIDDEN_ROLE", "Somente presidente ou tesoureira podem fazer esta ação.")
	}
	return nil
}

func (s *Service) List(ctx context.Context, teamID, userID, month, gameID string) ([]PaymentTaskItem, *Error) {
	if _, aerr := s.memberRole(ctx, teamID, userID); aerr != nil {
		return nil, aerr
	}
	refMonth, gamePtr, perr := parsePeriod(month, gameID)
	if perr != nil {
		return nil, perr
	}
	if gamePtr != nil {
		if !isUUID(*gamePtr) {
			return nil, newError(404, "NOT_FOUND", "Jogo não encontrado neste time.")
		}
		ok, err := s.repo.GameInTeam(ctx, teamID, *gamePtr)
		if err != nil {
			return nil, newError(500, "INTERNAL_ERROR", "Erro interno do servidor.")
		}
		if !ok {
			return nil, newError(404, "NOT_FOUND", "Jogo não encontrado neste time.")
		}
	}
	items, err := s.repo.List(ctx, teamID, refMonth, gamePtr)
	if err != nil {
		return nil, newError(500, "INTERNAL_ERROR", "Erro interno do servidor.")
	}
	if items == nil {
		items = make([]PaymentTaskItem, 0)
	}
	return items, nil
}

func (s *Service) Create(ctx context.Context, teamID, userID string, req CreatePaymentTaskRequest) (PaymentTaskItem, *Error) {
	if aerr := s.adminRole(ctx, teamID, userID); aerr != nil {
		return PaymentTaskItem{}, aerr
	}
	if req.TargetType == "" || req.TargetID == "" || req.TaskKey == "" {
		return PaymentTaskItem{}, newError(400, "VALIDATION_ERROR", "Alvo e tarefa são obrigatórios.")
	}
	refMonth, gamePtr, perr := parsePeriod(req.Month, req.GameID)
	if perr != nil {
		return PaymentTaskItem{}, perr
	}
	label, ok := taskLabels[req.TaskKey]
	if !ok {
		return PaymentTaskItem{}, newError(400, "VALIDATION_ERROR", "Tarefa inválida.")
	}
	note := strings.TrimSpace(req.Note)
	noteLen := len([]rune(note))
	if noteLen > 200 || (req.TaskKey == "outros" && noteLen < 3) {
		return PaymentTaskItem{}, newError(400, "VALIDATION_ERROR", "A nota deve ter de 3 a 200 caracteres para 'outros' e até 200 nas demais.")
	}
	if req.TargetType != TargetMember && req.TargetType != TargetExternal {
		return PaymentTaskItem{}, newError(400, "VALIDATION_ERROR", "Tipo de alvo inválido.")
	}
	if gamePtr != nil {
		if !isUUID(*gamePtr) {
			return PaymentTaskItem{}, newError(404, "NOT_FOUND", "Jogo não encontrado neste time.")
		}
		exists, err := s.repo.GameInTeam(ctx, teamID, *gamePtr)
		if err != nil {
			return PaymentTaskItem{}, newError(500, "INTERNAL_ERROR", "Erro interno do servidor.")
		}
		if !exists {
			return PaymentTaskItem{}, newError(404, "NOT_FOUND", "Jogo não encontrado neste time.")
		}
	}
	if !isUUID(req.TargetID) {
		return PaymentTaskItem{}, newError(422, "TARGET_NOT_IN_TEAM", "O alvo não pertence a este time.")
	}
	targetName, found, err := s.repo.TargetInTeam(ctx, teamID, req.TargetType, req.TargetID)
	if err != nil {
		return PaymentTaskItem{}, newError(500, "INTERNAL_ERROR", "Erro interno do servidor.")
	}
	if !found {
		return PaymentTaskItem{}, newError(422, "TARGET_NOT_IN_TEAM", "O alvo não pertence a este time.")
	}
	item, err := s.repo.Upsert(ctx, UpsertInput{
		TeamID:         teamID,
		ReferenceMonth: refMonth,
		GameID:         gamePtr,
		TargetType:     req.TargetType,
		TargetID:       req.TargetID,
		TargetName:     targetName,
		TaskKey:        req.TaskKey,
		TaskLabel:      label,
		Note:           note,
		ConfirmedBy:    userID,
	})
	if err != nil {
		return PaymentTaskItem{}, newError(500, "INTERNAL_ERROR", "Erro interno do servidor.")
	}
	return item, nil
}

func (s *Service) Delete(ctx context.Context, teamID, userID, paymentTaskID string) *Error {
	if aerr := s.adminRole(ctx, teamID, userID); aerr != nil {
		return aerr
	}
	if !isUUID(paymentTaskID) {
		return nil
	}
	if err := s.repo.Delete(ctx, teamID, paymentTaskID); err != nil {
		return newError(500, "INTERNAL_ERROR", "Erro interno do servidor.")
	}
	return nil
}
