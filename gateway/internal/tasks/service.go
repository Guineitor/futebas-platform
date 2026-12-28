package tasks

import (
	"context"
	"errors"
	"net/http"

	"futebas/gateway/internal/auth"
)

// Service concentra autorização por membership e regras da máquina de estados.
type Service struct {
	repo Repository
}

// NewService cria o serviço de tarefas com o repositório injetado.
func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// Generate gera idempotentemente as 5 tarefas padrão de um jogo do time.
func (s *Service) Generate(ctx context.Context, teamID, gameID string) (*TasksResponse, error) {
	if err := s.requireMembership(ctx, teamID); err != nil {
		return nil, err
	}
	if err := s.requireGame(ctx, teamID, gameID); err != nil {
		return nil, err
	}
	if err := s.repo.EnsureDefaultTasks(ctx, teamID, gameID); err != nil {
		return nil, mapRepoError(err)
	}
	return s.tasksResponse(ctx, teamID, gameID)
}

// List devolve leitura pura das tarefas do jogo (nunca cria ocorrências).
func (s *Service) List(ctx context.Context, teamID, gameID string) (*TasksResponse, error) {
	if err := s.requireMembership(ctx, teamID); err != nil {
		return nil, err
	}
	if err := s.requireGame(ctx, teamID, gameID); err != nil {
		return nil, err
	}
	return s.tasksResponse(ctx, teamID, gameID)
}

func (s *Service) tasksResponse(ctx context.Context, teamID, gameID string) (*TasksResponse, error) {
	tasks, err := s.repo.ListTasks(ctx, teamID, gameID)
	if err != nil {
		return nil, mapRepoError(err)
	}
	if tasks == nil {
		tasks = []Task{}
	}
	return &TasksResponse{GameID: gameID, Tasks: tasks}, nil
}

// Patch aplica troca/liberação de responsável e/ou transição de status sem tocar em RBAC.
func (s *Service) Patch(ctx context.Context, teamID, taskID string, in PatchInput) (*Task, error) {
	if err := s.requireMembership(ctx, teamID); err != nil {
		return nil, err
	}
	if !isUUID(taskID) {
		return nil, domainError(http.StatusNotFound, "NOT_FOUND", "Tarefa não encontrada.")
	}
	if err := validatePatchInput(in); err != nil {
		return nil, err
	}
	current, err := s.repo.GetTask(ctx, teamID, taskID)
	if err != nil {
		return nil, mapRepoError(err)
	}

	nextAssignee, nextStatus, err := s.resolvePatch(ctx, teamID, current, in)
	if err != nil {
		return nil, err
	}
	updated, err := s.repo.UpdateTask(ctx, teamID, taskID, nextAssignee, nextStatus)
	if err != nil {
		return nil, mapRepoError(err)
	}
	return updated, nil
}

func (s *Service) resolvePatch(ctx context.Context, teamID string, current *Task, in PatchInput) (*string, string, error) {
	assignee := cloneString(current.AssigneeID)
	status := current.Status
	if !in.AssigneeSet {
		if in.StatusSet {
			status = in.Status
			if err := validateTransition(current.Status, status, assignee); err != nil {
				return nil, "", err
			}
		}
		return assignee, status, nil
	}

	if in.AssigneeID == nil {
		// Liberar (assigneeId: null) zera responsável e reabre em 'open', inclusive sem status.
		if in.StatusSet && in.Status != StatusOpen {
			return nil, "", invalidTransitionErr()
		}
		return nil, StatusOpen, nil
	}
	if _, err := s.repo.MembershipRole(ctx, teamID, *in.AssigneeID); err != nil {
		if errors.Is(err, ErrNotMember) {
			return nil, "", domainError(http.StatusUnprocessableEntity, "ASSIGNEE_NOT_MEMBER", "Responsável precisa ser membra deste racha.")
		}
		return nil, "", mapRepoError(err)
	}
	assignee = cloneString(in.AssigneeID)
	if in.StatusSet {
		status = in.Status
		if err := validateTransition(current.Status, status, assignee); err != nil {
			return nil, "", err
		}
	}
	return assignee, status, nil
}

func validateTransition(from, to string, assignee *string) error {
	if from == to {
		return nil
	}
	switch {
	case from == StatusOpen && to == StatusDone:
		if assignee == nil {
			return domainError(http.StatusUnprocessableEntity, "ASSIGNEE_REQUIRED", "Assuma a tarefa antes de concluir.")
		}
		return nil
	case from == StatusDone && to == StatusConfirmed:
		return nil
	case (from == StatusDone || from == StatusConfirmed) && to == StatusOpen:
		return nil
	default:
		return invalidTransitionErr()
	}
}

func validatePatchInput(in PatchInput) error {
	if !in.AssigneeSet && !in.StatusSet {
		return domainError(http.StatusBadRequest, "VALIDATION_ERROR", "Informe assigneeId ou status.")
	}
	if in.StatusSet && !validStatus(in.Status) {
		return domainError(http.StatusBadRequest, "VALIDATION_ERROR", "status deve ser open, done ou confirmed.")
	}
	if in.AssigneeSet && in.AssigneeID != nil && !isUUID(*in.AssigneeID) {
		return domainError(http.StatusBadRequest, "VALIDATION_ERROR", "assigneeId deve ser um UUID válido.")
	}
	return nil
}

func (s *Service) requireMembership(ctx context.Context, teamID string) error {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok || !isUUID(userID) {
		return domainError(http.StatusUnauthorized, "UNAUTHORIZED", "Sessão inválida ou expirada.")
	}
	if !isUUID(teamID) {
		return domainError(http.StatusForbidden, "FORBIDDEN", "Você não é membra deste racha.")
	}
	if _, err := s.repo.MembershipRole(ctx, teamID, userID); err != nil {
		if errors.Is(err, ErrNotMember) {
			return domainError(http.StatusForbidden, "FORBIDDEN", "Você não é membra deste racha.")
		}
		return mapRepoError(err)
	}
	return nil
}

func (s *Service) requireGame(ctx context.Context, teamID, gameID string) error {
	if !isUUID(gameID) {
		return domainError(http.StatusNotFound, "NOT_FOUND", "Jogo não encontrado.")
	}
	exists, err := s.repo.GameExists(ctx, teamID, gameID)
	if err != nil {
		return mapRepoError(err)
	}
	if !exists {
		return domainError(http.StatusNotFound, "NOT_FOUND", "Jogo não encontrado.")
	}
	return nil
}

func invalidTransitionErr() *Error {
	return domainError(http.StatusUnprocessableEntity, "INVALID_TRANSITION", "Transição de status não permitida.")
}
