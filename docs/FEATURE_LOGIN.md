# FEATURE_LOGIN — Plano da feature

## Escopo
Login com Google, Apple e E-mail/senha no app Angular 22 (`app/`) + Go Gateway em `gateway/` com Postgres via Docker Compose. Sem PKCE (usa ID tokens das SDKs oficiais), sem verificação de e-mail, sem router Angular (gate por signal na casca).

## Diagrama de fluxo (texto)
```text
Angular (Login)                                     Go Gateway (:8080)                  Postgres (compose)
     |  Google GIS renderButton -> idToken                 |                                |
     |  Apple JS usePopup -> id_token                      |                                |
     |  Form email/senha (register | login)                |                                |
     |---- POST /auth/google | /auth/apple | /auth/email/... ---->|                            |
     |                                                   |-- valida JWKS iss/aud/exp ------->|  (JWKS externo)
     |                                                   |   ou bcrypt compare/hash         |
     |                                                   |-- upsert/select users --------->|
     |                                                   |-- token.Manager.IssuePair ----->|
     |                                                   |-- INSERT refresh_tokens(jti) -->|
     |<--- 200 { accessToken, refreshToken, expiresIn, user } |                            |
     |  salva tokens em localStorage (STORAGE_KEYS.authTokens) |                            |
     |  userState.set(user) -> app.html troca p/ app-shell  |                                |

Requisição autenticada (ex.: GET /auth/me):
     |-- Bearer accessToken ------------------------------>| AuthMiddleware (HS256, exp)    |
     |   (access expirado -> 401 -> interceptor chama /auth/refresh single-flight, repete 1x) |
POST /auth/refresh { refreshToken }:
     |                                                   |-- ValidateRefresh + SELECT jti |
     |                                                   |   (revoked_at IS NULL, exp > now)
     |                                                   |-- UPDATE revoked_at + INSERT novo jti
     |<-- 200 novo par (rotação) -------------------------|                                |
Logout: POST /auth/logout { refreshToken } -> UPDATE revoked_at -> 204 -> limpa localStorage.
```

## Configuração externa necessária (humano)
- `GOOGLE_CLIENT_ID` / `googleClientId` no Angular: criado no Google Cloud Console (Web client), origem JS autorizada `http://localhost:4200` (e domínio de produção).
- `APPLE_CLIENT_ID` / `appleClientId`: Services ID no Apple Developer (ex.: `com.futebas.web`) e Return URL configurada para o origin (Apple exige HTTPS em produção; popup exige `redirectURI` válido registrado). Em dev local sem Client IDs válidos, Google/Apple não autenticam de verdade — apenas e-mail/senha funciona end-to-end local; OAuth é coberto por testes mockados.
- `JWT_SECRET` com >=32 caracteres aleatórios no ambiente local/produção.

## Sequência de execução humana (um agente por vez)
Ordem obrigatória: **Agente 1 -> Agente 4 -> Agente 3 -> Agente 2**. Entre sessões, o humano confere o comando de verificação de cada etapa antes de abrir a próxima. Prompts completos estão na entrega da conversa (copiar cada bloco para uma sessão limpa do Kimi Code CLI com Kimi K3.2 Flash, reasoning Low — High no Agente 1).

## Tarefas por agente

Os quatro prompts (na conversa) já são autocontidos e embutem o contrato; a leitura de `docs/AI_CONTEXT.md` listada abaixo é opcional (consulta rápida), não obrigatória.

### Tarefa 1 — Agente 1 (Arquitetura, sem código de produção)
- Ler no máximo `docs/DECISIONS.md` e `docs/AI_CONTEXT.md` (ou apenas o próprio prompt, que já traz as decisões).
- Escrever `docs/ARCH_LOGIN_SPEC.md` curto (<= 120 linhas): fluxos felizes e de erro, tabela de claims, ciclo de vida access/refresh e rotação, responsabilidades do middleware e de cada camada, matriz de ameaças mínimas (roubo de refresh, reuso de `jti` revogado, conta OAuth sem senha, enumeração de e-mail) e checklist de env vars. Não alterar contratos já fixados.

### Tarefa 2 — Agente 4 (Pacote JWT `internal/token`)
- Criar `gateway/go.mod` (`module futebas/gateway`) se ausente, `gateway/internal/token/token.go` e `token_test.go`.
- Implementar exatamente `NewManager`, `NewManagerFromEnv`, `IssuePair`, `ValidateAccess`, `ValidateRefresh` e tipos/constantes do `AI_CONTEXT.md`. Sem banco e sem HTTP.
- Testes: emissão/validação feliz, secret errado, token expirado (relógio/tempo via emissão com TTL negativo em helper interno de teste), `type` trocado (refresh rejeitado em `ValidateAccess`), `JWT_SECRET` curta rejeitada. `go test ./internal/token/...` verde.

