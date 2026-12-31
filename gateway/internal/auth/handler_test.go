package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"futebas/gateway/internal/token"
)

type fakeRefresh struct {
	userID    string
	expiresAt time.Time
	revoked   bool
}

type fakeRepo struct {
	mu       sync.Mutex
	users    map[string]*User
	refreshe map[string]fakeRefresh
	nextID   int
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{users: make(map[string]*User), refreshe: make(map[string]fakeRefresh)}
}

func (r *fakeRepo) FindByEmail(_ context.Context, email string) (*User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, u := range r.users {
		if u.Email == email {
			cp := *u
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *fakeRepo) FindByID(_ context.Context, id string) (*User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u := r.users[id]
	if u == nil {
		return nil, nil
	}
	cp := *u
	return &cp, nil
}

func (r *fakeRepo) FindByProviderID(_ context.Context, provider, providerID string) (*User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, u := range r.users {
		if u.Provider == provider && u.ProviderID == providerID && providerID != "" {
			cp := *u
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *fakeRepo) CreateUser(_ context.Context, u *User) (*User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.users {
		if existing.Email == u.Email {
			return nil, errEmailExists
		}
	}
	r.nextID++
	cp := *u
	cp.ID = fmt.Sprintf("user-%d", r.nextID)
	r.users[cp.ID] = &cp
	out := cp
	return &out, nil
}

func (r *fakeRepo) InsertRefresh(_ context.Context, jti, userID string, expiresAt time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.refreshe[jti] = fakeRefresh{userID: userID, expiresAt: expiresAt}
	return nil
}

func (r *fakeRepo) ConsumeRefresh(_ context.Context, jti string, now time.Time) (string, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rt, ok := r.refreshe[jti]
	if !ok || rt.revoked || !rt.expiresAt.After(now) {
		return "", false, nil
	}
	rt.revoked = true
	r.refreshe[jti] = rt
	return rt.userID, true, nil
}

func (r *fakeRepo) RevokeRefresh(_ context.Context, jti string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	rt, ok := r.refreshe[jti]
	if ok && !rt.revoked {
		rt.revoked = true
		r.refreshe[jti] = rt
	}
	return nil
}

const testJWTSecret = "12345678901234567890123456789012"

func newTestManager(t *testing.T) *token.Manager {
	t.Helper()
	m, err := token.NewManager(testJWTSecret, "futebas-gateway", "futebas-app")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func newTestHandler(t *testing.T, cfg OAuthConfig, origin string) http.Handler {
	t.Helper()
	tokens := newTestManager(t)
	svc, err := NewService(newFakeRepo(), tokens, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return NewHandler(svc, tokens, origin).Routes()
}

type authResp struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	ExpiresIn    int64  `json:"expiresIn"`
	User         struct {
		ID        string `json:"id"`
		Email     string `json:"email"`
		Name      string `json:"name"`
		AvatarURL string `json:"avatarUrl"`
		Provider  string `json:"provider"`
	} `json:"user"`
}

func doRequest(h http.Handler, method, path, bearer string, body []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeAuthResp(t *testing.T, rec *httptest.ResponseRecorder) authResp {
	t.Helper()
	var out authResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("resposta JSON inválida (%d): %s (%v)", rec.Code, rec.Body.String(), err)
	}
	return out
}

func decodeErrorCode(t *testing.T, rec *httptest.ResponseRecorder) (string, string) {
	t.Helper()
	var out struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("erro não é JSON (%d): %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q", ct)
	}
	return out.Error.Code, out.Error.Message
}

func TestFullEmailFlow(t *testing.T) {
	h := newTestHandler(t, OAuthConfig{}, "")

	rec := doRequest(h, "POST", "/auth/email/register", "", []byte(`{"email":" Ana@Example.com ","password":"senha12345"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("register status = %d, body = %s", rec.Code, rec.Body.String())
	}
	reg := decodeAuthResp(t, rec)
	if reg.ExpiresIn != 3600 || reg.User.Provider != "email" || reg.User.Email != "ana@example.com" {
		t.Fatalf("register resposta inesperada: %+v", reg)
	}

	me := doRequest(h, "GET", "/auth/me", reg.AccessToken, nil)
	if me.Code != http.StatusOK {
		t.Fatalf("me status = %d, body = %s", me.Code, me.Body.String())
	}
	var meBody struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if err := json.Unmarshal(me.Body.Bytes(), &meBody); err != nil || meBody.User.ID != reg.User.ID {
		t.Fatalf("me inesperado: %s", me.Body.String())
	}
	meNoAuth := doRequest(h, "GET", "/auth/me", "", nil)
	if meNoAuth.Code != http.StatusUnauthorized {
		t.Fatalf("me sem Bearer deveria dar 401, veio %d", meNoAuth.Code)
	}
	if code, _ := decodeErrorCode(t, meNoAuth); code != "UNAUTHORIZED" {
		t.Fatalf("code = %s", code)
	}

	login := doRequest(h, "POST", "/auth/email/login", "", []byte(`{"email":"ana@example.com","password":"senha12345"}`))
	if login.Code != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", login.Code, login.Body.String())
	}
	logged := decodeAuthResp(t, login)

	ref := doRequest(h, "POST", "/auth/refresh", "", []byte(fmt.Sprintf(`{"refreshToken":%q}`, logged.RefreshToken)))
	if ref.Code != http.StatusOK {
		t.Fatalf("refresh status = %d, body = %s", ref.Code, ref.Body.String())
	}
	refreshed := decodeAuthResp(t, ref)
	if refreshed.RefreshToken == logged.RefreshToken || refreshed.AccessToken == "" {
		t.Fatal("refresh deveria emitir novo par")
	}

	reuse := doRequest(h, "POST", "/auth/refresh", "", []byte(fmt.Sprintf(`{"refreshToken":%q}`, logged.RefreshToken)))
	if reuse.Code != http.StatusUnauthorized {
		t.Fatalf("reuso de refresh antigo deveria dar 401, veio %d", reuse.Code)
	}
	if code, _ := decodeErrorCode(t, reuse); code != "INVALID_REFRESH_TOKEN" {
		t.Fatalf("reuso code = %s", code)
	}

	out := doRequest(h, "POST", "/auth/logout", "", []byte(fmt.Sprintf(`{"refreshToken":%q}`, refreshed.RefreshToken)))
	if out.Code != http.StatusNoContent || out.Body.Len() != 0 {
		t.Fatalf("logout status = %d, body len = %d", out.Code, out.Body.Len())
	}
	afterLogout := doRequest(h, "POST", "/auth/refresh", "", []byte(fmt.Sprintf(`{"refreshToken":%q}`, refreshed.RefreshToken)))
	if afterLogout.Code != http.StatusUnauthorized {
		t.Fatalf("refresh após logout deveria dar 401, veio %d", afterLogout.Code)
	}

	badOut := doRequest(h, "POST", "/auth/logout", "", []byte(`{invalid`))
	if badOut.Code != http.StatusBadRequest {
		t.Fatalf("logout com JSON inválido deveria dar 400, veio %d", badOut.Code)
	}
	invOut := doRequest(h, "POST", "/auth/logout", "", []byte(`{"refreshToken":"token-invalido"}`))
	if invOut.Code != http.StatusNoContent {
		t.Fatalf("logout idempotente com token inválido deveria dar 204, veio %d", invOut.Code)
	}
}

func TestAuthErrorRules(t *testing.T) {
	h := newTestHandler(t, OAuthConfig{}, "")

	weak := doRequest(h, "POST", "/auth/email/register", "", []byte(`{"email":"a@b.com","password":"1234567"}`))
	if weak.Code != http.StatusBadRequest {
		t.Fatalf("weak status = %d", weak.Code)
	}
	if code, _ := decodeErrorCode(t, weak); code != "WEAK_PASSWORD" {
		t.Fatalf("weak code = %s", code)
	}

	if rec := doRequest(h, "POST", "/auth/email/register", "", []byte(`{"email":"dup@b.com","password":"12345678"}`)); rec.Code != http.StatusOK {
		t.Fatalf("primeiro registro falhou: %s", rec.Body.String())
	}
	dup := doRequest(h, "POST", "/auth/email/register", "", []byte(`{"email":"DUP@b.com","password":"12345678"}`))
	if dup.Code != http.StatusConflict {
		t.Fatalf("duplicado status = %d", dup.Code)
	}
	if code, _ := decodeErrorCode(t, dup); code != "EMAIL_EXISTS" {
		t.Fatalf("duplicado code = %s", code)
	}

	badJSON := doRequest(h, "POST", "/auth/email/register", "", []byte(`{`))
	if badJSON.Code != http.StatusBadRequest {
		t.Fatalf("JSON malformado status = %d", badJSON.Code)
	}
	if code, _ := decodeErrorCode(t, badJSON); code != "VALIDATION_ERROR" {
		t.Fatalf("JSON malformado code = %s", code)
	}

	wrongPass := doRequest(h, "POST", "/auth/email/login", "", []byte(`{"email":"dup@b.com","password":"errada999"}`))
	if wrongPass.Code != http.StatusUnauthorized {
		t.Fatalf("senha errada status = %d", wrongPass.Code)
	}
	wCode, wMsg := decodeErrorCode(t, wrongPass)

	googleIDToken := newJWKSFixture(t)
	hOAuth := newTestHandler(t, OAuthConfig{
		GoogleClientID: "google-client",
		GoogleJWKSURL:  googleIDToken.server.URL,
	}, "")

	oauthReg := doRequest(hOAuth, "POST", "/auth/google", "", []byte(fmt.Sprintf(`{"idToken":%q}`, googleIDToken.token("google-sub-1", "oauth@b.com", "google-client", "https://accounts.google.com"))))
	if oauthReg.Code != http.StatusOK {
		t.Fatalf("oauth register status = %d, body = %s", oauthReg.Code, oauthReg.Body.String())
	}
	oauthUser := decodeAuthResp(t, oauthReg)
	if oauthUser.User.Provider != "google" {
		t.Fatalf("provider esperado google, veio %s", oauthUser.User.Provider)
	}

	loginGoogleEmail := doRequest(hOAuth, "POST", "/auth/email/login", "", []byte(`{"email":"oauth@b.com","password":"qualquer123"}`))
	if loginGoogleEmail.Code != http.StatusUnauthorized {
		t.Fatalf("login em conta Google deveria dar 401, veio %d", loginGoogleEmail.Code)
	}
	gCode, gMsg := decodeErrorCode(t, loginGoogleEmail)
	if gCode != wCode || gMsg != wMsg {
		t.Fatalf("mensagens diferentes: (%q,%q) vs (%q,%q)", wCode, wMsg, gCode, gMsg)
	}

	loginGoogleWrongPass := doRequest(hOAuth, "POST", "/auth/email/login", "", []byte(`{"email":"oauth@b.com","password":"outrasenha"}`))
	if loginGoogleWrongPass.Code != http.StatusUnauthorized {
		t.Fatalf("senha qualquer em conta Google deveria dar 401")
	}

	disabled := doRequest(h, "POST", "/auth/google", "", []byte(`{"idToken":"qualquer"}`))
	if disabled.Code != http.StatusServiceUnavailable {
		t.Fatalf("google desabilitado status = %d", disabled.Code)
	}
	if code, _ := decodeErrorCode(t, disabled); code != "AUTH_PROVIDER_DISABLED" {
		t.Fatalf("google desabilitado code = %s", code)
	}
	appleDisabled := doRequest(h, "POST", "/auth/apple", "", []byte(`{"idToken":"qualquer"}`))
	if appleDisabled.Code != http.StatusServiceUnavailable {
		t.Fatalf("apple desabilitado status = %d", appleDisabled.Code)
	}
	if code, _ := decodeErrorCode(t, appleDisabled); code != "AUTH_PROVIDER_DISABLED" {
		t.Fatalf("apple desabilitado code = %s", code)
	}

	oauthLoginAgain := doRequest(hOAuth, "POST", "/auth/google", "", []byte(fmt.Sprintf(`{"idToken":%q}`, googleIDToken.token("google-sub-1", "oauth@b.com", "google-client", "accounts.google.com"))))
	if oauthLoginAgain.Code != http.StatusOK {
		t.Fatalf("oauth login recorrente falhou: %s", oauthLoginAgain.Body.String())
	}
	againUser := decodeAuthResp(t, oauthLoginAgain)
	if againUser.User.ID != oauthUser.User.ID {
		t.Fatalf("usuário OAuth recorrente deveria manter ID: %s != %s", againUser.User.ID, oauthUser.User.ID)
	}
}

func TestRegisterName(t *testing.T) {
	h := newTestHandler(t, OAuthConfig{}, "")

	rec := doRequest(h, "POST", "/auth/email/register", "", []byte(`{"email":"gui@example.com","password":"senha12345","name":"  Guilherme Teste  "}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("register com name status = %d, body = %s", rec.Code, rec.Body.String())
	}
	reg := decodeAuthResp(t, rec)
	if reg.User.Name != "Guilherme Teste" {
		t.Fatalf("name trim esperado %q, veio %q", "Guilherme Teste", reg.User.Name)
	}
	me := doRequest(h, "GET", "/auth/me", reg.AccessToken, nil)
	if me.Code != http.StatusOK {
		t.Fatalf("me status = %d, body = %s", me.Code, me.Body.String())
	}
	var meBody struct {
		User struct {
			Name string `json:"name"`
		} `json:"user"`
	}
	if err := json.Unmarshal(me.Body.Bytes(), &meBody); err != nil || meBody.User.Name != "Guilherme Teste" {
		t.Fatalf("me name inesperado: %s", me.Body.String())
	}

	for email, payload := range map[string]string{
		"semname@example.com": `{"email":"semname@example.com","password":"senha12345"}`,
		"vazio@example.com":   `{"email":"vazio@example.com","password":"senha12345","name":"   "}`,
		"utf8@example.com":    `{"email":"utf8@example.com","password":"senha12345","name":"` + strings.Repeat("é", 40) + `"}`,
	} {
		rec := doRequest(h, "POST", "/auth/email/register", "", []byte(payload))
		if rec.Code != http.StatusOK {
			t.Fatalf("register %s status = %d, body = %s", email, rec.Code, rec.Body.String())
		}
		got := decodeAuthResp(t, rec).User.Name
		want := strings.Split(email, "@")[0]
		if email == "utf8@example.com" {
			want = strings.Repeat("é", 40)
		}
		if got != want {
			t.Fatalf("register %s name = %q, esperado %q", email, got, want)
		}
	}

	for _, tc := range []struct {
		email string
		name  string
	}{
		{"umchar@example.com", "A"},
		{"umchartrim@example.com", " A "},
		{"oitum@example.com", strings.Repeat("a", 81)},
	} {
		payload, _ := json.Marshal(map[string]string{"email": tc.email, "password": "senha12345", "name": tc.name})
		bad := doRequest(h, "POST", "/auth/email/register", "", payload)
		if bad.Code != http.StatusBadRequest {
			t.Fatalf("name inválido (%q) status = %d, esperado 400", tc.name, bad.Code)
		}
		if code, _ := decodeErrorCode(t, bad); code != "VALIDATION_ERROR" {
			t.Fatalf("name inválido code = %s, esperado VALIDATION_ERROR", code)
		}
		login := doRequest(h, "POST", "/auth/email/login", "", []byte(fmt.Sprintf(`{"email":%q,"password":"senha12345"}`, tc.email)))
		if login.Code != http.StatusUnauthorized {
			t.Fatalf("usuário com name inválido não deveria ter sido persistido, login status = %d", login.Code)
		}
	}

	boundary, _ := json.Marshal(map[string]string{"email": "max80@example.com", "password": "senha12345", "name": strings.Repeat("a", 80)})
	if rec := doRequest(h, "POST", "/auth/email/register", "", boundary); rec.Code != http.StatusOK {
		t.Fatalf("name com 80 runas deveria ser aceito, status = %d", rec.Code)
	}
}

func TestCORS(t *testing.T) {
	const origin = "http://localhost:4200"
	h := newTestHandler(t, OAuthConfig{}, origin)

	opt := doRequest(h, "OPTIONS", "/auth/email/login", "", nil)
	if opt.Code != http.StatusNoContent {
		t.Fatalf("OPTIONS status = %d", opt.Code)
	}
	if got := opt.Header().Get("Access-Control-Allow-Origin"); got != origin {
		t.Fatalf("Allow-Origin = %q", got)
	}
	if got := opt.Header().Get("Access-Control-Allow-Headers"); got != "Authorization, Content-Type" {
		t.Fatalf("Allow-Headers = %q", got)
	}
	if got := opt.Header().Get("Access-Control-Allow-Methods"); got != "GET, POST, OPTIONS" {
		t.Fatalf("Allow-Methods = %q", got)
	}

	noCors := newTestHandler(t, OAuthConfig{}, "")
	rec := doRequest(noCors, "POST", "/auth/email/login", "", []byte(`{}`))
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("CORS desabilitado não deveria enviar Allow-Origin, veio %q", got)
	}
}

type jwksFixture struct {
	priv   *rsa.PrivateKey
	server *httptest.Server
}

func newJWKSFixture(t *testing.T) *jwksFixture {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	const kid = "test-key-1"
	eBytes := big.NewInt(int64(priv.PublicKey.E)).Bytes()
	jwks := map[string]any{
		"keys": []map[string]any{{
			"kid": kid,
			"kty": "RSA",
			"alg": "RS256",
			"use": "sig",
			"n":   base64.RawURLEncoding.EncodeToString(priv.PublicKey.N.Bytes()),
			"e":   base64.RawURLEncoding.EncodeToString(eBytes),
		}},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jwks)
	}))
	t.Cleanup(srv.Close)
	return &jwksFixture{priv: priv, server: srv}
}

func (f *jwksFixture) token(sub, email, aud, iss string) string {
	return f.signedToken(sub, email, aud, iss, time.Now().Add(time.Hour))
}

func (f *jwksFixture) signedToken(sub, email, aud, iss string, exp time.Time) string {
	claims := jwt.MapClaims{
		"sub":   sub,
		"email": email,
		"name":  "Usuário OAuth",
		"aud":   aud,
		"iss":   iss,
		"exp":   exp.Unix(),
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = "test-key-1"
	s, err := tok.SignedString(f.priv)
	if err != nil {
		panic(err)
	}
	return s
}

func TestOAuthJWKSValidation(t *testing.T) {
	f := newJWKSFixture(t)

	googleV, err := newOAuthVerifier(f.server.URL, "google-aud", []string{"accounts.google.com", "https://accounts.google.com"})
	if err != nil {
		t.Fatal(err)
	}
	sub, email, _, _, err := googleV.Verify(context.Background(), f.token("sub-g", "g@b.com", "google-aud", "accounts.google.com"))
	if err != nil || sub != "sub-g" || email != "g@b.com" {
		t.Fatalf("token Google válido rejeitado: sub=%q email=%q err=%v", sub, email, err)
	}
	if _, _, _, _, err := googleV.Verify(context.Background(), f.token("sub-g", "g@b.com", "outra-aud", "accounts.google.com")); err == nil {
		t.Fatal("audience errada deveria ser rejeitada")
	}
	if _, _, _, _, err := googleV.Verify(context.Background(), f.token("sub-g", "g@b.com", "google-aud", "https://evil.example.com")); err == nil {
		t.Fatal("issuer errado deveria ser rejeitado")
	}
	if _, _, _, _, err := googleV.Verify(context.Background(), f.signedToken("sub-g", "g@b.com", "google-aud", "accounts.google.com", time.Now().Add(-time.Minute))); err == nil {
		t.Fatal("token expirado deveria ser rejeitado")
	}

	appleV, err := newOAuthVerifier(f.server.URL, "apple-aud", []string{"https://appleid.apple.com"})
	if err != nil {
		t.Fatal(err)
	}
	sub, _, _, _, err = appleV.Verify(context.Background(), f.token("sub-a", "a@privaterelay.appleid.com", "apple-aud", "https://appleid.apple.com"))
	if err != nil || sub != "sub-a" {
		t.Fatalf("token Apple válido rejeitado: err=%v", err)
	}
	if _, _, _, _, err := appleV.Verify(context.Background(), f.token("sub-a", "a@b.com", "apple-aud", "accounts.google.com")); err == nil {
		t.Fatal("issuer Google não deveria valer no Apple")
	}
}
