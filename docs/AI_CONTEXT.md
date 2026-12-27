# AI_CONTEXT — Contrato para agentes (Login Futebas)

Contrato único para os 4 agentes. Não reinterpretar nem renomear campos, rotas, tipos ou assinaturas abaixo. Leia `app/AGENTS.md` apenas se for tocar em `app/`.

## Proibições globais
- PROIBIDO criar subagentes, usar `Agent`/`AgentSwarm`, modo goal ou paralelismo de agentes. Trabalhe sozinho na sessão atual.
- PROIBIDO exploração ampla (`find`/`grep` recursivo no repo inteiro, ler `node_modules`). Ler apenas os arquivos listados no seu prompt.
- Modelo alvo: Kimi K3.2 Flash, reasoning **Low** (ou High apenas na revisão do Agente 1).
- Sem `any` em TS (usar `unknown` + type guards ou interfaces mínimas locais). Sem `any` genérico em Go (`map[string]any` só para claims JWKS se indispensável; preferir structs tipadas).
- Não commitar secrets nem valores reais de Client ID/secret no repo.

## Angular 22 (`app/`) — convenções aplicáveis
- Angular 22.3.4 zoneless (sem ZoneJS). Omitir `standalone` e `changeDetection` (OnPush default). Classes sem sufixo (`export class Login`), selector `app-login`.
- Arquivos em pasta própria: `features/login/login.ts`, `login.html`, `login.css`, `login.spec.ts` (padrão `fileNameStyleGuide: "2025"`).
- Serviços globais com `@Service()` de `@angular/core` (singleton, sem provedores customizados nem construtor DI) e `inject()` por campo. Estado: signal privado mutável + leitura `asReadonly()` e `computed()`; atualizações com `.set()`/`.update()` imutáveis. `effect()` só para integração imperativa externa.
- Signal Forms (`@angular/forms/signals`): `signal<Model>(...)` + `form(model, schema)` + diretiva `FormField` em `imports`; `<input [formField]="form.email">`; envio com `submit(form, { action: async (field) => ... })`. Em `[formField]` NUNCA escrever `name`, `maxlength` ou `maxLength` no HTML (usar `maxLength`/`minLength` no schema). Regras NG8022.
- Template: `@if`/`@else`/`@for` (sem `*ngIf`), botões `type="button"` (ou `"submit"` real), labels associados, touch targets >=44px, ícones Lucide importados literalmente (sem emoji).
- `app.config.ts` hoje NÃO tem `provideRouter` nem `provideHttpClient`. Não adicionar `provideRouter`. Adicionar apenas `provideHttpClient(withInterceptors([authInterceptor]))`.
- Shell atual (`app.html`): splash -> `@if (!onboarding.completed())` `<app-onboarding/>` `@else` `<app-shell/>`. Encaixe do login: quando `auth.initializing()` for false e `!auth.isAuthenticated()`, renderizar `<app-login/>` antes da lógica de onboarding. `Login` tem `selector: 'app-login'`.
- `STORAGE_KEYS` em `app/src/app/core/constants/storage-keys.ts`: adicionar `authTokens: 'futebas.auth.tokens.v1'` (valor JSON `{ accessToken, refreshToken }`).
- Testes: Vitest (`toBe(false)`, não `toBeFalse`) + `provideHttpClientTesting` para HTTP. Verificar em `app/`: `npm run build` e `npm run test:run` (Node 22: `nvm use` se necessário).

