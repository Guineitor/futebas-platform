Você é o Agente 3 (Go API Gateway) do login Futebas. Modelo alvo: Kimi K3.2 Flash, reasoning Low. Trabalhe exclusivamente dentro de `gateway/`.

PRÉ-REQUISITO: o Agente 4 já rodou e `gateway/internal/token` existe.

PROIBIÇÕES OBRIGATÓRIAS:
- PROIBIDO usar subagentes (Agent/Task/AgentSwarm), swarm, modo goal ou paralelismo de agentes. Trabalhe sozinho.
- PROIBIDO exploração ampla: não leia nada em `app/` nem docs fora do necessário, não rode find/grep recursivo no repo inteiro. Leia apenas `gateway/go.mod` e `gateway/internal/token/token.go`.
- PROIBIDO reescrever/editar `gateway/internal/token/*` ou usar framework HTTP externo (sem Gin/Echo/Fiber). Use stdlib `net/http` (ServeMux Go 1.22+ com padrões `"POST /auth/..."`).

API PRONTA DO PACOTE `internal/token` (confirme lendo `token.go`, não modifique):
- Constantes: `AccessTTL = 15*time.Minute`, `RefreshTTL = 7*24*time.Hour`, `TypeAccess = "access"`, `TypeRefresh = "refresh"`.
- `type Claims struct { Email string; Name string; Type string; jwt.RegisteredClaims }` (`Subject` = user UUID, `ID` = `jti` hex de 32 chars).
- `type Pair struct { AccessToken, RefreshToken, RefreshJTI string; RefreshExp time.Time; ExpiresIn int64 }` (`ExpiresIn` = 900).
- `NewManagerFromEnv() (*Manager, error)`, `IssuePair(userID, email, name string) (Pair, error)`, `ValidateAccess(raw string) (*Claims, error)`, `ValidateRefresh(raw string) (*Claims, error)`, sentinela `ErrInvalidToken`.

DEPS PERMITIDAS (adicione ao go.mod):
`github.com/golang-jwt/jwt/v5`, `github.com/jackc/pgx/v5`, `github.com/MicahParks/keyfunc/v3`, `golang.org/x/crypto/bcrypt`. Sem ORM, sem golang-migrate, sem lib UUID externa (`users.id` usa `DEFAULT gen_random_uuid()`).

ARQUIVOS A CRIAR/EDITAR (somente estes dentro de `gateway/`):
1. `docker-compose.yml` — SOMENTE serviço `postgres`: image `postgres:16-alpine`, env `POSTGRES_USER=futebas`, `POSTGRES_PASSWORD=futebas`, `POSTGRES_DB=futebas`, ports `"5432:5432"`, volume `pgdata:/var/lib/postgresql/data` (declarado em `volumes:` top-level), healthcheck `test: ["CMD-SHELL", "pg_isready -U futebas -d futebas"]`, `interval: 5s`, `timeout: 3s`, `retries: 10`. Comentário curto no topo com comandos `docker compose up -d postgres` e `docker compose down`. Sem serviço `api` e sem Dockerfile.
2. `.env.example` — `JWT_SECRET=troque-por-uma-chave-com-pelo-menos-32-caracteres`, `DATABASE_URL=postgres://futebas:futebas@localhost:5432/futebas?sslmode=disable`, `GOOGLE_CLIENT_ID=`, `APPLE_CLIENT_ID=`, `PORT=8080` e comentários para `JWT_ISSUER` (default `futebas-gateway`), `JWT_AUDIENCE` (default `futebas-app`), `CORS_ALLOWED_ORIGIN` (vazio default). Sem secrets reais.
3. `internal/auth/migrations/001_init.sql` (idempotente com `CREATE TABLE IF NOT EXISTS`):
   - `users(id uuid PRIMARY KEY DEFAULT gen_random_uuid(), email text NOT NULL UNIQUE, name text NOT NULL DEFAULT '', avatar_url text NOT NULL DEFAULT '', password_hash text, provider text NOT NULL CHECK (provider IN ('google','apple','email')), provider_id text, created_at timestamptz NOT NULL DEFAULT now(), CONSTRAINT users_provider_pid_key UNIQUE (provider, provider_id))` (NULLs são distintos no Postgres; `provider_id` é NULL para `provider='email'`).
   - `refresh_tokens(jti text PRIMARY KEY, user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE, expires_at timestamptz NOT NULL, revoked_at timestamptz, created_at timestamptz NOT NULL DEFAULT now())` (`jti` é texto hex de 32 chars, coluna `text`, NÃO `uuid`).
