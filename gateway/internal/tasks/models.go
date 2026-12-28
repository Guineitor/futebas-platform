package tasks

import (
	"context"
	"errors"
	"net/http"
)

const (
	KindBola         = "bola"
	KindColetes      = "coletes"
	KindPagarAluguel = "pagar_aluguel"
	KindLevarCaixa   = "levar_caixa"
	KindSumula       = "sumula"

	StatusOpen      = "open"
	StatusDone      = "done"
	StatusConfirmed = "confirmed"
)

var (
	ErrNotMember    = errors.New("membership not found")
	ErrGameNotFound = errors.New("game not found")
	ErrTaskNotFound = errors.New("task not found")
)

var defaultKinds = []string{
	KindBola, KindColetes, KindPagarAluguel, KindLevarCaixa, KindSumula,
}

// Task segue o schema Task do OpenAPI (assigneeId/assigneeName nulos sem omitempty).
type Task struct {
	ID           string  `json:"id"`
	TeamID       string  `json:"teamId"`
	GameID       string  `json:"gameId"`
	Kind         string  `json:"kind"`
	AssigneeID   *string `json:"assigneeId"`
	AssigneeName *string `json:"assigneeName"`
	Status       string  `json:"status"`
	DueDate      string  `json:"dueDate"`
	UpdatedAt    string  `json:"updatedAt"`
}

// TasksResponse é o envelope { gameId, tasks } das rotas de coleção.
type TasksResponse struct {
	GameID string `json:"gameId"`
	Tasks  []Task `json:"tasks"`
}

// PatchInput representa a presença explícita dos campos de PatchTaskRequest.
// AssigneeSet=true com AssigneeID=nil significa assigneeId: null ("liberar").
type PatchInput struct {
	AssigneeSet bool
	AssigneeID  *string
	StatusSet   bool
	Status      string
}

// Error é um erro de domínio serializado como { error: { code, message } }.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Repository abstrai persistência SQL (PgRepository) ou em memória nos testes unitários.
type Repository interface {
	MembershipRole(ctx context.Context, teamID, userID string) (string, error)
	GameExists(ctx context.Context, teamID, gameID string) (bool, error)
	EnsureDefaultTasks(ctx context.Context, teamID, gameID string) error
	ListTasks(ctx context.Context, teamID, gameID string) ([]Task, error)
	GetTask(ctx context.Context, teamID, taskID string) (*Task, error)
	UpdateTask(ctx context.Context, teamID, taskID string, assigneeID *string, status string) (*Task, error)
}

func validStatus(status string) bool {
	return status == StatusOpen || status == StatusDone || status == StatusConfirmed
}

func domainError(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

func mapRepoError(err error) error {
	switch {
	case errors.Is(err, ErrGameNotFound):
		return domainError(http.StatusNotFound, "NOT_FOUND", "Jogo não encontrado.")
	case errors.Is(err, ErrTaskNotFound):
		return domainError(http.StatusNotFound, "NOT_FOUND", "Tarefa não encontrada.")
	default:
		return domainError(http.StatusInternalServerError, "INTERNAL_ERROR", "Erro interno do servidor.")
	}
}

func cloneString(s *string) *string {
	if s == nil {
		return nil
	}
	v := *s
	return &v
}
