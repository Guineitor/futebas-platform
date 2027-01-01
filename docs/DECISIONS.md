# DECISIONS — Login (ADR log)

Formato: decisão, racional, alternativas, impacto no custo de tokens.

## ADR-001 — JWT HS256 compartilhado (sem RS256)
- **Decisão:** assinatura HS256 via `github.com/golang-jwt/jwt/v5`, chave em `JWT_SECRET` (>= 32 bytes), `iss`/`aud` fixos.
- **Racional:** um único serviço emissor/validador (Go Gateway); chave simétrica evita par de chaves, rotação de chaves públicas e JWKS próprio.
- **Alternativas:** RS256/ES256 (necessário só com múltiplos validadores ou expor chave pública; não se aplica agora).
- **Custo de tokens:** pacote `internal/token` de 1 arquivo e testes curtos; nenhuma infraestrutura de chaves.

## ADR-002 — OAuth por ID token via GIS + Apple Sign-in JS (sem PKCE no MVP)
- **Decisão:** SPA obtém ID token com Google Identity Services (`renderButton`) e Apple Sign-in JS (`usePopup: true`) e envia a `POST /auth/google` e `POST /auth/apple`; backend valida assinatura via JWKS oficial, `iss`, `aud`, `exp`.
- **Racional:** fluxo nativo das SDKs oficiais para web; dispensa redirect server-side, troca de authorization code, `state`/`code_verifier` e endpoints de callback no gateway.
- **Alternativas:** OAuth 2.0 Authorization Code + PKCE completo (mais movimentação de redirect e código de troca de token; reavaliar se houver app mobile nativo).
- **Custo de tokens:** elimina ~2 endpoints e toda lógica PKCE dos Agentes 2, 3 e 1.

## ADR-003 — Access 15 min + Refresh 7 d com rotação e `jti` no Postgres
- **Decisão:** access JWT (15 min) stateless; refresh JWT (7 d) com `type: "refresh"` e `jti` persistido em `refresh_tokens`. `POST /auth/refresh` valida, marca `revoked_at` do `jti` antigo e emite novo par (rotação). `POST /auth/logout` revoga o `jti` atual.
- **Racional:** sessão longa sem manter access token válido por dias; revogação imediata de refresh comprometido com uma única tabela simples. Refresh JWT evita tabela extra de segredos opacos.
- **Alternativas:** só access token (logout/expiração ruins); refresh stateless sem banco (sem revogação real).
- **Custo de tokens:** 1 tabela SQL e 1 UPDATE no fluxo de refresh; sem filas nem Redis.

## ADR-004 — PostgreSQL via `pgx` + `docker compose` (sem ORM e sem migration tool externa)
- **Decisão:** banco Postgres 16 em `gateway/docker-compose.yml` (serviço `postgres` com healthcheck e volume; API Go em profile opcional `full`). Conexão com `pgx/v5` pool, SQL explícito e DDL `CREATE TABLE IF NOT EXISTS` embutido (`//go:embed`) aplicado na inicialização.
- **Racional:** pedido explícito de PostgreSQL orquestrado por Docker Compose para subir/desligar conforme necessidade; SQL puro evita curva e verbosidade de ORM e biblioteca de migrações.
- **Alternativas:** SQLite (descartado pelo usuário); GORM/sqlc/migrate (mais deps e código gerado).
- **Custo de tokens:** 1 arquivo SQL curto e 3–4 queries `pgx` diretas; zero geração de código.

## ADR-005 — E-mail + senha com bcrypt (`DefaultCost`), sem verificação de e-mail no MVP
- **Decisão:** `POST /auth/email/register` e `POST /auth/email/login`, senha mínima de 8 caracteres, hash bcrypt `DefaultCost`, e-mail normalizado (`TrimSpace` + `ToLower`) e único.
- **Racional:** escopo mínimo pedido; sem servidor SMTP, templates ou tokens de verificação. Contas OAuth têm `password_hash NULL`.
- **Alternativas:** verificação por e-mail ou magic link/OTP (exigem provedor SMTP e estado extra).
- **Custo de tokens:** evita templates de e-mail, 2 endpoints extras e testes de token de verificação.

