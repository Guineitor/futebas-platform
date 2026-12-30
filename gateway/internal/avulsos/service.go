package avulsos

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

type Repository interface {
	MemberRole(ctx context.Context, teamID, userID string) (string, error)
	GameInfo(ctx context.Context, teamID, gameID string) (*GameInfo, error)
	ListByGame(ctx context.Context, gameID string) ([]GameAvulso, error)
	Create(ctx context.Context, gameID, name string, isFirstTime bool, amountCents int64, createdBy string, now time.Time) (*GameAvulso, error)
	Settle(ctx context.Context, teamID, avulsoID, userID string, now time.Time) (*GameAvulso, error)
}

type Service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo, now: time.Now}
}

// WithClock substitui o relógio do serviço (usado nos testes de lista fechada e baixa).
func (s *Service) WithClock(now func() time.Time) *Service {
	if now != nil {
		s.now = now
	}
	return s
}

func (s *Service) requireMemberRole(ctx context.Context, teamID, userID string) (string, error) {
	if userID == "" {
		return "", domainError(http.StatusUnauthorized, "UNAUTHORIZED", "Sessão inválida ou expirada.")
	}
	if !isUUID(teamID) {
		return "", forbiddenError()
	}
	role, err := s.repo.MemberRole(ctx, teamID, userID)
	if err != nil {
		return "", err
	}
	if role == "" {
		return "", forbiddenError()
	}
	return role, nil
}

func (s *Service) gameInfo(ctx context.Context, teamID, gameID string) (*GameInfo, error) {
	if !isUUID(gameID) {
		return nil, notFoundError()
	}
	info, err := s.repo.GameInfo(ctx, teamID, gameID)
	if errors.Is(err, ErrNotFound) {
		return nil, notFoundError()
	}
	if err != nil {
		return nil, err
	}
	return info, nil
}

func (s *Service) List(ctx context.Context, teamID, gameID, userID string) (*GameAvulsosResponse, error) {
	if _, err := s.requireMemberRole(ctx, teamID, userID); err != nil {
		return nil, err
	}
	if _, err := s.gameInfo(ctx, teamID, gameID); err != nil {
		return nil, err
	}
	items, err := s.repo.ListByGame(ctx, gameID)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = make([]GameAvulso, 0)
	}
	return &GameAvulsosResponse{Avulsos: items}, nil
}

// Create aplica a ordem exata: membership -> jogo do time (404) -> mensal (422) -> nome (400) -> lista fechada (409) -> duplicidade (409).
func (s *Service) Create(ctx context.Context, teamID, gameID, userID string, rawBody []byte) (*GameAvulso, error) {
	if _, err := s.requireMemberRole(ctx, teamID, userID); err != nil {
		return nil, err
	}
	info, err := s.gameInfo(ctx, teamID, gameID)
	if err != nil {
		return nil, err
	}
	if info.PaymentFrequency != FrequencyMensal {
		return nil, domainError(http.StatusUnprocessableEntity, "AVULSO_ONLY_MONTHLY", "Avulsos de jogo são permitidos apenas em rachas mensais.")
	}

	var req CreateGameAvulsoRequest
	if err := json.Unmarshal(rawBody, &req); err != nil {
		return nil, domainError(http.StatusBadRequest, "VALIDATION_ERROR", "Corpo da requisição inválido.")
	}
	name := strings.TrimSpace(req.Name)
	if n := utf8.RuneCountInString(name); n < 2 || n > 80 {
		return nil, domainError(http.StatusBadRequest, "VALIDATION_ERROR", "name deve ter entre 2 e 80 caracteres.")
	}

	now := s.now().UTC()
	if !now.Before(info.ClosesAt) {
		return nil, domainError(http.StatusConflict, "LIST_CLOSED", "A lista deste jogo já está fechada.")
	}
	avulso, err := s.repo.Create(ctx, gameID, name, req.IsFirstTime, info.ValorAvulsoCents, userID, now)
	if errors.Is(err, ErrDuplicateName) {
		return nil, domainError(http.StatusConflict, "AVULSO_EXISTS", "Já existe um avulso com este nome neste jogo.")
	}
	if err != nil {
		return nil, err
	}
	return avulso, nil
}

func (s *Service) Settle(ctx context.Context, teamID, avulsoID, userID string) (*SettleGameAvulsoResponse, error) {
	role, err := s.requireMemberRole(ctx, teamID, userID)
	if err != nil {
		return nil, err
	}
	if role != RolePresidente && role != RoleTesoureira {
		return nil, domainError(http.StatusForbidden, "FORBIDDEN_ROLE", "Somente o presidente ou a tesoureira podem dar baixa no avulso.")
	}
	if !isUUID(avulsoID) {
		return nil, notFoundError()
	}
	item, err := s.repo.Settle(ctx, teamID, avulsoID, userID, s.now().UTC())
	if errors.Is(err, ErrNotFound) {
		return nil, notFoundError()
	}
	if err != nil {
		return nil, err
	}
	res := &SettleGameAvulsoResponse{
		ID: item.ID, GameID: item.GameID, AmountCents: item.AmountCents, Status: StatusPaid,
	}
	if item.PaidAt != nil {
		res.PaidAt = *item.PaidAt
	}
	return res, nil
}
