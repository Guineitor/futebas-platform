package booking

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

// Handler expõe as rotas HTTP de booking. Espera requisições já autenticadas por AuthMiddleware.
type Handler struct {
	svc *Service
}

// NewHandler cria Handler com repositório injetado (Postgres via NewPgRepository ou fake em testes).
func NewHandler(repo Repository, opts ...Option) *Handler {
	return &Handler{svc: NewService(repo, opts...)}
}

// RegisterRoutes registra as rotas de booking em mux (padrão FUT-09: apiMux sob AuthMiddleware).
func RegisterRoutes(mux *http.ServeMux, h *Handler) {
	mux.HandleFunc("POST /api/teams/{teamId}/games", h.createGame)
	mux.HandleFunc("GET /api/teams/{teamId}/games", h.listGames)
	mux.HandleFunc("GET /api/teams/{teamId}/games/{gameId}", h.getGame)
	mux.HandleFunc("POST /api/teams/{teamId}/games/{gameId}/rsvp", h.upsertRSVP)
	mux.HandleFunc("POST /api/teams/{teamId}/games/ensure-next", h.ensureNext)
	mux.HandleFunc("POST /api/teams/{teamId}/games/confirm-date", h.confirmDate)
}

// Routes devolve um http.Handler com as rotas de booking (também sem AuthMiddleware embutido).
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	RegisterRoutes(mux, h)
	return mux
}

type createGameRequest struct {
	StartsAt        string `json:"startsAt"`
	VenueName       string `json:"venueName"`
	RentAmountCents *int64 `json:"rentAmountCents"`
}

type rsvpRequest struct {
	Status      string  `json:"status"`
	IsFirstTime bool    `json:"isFirstTime"`
	GuestName   *string `json:"guestName"`
}

func (h *Handler) createGame(w http.ResponseWriter, r *http.Request) {
	var body createGameRequest
	if !decodeBody(w, r, &body) {
		return
	}
	startsAt, err := time.Parse(time.RFC3339, body.StartsAt)
	if err != nil || body.RentAmountCents == nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "startsAt (date-time) e rentAmountCents são obrigatórios.")
		return
	}
	g, err := h.svc.CreateGame(r.Context(), r.PathValue("teamId"), CreateGameInput{
		StartsAt:        startsAt,
		VenueName:       body.VenueName,
		RentAmountCents: *body.RentAmountCents,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, g)
}

func (h *Handler) listGames(w http.ResponseWriter, r *http.Request) {
	upcoming := r.URL.Query().Get("upcoming") == "true"
	games, err := h.svc.ListGames(r.Context(), r.PathValue("teamId"), upcoming)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"games": games})
}

func (h *Handler) getGame(w http.ResponseWriter, r *http.Request) {
	g, err := h.svc.GetGame(r.Context(), r.PathValue("teamId"), r.PathValue("gameId"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func (h *Handler) upsertRSVP(w http.ResponseWriter, r *http.Request) {
	var body rsvpRequest
	if !decodeBody(w, r, &body) {
		return
	}
	g, err := h.svc.UpsertRSVP(r.Context(), r.PathValue("teamId"), r.PathValue("gameId"), RSVPInput{
		Status:      body.Status,
		IsFirstTime: body.IsFirstTime,
		GuestName:   body.GuestName,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func (h *Handler) ensureNext(w http.ResponseWriter, r *http.Request) {
	games, err := h.svc.EnsureNext(r.Context(), r.PathValue("teamId"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if games == nil {
		games = []Game{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"games": games})
}

func (h *Handler) confirmDate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StartsAt string `json:"startsAt"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	g, err := h.svc.ConfirmDate(r.Context(), r.PathValue("teamId"), body.StartsAt)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Corpo da requisição inválido.")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}

func writeServiceError(w http.ResponseWriter, err error) {
	var be *Error
	if errors.As(err, &be) {
		writeError(w, be.Status, be.Code, be.Message)
		return
	}
	writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Erro interno do servidor.")
}