## Go (`gateway/`) — convenções e layout
- Módulo: `futebas/gateway` (`go mod init futebas/gateway` na pasta `gateway/`).
- Deps permitidas: `github.com/golang-jwt/jwt/v5`, `github.com/jackc/pgx/v5` (pgxpool), `github.com/MicahParks/keyfunc/v3`, `golang.org/x/crypto/bcrypt`. Stdlib `net/http` (Go 1.22+ ServeMux com métodos, ex.: `"POST /auth/google"`), `encoding/json`, `crypto/rand`. Sem framework HTTP (sem Gin/Echo/Fiber).
- Layout:
  - `gateway/cmd/api/main.go` — monta config por env, pool `pgx`, DDL embed, handlers, `http.ListenAndServe`.
  - `gateway/internal/token/` — pacote puro JWT HS256 (Agente 4; NÃO reescrever no Agente 3).
  - `gateway/internal/auth/` — `service.go` (usuários, bcrypt, OAuth JWKS, rotação refresh), `handler.go` (endpoints HTTP), `middleware.go` (`AuthMiddleware`, `UserIDFromContext`), testes.
  - `gateway/internal/auth/migrations/001_init.sql` — DDL embutido via `//go:embed`.
  - `gateway/docker-compose.yml` — Postgres 16 + healthcheck + volume; API em profile `full` opcional.
  - `gateway/.env.example` — variáveis sem valores secretos reais.

### API exata do pacote `internal/token` (assinaturas fixas)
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
    jwt.RegisteredClaims // Subject = userID (UUID string), ID = jti, Issuer, Audience, IssuedAt, ExpiresAt
}

type Pair struct {
    AccessToken  string
    RefreshToken string
    RefreshJTI   string    // igual a claims.ID do refresh
    RefreshExp   time.Time // exp do refresh
    ExpiresIn    int64     // 900 (segundos do access)
}

type Manager struct{ /* campos privados */ }

func NewManager(secret, issuer, audience string) (*Manager, error) // secret >= 32 bytes
func NewManagerFromEnv() (*Manager, error) // lê JWT_SECRET (obrigatório >=32B), JWT_ISSUER (default "futebas-gateway"), JWT_AUDIENCE (default "futebas-app")
func (m *Manager) IssuePair(userID, email, name string) (Pair, error)
func (m *Manager) ValidateAccess(raw string) (*Claims, error)  // exige Type == "access"
func (m *Manager) ValidateRefresh(raw string) (*Claims, error) // exige Type == "refresh"
```
- Sempre fixar `jwt.WithValidMethods([]string{"HS256"})` e validar `iss`/`aud` no parser. `jti` = 16 bytes aleatórios de `crypto/rand` em hex (sem dependência UUID externa). Refresh não leva `email`/`name`. Retornos de erro são sentinelas exportados (`ErrInvalidToken`) para handlers mapearem 401.

### Schema SQL (`001_init.sql`, idempotente)
- `users`: `id uuid PRIMARY KEY DEFAULT gen_random_uuid()`, `email text NOT NULL UNIQUE` (sempre lowercase), `name text NOT NULL DEFAULT ''`, `avatar_url text NOT NULL DEFAULT ''`, `password_hash text` (NULL para OAuth), `provider text NOT NULL CHECK (provider IN ('google','apple','email'))`, `provider_id text` (NULL para email), `created_at timestamptz NOT NULL DEFAULT now()`, `CONSTRAINT users_provider_pid_key UNIQUE (provider, provider_id)` (NULLs distintos no Postgres permitem vários emails).
- `refresh_tokens`: `jti text PRIMARY KEY` (o `jti` do pacote `token` é hex de 16 bytes = 32 chars, não formato UUID com hífens), `user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE`, `expires_at timestamptz NOT NULL`, `revoked_at timestamptz`, `created_at timestamptz NOT NULL DEFAULT now()`.

### Variáveis de ambiente (Go)
`JWT_SECRET` (obrigatória, >=32 bytes), `JWT_ISSUER` (`futebas-gateway`), `JWT_AUDIENCE` (`futebas-app`), `DATABASE_URL` (default `postgres://futebas:futebas@localhost:5432/futebas?sslmode=disable`), `GOOGLE_CLIENT_ID`, `APPLE_CLIENT_ID` (Services ID, ex.: `com.futebas.web`), `PORT` (default `8080`), `CORS_ALLOWED_ORIGIN` (vazio por padrão = sem header CORS; se preenchido, refletir apenas essa origin exata).

