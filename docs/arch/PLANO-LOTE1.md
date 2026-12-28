# PLANO-LOTE1 — Liberação controlada das issues do Lote 1

## 0. Portão de entrada: `main` commitada antes de qualquer worktree

- Nenhuma issue de código pode abrir worktree com a `main` suja ou sem estes artefatos commitados. As worktrees do Kimi partem do `HEAD` da `main` local; só abra worktrees **depois** de conferir `git status` limpo e `git log -1 --oneline` mostrando o commit de arquitetura deste portão.
- `docs/arch/ADR-001-mvp-go.md` e `docs/arch/openapi-slice1.yaml` **já estão commitados na `main`** e são a fonte única da verdade para Front e Back.
- **Precedência sobre `docs/mvp/BACKLOG.md`:** o BACKLOG continua válido como especificação funcional detalhada das FUT-01 a FUT-10, exceto nos pontos em que este plano, o ADR-001 e o OpenAPI fixam decisões que o BACKLOG deixou em aberto ou descreveu de forma anterior a este portão:
  1. **`docs/arch/openapi-slice1.yaml` está congelado:** não é reescrito pela FUT-01 nem editado por nenhuma issue do Lote 1 (arquivo proibido para todas).
  2. **Centavos são `BIGINT`** em SQL (`rent_amount_cents`, `amount_cents`, `signed_amount_cents`), não `integer`, e `integer`/`int64` em Go (`int64` recomendado nos structs).
  3. **Envelopes e regras exatas de request/response** seguem `openapi-slice1.yaml` (ex.: `{ teams: [...] }`, `{ games: [...] }`, `{ charges: [...] }`, `{ tasks: [...] }`, `Game` com `confirmed`/`listClosed`/`confirmedCount`, `Team` com `role`).
  4. **Settle / Reverse:** `settle` retorna `200` idempotente quando já `PAID` (`409 CHARGE_VOID` se `VOID`); `reverse` insere linha `reversal` negativa e muda cobrança para `VOID` (não volta para `PENDING`), retornando `409 ALREADY_REVERSED` se já estornada ou `409 CHARGE_NOT_PAID` se ainda `PENDING`.
  5. **Tarefas:** `GET .../tasks` é leitura pura (pode devolver lista vazia); quem gera as 5 tarefas idempotentemente é `POST .../tasks`.
  6. **Montagem HTTP e CORS:** `internal/auth/**` é intocável. Mux raiz, CORS de `/api` e timeouts/graceful shutdown vivem em `gateway/cmd/api/main.go` (FUT-01), conforme ADR-001 §1.

## 1. Doutrina de simplicidade evolutiva

- **Regra dos 2 usos:** só extraia helper/interface compartilhada quando existir a segunda necessidade real; duplicar 10 linhas de checagem de membership em dois pacotes é preferível a criar pacote `common`/`shared` prematuro.
- **Funções ≤ 80 linhas; arquivos ≤ 250 linhas.** Se passar disso, divida por responsabilidade (ex.: `handler.go`, `service.go`, `repo.go`), não por gambiarra de compactação.
- **Zero pacote/dependência nova sem autorização humana prévia.** Não editar `go.mod`/`go.sum` nem `package.json`. Stdlib `net/http` + `pgx/v5` + SQL explícito; proibido Gin, GORM, Fx/Wire, `goose` e métodos genéricos em regra de negócio.
- **Reuso de auth:** `internal/auth` e `internal/token` não são editados. Use `auth.AuthMiddleware` (método de `*auth.Handler`) e `auth.UserIDFromContext(ctx)`. Frontend reutiliza `AuthService` e interceptor JWT existentes sem alterá-los.

## 2. Matriz de paralelismo do Lote 1 (4 issues, zero overlap de arquivos)

| Issue | Agente exato | Pode abrir já na `main` commitada? | Roda em paralelo com | Dependência real de merge/execução |
|---|---|---|---|---|
| **FUT-01** | `go-developer` | Sim | FUT-02, FUT-03, FUT-05 | Nenhuma. Entrega primeiro de preferência (migration 002 + `main.go`) |
| **FUT-02** | `frontend-angular` | Sim (OpenAPI já na `main`) | FUT-01, FUT-03, FUT-05 | Depende do contrato OpenAPI (já na `main`); integração contra backend real exige FUT-01 mergeada, mas todos os testes usam `provideHttpClientTesting` |
| **FUT-03** | `go-developer` | Sim | FUT-01, FUT-02, FUT-05 | Código e `go test ./...` paralelos (fakes + `t.Skip` sem `TEST_DATABASE_URL`); testes SQL reais exigem schema da FUT-01 aplicado no Postgres |
| **FUT-05** | `go-developer` | Sim | FUT-01, FUT-02, FUT-03 | Mesma regra da FUT-03: unitários em paralelo; validação concorrente SQL real (`TEST_DATABASE_URL`) após migration 002 da FUT-01 |