## ADR-006 — Mesma origem + Bearer header; tokens no `localStorage`
- **Decisão:** front chama caminhos relativos `/auth/...` (em dev, `app/proxy.conf.json` faz proxy para `http://localhost:8080`; em produção, reverse proxy/serve atrás do gateway). Access e refresh ficam no `localStorage` sob `STORAGE_KEYS.authTokens`. Header `Authorization: Bearer`. Sem cookies e sem CSRF token.
- **Racional:** coerente com refresh no body JSON e Bearer; proxy elimina CORS no navegador.
- **Alternativas:** cookie HttpOnly (exigiria CSRF e `credentials`); CORS aberto entre origens distintas (mais config e superfície de ataque).
- **Custo de tokens:** interceptor funcional de ~40 linhas, sem lógica de CSRF/XSRF cookie.

## ADR-007 — Gate de login por Signal na casca (sem introduzir Angular Router agora)
- **Decisão:** `App` exibe `<app-login/>` quando `!auth.isAuthenticated()` (e splash enquanto `auth.initializing()`), antes de `Onboarding`/`AppShell`. Não adicionar `provideRouter` nesta feature.
- **Racional:** o app hoje é uma casca dirigida por `ShellStore` (`view` signal) e não possui `Router` configurado; introduzir router exigiria refatorar shell, deep links e PWA sem necessidade para autenticar.
- **Alternativas:** `provideRouter` + `authGuard` + `router-outlet` (mais arquivos, risco de regressão na shell atual).
- **Custo de tokens:** economiza config de rotas, testes de navegação e refactor de `app.html`/`ShellStore`. Guard fica como ADR futuro quando rotas existirem.

## ADR-008 — Execução humana sequencial com modelo Flash (sem subagentes)
- **Decisão:** prompts executados um por sessão manual (ordem: Agente 1 -> Agente 4 -> Agente 3 -> Agente 2), modelo Kimi K3.2 Flash com reasoning Low ou High. Contratos compartilhados fixados literalmente em `AI_CONTEXT.md` e repetidos apenas no recorte de cada prompt.
- **Racional:** proibição explícita de subagentes/swarm; ordem fixa evita que Agente 3 e Agente 4 editem `go.mod` ou reescrevam `internal/token` ao mesmo tempo.
- **Custo de tokens:** cada sessão lê no máximo 3–5 arquivos pequenos e escreve só seus arquivos alvo.

## ADR-009 — Consistência entre baixa mensal por tarefa e CRUD legado de `payment-tasks`
- **Decisão:** `Upsert`/`Delete` mensal (`game_id IS NULL`) em `paymenttasks` reverte transacionalmente para `PENDING` a `monthly_fees` baixada por tarefa (`payment_entry_id IS NULL` e sem `monthly_fee_payment` vigente no ledger) antes de apagar/substituir a linha em `payment_task_settlements`, gravando log `fee.reverse_task` em `team_finance_logs`. Na UI mensal, `taskLabel`/`note` são enriquecidos de `GET /payment-tasks?month=` apenas para exibição; `paymentStatus` e `Estornar` vêm exclusivamente de `monthly-fees`.
- **Racional:** a tabela `payment_task_settlements` é compartilhada entre o CRUD legado e `monthly-fees/task-settle`; sem reversão transacional, apagar/substituir a tarefa deixava a mensalidade `PAID` órfã (`reverse` 409 e `settle` em dinheiro sem crédito no caixa). Na UI, manter status vindo só de `monthly-fees` preserva a decisão da FUT-65 de não aplicar overlay que esconda `Estornar`.
- **Alternativas:** bloquear `Delete`/`Upsert` legados com 409 (exigiria mudança de contrato OpenAPI e quebraria clientes legados); voltar overlay de tarefa no frontend (reintroduziria esconder `Estornar`).
- **Custo de tokens:** 1 helper transacional no repositório `paymenttasks` (ordem de lock `monthly_fees` → `payment_task_settlements`) e ~11 linhas em `rachas.ts`, zero migration e zero mudança de contrato HTTP.
