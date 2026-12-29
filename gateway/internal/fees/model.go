package fees

import (
	"net/http"
	"time"
)

const (
	RoleTesoureira = "tesoureira"
	StatusPending  = "PENDING"
	StatusPaid     = "PAID"
)

type FeeItem struct {
	UserID      string     `json:"userId"`
	Name        string     `json:"name"`
	Role        string     `json:"role"`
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

// GamesInMonth conta as ocorrências reais do weekday no mês (fallback 4 se indefinido).
func GamesInMonth(weekday string, year int, month time.Month) int {
	weekdayMap := map[string]time.Weekday{
		"segunda-feira": time.Monday, "terça-feira": time.Tuesday, "quarta-feira": time.Wednesday,
		"quinta-feira": time.Thursday, "sexta-feira": time.Friday, "sábado": time.Saturday, "domingo": time.Sunday,
	}
	wd, ok := weekdayMap[weekday]
	if !ok {
		return 4
	}
	daysInMonth := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
	count := 0
	for day := 1; day <= daysInMonth; day++ {
		if time.Date(year, month, day, 0, 0, 0, 0, time.UTC).Weekday() == wd {
			count++
		}
	}
	return count
}
