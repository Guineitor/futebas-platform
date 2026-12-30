package auth

import (
	"encoding/json"
	"net/http"

	"futebas/gateway/internal/token"
)

type Handler struct {
	svc           *Service
	tokens        *token.Manager
	allowedOrigin string
}

func NewHandler(svc *Service, tokens *token.Manager, allowedOrigin string) *Handler {
	return &Handler{svc: svc, tokens: tokens, allowedOrigin: allowedOrigin}
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/google", h.handleOAuth(ProviderGoogle))
	mux.HandleFunc("POST /auth/apple", h.handleOAuth(ProviderApple))
	mux.HandleFunc("POST /auth/email/register", h.handleRegister)
	mux.HandleFunc("POST /auth/email/login", h.handleLoginEmail)
	mux.HandleFunc("POST /auth/refresh", h.handleRefresh)
	mux.HandleFunc("POST /auth/logout", h.handleLogout)
	mux.Handle("GET /auth/me", h.AuthMiddleware(http.HandlerFunc(h.handleMe)))

	if h.allowedOrigin == "" {
		return mux
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", h.allowedOrigin)
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func statusForCode(code string) int {
	switch code {
	case "EMAIL_EXISTS":
		return http.StatusConflict
	case "INVALID_CREDENTIALS", "INVALID_REFRESH_TOKEN", "UNAUTHORIZED":
		return http.StatusUnauthorized
	case "AUTH_PROVIDER_DISABLED":
		return http.StatusServiceUnavailable
	default:
		return http.StatusBadRequest
	}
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
	if ae, ok := err.(*AuthError); ok {
		writeError(w, statusForCode(ae.Code), ae.Code, ae.Message)
		return
	}
	writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Erro interno do servidor.")
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Corpo da requisição inválido.")
		return false
	}
	return true
}

type userResponse struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatarUrl"`
	Provider  string `json:"provider"`
}

func toUserResponse(u *User) userResponse {
	return userResponse{ID: u.ID, Email: u.Email, Name: u.Name, AvatarURL: u.AvatarURL, Provider: u.Provider}
}

func writeAuthResult(w http.ResponseWriter, res *AuthResult) {
	writeJSON(w, http.StatusOK, map[string]any{
		"accessToken":  res.Pair.AccessToken,
		"refreshToken": res.Pair.RefreshToken,
		"expiresIn":    res.Pair.ExpiresIn,
		"user":         toUserResponse(res.User),
	})
}

func (h *Handler) handleOAuth(provider string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			IDToken string `json:"idToken"`
			Token   string `json:"token"`
			Name    string `json:"name"`
		}
		if !decodeBody(w, r, &body) {
			return
		}
		idToken := body.IDToken
		if idToken == "" {
			idToken = body.Token
		}
		res, err := h.svc.AuthenticateOAuth(r.Context(), provider, idToken, body.Name)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeAuthResult(w, res)
	}
}

func (h *Handler) handleRegister(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Name     string `json:"name"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if normalizeEmail(body.Email) == "" || body.Password == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "E-mail e senha são obrigatórios.")
		return
	}
	res, err := h.svc.Register(r.Context(), body.Email, body.Password, body.Name)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeAuthResult(w, res)
}

func (h *Handler) handleLoginEmail(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if normalizeEmail(body.Email) == "" || body.Password == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "E-mail e senha são obrigatórios.")
		return
	}
	res, err := h.svc.LoginEmail(r.Context(), body.Email, body.Password)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeAuthResult(w, res)
}

func (h *Handler) handleRefresh(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RefreshToken string `json:"refreshToken"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if body.RefreshToken == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "refreshToken é obrigatório.")
		return
	}
	res, err := h.svc.Refresh(r.Context(), body.RefreshToken)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeAuthResult(w, res)
}

func (h *Handler) handleLogout(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RefreshToken string `json:"refreshToken"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	_ = h.svc.Logout(r.Context(), body.RefreshToken)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleMe(w http.ResponseWriter, r *http.Request) {
	userID, ok := UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sessão inválida ou expirada.")
		return
	}
	u, err := h.svc.GetUser(r.Context(), userID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": toUserResponse(u)})
}