## Contrato HTTP (prefixo `/auth`, JSON, sem cookies)
Todos os endpoints de emissão retornam `200` com `AuthResponse`:
```json
{
  "accessToken": "<jwt>",
  "refreshToken": "<jwt>",
  "expiresIn": 900,
  "user": { "id": "uuid", "email": "a@b.com", "name": "Nome", "avatarUrl": "https://...", "provider": "email" }
}
```
`user.provider` é `"google" | "apple" | "email"`; omitir `avatarUrl` quando vazio (ou enviar string — front aceita opcional/vazio).

| Rota | Body JSON | Sucesso | Erros principais |
|---|---|---|---|
| `POST /auth/google` | `{ "idToken": string }` | `200 AuthResponse` (cria conta se novo) | `400 INVALID_PROVIDER_TOKEN` |
| `POST /auth/apple` | `{ "idToken": string, "name"?: string }` | `200 AuthResponse` (cria se novo; usa `name` do body só na criação se vier) | `400 INVALID_PROVIDER_TOKEN` |
| `POST /auth/email/register` | `{ "email": string, "password": string, "name": string }` | `200 AuthResponse` | `409 EMAIL_EXISTS`, `400 WEAK_PASSWORD`, `400 VALIDATION_ERROR` |
| `POST /auth/email/login` | `{ "email": string, "password": string }` | `200 AuthResponse` | `401 INVALID_CREDENTIALS` (mensagem genérica, mesmo p/ usuário inexistente) |
| `POST /auth/refresh` | `{ "refreshToken": string }` | `200 AuthResponse` (rotação: revoga `jti` antigo e insere novo) | `401 INVALID_REFRESH_TOKEN` |
| `POST /auth/logout` | `{ "refreshToken": string }` | `204` (idempotente: revoga `jti` se válido, mesmo que expirado/revogado) | `400 VALIDATION_ERROR` (só se body inválido) |
| `GET /auth/me` | — (`Authorization: Bearer <access>`) | `200 { "user": AuthUser }` | `401 UNAUTHORIZED` |

- Erro padrão JSON: `{ "error": { "code": "<CODE>", "message": "<texto PT-BR curto e seguro>" } }`. Senha mínima: 8 caracteres. Contas OAuth não podem fazer login por senha (`INVALID_CREDENTIALS`).
- Validação OAuth no backend:
  - Google: JWKS `https://www.googleapis.com/oauth2/v3/certs`, `iss` em `["accounts.google.com", "https://accounts.google.com"]`, `aud == GOOGLE_CLIENT_ID`, `exp` válido. Extrair `sub` (`provider_id`), `email`, `name`, `picture` (`avatar_url`).
  - Apple: JWKS `https://appleid.apple.com/auth/keys`, `iss == "https://appleid.apple.com"`, `aud == APPLE_CLIENT_ID`, `exp` válido. Extrair `sub` (`provider_id`) e `email` (fallback `name` = prefixo do e-mail ou `""`). Cachear JWKS em memória via `keyfunc/v3` (uma instância por provider reutilizada, nunca baixar JWKS por request).
- Middleware Go: `func (h *Handler) AuthMiddleware(next http.Handler) http.Handler` valida `Bearer` com `ValidateAccess` e guarda `claims.Subject` no contexto; `func UserIDFromContext(ctx context.Context) (string, bool)` recupera. Protege `GET /auth/me`.

## Fluxo de rotação e cliente Angular
- Interceptor Angular: NÃO adicionar Bearer nas rotas públicas (`/auth/google`, `/auth/apple`, `/auth/email/register`, `/auth/email/login`, `/auth/refresh`); adicionar `Authorization: Bearer` nas demais requests para a API. Em `401` fora das rotas públicas, chama `AuthService.refresh()` single-flight (Promise compartilhada) e reenvia a request 1x; se o refresh falhar, limpa tokens (`logout` local).
- `restoreSession` no `AuthService`: se houver `refreshToken` salvo, tenta `POST /auth/refresh` ao iniciar e termina `initializing = false`; sem token salvo, `initializing` inicia `false`.
