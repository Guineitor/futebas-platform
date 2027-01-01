package booking

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"time"
)

const (
	StatusConfirmed = "confirmed"
	StatusDeclined  = "declined"
	listCloseWindow = 48 * time.Hour
)

var (
	ErrNotMember     = errors.New("membership not found")
	ErrTeamNotFound  = errors.New("team not found")
	ErrGameNotFound  = errors.New("game not found")
	ErrListClosed    = errors.New("list closed")
	ErrGuestConflict = errors.New("guest name conflict")
)

// Error representa erro de domínio/HTTP com código estável do OpenAPI.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// ConfirmedPerson é item de Game.confirmed (usuária com conta ou convidada sem conta).
type ConfirmedPerson struct {
	RsvpID      string  `json:"rsvpId"`
	UserID      *string `json:"userId"`
	Name        string  `json:"name"`
	IsFirstTime bool    `json:"isFirstTime"`
}

// Game segue o schema Game de docs/arch/openapi-slice1.yaml.
type Game struct {
	ID              string            `json:"id"`
	TeamID          string            `json:"teamId"`
	StartsAt        time.Time         `json:"startsAt"`
	ClosesAt        time.Time         `json:"closesAt"`
	VenueName       string            `json:"venueName"`
	RentAmountCents int64             `json:"rentAmountCents"`
	ListClosed      bool              `json:"listClosed"`
	ConfirmedCount  int               `json:"confirmedCount"`
	FirstTimeCount  int               `json:"firstTimeCount"`
	Confirmed       []ConfirmedPerson `json:"confirmed"`
	CreatedBy       string            `json:"createdBy"`
	CreatedAt       time.Time         `json:"createdAt"`
}

// CreateGameInput carrega os campos validados de CreateGameRequest.
type CreateGameInput struct {
	StartsAt        time.Time
	VenueName       string
	RentAmountCents int64
}

// RSVPInput carrega os campos de RsvpRequest (GuestName nil = RSVP da própria usuária).
type RSVPInput struct {
	Status      string
	IsFirstTime bool
	GuestName   *string
}

// ScheduleSlot é um par dia da semana + horário próprio de geração de jogos.
type ScheduleSlot struct {
	Weekday   string `json:"weekday"`
	StartTime string `json:"startTime"`
}

// TeamSchedule carrega os dados de teams usados na geração idempotente de jogos.
type TeamSchedule struct {
	PaymentFrequency string
	PaymentDueDay    *int
	Weekday          string
	Weekdays         []string
	ScheduleSlots    []ScheduleSlot
	LockedAt         *time.Time
	StartTime        string
	VenueName        string
	RentAmountCents  int64
}

func errTeamLocked() *Error {
	return &Error{http.StatusConflict, "TEAM_LOCKED", "Este racha é histórico e está em somente leitura."}
}

// Repository abstrai persistência SQL (PgRepository) ou em memória para testes.
type Repository interface {
	MembershipRole(ctx context.Context, teamID, userID string) (string, error)
	TeamVenueName(ctx context.Context, teamID string) (string, error)
	TeamSchedule(ctx context.Context, teamID string) (TeamSchedule, error)
	CreateGame(ctx context.Context, g Game) (*Game, error)
	EnsureGames(ctx context.Context, teamID, userID string, starts []time.Time, sched TeamSchedule) ([]Game, error)
	ConfirmGameDate(ctx context.Context, teamID, userID string, startsAt time.Time) (*Game, error)
	ListGames(ctx context.Context, teamID string, upcoming bool, now time.Time) ([]Game, error)
	GetGame(ctx context.Context, teamID, gameID string) (*Game, error)
	UpsertRSVP(ctx context.Context, teamID, gameID, userID string, in RSVPInput, now time.Time) (*Game, error)
}

type config struct {
	now func() time.Time
}

// Option configura Handler/Service (ex.: WithClock).
type Option func(*config)

// WithClock injeta relógio (default time.Now). Útil para testar o corte exato de 48h.
func WithClock(now func() time.Time) Option {
	return func(c *config) {
		if now != nil {
			c.now = now
		}
	}
}

func decorateGame(g *Game, now time.Time) *Game {
	if g.Confirmed == nil {
		g.Confirmed = []ConfirmedPerson{}
	}
	first := 0
	for _, p := range g.Confirmed {
		if p.IsFirstTime {
			first++
		}
	}
	g.ListClosed = !now.Before(g.ClosesAt)
	g.ConfirmedCount = len(g.Confirmed)
	g.FirstTimeCount = first
	return g
}

func mapRepoError(err error) error {
	var be *Error
	if errors.As(err, &be) {
		return be
	}
	switch {
	case errors.Is(err, ErrGameNotFound), errors.Is(err, ErrTeamNotFound):
		return &Error{http.StatusNotFound, "NOT_FOUND", "Jogo não encontrado."}
	case errors.Is(err, ErrListClosed):
		return &Error{http.StatusConflict, "LIST_CLOSED", "A lista de presença está fechada para este jogo."}
	case errors.Is(err, ErrGuestConflict):
		return &Error{http.StatusConflict, "CONFLICT", "Já existe convidada com esse nome neste jogo."}
	default:
		return &Error{http.StatusInternalServerError, "INTERNAL_ERROR", "Erro interno do servidor."}
	}
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}
