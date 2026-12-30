package token

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestNewManager(t *testing.T) {
	if _, err := NewManager(strings.Repeat("a", 31), "iss", "aud"); err == nil {
		t.Fatal("esperava erro para secret de 31 bytes")
	}
	if _, err := NewManager(strings.Repeat("a", 32), "iss", "aud"); err != nil {
		t.Fatalf("secret de 32 bytes deveria ser aceito: %v", err)
	}
	if _, err := NewManager(strings.Repeat("a", 32), "", "aud"); err == nil {
		t.Fatal("esperava erro para issuer vazio")
	}
}

func TestNewManagerFromEnv(t *testing.T) {
	t.Setenv("JWT_SECRET", "")
	if _, err := NewManagerFromEnv(); err == nil {
		t.Fatal("esperava erro sem JWT_SECRET")
	}
	t.Setenv("JWT_SECRET", strings.Repeat("b", 32))
	t.Setenv("JWT_ISSUER", "")
	t.Setenv("JWT_AUDIENCE", "")
	m, err := NewManagerFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if m.issuer != "futebas-gateway" || m.audience != "futebas-app" {
		t.Fatalf("defaults incorretos: %q %q", m.issuer, m.audience)
	}
}

func TestIssueAndValidatePair(t *testing.T) {
	m, err := NewManager(strings.Repeat("s", 32), "futebas-gateway", "futebas-app")
	if err != nil {
		t.Fatal(err)
	}
	pair, err := m.IssuePair("user-uuid", "ana@example.com", "Ana")
	if err != nil {
		t.Fatal(err)
	}
	if AccessTTL != time.Hour || pair.ExpiresIn != 3600 {
		t.Fatalf("AccessTTL = %v, ExpiresIn = %d", AccessTTL, pair.ExpiresIn)
	}
	ac, err := m.ValidateAccess(pair.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if ac.Subject != "user-uuid" || ac.Email != "ana@example.com" || ac.Name != "Ana" || ac.Type != TypeAccess {
		t.Fatalf("claims access inesperados: %+v", ac)
	}
	if got := ac.ExpiresAt.Time.Sub(ac.IssuedAt.Time); got != time.Hour {
		t.Fatalf("exp - iat do access = %v, esperado 1h", got)
	}
	rc, err := m.ValidateRefresh(pair.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if got := rc.ExpiresAt.Time.Sub(rc.IssuedAt.Time); got != 7*24*time.Hour {
		t.Fatalf("exp - iat do refresh = %v, esperado 7 dias", got)
	}
	if rc.Type != TypeRefresh || rc.ID != pair.RefreshJTI || rc.Email != "" {
		t.Fatalf("claims refresh inesperados: %+v", rc)
	}
	diff := rc.ExpiresAt.Time.Sub(pair.RefreshExp)
	if diff < -time.Second || diff > time.Second {
		t.Fatalf("exp do refresh difere de pair.RefreshExp: %v", diff)
	}
	if ac.ID == rc.ID {
		t.Fatal("jti do access deve ser diferente do refresh")
	}
	if _, err := m.ValidateAccess(pair.RefreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("refresh como access deveria falhar com ErrInvalidToken: %v", err)
	}
	if _, err := m.ValidateRefresh(pair.AccessToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("access como refresh deveria falhar com ErrInvalidToken: %v", err)
	}
}

func TestValidationFailures(t *testing.T) {
	m, _ := NewManager(strings.Repeat("s", 32), "futebas-gateway", "futebas-app")
	other, _ := NewManager(strings.Repeat("x", 32), "futebas-gateway", "futebas-app")
	pair, _ := other.IssuePair("u1", "", "")
	if _, err := m.ValidateAccess(pair.AccessToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatal("token com outro secret deveria falhar")
	}

	sign := func(claims Claims, method jwt.SigningMethod, key any) string {
		tok := jwt.NewWithClaims(method, claims)
		s, err := tok.SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	base := func() Claims {
		return Claims{
			Type: TypeAccess,
			RegisteredClaims: jwt.RegisteredClaims{
				Subject:   "u1",
				ID:        "jti-1",
				Issuer:    "futebas-gateway",
				Audience:  jwt.ClaimStrings{"futebas-app"},
				ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
			},
		}
	}
	c := base()
	c.Issuer = "outro"
	if _, err := m.ValidateAccess(sign(c, jwt.SigningMethodHS256, m.secret)); !errors.Is(err, ErrInvalidToken) {
		t.Fatal("issuer errado deveria falhar")
	}
	c = base()
	c.Audience = jwt.ClaimStrings{"outro"}
	if _, err := m.ValidateAccess(sign(c, jwt.SigningMethodHS256, m.secret)); !errors.Is(err, ErrInvalidToken) {
		t.Fatal("audience errada deveria falhar")
	}
	c = base()
	c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Hour))
	if _, err := m.ValidateAccess(sign(c, jwt.SigningMethodHS256, m.secret)); !errors.Is(err, ErrInvalidToken) {
		t.Fatal("token expirado deveria falhar")
	}
	if _, err := m.ValidateAccess(sign(base(), jwt.SigningMethodHS512, m.secret)); !errors.Is(err, ErrInvalidToken) {
		t.Fatal("HS512 deveria ser rejeitado")
	}
}

func TestValidateAccessOneHourWindow(t *testing.T) {
	m, _ := NewManager(strings.Repeat("s", 32), "futebas-gateway", "futebas-app")
	signAt := func(age time.Duration) string {
		iat := time.Now().Add(-age)
		tok := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
			Type: TypeAccess,
			RegisteredClaims: jwt.RegisteredClaims{
				Subject:   "u1",
				ID:        "jti-ttl",
				Issuer:    "futebas-gateway",
				Audience:  jwt.ClaimStrings{"futebas-app"},
				IssuedAt:  jwt.NewNumericDate(iat),
				ExpiresAt: jwt.NewNumericDate(iat.Add(AccessTTL)),
			},
		})
		s, err := tok.SignedString(m.secret)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if _, err := m.ValidateAccess(signAt(59*time.Minute + 59*time.Second)); err != nil {
		t.Fatalf("access com 59min59s deveria ser aceito: %v", err)
	}
	if _, err := m.ValidateAccess(signAt(time.Hour + time.Second)); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("access expirado deveria falhar com ErrInvalidToken: %v", err)
	}
}