### Tarefa 3 — Agente 3 (Go Gateway: HTTP, Postgres, OAuth, Compose)
- Ler apenas `gateway/internal/token/token.go` (não reescrever `token`); o contrato completo já está no prompt.
- Criar/editar só em `gateway/`: `docker-compose.yml` (`postgres:16-alpine`, usuário/senha/db `futebas`, porta `5432`, volume `pgdata`, healthcheck `pg_isready`, serviço `api` opcional com `profiles: ["full"]`), `.env.example`, `cmd/api/main.go`, `internal/auth/migrations/001_init.sql`, `internal/auth/{service.go,handler.go,middleware.go}` e testes `*_test.go` (com interface de repositório mockada e `httptest` para JWKS local via servidor de teste — injetar URL de JWKS por dependência interna sem mudar contrato público).
- `main.go` aplica `001_init.sql` na subida (idempotente). Se `GOOGLE_CLIENT_ID`/`APPLE_CLIENT_ID` vazios, subir normalmente mas responder `503 AUTH_PROVIDER_DISABLED` nas rotas desse provider (facilita dev local só com e-mail).
- Verificar: `docker compose up -d postgres` (e `docker compose down` funciona), `go build ./...` e `go test ./...`. Smoke manual opcional com `curl` em `/auth/email/register`, `/auth/email/login`, `/auth/me` (com Bearer) e `/auth/refresh` (confirmando rotação: reusar o refresh antigo retorna `401 INVALID_REFRESH_TOKEN`).

### Tarefa 4 — Agente 2 (Angular: login + auth state + interceptor)
- Ler apenas `app/AGENTS.md` (ou seguir as regras resumidas no prompt), `app/src/app/app.ts`, `app/src/app/app.html`, `app/src/app/app.config.ts`, `app/src/app/core/constants/storage-keys.ts` e `app/angular.json`. Não ler outras features.
- Criar `core/auth/auth.model.ts`, `core/auth/auth.config.ts` (`AUTH_CONFIG` InjectionToken `{ googleClientId, appleClientId, appleRedirectUri }`, defaults vazios + redirectUri `window.location.origin`), `core/auth/oauth-loader.ts` (carregamento lazy de scripts GIS/Apple com Promise cacheada e interfaces tipadas mínimas, zero `any`), `core/auth/auth.service.ts` (`@Service()`), `core/auth/auth.interceptor.ts`, `features/login/{login.ts,login.html,login.css,login.spec.ts}` e `core/auth/auth.service.spec.ts` (sem arquivo barrel `index.ts`).
- Editar apenas: `storage-keys.ts` (adicionar `authTokens`), `app.config.ts` (`provideHttpClient(withInterceptors([authInterceptor]))` + `AUTH_CONFIG` lendo de constantes de dev substituíveis), `app.ts` e `app.html` (gate `<app-login/>` por signals), `angular.json` + novo `app/proxy.conf.json` (`/auth` -> `http://localhost:8080`).
- Comportamento do `Login`:
  - Toggle `login` | `register` (mostra campo `name` só em register; `required` condicional via schema `validate`).
  - Signal Forms para `email`/`password`/`name`, erros em `.touched() && .invalid()`, `submit()` chamando `AuthService.loginWithEmail` ou `registerWithEmail`. Erro de API exibido em `<p role="alert">`.
  - Google: `renderButton` em container quando `googleClientId` estiver configurado; senão botão desabilitado com texto curto indicando configuração pendente.
  - Apple: botão Angular chama `AppleID.auth.signIn()` após `AppleID.auth.init({ clientId, scope: 'name email', redirectURI, usePopup: true })`; envia `id_token` e `name` (se `user.name` vier no retorno) para `/auth/apple`.
  - Login bem-sucedido: salva tokens, atualiza signals (`isAuthenticated()` true -> casca troca para onboarding/shell automaticamente). Logout expõe método na `AuthService` (não precisa criar tela de settings).
- Testes Vitest (mocks de `HttpClient` via `provideHttpClientTesting` e do loader OAuth): login email feliz salva tokens e seta user, erro 401 exibe mensagem sem salvar tokens, register valida senha < 8, interceptor anexa Bearer e faz refresh único em 401, `restoreSession` sem token não faz HTTP.
- Verificar em `app/`: `npm run build` e `npm run test:run` verdes.

## Critérios de aceite finais (humanos)
1. `docker compose -f gateway/docker-compose.yml up -d postgres` sobe Postgres saudável; `down` desliga.
2. `go test ./...` em `gateway/` passa; `npm run build` e `npm run test:run` em `app/` passam.
3. Com API e app rodando (`go run ./cmd/api` com envs e `npm start` em `app/`), cadastro e login por e-mail funcionam de ponta a ponta, recarregar a página restaura sessão via `/auth/refresh`, token antigo de refresh falha após rotação, e expirar o access dispara refresh transparente em `GET /auth/me`.
4. Nenhum `any` em TS, nenhum `NgModule`/`FormsModule`/`ngModel`, nenhum uso de `provideRouter` ou `zone.js`.
