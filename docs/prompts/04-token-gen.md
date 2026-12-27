Você é o Agente 4 (Token Generation JWT) do login Futebas. Modelo alvo: Kimi K3.2 Flash, reasoning Low. Escopo fechado: pacote Go puro de assinatura/validação JWT HS256.

PROIBIÇÕES OBRIGATÓRIAS:
- PROIBIDO usar subagentes (Agent/Task/AgentSwarm), swarm, modo goal ou paralelismo de agentes. Trabalhe sozinho.
- PROIBIDO exploração ampla: não leia arquivos fora de `gateway/` (e em `gateway/` leia no máximo `go.mod` se existir). Não rode find/grep no repo.
- PROIBIDO criar HTTP handlers, middleware, banco de dados, `docker-compose.yml`, `cmd/` ou qualquer outro pacote. Não crie servidor HTTP.
- ÚNICA dependência externa permitida: `github.com/golang-jwt/jwt/v5` (mais stdlib). Sem lib UUID externa e sem ORM.

ESCOPO DE ARQUIVOS (crie/edite SOMENTE estes):
1. `gateway/go.mod` — se não existir, crie com `cd gateway && go mod init futebas/gateway`. Não apague `go.mod` existente.
2. `gateway/internal/token/token.go`
3. `gateway/internal/token/token_test.go`
4. `gateway/go.sum` (gerado por `go mod tidy`).

API PÚBLICA EXATA (não mude nomes, tipos nem assinaturas — outro agente vai importar exatamente isto):
```go
package token

import (
    "time"
    "github.com/golang-jwt/jwt/v5"
)

const (
    AccessTTL   = 15 * time.Minute
    RefreshTTL  = 7 * 24 * time.Hour
    TypeAccess  = "access"
    TypeRefresh = "refresh"
)

type Claims struct {
    Email string `json:"email,omitempty"`
    Name  string `json:"name,omitempty"`
    Type  string `json:"type"`
    jwt.RegisteredClaims // Subject = userID, ID = jti, Issuer, Audience, IssuedAt, ExpiresAt
}

type Pair struct {
    AccessToken  string
    RefreshToken string
    RefreshJTI   string    // igual a claims.ID do refresh emitido
    RefreshExp   time.Time // exp do refresh emitido
    ExpiresIn    int64     // 900 (AccessTTL em segundos)
}

type Manager struct{ /* campos privados */ }

func NewManager(secret, issuer, audience string) (*Manager, error)
func NewManagerFromEnv() (*Manager, error)
func (m *Manager) IssuePair(userID, email, name string) (Pair, error)
func (m *Manager) ValidateAccess(raw string) (*Claims, error)
func (m *Manager) ValidateRefresh(raw string) (*Claims, error)
```

REGRAS DE IMPLEMENTAÇÃO:
- Exporte `var ErrInvalidToken = errors.New("token inválido")`. TODOS os erros de validação (`ValidateAccess`/`ValidateRefresh`) devem satisfazer `errors.Is(err, ErrInvalidToken)` (use `fmt.Errorf("%w: ...", ErrInvalidToken)` ou `ErrInvalidToken`).
- `NewManager`: exige `len(secret) >= 32` bytes e `issuer`/`audience` não vazios (erro descritivo caso contrário). Guarde `[]byte(secret)` em campo privado junto com issuer/audience.
- `NewManagerFromEnv`: lê `os.Getenv("JWT_SECRET")` (obrigatória, >=32 bytes — repassa para `NewManager`), `JWT_ISSUER` (se vazio usa `"futebas-gateway"`), `JWT_AUDIENCE` (se vazio usa `"futebas-app"`).
- `jti`: gere com `crypto/rand.Read` de 16 bytes convertidos para hex (`hex.EncodeToString` -> 32 chars). Sem dependência `uuid`.
- `IssuePair(userID, email, name)`:
  - Rejeita `userID == ""` com erro.
  - `now := time.Now()`; access: `Subject=userID`, `ID=newJTI()`, `Issuer=m.issuer`, `Audience=jwt.ClaimStrings{m.audience}`, `IssuedAt=jwt.NewNumericDate(now)`, `ExpiresAt=jwt.NewNumericDate(now.Add(AccessTTL))`, `Type=TypeAccess`, `Email=email`, `Name=name`.
  - Refresh: mesmos `iss`/`aud`/`sub`/`iat`, `exp` com `now.Add(RefreshTTL)` e NOVO `jti` diferente do access, `Type=TypeRefresh`, `Email=""`, `Name=""` (omitidos no JSON por `omitempty`).
  - Assina com `jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)`. `ExpiresIn = int64(AccessTTL / time.Second)` (900). `Pair.RefreshJTI` = `jti` do refresh; `Pair.RefreshExp` = `exp` do refresh.
- `ValidateAccess` e `ValidateRefresh`:
  - Use `jwt.ParseWithClaims(raw, &Claims{}, func(*jwt.Token) (any, error) { return m.secret, nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(m.issuer), jwt.WithAudience(m.audience))`.
  - Exija `err == nil`, `tok != nil && tok.Valid` e type assertion `claims, ok := tok.Claims.(*Claims)` (`!ok` -> `ErrInvalidToken`).
  - `ValidateAccess` exige `claims.Type == TypeAccess`; `ValidateRefresh` exige `claims.Type == TypeRefresh`. Divergência retorna erro com `ErrInvalidToken`.

TESTES (`token_test.go`, sem sleeps — para expirado, monte `Claims` com `ExpiresAt` no passado e assine com o secret correto no próprio teste):
- `NewManager` rejeita secret com 31 chars e aceita com 32.
- `NewManagerFromEnv` com `t.Setenv`: sem `JWT_SECRET` falha; com secret de 32+ chars usa defaults de issuer/audience.
- `IssuePair` feliz: `ValidateAccess` retorna `Subject`, `Email`, `Name`, `Type=="access"`; `ValidateRefresh` retorna `Type=="refresh"`, `ID == pair.RefreshJTI`, `ExpiresAt` próximo de `pair.RefreshExp` (tolerância 1s) e `Email==""`; `pair.ExpiresIn == 900`; `jti` do access != do refresh.
- Refresh passado para `ValidateAccess` falha (e access em `ValidateRefresh` falha) com `errors.Is(err, ErrInvalidToken)`.
- Token assinado com outro secret falha; `iss` errado falha; `aud` errado falha; assinado com HS512 rejeitado por `WithValidMethods` (opcional mas recomendado).
- Token expirado falha com `ErrInvalidToken`.

VERIFICAÇÃO OBRIGATÓRIA:
- Dentro de `gateway/`: `go mod tidy` e `go test ./internal/token/... -v` e `go vet ./internal/token/...`. Tudo verde.

RESPOSTA FINAL CURTA: máximo 6 linhas informando arquivos criados, comando `go test` e resultado. Não cole o código na resposta.
