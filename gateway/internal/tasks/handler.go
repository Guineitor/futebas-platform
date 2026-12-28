package tasks

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// Handler expõe as rotas HTTP de tasks. Espera requisições já autenticadas por AuthMiddleware.
type Handler struct {
	svc *Service
}

// NewHandler cria Handler com repositório injetado (Postgres via NewPgRepository ou fake).
func NewHandler(repo Repository) *Handler {
	return &Handler{svc: NewService(repo)}
}

// RegisterRoutes registra as 3 rotas de tasks em mux (montar em apiMux sob AuthMiddleware).
func RegisterRoutes(mux *http.ServeMux, h *Handler) {
	mux.HandleFunc("POST /api/teams/{teamId}/games/{gameId}/tasks", h.generateTasks)
	mux.HandleFunc("GET /api/teams/{teamId}/games/{gameId}/tasks", h.listTasks)
	mux.HandleFunc("PATCH /api/teams/{teamId}/tasks/{taskId}", h.patchTask)
}

// Routes devolve um http.Handler com as rotas de tasks (sem AuthMiddleware embutido).
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	RegisterRoutes(mux, h)
	return mux
}

func (h *Handler) generateTasks(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.Generate(r.Context(), r.PathValue("teamId"), r.PathValue("gameId"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) listTasks(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.List(r.Context(), r.PathValue("teamId"), r.PathValue("gameId"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) patchTask(w http.ResponseWriter, r *http.Request) {
	in, ok := decodePatchRequest(w, r)
	if !ok {
		return
	}
	task, err := h.svc.Patch(r.Context(), r.PathValue("teamId"), r.PathValue("taskId"), in)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func decodePatchRequest(w http.ResponseWriter, r *http.Request) (PatchInput, bool) {
	var raw map[string]json.RawMessage
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(&raw); err != nil || raw == nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Corpo da requisição inválido.")
		return PatchInput{}, false
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Corpo da requisição inválido.")
		return PatchInput{}, false
	}

	var in PatchInput
	if rawAssignee, ok := raw["assigneeId"]; ok {
		in.AssigneeSet = true
		if !bytes.Equal(bytes.TrimSpace(rawAssignee), []byte("null")) {
			var id string
			if err := json.Unmarshal(rawAssignee, &id); err != nil || !isUUID(id) {
				writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "assigneeId deve ser UUID ou null.")
				return PatchInput{}, false
			}
			in.AssigneeID = &id
		}
	}
	if rawStatus, ok := raw["status"]; ok {
		in.StatusSet = true
		if err := json.Unmarshal(rawStatus, &in.Status); err != nil || !validStatus(in.Status) {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "status deve ser open, done ou confirmed.")
			return PatchInput{}, false
		}
	}
	if err := validatePatchInput(in); err != nil {
		writeServiceError(w, err)
		return PatchInput{}, false
	}
	return in, true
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