`qa-reviewer` apenas revisa (não implementa issues deste lote). Ordem recomendada de merge após revisão verde: FUT-01 → FUT-02/FUT-03/FUT-05 (rebase de cada worktree na `main` atualizada antes de mergear, repetindo o comando de aceite).

---

## 3. FUT-01 — Fundação multi-tenant: migration 002, `team` e montagem base no `main.go`

- **Agente responsável exato:** `go-developer`
- **Comando para abrir worktree:** `kimi -w fut-01-team --agent go-developer`
- **Base de escopo:** FUT-01 de `docs/mvp/BACKLOG.md`, com as correções/precedências da seção 0 deste plano e do ADR-001.
- **Arquivos EXCLUSIVOS permitidos:**
  - `gateway/internal/team/**` (código Go, `migrations/002_mvp_slice.sql`, `migrations.go` com `//go:embed`, testes `*_test.go`)
  - `gateway/cmd/api/main.go`
- **Arquivos PROIBIDOS:** `gateway/internal/auth/**`, `gateway/internal/token/**`, `gateway/internal/booking/**`, `gateway/internal/ledger/**`, `gateway/internal/tasks/**`, `gateway/cmd/api/main_test.go`, `gateway/go.mod`, `gateway/go.sum`, `docs/arch/**` (inclusive `openapi-slice1.yaml`), `docs/mvp/**`, `docker-compose.yml`, `gateway/docker-compose.yml`, `app/**`.
- **Entregas obrigatórias:**
  1. `002_mvp_slice.sql` com exatamente as **7 tabelas novas** (`teams`, `memberships`, `game_sessions`, `game_rsvps`, `charges`, `ledger_entries`, `task_occurrences`) nas colunas/constraints/índices do ADR-001 §4, centavos `BIGINT`, totalmente idempotente (`IF NOT EXISTS`). `users` e `refresh_tokens` intocadas.
  2. Pacote `team` com rotas (sob mux recebido): `POST /api/teams`, `GET /api/teams`, `POST /api/teams/join`, `GET /api/teams/{teamId}`, `GET /api/teams/{teamId}/members`, `PATCH /api/teams/{teamId}/members/{userId}/role` — assinatura e envelopes exatos do OpenAPI (`201` no `POST /api/teams`; `200` nos demais; `Team.role` sempre preenchido com o papel da usuária logada). Criar time gera `invite_code` aleatório seguro e insere `teams` + membership `presidente` na **mesma transação**. `join` é idempotente e nunca rebaixa papel existente para `membro`. `PATCH` de papel só para `presidente`.
  3. `main.go` refatorado conforme ADR-001 §1: `newMux(...)` compartilhado, `/auth/` delegado a `authHandler.Routes()`, `/api/` sob `authHandler.AuthMiddleware(...)`, rotas de `team` registradas, wrapper CORS de `/api` (`GET, POST, PATCH, PUT, OPTIONS`, origem `CORS_ALLOWED_ORIGIN` com fallback `http://localhost:4200`), migration `auth` depois `team` no startup, e `http.Server` com timeouts + graceful shutdown (`SIGINT`/`SIGTERM`). Preparar assinatura de `newMux` para receber/acoplar depois `booking`, `ledger` e `tasks` em FUT-09 (pode deixar um `apiMux *http.ServeMux` interno extensível ou hook claro).
  4. Testes em `gateway/internal/team/**` com repositório fake/em memória + `httptest` cobrindo: `401` sem Bearer (via `AuthMiddleware` real com `token.NewManager` e secret de teste ≥32 chars), criação com papel `presidente` e `inviteCode`, join repetido sem duplicar, cross-team `403`/`404` em `GET /teams/{B}`, `GET /members` e `PATCH` de papel, e `membro` recebendo `403` no `PATCH` de papel.
- **Comando de aceite exato:** `cd gateway && go vet ./... && go test ./...`
- **Depende de:** nenhuma (requisito de portão: arquitetura commitada na `main`).
- **Pode rodar em paralelo com:** FUT-02, FUT-03, FUT-05.

---

## 4. FUT-02 — Contexto do time ativo (`core/team`), tela `rachas` e proxy `/api`

