package token

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	AccessTTL   = 15 * time.Minute
	RefreshTTL  = 7 * 24 * time.Hour
	TypeAccess  = "access"
	TypeRefresh = "refresh"
)

var ErrInvalidToken = errors.New("token inválido")

type Claims struct {
	Email string `json:"email,omitempty"`
	Name  string `json:"name,omitempty"`
	Type  string `json:"type"`
	jwt.RegisteredClaims
}

type Pair struct {
	AccessToken  string
	RefreshToken string
	RefreshJTI   string
	RefreshExp   time.Time
	ExpiresIn    int64
}

type Manager struct {
	secret   []byte
	issuer   string
	audience string
}

func NewManager(secret, issuer, audience string) (*Manager, error) {
	if len(secret) < 32 {
		return nil, errors.New("JWT_SECRET deve ter pelo menos 32 bytes")
	}
	if issuer == "" || audience == "" {
		return nil, errors.New("issuer e audience são obrigatórios")
	}
	return &Manager{secret: []byte(secret), issuer: issuer, audience: audience}, nil
}

func NewManagerFromEnv() (*Manager, error) {
	issuer := os.Getenv("JWT_ISSUER")
	if issuer == "" {
		issuer = "futebas-gateway"
	}
	audience := os.Getenv("JWT_AUDIENCE")
	if audience == "" {
		audience = "futebas-app"
	}
	return NewManager(os.Getenv("JWT_SECRET"), issuer, audience)
}

func newJTI() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (m *Manager) IssuePair(userID, email, name string) (Pair, error) {
	if userID == "" {
		return Pair{}, errors.New("userID é obrigatório")
	}
	now := time.Now()
	accessJTI, err := newJTI()
	if err != nil {
		return Pair{}, err
	}
	refreshJTI, err := newJTI()
	if err != nil {
		return Pair{}, err
	}
	refreshExp := now.Add(RefreshTTL)

	accessClaims := Claims{
		Email: email,
		Name:  name,
		Type:  TypeAccess,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			ID:        accessJTI,
			Issuer:    m.issuer,
			Audience:  jwt.ClaimStrings{m.audience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(AccessTTL)),
		},
	}
	refreshClaims := Claims{
		Type: TypeRefresh,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			ID:        refreshJTI,
			Issuer:    m.issuer,
			Audience:  jwt.ClaimStrings{m.audience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(refreshExp),
		},
	}

	accessToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims).SignedString(m.secret)
	if err != nil {
		return Pair{}, err
	}
	refreshToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims).SignedString(m.secret)
	if err != nil {
		return Pair{}, err
	}

	return Pair{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		RefreshJTI:   refreshJTI,
		RefreshExp:   refreshExp,
		ExpiresIn:    int64(AccessTTL / time.Second),
	}, nil
}

func (m *Manager) validate(raw, expectedType string) (*Claims, error) {
	tok, err := jwt.ParseWithClaims(raw, &Claims{}, func(*jwt.Token) (any, error) {
		return m.secret, nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(m.issuer), jwt.WithAudience(m.audience))
	if err != nil || tok == nil || !tok.Valid {
		return nil, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}
	claims, ok := tok.Claims.(*Claims)
	if !ok || claims.Type != expectedType {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

func (m *Manager) ValidateAccess(raw string) (*Claims, error) {
	return m.validate(raw, TypeAccess)
}

func (m *Manager) ValidateRefresh(raw string) (*Claims, error) {
	return m.validate(raw, TypeRefresh)
}
