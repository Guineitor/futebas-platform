package auth

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"futebas/gateway/internal/token"
)

const (
	ProviderGoogle = "google"
	ProviderApple  = "apple"
	ProviderEmail  = "email"

	defaultGoogleJWKSURL = "https://www.googleapis.com/oauth2/v3/certs"
	defaultAppleJWKSURL  = "https://appleid.apple.com/auth/keys"
)

var errEmailExists = errors.New("email já cadastrado")

type AuthError struct {
	Code    string
	Message string
}

func (e *AuthError) Error() string { return e.Code + ": " + e.Message }

func authErr(code, msg string) *AuthError { return &AuthError{Code: code, Message: msg} }

type User struct {
	ID           string
	Email        string
	Name         string
	AvatarURL    string
	PasswordHash *string
	Provider     string
	ProviderID   string
}

type AuthResult struct {
	Pair token.Pair
	User *User
}

type Repository interface {
	FindByEmail(ctx context.Context, email string) (*User, error)
	FindByID(ctx context.Context, id string) (*User, error)
	FindByProviderID(ctx context.Context, provider, providerID string) (*User, error)
	CreateUser(ctx context.Context, u *User) (*User, error)
	InsertRefresh(ctx context.Context, jti, userID string, expiresAt time.Time) error
	ConsumeRefresh(ctx context.Context, jti string, now time.Time) (string, bool, error)
	RevokeRefresh(ctx context.Context, jti string) error
}

type PgRepository struct {
	pool *pgxpool.Pool
}

func NewPgRepository(pool *pgxpool.Pool) *PgRepository { return &PgRepository{pool: pool} }

const userColumns = "id, email, name, avatar_url, password_hash, provider, provider_id"

func scanUser(row pgx.Row) (*User, error) {
	var u User
	var passwordHash, providerID *string
	if err := row.Scan(&u.ID, &u.Email, &u.Name, &u.AvatarURL, &passwordHash, &u.Provider, &providerID); err != nil {
		return nil, err
	}
	u.PasswordHash = passwordHash
	if providerID != nil {
		u.ProviderID = *providerID
	}
	return &u, nil
}

func (r *PgRepository) findOne(ctx context.Context, query string, args ...any) (*User, error) {
	u, err := scanUser(r.pool.QueryRow(ctx, query, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return u, err
}

func (r *PgRepository) FindByEmail(ctx context.Context, email string) (*User, error) {
	return r.findOne(ctx, "SELECT "+userColumns+" FROM users WHERE email = $1", email)
}

func (r *PgRepository) FindByID(ctx context.Context, id string) (*User, error) {
	return r.findOne(ctx, "SELECT "+userColumns+" FROM users WHERE id = $1", id)
}

func (r *PgRepository) FindByProviderID(ctx context.Context, provider, providerID string) (*User, error) {
	return r.findOne(ctx, "SELECT "+userColumns+" FROM users WHERE provider = $1 AND provider_id = $2", provider, providerID)
}

func (r *PgRepository) CreateUser(ctx context.Context, u *User) (*User, error) {
	var providerID *string
	if u.ProviderID != "" {
		providerID = &u.ProviderID
	}
	out, err := scanUser(r.pool.QueryRow(ctx,
		`INSERT INTO users (email, name, avatar_url, password_hash, provider, provider_id)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING `+userColumns,
		u.Email, u.Name, u.AvatarURL, u.PasswordHash, u.Provider, providerID))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, errEmailExists
		}
		return nil, err
	}
	return out, nil
}

func (r *PgRepository) InsertRefresh(ctx context.Context, jti, userID string, expiresAt time.Time) error {
	_, err := r.pool.Exec(ctx,
		"INSERT INTO refresh_tokens (jti, user_id, expires_at) VALUES ($1, $2, $3)",
		jti, userID, expiresAt)
	return err
}

func (r *PgRepository) ConsumeRefresh(ctx context.Context, jti string, now time.Time) (string, bool, error) {
	var userID string
	err := r.pool.QueryRow(ctx,
		`UPDATE refresh_tokens SET revoked_at = now()
		 WHERE jti = $1 AND revoked_at IS NULL AND expires_at > $2
		 RETURNING user_id`, jti, now).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return userID, err == nil, err
}