- **Agente responsável exato:** `frontend-angular`
- **Comando para abrir worktree:** `kimi -w fut-02-rachas --agent frontend-angular`
- **Base de escopo:** FUT-02 de `docs/mvp/BACKLOG.md`, com os ajustes de integração abaixo (o `app.ts` real não é um gate simples).
- **Arquivos EXCLUSIVOS permitidos:**
  - `app/src/app/core/team/**`
  - `app/src/app/features/rachas/**`
  - `app/src/app/core/constants/storage-keys.ts` (somente adicionar chave nova; não alterar `authTokens`)
  - `app/src/app/app.ts`
  - `app/src/app/app.html`
  - `app/proxy.conf.json`
- **Arquivos PROIBIDOS:** `app/src/app/core/auth/**`, `app/src/app/app.config.ts`, `app/src/app/core/shell/**`, `app/src/app/features/onboarding/**`, `app/src/app/features/login/**`, `app/src/app/features/plan/**`, `app/src/app/features/home/**`, `app/src/app/features/invites/**`, `app/src/app/features/social/**`, `app/src/app/layout/**`, `app/src/app/app.spec.ts` (se existir; testar a integração dentro de `features/rachas/*.spec.ts` ou spec local própria), `app/package.json`, `gateway/**`, `docs/**`, `docker-compose.yml`.
- **Entregas obrigatórias:**
  1. `core/team/`: modelos TS alinhados a `openapi-slice1.yaml` (`Role = 'presidente' | 'tesoureira' | 'membro'`, `Team`, `Member`, `CreateTeamRequest` etc.), `TeamApiService` (`@Service()`, `inject(HttpClient)`, envelopes `{ teams }`, `{ members }`) e `TeamContext` (`@Service()`, signal privado + `asReadonly()`, `activeTeam` e `activeRole` via `computed()` — `activeRole` deriva de `activeTeam().role`). Persistir só `activeTeamId` em `localStorage` com chave nova em `storage-keys.ts`.
  2. `features/rachas/`: componente `Rachas` (sem sufixo `Component`) com lista/seleção de rachas, criação via Signal Forms (`kind`, `weekday`, `startTime`, `venueName`, aluguel em R$ convertido para `rentAmountCents`, `welcomeText`), entrada por `inviteCode`, botão "Copiar código" (`navigator.clipboard` + fallback visível) e lista de membros com nomes/papéis. Estados carregando/vazio/erro (`<p role="alert">`) e sucesso, touch targets ≥44px, sem overflow a 375px.
  3. `app/proxy.conf.json`: manter `"/auth"` intacto e adicionar `"/api": { "target": "http://localhost:8080", "secure": false, "changeOrigin": true }`.
  4. **Integração no shell real (`app.ts`/`app.html`):** hoje o template usa `SplashScreen`, `Onboarding` (`OnboardingStore`), `AppShell` (`ShellStore`) e `Login`. Antes de editar, ler `app.html`, `app-shell.ts` e `onboarding.store.ts` apenas para integrar. Regras: preservar splash/initializing, preservar `<app-login/>` quando `!auth.isAuthenticated()`, **não remover** `AppShell` nem `Onboarding` abruptamente — garantir que quando a usuária estiver autenticada e a jornada existente concluída (ou via ponto de entrada claro dentro do shell existente, sem `provideRouter`) ela acesse `<app-rachas/>`, e que o build compile com `imports` literais. Se o acoplamento com `AppShell`/`Onboarding` exigir decisão fora destes arquivos, expor a entrada de `Rachas` no gate autenticado de `app.html` sem apagar o shell/onboarding existente e documentar no resumo da entrega. Não importar `Jogo`, `Caixa` ou `Tarefas`.
  5. Testes Vitest com `provideHttpClientTesting`, DOM real (`await fixture.whenStable()`), cobrindo criação (atualiza store imutavelmente e seta ativo), join inválido (`4xx` mostra `role="alert"` e mantém racha anterior), copiar código e lista de membros. Seguir `app/AGENTS.md`: NG8022 (sem `name`/`maxlength` manual em `[formField]`), zero `any`/`ngModel`/`FormsModule`, ícones Lucide literais sem emoji.
- **Comando de aceite exato:** `cd app && npm run test:run` (além disso, obrigatoriamente `cd app && npm run build`)
- **Depende de:** contrato OpenAPI (já commitado na `main`). Não depende do código da FUT-01 para compilar/testar.
- **Pode rodar em paralelo com:** FUT-01, FUT-03, FUT-05.

---

