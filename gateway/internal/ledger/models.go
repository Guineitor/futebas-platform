package ledger

import (
	"net/http"
	"time"
)

const (
	RolePresidente = "presidente"
	RoleTesoureira = "tesoureira"
	RoleMembro     = "membro"

	StatusPending = "PENDING"
	StatusPaid    = "PAID"
	StatusVoid    = "VOID"

	KindChargePayment     = "charge_payment"
	KindReversal          = "reversal"
	KindMonthlyFeePayment = "monthly_fee_payment"
	KindAvulsoPayment     = "avulso_payment"
	KindVenuePayment      = "venue_payment"

	DefaultReversalNote = "Estorno de baixa manual"
)

type Charge struct {
	ID          string    `json:"id"`
	TeamID      string    `json:"teamId"`
	GameID      string    `json:"gameId"`
	RSVPID      string    `json:"rsvpId"`
	UserID      *string   `json:"userId"`
	DisplayName string    `json:"displayName"`
	AmountCents int64     `json:"amountCents"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
}

type ChargesResponse struct {
	GameID          string   `json:"gameId"`
	RentAmountCents int64    `json:"rentAmountCents"`
	Charges         []Charge `json:"charges"`
}

type LedgerEntry struct {
	ID                string    `json:"id"`
	TeamID            string    `json:"teamId"`
	ChargeID          *string   `json:"chargeId"`
	ReversesEntryID   *string   `json:"reversesEntryId"`
	Kind              string    `json:"kind"`
	SignedAmountCents int64     `json:"signedAmountCents"`
	Note              string    `json:"note"`
	DisplayName       string    `json:"displayName,omitempty"`
	CreatedBy         string    `json:"createdBy"`
	CreatedAt         time.Time `json:"createdAt"`
}

type LedgerResponse struct {
	BalanceCents int64         `json:"balanceCents"`
	Entries      []LedgerEntry `json:"entries"`
	HasMore      bool          `json:"hasMore"`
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

func gameNotFoundError() *Error {
	return domainError(http.StatusNotFound, "NOT_FOUND", "Jogo não encontrado.")
}

func chargeNotFoundError() *Error {
	return domainError(http.StatusNotFound, "NOT_FOUND", "Cobrança não encontrada.")
}
