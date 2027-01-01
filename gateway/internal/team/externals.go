package team

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

// ErrExternalExists sinaliza violação do índice único de apelido ativo por racha.
var ErrExternalExists = errors.New("externo com apelido já existe no time")

// ExternalParticipant corresponde ao schema ExternalParticipant do OpenAPI.
type ExternalParticipant struct {
	ID        string    `json:"id"`
	TeamID    string    `json:"teamId"`
	Nickname  string    `json:"nickname"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"createdAt"`
	HasBall   bool      `json:"hasBall"`
}

// ListExternals lista apenas externos ativos do racha para qualquer membro.
func (s *Service) ListExternals(ctx context.Context, teamID, userID string) ([]ExternalParticipant, error) {
	if _, err := s.GetForMember(ctx, teamID, userID); err != nil {
		return nil, err
	}
	externals, err := s.repo.ListExternals(ctx, teamID)
	if externals == nil && err == nil {
		externals = make([]ExternalParticipant, 0)
	}
	return externals, err
}

// CreateExternal cadastra externo ativo e sincroniza presença nos jogos futuros.
func (s *Service) CreateExternal(ctx context.Context, teamID, userID, nickname string) (*ExternalParticipant, error) {
	t, err := s.GetForMember(ctx, teamID, userID)
	if err != nil {
		return nil, err
	}
	if t.LockedAt != nil {
		return nil, teamLockedError()
	}
	nickname = strings.TrimSpace(nickname)
	if n := utf8.RuneCountInString(nickname); n < 2 || n > 80 {
		return nil, validationError("nickname deve ter entre 2 e 80 caracteres.")
	}
	created, err := s.repo.CreateExternal(ctx, teamID, nickname, userID, s.now())
	if errors.Is(err, ErrExternalExists) {
		return nil, &Error{Status: http.StatusConflict, Code: "EXTERNAL_EXISTS", Message: "Já existe uma pessoa com esse apelido neste racha."}
	}
	if err != nil {
		return nil, err
	}
	return created, nil
}

// DeleteExternal faz soft-delete do externo ativo e ajusta presença e mensalidades futuras.
func (s *Service) DeleteExternal(ctx context.Context, teamID, externalID, userID string) error {
	t, err := s.GetForMember(ctx, teamID, userID)
	if err != nil {
		return err
	}
	if t.LockedAt != nil {
		return teamLockedError()
	}
	removed, err := s.repo.DeleteExternal(ctx, teamID, externalID, s.now())
	if err != nil {
		return err
	}
	if !removed {
		return &Error{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Externo não encontrado neste racha."}
	}
	return nil
}
