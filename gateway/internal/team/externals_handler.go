package team

import (
	"net/http"
)

type createExternalRequest struct {
	Nickname string `json:"nickname"`
}

type externalsResponse struct {
	Externals []ExternalParticipant `json:"externals"`
}

func (h *Handler) listExternals(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	externals, err := h.svc.ListExternals(r.Context(), r.PathValue("teamId"), userID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if externals == nil {
		externals = make([]ExternalParticipant, 0)
	}
	writeJSON(w, http.StatusOK, externalsResponse{Externals: externals})
}

func (h *Handler) createExternal(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	var body createExternalRequest
	if !decodeBody(w, r, &body) {
		return
	}
	external, err := h.svc.CreateExternal(r.Context(), r.PathValue("teamId"), userID, body.Nickname)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, external)
}

func (h *Handler) deleteExternal(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	err := h.svc.DeleteExternal(r.Context(), r.PathValue("teamId"), r.PathValue("externalId"), userID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