func (r *PgRepository) RevokeRefresh(ctx context.Context, jti string) error {
	_, err := r.pool.Exec(ctx,
		"UPDATE refresh_tokens SET revoked_at = now() WHERE jti = $1 AND revoked_at IS NULL", jti)
	return err
}

type OAuthConfig struct {
	GoogleClientID string
	AppleClientID  string
	GoogleJWKSURL  string
	AppleJWKSURL   string
}

type Service struct {
	repo   Repository
	tokens *token.Manager
	cfg    OAuthConfig
	google *oauthVerifier
	apple  *oauthVerifier
}

func NewService(repo Repository, tokens *token.Manager, cfg OAuthConfig) (*Service, error) {
	if cfg.GoogleJWKSURL == "" {
		cfg.GoogleJWKSURL = defaultGoogleJWKSURL
	}
	if cfg.AppleJWKSURL == "" {
		cfg.AppleJWKSURL = defaultAppleJWKSURL
	}
	s := &Service{repo: repo, tokens: tokens, cfg: cfg}
	if cfg.GoogleClientID != "" {
		v, err := newOAuthVerifier(cfg.GoogleJWKSURL, cfg.GoogleClientID, []string{"accounts.google.com", "https://accounts.google.com"})
		if err != nil {
			return nil, err
		}
		s.google = v
	}
	if cfg.AppleClientID != "" {
		v, err := newOAuthVerifier(cfg.AppleJWKSURL, cfg.AppleClientID, []string{"https://appleid.apple.com"})
		if err != nil {
			return nil, err
		}
		s.apple = v
	}
	return s, nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func (s *Service) issueFor(ctx context.Context, u *User) (*AuthResult, error) {
	pair, err := s.tokens.IssuePair(u.ID, u.Email, u.Name)
	if err != nil {
		return nil, err
	}
	if err := s.repo.InsertRefresh(ctx, pair.RefreshJTI, u.ID, pair.RefreshExp); err != nil {
		return nil, err
	}
	return &AuthResult{Pair: pair, User: u}, nil
}

func (s *Service) Register(ctx context.Context, email, password, name string) (*AuthResult, error) {
	email = normalizeEmail(email)
	if email == "" {
		return nil, authErr("VALIDATION_ERROR", "E-mail é obrigatório.")
	}
	if len(password) < 8 {
		return nil, authErr("WEAK_PASSWORD", "A senha deve ter pelo menos 8 caracteres.")
	}
	name = strings.TrimSpace(name)
	if name != "" {
		if n := utf8.RuneCountInString(name); n < 2 || n > 80 {
			return nil, authErr("VALIDATION_ERROR", "O nome deve ter entre 2 e 80 caracteres.")
		}
	} else {
		name = strings.Split(email, "@")[0]
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	hashStr := string(hash)
	u, err := s.repo.CreateUser(ctx, &User{
		Email:        email,
		Name:         name,
		PasswordHash: &hashStr,
		Provider:     ProviderEmail,
	})
	if errors.Is(err, errEmailExists) {
		return nil, authErr("EMAIL_EXISTS", "Este e-mail já está cadastrado.")
	}
	if err != nil {
		return nil, err
	}
	return s.issueFor(ctx, u)
}

func (s *Service) LoginEmail(ctx context.Context, email, password string) (*AuthResult, error) {
	email = normalizeEmail(email)
	u, err := s.repo.FindByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if u == nil || u.PasswordHash == nil {
		return nil, authErr("INVALID_CREDENTIALS", "E-mail ou senha inválidos.")
	}
	if bcrypt.CompareHashAndPassword([]byte(*u.PasswordHash), []byte(password)) != nil {
		return nil, authErr("INVALID_CREDENTIALS", "E-mail ou senha inválidos.")
	}
	return s.issueFor(ctx, u)
}

func (s *Service) LoginOAuth(ctx context.Context, provider, subject, email, name, avatarURL, bodyName string) (*AuthResult, error) {
	if subject == "" {
		return nil, authErr("INVALID_PROVIDER_TOKEN", "Token do provedor inválido.")
	}
	u, err := s.repo.FindByProviderID(ctx, provider, subject)
	if err != nil {
		return nil, err
	}
	if u != nil {
		return s.issueFor(ctx, u)
	}
	email = normalizeEmail(email)
	if email == "" {
		email = subject + "@privaterelay.local"
	}
	if name == "" {
		name = bodyName
	}
	if name == "" {
		name = strings.Split(email, "@")[0]
	}
	u, err = s.repo.CreateUser(ctx, &User{
		Email:      email,
		Name:       name,
		AvatarURL:  avatarURL,
		Provider:   provider,
		ProviderID: subject,
	})
	if errors.Is(err, errEmailExists) {
		return nil, authErr("EMAIL_EXISTS", "Este e-mail já está cadastrado.")
	}
	if err != nil {
		return nil, err
	}
	return s.issueFor(ctx, u)
}

func (s *Service) AuthenticateOAuth(ctx context.Context, provider, idToken, bodyName string) (*AuthResult, error) {
	var v *oauthVerifier
	switch provider {
	case ProviderGoogle:
		if s.cfg.GoogleClientID == "" {
			return nil, authErr("AUTH_PROVIDER_DISABLED", "Login com Google indisponível no momento.")
		}
		v = s.google
	case ProviderApple:
		if s.cfg.AppleClientID == "" {
			return nil, authErr("AUTH_PROVIDER_DISABLED", "Login com Apple indisponível no momento.")
		}
		v = s.apple
	default:
		return nil, authErr("VALIDATION_ERROR", "Provedor inválido.")
	}
	subject, email, name, picture, err := v.Verify(ctx, idToken)
	if err != nil {
		return nil, authErr("INVALID_PROVIDER_TOKEN", "Não foi possível validar o token do provedor.")
	}
	return s.LoginOAuth(ctx, provider, subject, email, name, picture, bodyName)
}

func (s *Service) Refresh(ctx context.Context, refreshToken string) (*AuthResult, error) {
	invalid := authErr("INVALID_REFRESH_TOKEN", "Sessão expirada. Faça login novamente.")
	claims, err := s.tokens.ValidateRefresh(refreshToken)
	if err != nil {
		return nil, invalid
	}
	userID, ok, err := s.repo.ConsumeRefresh(ctx, claims.ID, time.Now())
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, invalid
	}
	u, err := s.repo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, invalid
	}
	return s.issueFor(ctx, u)
}

