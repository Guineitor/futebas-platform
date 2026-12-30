package ledger

import (
	"context"
	"net/http"
	"strings"
	"unicode/utf8"
)

type Repository interface {
	MemberRole(ctx context.Context, teamID, userID string) (string, error)
	GenerateCharges(ctx context.Context, teamID, gameID string) (*ChargesResponse, error)
	ListCharges(ctx context.Context, teamID, gameID string) (*ChargesResponse, error)
	Settle(ctx context.Context, teamID, chargeID, userID string) (*Charge, error)
	Reverse(ctx context.Context, teamID, chargeID, userID, note string) (*Charge, error)
	GetLedger(ctx context.Context, teamID string, limit int) (*LedgerResponse, error)
}

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service { return &Service{repo: repo} }

func (s *Service) memberRole(ctx context.Context, teamID, userID string) (string, error) {
	role, err := s.repo.MemberRole(ctx, teamID, userID)
	if err != nil {
		return "", err
	}
	if role == "" {
		return "", domainError(http.StatusForbidden, "FORBIDDEN", "Usuária não é membra deste racha.")
	}
	return role, nil
}

func (s *Service) requireMember(ctx context.Context, teamID, userID string) error {
	_, err := s.memberRole(ctx, teamID, userID)
	return err
}

func (s *Service) requireFinanceRole(ctx context.Context, teamID, userID string) error {
	role, err := s.memberRole(ctx, teamID, userID)
	if err != nil {
		return err
	}
	if role != RolePresidente && role != RoleTesoureira {
		return domainError(http.StatusForbidden, "FORBIDDEN_ROLE", "Somente o presidente ou a tesoureira podem executar esta ação.")
	}
	return nil
}

func (s *Service) GenerateCharges(ctx context.Context, teamID, gameID, userID string) (*ChargesResponse, error) {
	if err := s.requireFinanceRole(ctx, teamID, userID); err != nil {
		return nil, err
	}
	return s.repo.GenerateCharges(ctx, teamID, gameID)
}

func (s *Service) ListCharges(ctx context.Context, teamID, gameID, userID string) (*ChargesResponse, error) {
	if err := s.requireMember(ctx, teamID, userID); err != nil {
		return nil, err
	}
	return s.repo.ListCharges(ctx, teamID, gameID)
}

func (s *Service) Settle(ctx context.Context, teamID, chargeID, userID string) (*Charge, error) {
	if err := s.requireFinanceRole(ctx, teamID, userID); err != nil {
		return nil, err
	}
	return s.repo.Settle(ctx, teamID, chargeID, userID)
}

func (s *Service) Reverse(ctx context.Context, teamID, chargeID, userID, note string) (*Charge, error) {
	if err := s.requireFinanceRole(ctx, teamID, userID); err != nil {
		return nil, err
	}
	note = strings.TrimSpace(note)
	if note == "" {
		note = DefaultReversalNote
	}
	if utf8.RuneCountInString(note) > 200 {
		return nil, domainError(http.StatusBadRequest, "VALIDATION_ERROR", "note deve ter no máximo 200 caracteres.")
	}
	return s.repo.Reverse(ctx, teamID, chargeID, userID, note)
}

func (s *Service) GetLedger(ctx context.Context, teamID, userID string, limit int) (*LedgerResponse, error) {
	if err := s.requireMember(ctx, teamID, userID); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	return s.repo.GetLedger(ctx, teamID, limit)
}

func splitAmounts(total int64, n int) []int64 {
	out := make([]int64, n)
	if n <= 0 {
		return out
	}
	base, rem := total/int64(n), total%int64(n)
	for i := range out {
		out[i] = base
		if int64(i) < rem {
			out[i]++
		}
	}
	return out
}