## 5. FUT-03 — Domínio `booking`: jogos da semana, RSVP e corte 48h

- **Agente responsável exato:** `go-developer`
- **Comando para abrir worktree:** `kimi -w fut-03-booking --agent go-developer`
- **Base de escopo:** FUT-03 de `docs/mvp/BACKLOG.md` + schemas/rotas de `openapi-slice1.yaml`.
- **Arquivos EXCLUSIVOS permitidos:**
  - `gateway/internal/booking/**` (`service.go`, `handler.go`, `repo.go`, `membership.go` local, `*_test.go` etc.)
- **Arquivos PROIBIDOS:** `gateway/cmd/api/**`, `gateway/internal/team/**` (inclusive `migrations/002_mvp_slice.sql`), `gateway/internal/ledger/**`, `gateway/internal/tasks/**`, `gateway/internal/auth/**`, `gateway/internal/token/**`, `gateway/go.mod`, `gateway/go.sum`, `docs/**`, `app/**`, `docker-compose.yml`.
- **Entregas obrigatórias e interface para FUT-09:**
  - Exportar `NewHandler(...)` e método/função de montagem `RegisterRoutes(mux *http.ServeMux, h *Handler)` (ou `Routes() http.Handler`) documentado no README ou doc.go do pacote para FUT-09 plugar em `main.go` sem adivinhar assinatura. O handler espera receber `r` já autenticado por `AuthMiddleware` e usa `auth.UserIDFromContext(ctx)`.
  - `POST /api/teams/{teamId}/games` (qualquer membra do time — `presidente`, `tesoureira` ou `membro`; `startsAt` futuro, `rentAmountCents >= 0`; `venueName` omitido usa `teams.venue_name`; grava `closes_at = starts_at - interval '48 hours'` → `201` com `Game`).
  - `GET /api/teams/{teamId}/games` (ordenado `starts_at ASC`, query `upcoming=true` filtrando `starts_at >= now` → `{ "games": [...] }`) e `GET /api/teams/{teamId}/games/{gameId}` (`Game` com `listClosed = !now.Before(closesAt)`, `confirmedCount`, `firstTimeCount` e `confirmed` com `rsvpId`, `userId`, `name`, `isFirstTime`).
  - `POST /api/teams/{teamId}/games/{gameId}/rsvp` (upsert seguro via `ON CONFLICT`; sem `guestName` usa `user_id` do JWT; com `guestName` valida 2–80 chars e unicidade case-insensitive por jogo). Se `status == "confirmed"` e `listClosed` → `409` `{ error: { code: "LIST_CLOSED", ... } }` sem alterar linha. `status == "declined"` permitido após fechamento. Retorna `200` com `Game` recalculado do servidor.
  - Relógio injetável `now func() time.Time` (default `time.Now`). Toda query filtra `team_id` (jogo do time B acessado sob `teamId` do time A retorna `404`; usuária sem membership recebe `403`).
  - Testes `httptest` + repositório fake/em memória provando limites exatos de 48h (`closesAt - 1s` aberta, `closesAt` fechada), bloqueio de `confirmed` e liberação de `declined` após fechamento, upsert sem duplicar contador, convidada com `isFirstTime` e cross-team `403`/`404`. Testes com Postgres real usam `TEST_DATABASE_URL` e `t.Skip` quando ausente.
- **Comando de aceite exato:** `cd gateway && go vet ./... && go test ./...`
- **Depende de:** tabela lógica `game_sessions`/`game_rsvps` fixada no ADR-001 §4 (migration física entregue por FUT-01). Compila e passa nos testes padrão sem FUT-01 mergeada.
- **Pode rodar em paralelo com:** FUT-01, FUT-02, FUT-05 (integração SQL real após merge da FUT-01).

---

## 6. FUT-05 — Domínio `ledger`: rateio exato, baixa manual Pix e ledger imutável

- **Agente responsável exato:** `go-developer`
- **Comando para abrir worktree:** `kimi -w fut-05-ledger --agent go-developer`
- **Base de escopo:** FUT-05 de `docs/mvp/BACKLOG.md` + decisões fixadas no OpenAPI e na seção 0 deste plano.
- **Arquivos EXCLUSIVOS permitidos:**
  - `gateway/internal/ledger/**`
