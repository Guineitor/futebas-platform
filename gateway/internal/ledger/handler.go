package ledger

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"futebas/gateway/internal/auth"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// RegisterRoutes registra as rotas de ledger em mux. O mux deve estar sob AuthMiddleware.
func RegisterRoutes(mux *http.ServeMux, h *Handler) {
	mux.HandleFunc("POST /api/teams/{teamId}/games/{gameId}/charges", h.generateCharges)
	mux.HandleFunc("GET /api/teams/{teamId}/games/{gameId}/charges", h.listCharges)
	mux.HandleFunc("POST /api/teams/{teamId}/charges/{chargeId}/settle", h.settle)
	mux.HandleFunc("POST /api/teams/{teamId}/charges/{chargeId}/reverse", h.reverse)
	mux.HandleFunc("GET /api/teams/{teamId}/ledger", h.getLedger)
	mux.HandleFunc("GET /api/teams/{teamId}/venue-accounts", h.getVenueAccounts)
	mux.HandleFunc("POST /api/teams/{teamId}/venue-accounts/{venueAccountId}/settle", h.settleVenueAccount)
	mux.HandleFunc("POST /api/teams/{teamId}/venue-accounts/{venueAccountId}/reverse", h.reverseVenueAccount)
	mux.HandleFunc("GET /api/teams/{teamId}/finance-logs", h.listFinanceLogs)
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
	writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Erro interno do servidor.")
}

func requestUserID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sessão inválida ou expirada.")
	}
	return id, ok
}

func decodeReverseBody(w http.ResponseWriter, r *http.Request) (string, bool) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Corpo da requisição inválido.")
		return "", false
	}
	if len(data) == 0 {
		return "", true
	}
	var body struct {
		Note string `json:"note"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Corpo da requisição inválido.")
		return "", false
	}
	return body.Note, true
}

func (h *Handler) generateCharges(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	res, err := h.svc.GenerateCharges(r.Context(), r.PathValue("teamId"), r.PathValue("gameId"), userID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) listCharges(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	res, err := h.svc.ListCharges(r.Context(), r.PathValue("teamId"), r.PathValue("gameId"), userID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) settle(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	res, err := h.svc.Settle(r.Context(), r.PathValue("teamId"), r.PathValue("chargeId"), userID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) reverse(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	note, ok := decodeReverseBody(w, r)
	if !ok {
		return
	}
	res, err := h.svc.Reverse(r.Context(), r.PathValue("teamId"), r.PathValue("chargeId"), userID, note)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func decodeOptionalReason(w http.ResponseWriter, r *http.Request) (string, bool) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Corpo da requisição inválido.")
		return "", false
	}
	if len(data) == 0 {
		return "", true
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Corpo da requisição inválido.")
		return "", false
	}
	return body.Reason, true
}

func (h *Handler) getVenueAccounts(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	res, err := h.svc.GetVenueAccounts(r.Context(), r.PathValue("teamId"), userID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) settleVenueAccount(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	reason, ok := decodeOptionalReason(w, r)
	if !ok {
		return
	}
	res, err := h.svc.SettleVenueAccount(r.Context(), r.PathValue("teamId"), r.PathValue("venueAccountId"), userID, reason)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) reverseVenueAccount(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	reason, ok := decodeOptionalReason(w, r)
	if !ok {
		return
	}
	res, err := h.svc.ReverseVenueAccount(r.Context(), r.PathValue("teamId"), r.PathValue("venueAccountId"), userID, reason)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) listFinanceLogs(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	res, err := h.svc.ListFinanceLogs(r.Context(), r.PathValue("teamId"), userID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) getLedger(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "limit deve ser um inteiro entre 1 e 100.")
			return
		}
		limit = n
	}
	offset := 0
	if raw := r.URL.Query().Get("offset"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "offset deve ser um inteiro maior ou igual a zero.")
			return
		}
		offset = n
	}
	res, err := h.svc.GetLedgerPage(r.Context(), r.PathValue("teamId"), userID, limit, offset)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
