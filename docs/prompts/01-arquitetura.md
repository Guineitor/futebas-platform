Você é o Agente 1 (Arquitetura) do login Futebas. Modelo alvo: Kimi K3.2 Flash (reasoning High ou Low). NÃO implemente código de produção.

PROIBIÇÕES OBRIGATÓRIAS:
- PROIBIDO usar subagentes (ferramentas Agent/Task/AgentSwarm), swarm, modo goal ou qualquer orquestração paralela. Trabalhe sozinho nesta sessão.
- PROIBIDO exploração ampla: não rode find/grep recursivo no repo, não abra outras pastas. Você pode ler NO MÁXIMO `docs/DECISIONS.md` e `docs/AI_CONTEXT.md` (opcional; o contexto abaixo já basta). Não leia código de `app/` nem `gateway/`.

DECISÕES FECHADAS (não reabra, não proponha alternativas como decisão):
- Backend Go em `gateway/` (módulo `futebas/gateway`), stdlib `net/http` (ServeMux Go 1.22+ com métodos), `pgx/v5` (Postgres 16 via `gateway/docker-compose.yml` com healthcheck e volume; DDL idempotente `CREATE TABLE IF NOT EXISTS` embutido via `//go:embed` aplicado no boot; sem ORM e sem golang-migrate).
- OAuth sem PKCE: Google Identity Services (`renderButton`) e Apple Sign-in JS (`usePopup: true`) entregam ID token no Angular; Angular posta o ID token ao gateway. Backend valida assinatura JWKS (`keyfunc/v3` cacheado em memória), `iss`, `aud`, `exp`.
  - Google JWKS `https://www.googleapis.com/oauth2/v3/certs`, iss `accounts.google.com` ou `https://accounts.google.com`, aud `GOOGLE_CLIENT_ID`.
  - Apple JWKS `https://appleid.apple.com/auth/keys`, iss `https://appleid.apple.com`, aud `APPLE_CLIENT_ID`.
- JWT HS256 com `github.com/golang-jwt/jwt/v5` (`jwt.WithValidMethods(["HS256"])`), `JWT_SECRET` >=32 bytes (env). Access 15 min com `type:"access"`, `email`, `name`; Refresh 7 d com `type:"refresh"` (sem email/name), `jti` (hex 16 bytes de crypto/rand), `sub` = user UUID, `iss` (default `futebas-gateway`), `aud` (default `futebas-app`), `iat`, `exp`.
- Rotação de refresh: `POST /auth/refresh` valida JWT, confere `jti` em `refresh_tokens` (`revoked_at IS NULL` e `expires_at > now()`), marca `revoked_at` do antigo e insere o novo `jti` na mesma transação, emitindo novo par. Reuso de `jti` revogado/expirado retorna `401 INVALID_REFRESH_TOKEN`. Logout revoga `jti` e devolve `204` idempotente.
- E-mail/senha bcrypt (`bcrypt.DefaultCost`), senha mínima 8 chars, sem e-mail de verificação. E-mail normalizado lowercase + unique. `provider` em `('google','apple','email')`, `provider_id` NULL para e-mail, `password_hash` NULL para OAuth. Login por senha em conta OAuth ou senha errada/inexistente retorna `401 INVALID_CREDENTIALS` com mensagem genérica.
- Mesma origem + Bearer (`Authorization: Bearer`), sem cookies e sem CSRF. Access e refresh no `localStorage` do Angular. CORS desligado por padrão (proxy `/auth` -> `localhost:8080` em dev; header só se `CORS_ALLOWED_ORIGIN` setado, nunca `*`).
- Angular 22 sem Router (`provideRouter` proibido nesta feature): casca `app.html` renderiza `<app-login/>` por signal quando `!auth.initializing()` e `!auth.isAuthenticated()`, antes de `Onboarding`/`AppShell`.

CONTRATO HTTP JÁ FIXADO (descreva-o, não mude nomes/status):
- `POST /auth/google` `{idToken}`; `POST /auth/apple` `{idToken, name?}`; `POST /auth/email/register` `{email,password,name}`; `POST /auth/email/login` `{email,password}`; `POST /auth/refresh` `{refreshToken}` -> todos retornam `200 {accessToken, refreshToken, expiresIn:900, user:{id,email,name,avatarUrl?,provider}}`.
- `POST /auth/logout` `{refreshToken}` -> `204`. `GET /auth/me` (protegido por `AuthMiddleware` que valida Bearer via `ValidateAccess` e guarda `claims.Subject` no contexto) -> `200 {user}`.
- Erro: `{error:{code,message}}` com codes `INVALID_PROVIDER_TOKEN` (400), `EMAIL_EXISTS` (409), `WEAK_PASSWORD` (400), `VALIDATION_ERROR` (400), `INVALID_CREDENTIALS` (401), `INVALID_REFRESH_TOKEN` (401), `UNAUTHORIZED` (401), `AUTH_PROVIDER_DISABLED` (503 quando Client ID do provider está vazio no env).

ÚNICO ARQUIVO QUE VOCÊ PODE CRIAR: `docs/ARCH_LOGIN_SPEC.md` (máximo 120 linhas, PT-BR, bullets curtos):
1. Sequência textual dos 7 fluxos (Google, Apple, register, login, refresh, logout, restore de sessão + 401 com refresh single-flight no interceptor).
2. Tabela de claims (access vs refresh) e ciclo de vida com rotação.
3. Tabela de responsabilidades (Angular AuthService/interceptor/Login | Handler HTTP | Service/Store pgx | Middleware | pacote internal/token). O pacote `internal/token` é puro (sem banco/HTTP) e expõe `NewManager`, `NewManagerFromEnv`, `IssuePair(userID,email,name) (Pair,error)`, `ValidateAccess`, `ValidateRefresh`.
4. Tabela curta de 5 ameaças e mitigações (XSS/roubo em localStorage, replay de refresh roubado, enumeração de e-mail, conta OAuth sem senha, alg confusion HS256).
5. Checklist das env vars: `JWT_SECRET`, `JWT_ISSUER`, `JWT_AUDIENCE`, `DATABASE_URL`, `GOOGLE_CLIENT_ID`, `APPLE_CLIENT_ID`, `PORT` (8080), `CORS_ALLOWED_ORIGIN`.

Ao terminar, responda em no máximo 6 linhas: arquivo escrito e 3 pontos de atenção para os próximos agentes. Não cole o documento inteiro na resposta.
