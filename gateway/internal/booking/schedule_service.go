package booking

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"time"

	"futebas/gateway/internal/auth"
)

// EnsureNext garante as datas mensais do ciclo até o próximo vencimento (qualquer membro autenticado).
func (s *Service) EnsureNext(ctx context.Context, teamID string) ([]Game, error) {
	if err := s.requireMembership(ctx, teamID); err != nil {
		return nil, err
	}
	sched, err := s.repo.TeamSchedule(ctx, teamID)
	if err != nil {
		return nil, mapRepoError(err)
	}
	if sched.PaymentFrequency != "mensal" {
		return []Game{}, nil
	}
	if sched.LockedAt != nil {
		return nil, errTeamLocked()
	}
	now := s.now()
	targets := monthlyWindowTargetsSlots(sched.ScheduleSlots, sched.Weekdays, sched.Weekday, sched.StartTime, sched.PaymentDueDay, now)
	if len(targets) == 0 {
		return []Game{}, nil
	}
	userID, _ := auth.UserIDFromContext(ctx)
	for i := range targets {
		targets[i] = targets[i].UTC().Truncate(time.Second)
	}
	games, err := s.repo.EnsureGames(ctx, teamID, userID, targets, sched)
	if err != nil {
		return nil, mapRepoError(err)
	}
	sort.Slice(games, func(i, j int) bool { return games[i].StartsAt.Before(games[j].StartsAt) })
	for i := range games {
		games[i] = *decorateGame(&games[i], now)
	}
	return games, nil
}

// ConfirmDate confirma uma data futura específica (somente presidente ou tesoureira).
func (s *Service) ConfirmDate(ctx context.Context, teamID, rawStartsAt string) (*Game, error) {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		return nil, &Error{http.StatusUnauthorized, "UNAUTHORIZED", "Sessão inválida ou expirada."}
	}
	if !isUUID(teamID) || !isUUID(userID) {
		return nil, &Error{http.StatusForbidden, "FORBIDDEN", "Você não é membra deste racha."}
	}
	role, err := s.repo.MembershipRole(ctx, teamID, userID)
	if errors.Is(err, ErrNotMember) {
		return nil, &Error{http.StatusForbidden, "FORBIDDEN", "Você não é membra deste racha."}
	}
	if err != nil {
		return nil, mapRepoError(err)
	}
	if role != "presidente" && role != "tesoureira" {
		return nil, &Error{http.StatusForbidden, "FORBIDDEN_ROLE", "Somente presidente ou tesoureira podem confirmar data."}
	}
	startsAt, err := time.Parse(time.RFC3339, rawStartsAt)
	if err != nil {
		return nil, &Error{http.StatusBadRequest, "VALIDATION_ERROR", "startsAt deve ser uma data no formato RFC3339."}
	}
	now := s.now()
	if !startsAt.After(now) {
		return nil, &Error{http.StatusBadRequest, "VALIDATION_ERROR", "startsAt deve ser uma data futura."}
	}
	startsAt = startsAt.UTC().Truncate(time.Second)
	if err := s.requireTeamUnlocked(ctx, teamID); err != nil {
		return nil, err
	}
	g, err := s.repo.ConfirmGameDate(ctx, teamID, userID, startsAt)
	if err != nil {
		return nil, mapRepoError(err)
	}
	return decorateGame(g, now), nil
}
