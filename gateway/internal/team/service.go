package team

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

// Service concentra validações e regras de negócio de times e papéis.
type Service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) *Service { return NewServiceWithClock(repo, time.Now) }

// NewServiceWithClock permite injetar o relógio nos testes determinísticos.
func NewServiceWithClock(repo Repository, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{repo: repo, now: now}
}

func validationError(msg string) *Error {
	return &Error{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: msg}
}

func validRole(role string) bool {
	return role == RolePresidente || role == RoleTesoureira || role == RoleMembro
}

func newInviteCode() (string, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Create cria o time e garante que o criador nasça presidente.
func (s *Service) Create(ctx context.Context, userID string, in CreateTeamInput) (*Team, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Kind = strings.TrimSpace(in.Kind)
	in.Weekday = strings.TrimSpace(in.Weekday)
	in.StartTime = strings.TrimSpace(in.StartTime)
	in.VenueName = strings.TrimSpace(in.VenueName)
	in.WelcomeText = strings.TrimSpace(in.WelcomeText)
	switch {
	case utf8.RuneCountInString(in.Name) < 2 || utf8.RuneCountInString(in.Name) > 80:
		return nil, validationError("name deve ter entre 2 e 80 caracteres.")
	case in.Kind != KindRachaAncora && in.Kind != KindColetivo:
		return nil, validationError("kind deve ser racha_ancora ou coletivo.")
	case in.RentAmountCents < 0:
		return nil, validationError("rentAmountCents deve ser maior ou igual a zero.")
	case in.ValorAvulsoCents < 0:
		return nil, validationError("valorAvulsoCents deve ser maior ou igual a zero.")
	case utf8.RuneCountInString(in.Weekday) > 20:
		return nil, validationError("weekday deve ter no máximo 20 caracteres.")
	case utf8.RuneCountInString(in.StartTime) > 10:
		return nil, validationError("startTime deve ter no máximo 10 caracteres.")
	case utf8.RuneCountInString(in.VenueName) > 120:
		return nil, validationError("venueName deve ter no máximo 120 caracteres.")
	case utf8.RuneCountInString(in.WelcomeText) > 500:
		return nil, validationError("welcomeText deve ter no máximo 500 caracteres.")
	}

	if err := normalizeCreateConfig(&in); err != nil {
		return nil, err
	}

	slots, weekdaysOut, weekdayOut, startTimeOut, err := normalizeScheduleSlots(in.ScheduleSlots, in.Weekdays, in.Weekday, in.StartTime, in.PaymentFrequency == PaymentFrequencyMensal)
	if err != nil {
		return nil, err
	}
	in.ScheduleSlots, in.Weekdays, in.Weekday, in.StartTime = slots, weekdaysOut, weekdayOut, startTimeOut

	for range 3 {
		code, err := newInviteCode()
		if err != nil {
			return nil, err
		}
		created, err := s.repo.CreateTeam(ctx, &Team{
			Name: in.Name, Kind: in.Kind, Weekday: in.Weekday, StartTime: in.StartTime,
			VenueName: in.VenueName, RentAmountCents: in.RentAmountCents, WelcomeText: in.WelcomeText,
			InviteCode: code, CreatedBy: userID,
			PaymentFrequency: in.PaymentFrequency, PaymentDueDay: in.PaymentDueDay,
			Modality: in.Modality, Weekdays: in.Weekdays, ScheduleSlots: in.ScheduleSlots,
			MemberMonthlyFeeCents: in.MemberMonthlyFeeCents, ExpectedMembers: in.ExpectedMembers,
			ValorAvulsoCents: in.ValorAvulsoCents,
		})
		if errors.Is(err, ErrInviteCodeTaken) {
			continue
		}
		if err != nil {
			return nil, err
		}
		created.Role = RolePresidente
		return created, nil
	}
	return nil, errors.New("não foi possível gerar invite_code único")
}

func normalizePaymentPeriodicity(freq string, dueDay *int) (string, *int, error) {
	if freq == "" {
		freq = PaymentFrequencyMensal
	}
	if freq != PaymentFrequencyDiaria && freq != PaymentFrequencyMensal {
		return "", nil, validationError("paymentFrequency deve ser diaria ou mensal.")
	}
	if dueDay != nil && (*dueDay < 1 || *dueDay > 31) {
		return "", nil, validationError("paymentDueDay deve estar entre 1 e 31.")
	}
	if freq == PaymentFrequencyMensal {
		if dueDay == nil {
			return "", nil, validationError("paymentDueDay é obrigatório quando paymentFrequency é mensal.")
		}
		return freq, dueDay, nil
	}
	return freq, nil, nil
}

func (s *Service) ListByUser(ctx context.Context, userID string) ([]Team, error) {
	teams, err := s.repo.ListByUser(ctx, userID)
	if teams == nil && err == nil {
		teams = []Team{}
	}
	for i := range teams {
		ensureTeamDefaults(&teams[i])
	}
	return teams, err
}

func (s *Service) GetForMember(ctx context.Context, teamID, userID string) (*Team, error) {
	t, err := s.repo.GetForMember(ctx, teamID, userID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, &Error{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "Você não é membra deste time."}
	}
	ensureTeamDefaults(t)
	return t, nil
}

func (s *Service) Join(ctx context.Context, userID, inviteCode string) (*Team, error) {
	code := strings.TrimSpace(inviteCode)
	if utf8.RuneCountInString(code) < 4 {
		return nil, validationError("inviteCode deve ter pelo menos 4 caracteres.")
	}
	t, err := s.repo.FindByInviteCode(ctx, code)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, &Error{Status: http.StatusNotFound, Code: "INVITE_NOT_FOUND", Message: "Código de convite não encontrado."}
	}
	role, err := s.repo.Join(ctx, t.ID, userID)
	if err != nil {
		return nil, err
	}
	t.Role = role
	ensureTeamDefaults(t)
	return t, nil
}