- **Arquivos PROIBIDOS:** `gateway/cmd/api/**`, `gateway/internal/team/**` (inclusive migration `002_mvp_slice.sql`), `gateway/internal/booking/**`, `gateway/internal/tasks/**`, `gateway/internal/auth/**`, `gateway/internal/token/**`, `gateway/go.mod`, `gateway/go.sum`, `docs/**`, `app/**`, `docker-compose.yml`.
- **Entregas obrigatórias e interface para FUT-09:**
  - Exportar `NewHandler(...)` e montagem `RegisterRoutes(mux *http.ServeMux, h *Handler)` (ou `Routes() http.Handler`) documentada para FUT-09. Acesso SQL direto a `game_sessions`, `game_rsvps`, `charges`, `ledger_entries`, `memberships` e `users` (join de leitura para nomes) — sem importar `team`, `booking` ou `tasks`. Usar `int64` para centavos.
  - `POST /api/teams/{teamId}/games/{gameId}/charges` (**somente `tesoureira`**; `presidente` e `membro` → `403`): lê `rent_amount_cents` e RSVP `confirmed`; `n == 0` → `422 NO_CONFIRMED_RSVP`; divisão `base = total / n`, `rem = total % n` com `+1` nas primeiras `rem` ordenadas por `rsvp_id` (`SUM` exato ao centavo). Idempotente por `UNIQUE (game_id, rsvp_id)` + `ON CONFLICT DO NOTHING` em transação; se rateio já existe, retorna a lista vigente sem duplicar nem alterar `PAID`/`VOID` → `200` `ChargesResponse`.
  - `GET /api/teams/{teamId}/games/{gameId}/charges` (qualquer membra do time) → `200` `ChargesResponse` (lista vazia antes do rateio). `displayName` = nome da usuária (`users.name`, com fallback e-mail se vazio) ou `guest_name`.
  - `POST /api/teams/{teamId}/charges/{chargeId}/settle` (**somente `tesoureira`**): transação única — insere `ledger_entries` (`kind='charge_payment'`, `signed_amount_cents = charge.amount_cents`, `charge_id`) e atualiza `status='PAID'` apenas se `PENDING`, protegido pelo índice único parcial. Se já `PAID`, retorna `200` com a cobrança sem segunda entrada no ledger. Se `VOID`, retorna `409 CHARGE_VOID`.
  - `POST /api/teams/{teamId}/charges/{chargeId}/reverse` (**somente `tesoureira`**): transação única — insere `ledger_entries` (`kind='reversal'`, `reverses_entry_id` = entrada original `charge_payment`, `signed_amount_cents` negativo, `note` do body ou default) e atualiza `charges.status = 'VOID'`. Se já estornada → `409 ALREADY_REVERSED`; se `PENDING` → `409 CHARGE_NOT_PAID`. **Proibido `UPDATE` ou `DELETE` em `ledger_entries`.**
  - `GET /api/teams/{teamId}/ledger` (qualquer membra) → `200` `{ balanceCents, entries }` com `balanceCents = COALESCE(SUM(signed_amount_cents), 0)` do time e `entries` por `created_at DESC` (`limit` query param default 50).
  - Todas as queries por `chargeId`/`gameId` incluem `team_id`. Testes unitários com fake/in-memory cobrindo centavos (20000/9 → 2×2223 + 7×2222), RBAC estrito (`presidente`/`membro` → `403` em rateio/settle/reverse), dupla baixa (sequencial e concorrente) com exatamente 1 entrada `charge_payment`, estorno devolvendo `balanceCents` ao valor anterior e duplo estorno sem nova linha, e cross-team `403`/`404` (inclusive `chargeId` do time B sob path do time A). Testes concorrentes reais de SQL rodam com `TEST_DATABASE_URL` (`t.Skip` sem ele).
- **Comando de aceite exato:** `cd gateway && go vet ./... && go test ./...`
- **Depende de:** tabelas da migration 002 definidas em ADR-001 §4 (migration física entregue por FUT-01). Compila e passa nos testes padrão sem FUT-01 mergeada.
- **Pode rodar em paralelo com:** FUT-01, FUT-02, FUT-03 (integração SQL real após merge da FUT-01).

---

## 7. Fila seguinte (NÃO liberar como issues ativas agora)

- **Após merge de FUT-01 (+ FUT-03/05):** FUT-07 (`tasks` Go, `go-developer`), FUT-04 (`jogo` Angular, depende de FUT-02/03), FUT-06 (`caixa` Angular, depende de FUT-02/05) e FUT-08 (`tarefas` Angular, depende de FUT-07).
- **Integração e fechamento:** FUT-09 (`main.go`/`main_test.go` Go, depende de FUT-03/05/07 mergeadas) e FUT-10 (shell Angular final + smoke da jornada, depende de FUT-02/04/06/08/09).
