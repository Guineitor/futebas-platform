package avulsos

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"futebas/gateway/internal/auth"
)

type Handler struct {
	svc *Service
}

func NewHandler(repo Repository) *Handler {
	return &Handler{svc: NewService(repo)}
}

// WithClock fixa o relógio usado para fechamento da lista e timestamp de baixa.
func (h *Handler) WithClock(now func() time.Time) *Handler {
	h.svc.WithClock(now)
	return h
}

func RegisterRoutes(mux *http.ServeMux, h *Handler) {
	mux.HandleFunc("GET /api/teams/{teamId}/games/{gameId}/avulsos", h.list)
	mux.HandleFunc("POST /api/teams/{teamId}/games/{gameId}/avulsos", h.create)
	mux.HandleFunc("POST /api/teams/{teamId}/avulsos/{avulsoId}/settle", h.settle)
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	RegisterRoutes(mux, h)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{"code": code, "message": msg},
	})
}

func writeServiceError(w http.ResponseWriter, err error) {
	var de *Error
	if errors.As(err, &de) {
		writeError(w, de.Status, de.Code, de.Message)
		return
	}
	slog.Error("erro interno em avulsos", "err", err)
	writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Erro interno do servidor.")
}

func requestUserID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id, ok := auth.UserIDFromContext(r.Context())
	if !ok || id == "" {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sessão inválida ou expirada.")
		return "", false
	}
	return id, true
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	res, err := h.svc.List(r.Context(), r.PathValue("teamId"), r.PathValue("gameId"), userID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Corpo da requisição inválido.")
		return
	}
	avulso, err := h.svc.Create(r.Context(), r.PathValue("teamId"), r.PathValue("gameId"), userID, raw)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, avulso)
}

func (h *Handler) settle(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	res, err := h.svc.Settle(r.Context(), r.PathValue("teamId"), r.PathValue("avulsoId"), userID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
