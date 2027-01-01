package fees

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"futebas/gateway/internal/auth"
)

type Handler struct {
	svc *Service
}

func NewHandler(repo Repository) *Handler {
	return &Handler{svc: NewService(repo)}
}

// WithClock fixa o relógio usado para mês default e timestamp de baixa.
func (h *Handler) WithClock(now func() time.Time) *Handler {
	h.svc.WithClock(now)
	return h
}

func RegisterRoutes(mux *http.ServeMux, h *Handler) {
	mux.HandleFunc("GET /api/teams/{teamId}/monthly-fees", h.getMonthlyFees)
	mux.HandleFunc("POST /api/teams/{teamId}/monthly-fees/{userId}/settle", h.settle)
	mux.HandleFunc("POST /api/teams/{teamId}/monthly-fees/externals/{externalId}/settle", h.settleExternal)
	mux.HandleFunc("POST /api/teams/{teamId}/monthly-fees/task-settle", h.taskSettle)
	mux.HandleFunc("POST /api/teams/{teamId}/monthly-fees/{userId}/reverse", h.reverse)
	mux.HandleFunc("POST /api/teams/{teamId}/monthly-fees/externals/{externalId}/reverse", h.reverseExternal)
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
	if !ok || id == "" {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sessão inválida ou expirada.")
		return "", false
	}
	return id, true
}

func (h *Handler) getMonthlyFees(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	res, err := h.svc.MonthlySummary(r.Context(), r.PathValue("teamId"), userID, r.URL.Query().Get("month"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func decodeSettleMonth(w http.ResponseWriter, r *http.Request) (string, bool) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Corpo da requisição inválido.")
		return "", false
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return "", true
	}
	var body struct {
		Month string `json:"month"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Corpo da requisição inválido.")
		return "", false
	}
	return body.Month, true
}

func (h *Handler) settle(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	month, ok := decodeSettleMonth(w, r)
	if !ok {
		return
	}
	res, err := h.svc.Settle(r.Context(), r.PathValue("teamId"), r.PathValue("userId"), userID, month)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) taskSettle(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Corpo da requisição inválido.")
		return
	}
	var body struct {
		Month      string `json:"month"`
		TargetType string `json:"targetType"`
		TargetID   string `json:"targetId"`
		TaskKey    string `json:"taskKey"`
		Note       string `json:"note"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Corpo da requisição inválido.")
		return
	}
	res, err := h.svc.SettleTask(r.Context(), r.PathValue("teamId"), userID, TaskSettleInput{
		Month: body.Month, TargetType: body.TargetType, TargetID: body.TargetID, TaskKey: body.TaskKey, Note: body.Note,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) settleExternal(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	month, ok := decodeSettleMonth(w, r)
	if !ok {
		return
	}
	res, err := h.svc.SettleExternal(r.Context(), r.PathValue("teamId"), r.PathValue("externalId"), userID, month)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func decodeReverseBody(w http.ResponseWriter, r *http.Request) (month, reason string, ok bool) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Corpo da requisição inválido.")
		return "", "", false
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return "", "", true
	}
	var body struct {
		Month  string `json:"month"`
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Corpo da requisição inválido.")
		return "", "", false
	}
	return body.Month, body.Reason, true
}

func (h *Handler) reverse(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	month, reason, ok := decodeReverseBody(w, r)
	if !ok {
		return
	}
	res, err := h.svc.Reverse(r.Context(), r.PathValue("teamId"), r.PathValue("userId"), userID, month, reason)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) reverseExternal(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	month, reason, ok := decodeReverseBody(w, r)
	if !ok {
		return
	}
	res, err := h.svc.ReverseExternal(r.Context(), r.PathValue("teamId"), r.PathValue("externalId"), userID, month, reason)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