4. `internal/auth/migrations.go` — `package auth` com `//go:embed migrations/001_init.sql` e `var MigrationSQL string` exportada.
5. `internal/auth/service.go` (domínio + persistência, sem net/http):
   - `type Repository interface` pequena cobrindo `FindByEmail`, `FindByID`, `FindByProviderID`, `CreateUser`, `InsertRefresh`, `ConsumeRefresh` (atômico: `UPDATE refresh_tokens SET revoked_at = now() WHERE jti = $1 AND revoked_at IS NULL AND expires_at > $2 RETURNING user_id`) e `RevokeRefresh` (`UPDATE ... SET revoked_at = now() WHERE jti = $1 AND revoked_at IS NULL`). Implementação `PgRepository` usando `*pgxpool.Pool`. Interface permite fake em memória nos testes.
   - Modelo `User` (`ID, Email, Name, AvatarURL string; PasswordHash *string; Provider, ProviderID string` — `ProviderID` string com `sql`/`pgx` nullable tratado via `*string` no banco).
   - Regras:
     - E-mail `strings.ToLower(strings.TrimSpace(email))`. Registro: `len(password) < 8` -> `WEAK_PASSWORD`; hash `bcrypt.GenerateFromPassword(..., bcrypt.DefaultCost)`; insert `provider='email'`, `provider_id=NULL`; e-mail duplicado -> `EMAIL_EXISTS`. Login: usuário inexistente, `password_hash == nil` (conta OAuth) ou bcrypt mismatch -> `INVALID_CREDENTIALS` com mensagem genérica idêntica ("E-mail ou senha inválidos.").
     - OAuth (`LoginOAuth(provider, subject, email, name, avatarURL, bodyName string)`): busca por `(provider, subject)`; se existe retorna; se não, normaliza e-mail (fallback `subject+"@privaterelay.local"` só se e-mail vazio) e cria com `password_hash=nil`, `provider_id=subject`, nome = `name` || `bodyName` || prefixo do e-mail. Trate corrida de e-mail único simplesmente retornando erro mapeado.
     - Após login/registro/OAuth/refresh válido, chama `tokens.IssuePair(user.ID, user.Email, user.Name)` e grava `pair.RefreshJTI`, `user.ID`, `pair.RefreshExp` em `refresh_tokens`.
     - Refresh: `ValidateRefresh` (falha -> `INVALID_REFRESH_TOKEN`), depois `ConsumeRefresh(claims.ID, time.Now())` (`ok=false` -> `INVALID_REFRESH_TOKEN`), busca usuário, emite novo `IssuePair` e insere novo refresh.
     - Logout: se `ValidateRefresh` passar, chama `RevokeRefresh(claims.ID)`; retorna sucesso idempotente (`204`) mesmo se token expirado/revogado/inválido (só body JSON malformado dá `400 VALIDATION_ERROR`).
   - Validação OAuth ID tokens com `keyfunc/v3` criado UMA vez por provider no struct de serviço/verifier (nunca por request), URLs padrão Google `https://www.googleapis.com/oauth2/v3/certs` e Apple `https://appleid.apple.com/auth/keys` sobregraváveis por campos internos de config (para testes com `httptest` local).
     - Parse com `jwt.Parse` e opções `jwt.WithValidMethods([]string{"RS256"})`, `jwt.WithKeyfunc(...)` (ou keyfunc do parser), `jwt.WithAudience(clientID)` + checagem manual de `iss` permitido: Google `"accounts.google.com"` ou `"https://accounts.google.com"`; Apple `"https://appleid.apple.com"`. `exp` validado pelo parser (`jwt` valida exp por padrão). Extraia `sub`, `email`, `name`, `picture` via struct de claims tipada ou `jwt.MapClaims` com conversão segura.
     - Se `GOOGLE_CLIENT_ID` vazio, `/auth/google` responde `503` code `AUTH_PROVIDER_DISABLED` (idem Apple com `APPLE_CLIENT_ID`).
