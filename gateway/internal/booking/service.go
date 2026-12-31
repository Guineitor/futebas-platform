package booking

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"futebas/gateway/internal/auth"
)

// Service concentra regras de negócio de jogos e RSVP.
type Service struct {
	repo Repository
	now  func() time.Time
}

// NewService cria Service com relógio padrão time.Now.
func NewService(repo Repository, opts ...Option) *Service {
	cfg := config{now: time.Now}
	for _, opt := range opts {
		opt(&cfg)
	}
	return &Service{repo: repo, now: cfg.now}
}

func (s *Service) requireMembership(ctx context.Context, teamID string) error {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		return &Error{http.StatusUnauthorized, "UNAUTHORIZED", "Sessão inválida ou expirada."}
	}
	if !isUUID(teamID) || !isUUID(userID) {
		return &Error{http.StatusForbidden, "FORBIDDEN", "Você não é membra deste racha."}
	}
	if _, err := s.repo.MembershipRole(ctx, teamID, userID); err != nil {
		if errors.Is(err, ErrNotMember) {
			return &Error{http.StatusForbidden, "FORBIDDEN", "Você não é membra deste racha."}
		}
		return mapRepoError(err)
	}
	return nil
}

func (s *Service) requireTeamUnlocked(ctx context.Context, teamID string) error {
	sched, err := s.repo.TeamSchedule(ctx, teamID)
	if err != nil {
		return mapRepoError(err)
	}
	if sched.LockedAt != nil {
		return errTeamLocked()
	}
	return nil
}

// CreateGame cria jogo com closes_at conforme payment_frequency do time (qualquer membra do time).
func (s *Service) CreateGame(ctx context.Context, teamID string, in CreateGameInput) (*Game, error) {
	if err := s.requireMembership(ctx, teamID); err != nil {
		return nil, err
	}
	if err := s.requireTeamUnlocked(ctx, teamID); err != nil {
		return nil, err
	}
	now := s.now()
	venue := strings.TrimSpace(in.VenueName)
	if !in.StartsAt.After(now) || in.RentAmountCents < 0 || utf8.RuneCountInString(venue) > 120 {
		return nil, &Error{http.StatusBadRequest, "VALIDATION_ERROR", "Informe startsAt futuro, rentAmountCents >= 0 e venueName até 120 caracteres."}
	}
	if venue == "" {
		var err error
		venue, err = s.repo.TeamVenueName(ctx, teamID)
		if err != nil {
			return nil, mapRepoError(err)
		}
	}
	userID, _ := auth.UserIDFromContext(ctx)
	g, err := s.repo.CreateGame(ctx, Game{
		ID:              newUUID(),
		TeamID:          teamID,
		StartsAt:        in.StartsAt,
		ClosesAt:        in.StartsAt.Add(-listCloseWindow),
		VenueName:       venue,
		RentAmountCents: in.RentAmountCents,
		CreatedBy:       userID,
		CreatedAt:       now,
	})
	if err != nil {
		return nil, mapRepoError(err)
	}
	return decorateGame(g, now), nil
}

// ListGames lista jogos do time ordenados por startsAt ASC (upcoming filtra starts_at >= now).
func (s *Service) ListGames(ctx context.Context, teamID string, upcoming bool) ([]Game, error) {
	if err := s.requireMembership(ctx, teamID); err != nil {
		return nil, err
	}
	now := s.now()
	games, err := s.repo.ListGames(ctx, teamID, upcoming, now)
	if err != nil {
		return nil, mapRepoError(err)
	}
	for i := range games {
		games[i] = *decorateGame(&games[i], now)
	}
	return games, nil
}

// GetGame retorna detalhe do jogo filtrado por teamID e userID membership.
func (s *Service) GetGame(ctx context.Context, teamID, gameID string) (*Game, error) {
	if err := s.requireMembership(ctx, teamID); err != nil {
		return nil, err
	}
	if !isUUID(gameID) {
		return nil, &Error{http.StatusNotFound, "NOT_FOUND", "Jogo não encontrado."}
	}
	g, err := s.repo.GetGame(ctx, teamID, gameID)
	if err != nil {
		return nil, mapRepoError(err)
	}
	return decorateGame(g, s.now()), nil
}

// UpsertRSVP grava/atualiza RSVP próprio ou de convidada e devolve Game recalculado.
func (s *Service) UpsertRSVP(ctx context.Context, teamID, gameID string, in RSVPInput) (*Game, error) {
	if err := s.requireMembership(ctx, teamID); err != nil {
		return nil, err
	}
	if !isUUID(gameID) {
		return nil, &Error{http.StatusNotFound, "NOT_FOUND", "Jogo não encontrado."}
	}
	if in.Status != StatusConfirmed && in.Status != StatusDeclined {
		return nil, &Error{http.StatusBadRequest, "VALIDATION_ERROR", "status deve ser confirmed ou declined."}
	}
	if in.GuestName != nil {
		name := strings.TrimSpace(*in.GuestName)
		if n := utf8.RuneCountInString(name); n < 2 || n > 80 {
			return nil, &Error{http.StatusBadRequest, "VALIDATION_ERROR", "guestName deve ter entre 2 e 80 caracteres."}
		}
		in.GuestName = &name
	}
	now := s.now()
	userID, _ := auth.UserIDFromContext(ctx)
	g, err := s.repo.UpsertRSVP(ctx, teamID, gameID, userID, in, now)
	if err != nil {
		return nil, mapRepoError(err)
	}
	return decorateGame(g, now), nil
}
