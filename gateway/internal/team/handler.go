package team

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"futebas/gateway/internal/auth"
)

// Handler expõe os casos de uso de team via net/http.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// RegisterRoutes registra as rotas de team em mux. O mux deve estar sob AuthMiddleware.
func RegisterRoutes(mux *http.ServeMux, h *Handler) {
	mux.HandleFunc("POST /api/teams", h.createTeam)
	mux.HandleFunc("GET /api/teams", h.listTeams)
	mux.HandleFunc("POST /api/teams/join", h.joinTeam)
	mux.HandleFunc("GET /api/teams/{teamId}", h.getTeam)
	mux.HandleFunc("PATCH /api/teams/{teamId}", h.updateTeamConfig)
	mux.HandleFunc("POST /api/teams/{teamId}/switch-frequency", h.switchFrequency)
	mux.HandleFunc("GET /api/teams/{teamId}/members", h.listMembers)
	mux.HandleFunc("PATCH /api/teams/{teamId}/members/{userId}/role", h.updateRole)
	mux.HandleFunc("PATCH /api/teams/{teamId}/ball-holder", h.setBallHolder)
	mux.HandleFunc("PUT /api/teams/{teamId}/ball-holders", h.setBallHolderFlag)
	mux.HandleFunc("GET /api/teams/{teamId}/externals", h.listExternals)
	mux.HandleFunc("POST /api/teams/{teamId}/externals", h.createExternal)
	mux.HandleFunc("DELETE /api/teams/{teamId}/externals/{externalId}", h.deleteExternal)
}

type createTeamRequest struct {
	Name                  string          `json:"name"`
	Kind                  string          `json:"kind"`
	Weekday               string          `json:"weekday"`
	Weekdays              []string        `json:"weekdays"`
	ScheduleSlots         []ScheduleSlot  `json:"scheduleSlots,omitempty"`
	StartTime             string          `json:"startTime"`
	VenueName             string          `json:"venueName"`
	RentAmountCents       *int64          `json:"rentAmountCents"`
	WelcomeText           string          `json:"welcomeText"`
	PaymentFrequency      string          `json:"paymentFrequency"`
	PaymentDueDay         *int            `json:"paymentDueDay"`
	Modality              string          `json:"modality"`
	MemberMonthlyFeeCents *int64          `json:"memberMonthlyFeeCents"`
	ExpectedMembers       *int            `json:"expectedMembers"`
	OriginTeamID          json.RawMessage `json:"originTeamId"`
	LockedAt              json.RawMessage `json:"lockedAt"`
	ValorAvulsoCents      int64           `json:"valorAvulsoCents"`
}

type setBallHolderRequest struct {
	UserID     *string `json:"userId"`
	ExternalID *string `json:"externalId"`
}

type joinTeamRequest struct {
	InviteCode string `json:"inviteCode"`
}

type updateRoleRequest struct {
	Role string `json:"role"`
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
	var be *Error
	if errors.As(err, &be) {
		writeError(w, be.Status, be.Code, be.Message)
		return
	}
	writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Erro interno do servidor.")
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Corpo da requisição inválido.")
		return false
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Corpo da requisição inválido.")
		return false
	}
	return true
}

func requestUserID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sessão inválida ou expirada.")
	}
	return id, ok
}

func (h *Handler) createTeam(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	var body createTeamRequest
	if !decodeBody(w, r, &body) {
		return
	}
	if body.RentAmountCents == nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "rentAmountCents é obrigatório.")
		return
	}
	if body.OriginTeamID != nil || body.LockedAt != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "originTeamId e lockedAt não são permitidos na criação.")
		return
	}
	t, err := h.svc.Create(r.Context(), userID, CreateTeamInput{
		Name: body.Name, Kind: body.Kind, Weekday: body.Weekday, Weekdays: body.Weekdays, ScheduleSlots: body.ScheduleSlots, StartTime: body.StartTime,
		VenueName: body.VenueName, RentAmountCents: *body.RentAmountCents, WelcomeText: body.WelcomeText,
		PaymentFrequency: body.PaymentFrequency, PaymentDueDay: body.PaymentDueDay,
		Modality: body.Modality, MemberMonthlyFeeCents: body.MemberMonthlyFeeCents, ExpectedMembers: body.ExpectedMembers,
		ValorAvulsoCents: body.ValorAvulsoCents,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (h *Handler) listTeams(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	teams, err := h.svc.ListByUser(r.Context(), userID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"teams": teams})
}

func (h *Handler) joinTeam(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	var body joinTeamRequest
	if !decodeBody(w, r, &body) {
		return
	}
	t, err := h.svc.Join(r.Context(), userID, body.InviteCode)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *Handler) getTeam(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	t, err := h.svc.GetForMember(r.Context(), r.PathValue("teamId"), userID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *Handler) listMembers(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	members, err := h.svc.ListMembers(r.Context(), r.PathValue("teamId"), userID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": members})
}

func (h *Handler) updateRole(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	var body updateRoleRequest
	if !decodeBody(w, r, &body) {
		return
	}
	m, err := h.svc.UpdateRole(r.Context(), userID, r.PathValue("teamId"), r.PathValue("userId"), body.Role)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (h *Handler) setBallHolder(w http.ResponseWriter, r *http.Request) {
	userID, ok := requestUserID(w, r)
	if !ok {
		return
	}
	var body setBallHolderRequest
	if !decodeBody(w, r, &body) {
		return
	}
	t, err := h.svc.SetBallHolder(r.Context(), r.PathValue("teamId"), userID, body.UserID, body.ExternalID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}