6. `internal/auth/handler.go` e `internal/auth/middleware.go`:
   - `Handler` com `NewHandler(svc ..., tokens *token.Manager, allowedOrigin string)` e método `Routes() http.Handler` registrando `"POST /auth/google"`, `"POST /auth/apple"`, `"POST /auth/email/register"`, `"POST /auth/email/login"`, `"POST /auth/refresh"`, `"POST /auth/logout"` e `"GET /auth/me"` (este embrulhado em `h.AuthMiddleware`).
   - CORS em `Routes()` só se `allowedOrigin` != "": `Access-Control-Allow-Origin: <allowedOrigin>` (valor exato, nunca `*`), `Access-Control-Allow-Headers: Authorization, Content-Type`, `Access-Control-Allow-Methods: GET, POST, OPTIONS` e `OPTIONS` respondendo `204`.
   - JSON decode com `http.MaxBytesReader(w, r.Body, 1<<20)`; body inválido -> `400` code `VALIDATION_ERROR`.
   - Sucesso de emissão `200` JSON exato: `{"accessToken":...,"refreshToken":...,"expiresIn":900,"user":{"id":...,"email":...,"name":...,"avatarUrl":...,"provider":"google|apple|email"}}` (`avatarUrl` com `omitempty` ou sempre presente; `provider` exato).
   - Erros JSON sempre `{"error":{"code":"<CODE>","message":"<PT-BR curto>"}}` com `Content-Type: application/json`. Codes/status: `INVALID_PROVIDER_TOKEN` (400), `EMAIL_EXISTS` (409), `WEAK_PASSWORD` (400), `VALIDATION_ERROR` (400), `INVALID_CREDENTIALS` (401), `INVALID_REFRESH_TOKEN` (401), `UNAUTHORIZED` (401), `AUTH_PROVIDER_DISABLED` (503). `GET /auth/me` -> `200 {"user":{...}}`.
   - `POST /auth/logout` -> `w.WriteHeader(http.StatusNoContent)` sem corpo.
   - `AuthMiddleware(next http.Handler) http.Handler`: exige header `Authorization: Bearer <token>`, valida com `tokens.ValidateAccess`, falha -> `401 UNAUTHORIZED` ("Sessão inválida ou expirada."), sucesso guarda `claims.Subject` em contexto com chave privada (`type ctxKey struct{}`) e chama `next`. Função `UserIDFromContext(ctx context.Context) (string, bool)`.
7. `cmd/api/main.go`:
   - `token.NewManagerFromEnv()` (`log.Fatal` se `JWT_SECRET` inválida/ausente).
   - `DATABASE_URL` (default `postgres://futebas:futebas@localhost:5432/futebas?sslmode=disable`), `pgxpool.New` + `Ping` com timeout 10s, executa `pool.Exec(ctx, auth.MigrationSQL)` no boot.
   - Lê `GOOGLE_CLIENT_ID`, `APPLE_CLIENT_ID`, `CORS_ALLOWED_ORIGIN`, `PORT` (default `8080`) e sobe `http.ListenAndServe(":"+port, h.Routes())`.
8. Testes (`internal/auth/*_test.go`):
   - `Repository` fake em memória + `token.NewManager("12345678901234567890123456789012", "futebas-gateway", "futebas-app")` real via `httptest.NewRecorder`/`NewRequest` contra `h.Routes()`:
     - fluxo register -> me com Bearer (`200`) e me sem Bearer (`401`) -> login -> refresh (retorna novo par e reusar refresh antigo retorna `401 INVALID_REFRESH_TOKEN`) -> logout (`204` e refresh posterior retorna `401`).
     - senha < 8 -> `400 WEAK_PASSWORD`; e-mail duplicado -> `409 EMAIL_EXISTS`; login em conta Google (criada via mock de verifier ou helper interno) -> `401 INVALID_CREDENTIALS` com mesma mensagem de senha errada.
     - `/auth/google` com Client ID vazio -> `503 AUTH_PROVIDER_DISABLED`.
   - Um teste unitário da validação JWKS Google/Apple usando `httptest.NewServer` servindo JWKS RSA gerada no teste (chave RSA 2048 via `crypto/rand`, JWK JSON com `kid`, `kty:"RSA"`, `alg:"RS256"`, `n` e `e` base64url) e `jwt` assinando com chave privada: aceita token com `aud`/`iss` certos e rejeita `aud` errado.

VERIFICAÇÃO OBRIGATÓRIA (dentro de `gateway/`):
- `go mod tidy`, `go build ./...`, `go vet ./...` e `go test ./...` (todos verdes).
- Se `docker` estiver disponível: `docker compose up -d postgres`, confirmar healthy e `docker compose down`. Se Docker não estiver disponível, informe na resposta sem simular.

RESPOSTA FINAL CURTA (máximo 12 linhas): arquivos criados, resultado de `go build`/`go test`/`docker compose` e comando mínimo para subir local (`JWT_SECRET=... go run ./cmd/api`). Não cole código na resposta.
