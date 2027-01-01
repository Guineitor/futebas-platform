package team

import (
	"context"
	"errors"
	"time"
)

const (
	RolePresidente = "presidente"
	RoleTesoureira = "tesoureira"
	RoleMembro     = "membro"

	KindRachaAncora = "racha_ancora"
	KindColetivo    = "coletivo"

	PaymentFrequencyDiaria = "diaria"
	PaymentFrequencyMensal = "mensal"

	ModalitySociety = "society"
	ModalityFutsal  = "futsal"
	ModalityVarzea  = "varzea"
	ModalityOutros  = "outros"
)

var ErrInviteCodeTaken = errors.New("invite_code já existe")

// Error representa um erro de negócio ou validação exposto pela API.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Team corresponde ao schema Team do OpenAPI; Role é o papel da usuária autenticada.
type Team struct {
	ID                    string          `json:"id"`
	Name                  string          `json:"name"`
	Kind                  string          `json:"kind"`
	Weekday               string          `json:"weekday"`
	StartTime             string          `json:"startTime"`
	VenueName             string          `json:"venueName"`
	RentAmountCents       int64           `json:"rentAmountCents"`
	WelcomeText           string          `json:"welcomeText"`
	InviteCode            string          `json:"inviteCode"`
	PaymentFrequency      string          `json:"paymentFrequency"`
	PaymentDueDay         *int            `json:"paymentDueDay"`
	Modality              string          `json:"modality"`
	Weekdays              []string        `json:"weekdays"`
	ScheduleSlots         []ScheduleSlot  `json:"scheduleSlots"`
	MemberMonthlyFeeCents *int64          `json:"memberMonthlyFeeCents"`
	ExpectedMembers       *int            `json:"expectedMembers"`
	OriginTeamID          *string         `json:"originTeamId"`
	LockedAt              *time.Time      `json:"lockedAt"`
	ValorAvulsoCents      int64           `json:"valorAvulsoCents"`
	BallHolder            *BallHolderInfo `json:"ballHolder"`
	Role                  string          `json:"role"`
	CreatedBy             string          `json:"createdBy"`
	CreatedAt             time.Time       `json:"createdAt"`
}

// BallHolderInfo identifica o membro ou externo responsável atual pela bola.
type BallHolderInfo struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Member corresponde ao schema Member do OpenAPI.
type Member struct {
	UserID   string    `json:"userId"`
	Name     string    `json:"name"`
	Email    string    `json:"email"`
	Role     string    `json:"role"`
	JoinedAt time.Time `json:"joinedAt"`
	HasBall  bool      `json:"hasBall"`
}

// CreateTeamInput carrega dados já validados para criação do time.
type CreateTeamInput struct {
	Name                  string
	Kind                  string
	Weekday               string
	StartTime             string
	VenueName             string
	RentAmountCents       int64
	WelcomeText           string
	PaymentFrequency      string
	PaymentDueDay         *int
	Modality              string
	Weekdays              []string
	ScheduleSlots         []ScheduleSlot `json:"scheduleSlots,omitempty"`
	MemberMonthlyFeeCents *int64
	ExpectedMembers       *int
	ValorAvulsoCents      int64 `json:"valorAvulsoCents"`
}

var ErrBallHolderTargetNotInTeam = errors.New("responsável pela bola não pertence ao time")

// ErrLastPresidentRequired indica tentativa de rebaixar o único presidente ativo do racha.
var ErrLastPresidentRequired = errors.New("o racha precisa manter pelo menos um presidente")

// Repository define o acesso a dados necessário aos casos de uso de team.
type Repository interface {
	CreateTeam(ctx context.Context, t *Team) (*Team, error)
	ListByUser(ctx context.Context, userID string) ([]Team, error)
	GetForMember(ctx context.Context, teamID, userID string) (*Team, error)
	FindByInviteCode(ctx context.Context, code string) (*Team, error)
	Join(ctx context.Context, teamID, userID string) (string, error)
	ListMembers(ctx context.Context, teamID string) ([]Member, error)
	UpdateMemberRole(ctx context.Context, teamID, userID, role string) (*Member, error)
	SetBallHolder(ctx context.Context, teamID string, userID, externalID *string) (*Team, error)
	SetBallHolderFlag(ctx context.Context, teamID string, in BallHolderFlagInput) error
	ListExternals(ctx context.Context, teamID string) ([]ExternalParticipant, error)
	CreateExternal(ctx context.Context, teamID, nickname, createdBy string, now time.Time) (*ExternalParticipant, error)
	DeleteExternal(ctx context.Context, teamID, externalID string, now time.Time) (bool, error)
	UpdateTeamConfig(ctx context.Context, teamID, userID string, in UpdateTeamConfigInput, now time.Time) (*Team, error)
	SwitchFrequency(ctx context.Context, teamID, actorUserID string, b *Team, newNameA string, now time.Time) (*Team, error)
}
