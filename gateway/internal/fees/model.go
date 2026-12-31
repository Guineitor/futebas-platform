package fees

import (
	"net/http"
	"time"
)

const (
	RolePresidente = "presidente"
	RoleTesoureira = "tesoureira"
	StatusPending  = "PENDING"
	StatusPaid     = "PAID"
)

type FeeItem struct {
	UserID      *string    `json:"userId"`
	ExternalID  *string    `json:"externalId"`
	IsExternal  bool       `json:"isExternal"`
	Name        string     `json:"name"`
	Role        *string    `json:"role"`
	AmountCents int64      `json:"amountCents"`
	Status      string     `json:"status"`
	PaidAt      *time.Time `json:"paidAt"`
}

type MonthlyFeesResponse struct {
	Month              string    `json:"month"`
	PaymentFrequency   string    `json:"paymentFrequency"`
	DueDay             *int      `json:"dueDay"`
	DueDate            *string   `json:"dueDate"`
	MonthlyTargetCents int64     `json:"monthlyTargetCents"`
	BaseAmountCents    int64     `json:"baseAmountCents"`
	PaidCents          int64     `json:"paidCents"`
	RemainingCents     int64     `json:"remainingCents"`
	Fees               []FeeItem `json:"fees"`
}

type SettleResponse struct {
	UserID      string    `json:"userId"`
	Month       string    `json:"month"`
	AmountCents int64     `json:"amountCents"`
	Status      string    `json:"status"`
	PaidAt      time.Time `json:"paidAt"`
}

type ExternalSettleResponse struct {
	ExternalID  string    `json:"externalId"`
	Month       string    `json:"month"`
	AmountCents int64     `json:"amountCents"`
	Status      string    `json:"status"`
	PaidAt      time.Time `json:"paidAt"`
}

type ReverseResponse struct {
	UserID      *string    `json:"userId"`
	ExternalID  *string    `json:"externalId"`
	IsExternal  bool       `json:"isExternal"`
	Month       string     `json:"month"`
	AmountCents int64      `json:"amountCents"`
	Status      string     `json:"status"`
	PaidAt      *time.Time `json:"paidAt"`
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

func feeNotFoundError() *Error {
	return domainError(http.StatusNotFound, "NOT_FOUND", "Mensalidade não encontrada para este mês.")
}
