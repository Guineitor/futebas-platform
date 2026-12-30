package avulsos

import (
	"errors"
	"net/http"
	"regexp"
	"time"
)

const (
	RolePresidente  = "presidente"
	RoleTesoureira  = "tesoureira"
	FrequencyMensal = "mensal"

	StatusPending = "PENDING"
	StatusPaid    = "PAID"
)

var (
	ErrNotFound      = errors.New("registro não encontrado")
	ErrDuplicateName = errors.New("nome de avulso já existe no jogo")

	uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

type GameAvulso struct {
	ID          string     `json:"id"`
	GameID      string     `json:"gameId"`
	Name        string     `json:"name"`
	IsFirstTime bool       `json:"isFirstTime"`
	AmountCents int64      `json:"amountCents"`
	Status      string     `json:"status"`
	PaidAt      *time.Time `json:"paidAt"`
	CreatedAt   time.Time  `json:"createdAt"`
}

type GameAvulsosResponse struct {
	Avulsos []GameAvulso `json:"avulsos"`
}

type CreateGameAvulsoRequest struct {
	Name        string `json:"name"`
	IsFirstTime bool   `json:"isFirstTime"`
}

type SettleGameAvulsoResponse struct {
	ID          string    `json:"id"`
	GameID      string    `json:"gameId"`
	AmountCents int64     `json:"amountCents"`
	Status      string    `json:"status"`
	PaidAt      time.Time `json:"paidAt"`
}

// GameInfo reúne os dados de game_sessions e teams lidos via SQL sem importar domínios vizinhos.
type GameInfo struct {
	PaymentFrequency string
	ValorAvulsoCents int64
	ClosesAt         time.Time
}

type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func domainError(status int, code, msg string) *Error {
	return &Error{Status: status, Code: code, Message: msg}
}

func notFoundError() *Error {
	return domainError(http.StatusNotFound, "NOT_FOUND", "Registro não encontrado.")
}

func forbiddenError() *Error {
	return domainError(http.StatusForbidden, "FORBIDDEN", "Você não é membra deste racha.")
}

func isUUID(v string) bool { return uuidPattern.MatchString(v) }
