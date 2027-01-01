package ledger

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

type Repository interface {
	MemberRole(ctx context.Context, teamID, userID string) (string, error)
	GenerateCharges(ctx context.Context, teamID, gameID string) (*ChargesResponse, error)
	ListCharges(ctx context.Context, teamID, gameID string) (*ChargesResponse, error)
	Settle(ctx context.Context, teamID, chargeID, userID string) (*Charge, error)
	Reverse(ctx context.Context, teamID, chargeID, userID, note string) (*Charge, error)
	GetLedgerPage(ctx context.Context, teamID string, limit, offset int) (*LedgerResponse, error)
}

type Service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) *Service { return &Service{repo: repo, now: time.Now} }

// WithClock permite injetar um relógio determinístico nos casos de uso com data/hora.
func (s *Service) WithClock(now func() time.Time) *Service {
	if now != nil {
		s.now = now
	}
	return s
}

func (s *Service) clock() time.Time {
	if s.now == nil {
		return time.Now()
	}
	return s.now()
}

func (s *Service) venueRepo() (VenueRepository, error) {
	repo, ok := s.repo.(VenueRepository)
	if !ok {
		return nil, domainError(http.StatusInternalServerError, "INTERNAL_ERROR", "Repositório sem suporte a contas da quadra.")
	}
	return repo, nil
}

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
	return s.GetLedgerPage(ctx, teamID, userID, limit, 0)
}

func (s *Service) GetLedgerPage(ctx context.Context, teamID, userID string, limit, offset int) (*LedgerResponse, error) {
	if err := s.requireMember(ctx, teamID, userID); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	return s.repo.GetLedgerPage(ctx, teamID, limit, offset)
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