func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	claims, err := s.tokens.ValidateRefresh(refreshToken)
	if err != nil {
		return nil
	}
	return s.repo.RevokeRefresh(ctx, claims.ID)
}

func (s *Service) GetUser(ctx context.Context, id string) (*User, error) {
	u, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, authErr("UNAUTHORIZED", "Sessão inválida ou expirada.")
	}
	return u, nil
}

type oauthVerifier struct {
	keyfunc  keyfunc.Keyfunc
	clientID string
	issuers  map[string]bool
}

type oauthClaims struct {
	Email   string `json:"email"`
	Name    string `json:"name"`
	Picture string `json:"picture"`
	jwt.RegisteredClaims
}

func newOAuthVerifier(jwksURL, clientID string, issuers []string) (*oauthVerifier, error) {
	kf, err := keyfunc.NewDefault([]string{jwksURL})
	if err != nil {
		return nil, err
	}
	allowed := make(map[string]bool, len(issuers))
	for _, iss := range issuers {
		allowed[iss] = true
	}
	return &oauthVerifier{keyfunc: kf, clientID: clientID, issuers: allowed}, nil
}

func (v *oauthVerifier) Verify(_ context.Context, raw string) (subject, email, name, picture string, err error) {
	claims := &oauthClaims{}
	tok, err := jwt.ParseWithClaims(raw, claims, v.keyfunc.Keyfunc,
		jwt.WithValidMethods([]string{"RS256"}),
		jwt.WithAudience(v.clientID))
	if err != nil || tok == nil || !tok.Valid {
		return "", "", "", "", errors.New("id token inválido")
	}
	if !v.issuers[claims.Issuer] || claims.Subject == "" {
		return "", "", "", "", errors.New("issuer ou subject inválido")
	}
	return claims.Subject, claims.Email, claims.Name, claims.Picture, nil
}