func (s *Service) ListMembers(ctx context.Context, teamID, userID string) ([]Member, error) {
	if _, err := s.GetForMember(ctx, teamID, userID); err != nil {
		return nil, err
	}
	members, err := s.repo.ListMembers(ctx, teamID)
	if members == nil && err == nil {
		members = []Member{}
	}
	return members, err
}

func (s *Service) UpdateRole(ctx context.Context, actorID, teamID, targetID, role string) (*Member, error) {
	if !validRole(role) {
		return nil, validationError("role deve ser presidente, tesoureira ou membro.")
	}
	actorTeam, err := s.GetForMember(ctx, teamID, actorID)
	if err != nil {
		return nil, err
	}
	if actorTeam.Role != RolePresidente {
		return nil, &Error{Status: http.StatusForbidden, Code: "FORBIDDEN_ROLE", Message: "Somente a presidente pode alterar papéis."}
	}
	if actorTeam.LockedAt != nil {
		return nil, teamLockedError()
	}
	m, err := s.repo.UpdateMemberRole(ctx, teamID, targetID, role)
	if errors.Is(err, ErrLastPresidentRequired) {
		return nil, &Error{Status: http.StatusConflict, Code: "LAST_PRESIDENT_REQUIRED", Message: "O racha precisa manter pelo menos um presidente. Promova outro membro antes de rebaixar este."}
	}
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, &Error{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Membra não encontrada neste time."}
	}
	return m, nil
}

// SetBallHolder define ou limpa o responsável atual pela bola do racha.
func (s *Service) SetBallHolder(ctx context.Context, teamID, actorID string, userID, externalID *string) (*Team, error) {
	actorTeam, err := s.GetForMember(ctx, teamID, actorID)
	if err != nil {
		return nil, err
	}
	if actorTeam.Role != RolePresidente && actorTeam.Role != RoleTesoureira {
		return nil, &Error{Status: http.StatusForbidden, Code: "FORBIDDEN_ROLE", Message: "Somente presidente ou tesoureira podem definir quem está com a bola."}
	}
	if actorTeam.LockedAt != nil {
		return nil, teamLockedError()
	}
	if userID != nil && externalID != nil {
		return nil, validationError("Informe apenas userId ou externalId, nunca ambos.")
	}
	if (userID != nil && strings.TrimSpace(*userID) == "") || (externalID != nil && strings.TrimSpace(*externalID) == "") {
		return nil, validationError("userId ou externalId inválido.")
	}
	t, err := s.repo.SetBallHolder(ctx, teamID, userID, externalID)
	if errors.Is(err, ErrBallHolderTargetNotInTeam) {
		return nil, &Error{Status: http.StatusUnprocessableEntity, Code: "BALL_HOLDER_NOT_IN_TEAM", Message: "O responsável pela bola deve ser membro do time ou externo ativo deste time."}
	}
	if err != nil {
		return nil, err
	}
	t.Role = actorTeam.Role
	return t, nil
}
