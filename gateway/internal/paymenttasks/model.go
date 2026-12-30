package paymenttasks

import (
	"fmt"
	"time"
)

const (
	TargetMember   = "member"
	TargetExternal = "external"
)

// taskLabels é a fonte da verdade para rótulos persistidos e validação de taskKey.
var taskLabels = map[string]string{
	"lavar_coletes":    "Lavar coletes",
	"costurar_coletes": "Costurar / remendar coletes",
	"levar_bola":       "Levar a bola",
	"sumula_caixa":     "Fazer a lista / súmula ou levar o caixa",
	"outros":           "Outros",
}

type PaymentTaskItem struct {
	ID          string    `json:"id"`
	TargetType  string    `json:"targetType"`
	TargetID    string    `json:"targetId"`
	TargetName  string    `json:"targetName"`
	TaskKey     string    `json:"taskKey"`
	TaskLabel   string    `json:"taskLabel"`
	Note        string    `json:"note"`
	ConfirmedBy string    `json:"confirmedBy"`
	CreatedAt   time.Time `json:"createdAt"`
}

type PaymentTasksResponse struct {
	Items []PaymentTaskItem `json:"items"`
}

type CreatePaymentTaskRequest struct {
	Month      string `json:"month"`
	GameID     string `json:"gameId"`
	TargetType string `json:"targetType"`
	TargetID   string `json:"targetId"`
	TaskKey    string `json:"taskKey"`
	Note       string `json:"note"`
}

type UpsertInput struct {
	TeamID         string
	ReferenceMonth *time.Time
	GameID         *string
	TargetType     string
	TargetID       string
	TargetName     string
	TaskKey        string
	TaskLabel      string
	Note           string
	ConfirmedBy    string
}

type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func newError(status int, code, msg string) *Error {
	return &Error{Status: status, Code: code, Message: msg}
}
