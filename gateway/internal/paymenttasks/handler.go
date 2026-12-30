package paymenttasks

import (
	"encoding/json"
	"io"
	"net/http"

	"futebas/gateway/internal/auth"
)

type Handler struct {
	svc *Service
}

func NewHandler(repo Repository) *Handler {
	return &Handler{svc: NewService(repo)}
}

func RegisterRoutes(mux *http.ServeMux, h *Handler) {
	mux.HandleFunc("GET /api/teams/{teamId}/payment-tasks", h.list)
	mux.HandleFunc("POST /api/teams/{teamId}/payment-tasks", h.create)
	mux.HandleFunc("DELETE /api/teams/{teamId}/payment-tasks/{paymentTaskId}", h.delete)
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

func writeServiceError(w http.ResponseWriter, e *Error) {
	writeError(w, e.Status, e.Code, e.Message)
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
	q := r.URL.Query()
	items, serr := h.svc.List(r.Context(), r.PathValue("teamId"), userID, q.Get("month"), q.Get("gameId"))
	if serr != nil {
		writeServiceError(w, serr)
		return
	}
	writeJSON(w, http.StatusOK, PaymentTasksResponse{Items: items})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	var req CreatePaymentTaskRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Corpo da requisição inválido.")
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Corpo da requisição inválido.")
		return
	}
	item, serr := h.svc.Create(r.Context(), r.PathValue("teamId"), userID, req)
	if serr != nil {
		writeServiceError(w, serr)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	serr := h.svc.Delete(r.Context(), r.PathValue("teamId"), userID, r.PathValue("paymentTaskId"))
	if serr != nil {
		writeServiceError(w, serr)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
