package fees

import (
	"context"
	"net/http"
	"regexp"
	"time"
	"unicode/utf8"
)

var monthPattern = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

type Repository interface {
	MemberRole(ctx context.Context, teamID, userID string) (string, error)
	MonthlySummary(ctx context.Context, teamID string, refMonth time.Time) (*MonthlyFeesResponse, error)
	Settle(ctx context.Context, teamID, targetUserID, actorUserID string, refMonth time.Time, paidAt time.Time) (*SettleResponse, error)
	SettleExternal(ctx context.Context, teamID, externalID, actorUserID string, refMonth time.Time, paidAt time.Time) (*ExternalSettleResponse, error)
	Reverse(ctx context.Context, teamID, targetUserID, actorUserID string, refMonth time.Time, reason string, now time.Time) (*ReverseResponse, error)
	ReverseExternal(ctx context.Context, teamID, externalID, actorUserID string, refMonth time.Time, reason string, now time.Time) (*ReverseResponse, error)
	SettleTask(ctx context.Context, teamID, actorUserID string, in TaskSettleInput, refMonth time.Time, paidAt time.Time) (*TaskSettleItem, error)
}

type Service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo, now: time.Now}
}

// WithClock substitui o relógio do serviço (usado para fixar meses e horários em testes).
func (s *Service) WithClock(now func() time.Time) *Service {
	if now != nil {
		s.now = now
	}
	return s
}

func (s *Service) memberRole(ctx context.Context, teamID, userID string) (string, error) {
	role, err := s.repo.MemberRole(ctx, teamID, userID)
	if err != nil {
		return "", err
	}
	if role == "" {
		return "", domainError(http.StatusForbidden, "FORBIDDEN", "Você não é membra deste racha.")
	}
	return role, nil
}

func (s *Service) referenceMonth(raw string) (time.Time, error) {
	if raw == "" {
		now := s.now()
		return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC), nil
	}
	if !monthPattern.MatchString(raw) {
		return time.Time{}, domainError(http.StatusBadRequest, "VALIDATION_ERROR", "month deve estar no formato YYYY-MM.")
	}
	ref, err := time.Parse("2006-01", raw)
	if err != nil || ref.Year() < 1 {
		return time.Time{}, domainError(http.StatusBadRequest, "VALIDATION_ERROR", "month deve estar no formato YYYY-MM.")
	}
	return ref, nil
}

func (s *Service) MonthlySummary(ctx context.Context, teamID, userID, rawMonth string) (*MonthlyFeesResponse, error) {
	if _, err := s.memberRole(ctx, teamID, userID); err != nil {
		return nil, err
	}
	ref, err := s.referenceMonth(rawMonth)
	if err != nil {
		return nil, err
	}
	return s.repo.MonthlySummary(ctx, teamID, ref)
}

func (s *Service) Settle(ctx context.Context, teamID, targetUserID, userID, rawMonth string) (*SettleResponse, error) {
	role, err := s.memberRole(ctx, teamID, userID)
	if err != nil {
		return nil, err
	}
	if role != RolePresidente && role != RoleTesoureira {
		return nil, domainError(http.StatusForbidden, "FORBIDDEN_ROLE", "Somente o presidente ou a tesoureira podem executar esta ação.")
	}
	ref, err := s.referenceMonth(rawMonth)
	if err != nil {
		return nil, err
	}
	return s.repo.Settle(ctx, teamID, targetUserID, userID, ref, s.now().UTC())
}

func (s *Service) SettleExternal(ctx context.Context, teamID, externalID, userID, rawMonth string) (*ExternalSettleResponse, error) {
	role, err := s.memberRole(ctx, teamID, userID)
	if err != nil {
		return nil, err
	}
	if role != RolePresidente && role != RoleTesoureira {
		return nil, domainError(http.StatusForbidden, "FORBIDDEN_ROLE", "Somente o presidente ou a tesoureira podem executar esta ação.")
	}
	ref, err := s.referenceMonth(rawMonth)
	if err != nil {
		return nil, err
	}
	return s.repo.SettleExternal(ctx, teamID, externalID, userID, ref, s.now().UTC())
}

func (s *Service) Reverse(ctx context.Context, teamID, targetUserID, userID, rawMonth, reason string) (*ReverseResponse, error) {
	return s.reverse(ctx, teamID, targetUserID, userID, rawMonth, reason, false)
}

func (s *Service) ReverseExternal(ctx context.Context, teamID, externalID, userID, rawMonth, reason string) (*ReverseResponse, error) {
	return s.reverse(ctx, teamID, externalID, userID, rawMonth, reason, true)
}

func (s *Service) reverse(ctx context.Context, teamID, targetID, userID, rawMonth, reason string, isExternal bool) (*ReverseResponse, error) {
	role, err := s.memberRole(ctx, teamID, userID)
	if err != nil {
		return nil, err
	}
	if role != RolePresidente && role != RoleTesoureira {
		return nil, domainError(http.StatusForbidden, "FORBIDDEN_ROLE", "Somente o presidente ou a tesoureira podem executar esta ação.")
	}
	if utf8.RuneCountInString(reason) > 200 {
		return nil, domainError(http.StatusBadRequest, "VALIDATION_ERROR", "reason deve ter no máximo 200 caracteres.")
	}
	ref, err := s.referenceMonth(rawMonth)
	if err != nil {
		return nil, err
	}
	if isExternal {
		return s.repo.ReverseExternal(ctx, teamID, targetID, userID, ref, reason, s.now().UTC())
	}
	return s.repo.Reverse(ctx, teamID, targetID, userID, ref, reason, s.now().UTC())
}
