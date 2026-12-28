# ADR-001 — Arquitetura do MVP Futebas em Go (`gateway/`) e Angular (`app/`)

- **Status:** Aprovado (Portão 2 — Tech Lead)
- **Data:** 2026-12-27
- **Contexto:** PRD (`docs/mvp/PRD-MVP.md`) e BACKLOG (`docs/mvp/BACKLOG.md`) aprovados. Auth JWT Bearer com refresh rotativo já existe e funciona em `gateway/internal/auth`, `gateway/internal/token` e `app/src/app/core/auth`. Não haverá `server/` novo, OTP, cookie HttpOnly ou reescrita de login.

## 1. Monólito modular e fronteiras de pacotes

Backend único no módulo `futebas/gateway` (`gateway/`), stdlib `net/http` (`http.ServeMux` com padrões `"MÉTODO /path/{param}"`) + `pgx/v5` (`pgxpool`).

- **Existentes (intocáveis):** `gateway/internal/auth` e `gateway/internal/token`. `booking`, `ledger`, `tasks` e `team` importam `auth` apenas para `AuthMiddleware` e `auth.UserIDFromContext(ctx)` — nunca editam esses pacotes.
- **Novos:** `gateway/internal/team`, `gateway/internal/booking`, `gateway/internal/ledger`, `gateway/internal/tasks`. Cada pacote exporta `Handler` e/ou `RegisterRoutes(mux *http.ServeMux, ...)` e recebe `pgxpool` (ou interface de repositório injetada para testes). Regras de negócio ficam em funções/métodos simples (`service.go`), HTTP em `handler.go`.
- **Isolamento entre domínios:** `booking`, `ledger` e `tasks` **não importam** uns aos outros nem `team`; leem/escrevem via SQL parametrizado (`$1`, `$2`) nas tabelas da migration 002. Helpers de checagem de membership ficam locais a cada pacote (regra dos 2 usos; sem pacote `shared`/`common` neste portão).

### Composição HTTP e ciclo de vida em `gateway/cmd/api/main.go`

Estado real hoje: `main.go` usa `http.ListenAndServe` sem timeouts/graceful shutdown e `authHandler.Routes()` devolve um mux próprio de `/auth`. `AuthMiddleware` é método de `*auth.Handler`. Como `internal/auth` não pode ser editado, **FUT-01** (única issue do Lote 1 dona de `main.go`) faz:

1. Extrair `newMux(deps...) http.Handler` compartilhado entre `main()` e testes (reusado em FUT-09): mux raiz delega subtree `"/auth/"` a `authHandler.Routes()` e `"/api/"` a `authHandler.AuthMiddleware(apiMux)` (assim toda rota `/api/...` exige JWT e devolve `401` sem Bearer).
2. Aplicar wrapper de CORS para `/api` no topo do handler (em `main.go`, sem tocar `auth`): origem de `CORS_ALLOWED_ORIGIN` (compose já passa `http://localhost:4200`; default dev `http://localhost:4200`), `Access-Control-Allow-Methods: GET, POST, PATCH, PUT, OPTIONS`, `Access-Control-Allow-Headers: Authorization, Content-Type`, preflight `OPTIONS` → `204`. Em dev local pelo Angular, `app/proxy.conf.json` também faz proxy de `"/api"` para `http://localhost:8080` (FUT-02).
3. Migrations no startup: `pool.Exec(ctx, auth.MigrationSQL)` primeiro (já existente) e logo depois `team.MigrationSQL` (`//go:embed migrations/002_mvp_slice.sql` em `gateway/internal/team/migrations.go` ou dentro de `team`), ambas idempotentes (`IF NOT EXISTS`).
4. `http.Server` com `ReadHeaderTimeout: 5s`, `ReadTimeout: 15s`, `WriteTimeout: 15s`, `IdleTimeout: 60s` e graceful shutdown via `signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)` + `srv.Shutdown` com timeout de 10s. `main.go` só volta a ser editado em FUT-09 (para plugar `booking`, `ledger` e `tasks` no mesmo `apiMux`).

## 2. Dependências e simplicidade evolutiva

- Manter exclusivamente as deps já em `gateway/go.mod`: `github.com/jackc/pgx/v5`, `github.com/golang-jwt/jwt/v5`, `github.com/MicahParks/keyfunc/v3`, `golang.org/x/crypto` + stdlib.
- **Proibido:** Gin, Echo, GORM, Fx/Wire, `goose`, pacotes novos em `go.mod` sem autorização humana prévia, métodos/funções genéricas em regra de negócio e pacote `shared` prematuro.
- Stripe fora do piloto. Se entrar em ciclo futuro aprovado, usar apenas SDK oficial `github.com/stripe/stripe-go` e migração posterior própria, nunca misturando saldo Stripe ao saldo interno.
- **Doutrina de simplicidade evolutiva:** regra dos 2 usos (só extrair abstração na 2ª necessidade real); funções ≤80 linhas; arquivos ≤250 linhas; zero pacote novo sem autorização.

## 3. Infra local, porta 5432 e testes

- Reutilizar `docker-compose.yml` da raiz (Postgres 16 + `gateway` + `angular` na 4200) e `gateway/docker-compose.yml` quando quiser subir só Postgres. Não criar compose paralelo. O proxy inline do compose raiz já encaminha `"/api"` para `http://gateway:8080` (ajustado neste portão).
- **Porta 5432:** livre na máquina neste portão (`ss` sem listener). Se houver Postgres local ocupando `5432`, alterar mapeamento de host no compose existente para `"5433:5432"` e apontar `DATABASE_URL` do host para `localhost:5433` (dentro do compose continua `postgres:5432`).
- **Rodar integração:** `docker compose -f gateway/docker-compose.yml up -d postgres`. Rodar a API aplica `001` e `002` no boot; para testes SQL diretos sem subir a API, aplicar o SQL via `docker exec -i <container_pg> psql -U futebas -d futebas < gateway/internal/team/migrations/002_mvp_slice.sql` e exportar `TEST_DATABASE_URL=postgres://futebas:futebas@localhost:5432/futebas?sslmode=disable`. Testes sem banco usam repositórios fake/em memória + `httptest` e testes SQL pulam com `t.Skip` quando `TEST_DATABASE_URL` está vazio — `go vet ./... && go test ./...` sempre passa offline.

## 4. Modelo de dados — Migration 002 (`002_mvp_slice.sql`, 7 tabelas novas, limite ≤9)

Reutiliza `users` por FK (sem alterá-la) e mantém `refresh_tokens` intacta. Todas as colunas monetárias em centavos são **`BIGINT`** (não `integer`). PKs `uuid DEFAULT gen_random_uuid()` e `created_at timestamptz NOT NULL DEFAULT now()` onde indicado. DDL idempotente (`CREATE TABLE IF NOT EXISTS`, `CREATE UNIQUE INDEX IF NOT EXISTS`).

| Tabela | Colunas, constraints e índices essenciais |
|---|---|
| `teams` | `id uuid PK`, `name text NOT NULL`, `kind text NOT NULL CHECK (kind IN ('racha_ancora','coletivo'))`, `weekday text NOT NULL DEFAULT ''`, `start_time text NOT NULL DEFAULT ''`, `venue_name text NOT NULL DEFAULT ''`, `rent_amount_cents BIGINT NOT NULL DEFAULT 0 CHECK (rent_amount_cents >= 0)`, `welcome_text text NOT NULL DEFAULT ''`, `invite_code text UNIQUE NOT NULL`, `created_by uuid NOT NULL REFERENCES users(id)`, `created_at timestamptz NOT NULL DEFAULT now()` |
| `memberships` | `team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE`, `user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE`, `role text NOT NULL CHECK (role IN ('presidente','tesoureira','membro'))`, `created_at timestamptz NOT NULL DEFAULT now()`, `PRIMARY KEY (team_id, user_id)` |
| `game_sessions` | `id uuid PK`, `team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE`, `starts_at timestamptz NOT NULL`, `closes_at timestamptz NOT NULL` (sempre `starts_at - interval '48 hours'` calculado no servidor), `venue_name text NOT NULL DEFAULT ''`, `rent_amount_cents BIGINT NOT NULL CHECK (rent_amount_cents >= 0)`, `created_by uuid NOT NULL REFERENCES users(id)`, `created_at timestamptz NOT NULL DEFAULT now()` |
| `game_rsvps` | `id uuid PK`, `game_id uuid NOT NULL REFERENCES game_sessions(id) ON DELETE CASCADE`, `user_id uuid NULL REFERENCES users(id) ON DELETE CASCADE`, `guest_name text NULL`, `status text NOT NULL CHECK (status IN ('confirmed','declined'))`, `is_first_time boolean NOT NULL DEFAULT false`, `created_at timestamptz NOT NULL DEFAULT now()`, `CHECK ((user_id IS NULL) <> (guest_name IS NULL))`; índices únicos parciais `(game_id, user_id) WHERE user_id IS NOT NULL` e `(game_id, lower(guest_name)) WHERE guest_name IS NOT NULL` |
| `charges` | `id uuid PK`, `team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE`, `game_id uuid NOT NULL REFERENCES game_sessions(id) ON DELETE CASCADE`, `rsvp_id uuid NOT NULL REFERENCES game_rsvps(id) ON DELETE CASCADE`, `amount_cents BIGINT NOT NULL CHECK (amount_cents > 0)`, `status text NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING','PAID','VOID'))`, `created_at timestamptz NOT NULL DEFAULT now()`, `UNIQUE (game_id, rsvp_id)` |
| `ledger_entries` | `id uuid PK`, `team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE`, `charge_id uuid NULL REFERENCES charges(id)`, `reverses_entry_id uuid NULL REFERENCES ledger_entries(id)`, `kind text NOT NULL CHECK (kind IN ('charge_payment','reversal'))`, `signed_amount_cents BIGINT NOT NULL CHECK (signed_amount_cents <> 0)`, `note text NOT NULL DEFAULT ''`, `created_by uuid NOT NULL REFERENCES users(id)`, `created_at timestamptz NOT NULL DEFAULT now()`; únicos parciais `UNIQUE (charge_id) WHERE kind = 'charge_payment'` e `UNIQUE (reverses_entry_id) WHERE kind = 'reversal'` |
| `task_occurrences` | `id uuid PK`, `team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE`, `game_id uuid NOT NULL REFERENCES game_sessions(id) ON DELETE CASCADE`, `kind text NOT NULL CHECK (kind IN ('bola','coletes','pagar_aluguel','levar_caixa','sumula'))`, `assignee_id uuid NULL REFERENCES users(id)`, `status text NOT NULL DEFAULT 'open' CHECK (status IN ('open','done','confirmed'))`, `due_date date NOT NULL`, `updated_at timestamptz NOT NULL DEFAULT now()`, `UNIQUE (game_id, kind)` |

**Ciclo do dinheiro e constraints:** rateio por comando explícito da `tesoureira` (`base = total / n`, `rem = total % n`, primeiras `rem` linhas ordenadas por `rsvp_id` recebem `+1`, `ON CONFLICT (game_id, rsvp_id) DO NOTHING`; se já rateado, retorna as cobranças vigentes sem reescrever `PAID`). `settle`: só `tesoureira`, transação única (`INSERT ledger_entries` + `UPDATE charges SET status='PAID' WHERE status='PENDING'`), idempotente (`200` se já `PAID`; `409 CHARGE_VOID` se `VOID`). `reverse`: só `tesoureira`, insere linha `reversal` com sinal negativo e `reverses_entry_id` preenchido e marca a cobrança `VOID` — cobrança `VOID` não é re-baixada (preserva o único parcial de `charge_payment`), e segundo estorno é bloqueado por `UNIQUE (reverses_entry_id)` (`409 ALREADY_REVERSED`). **Ledger é append-only:** proibido `UPDATE` ou `DELETE` em `ledger_entries`. `balanceCents = COALESCE(SUM(signed_amount_cents), 0)` do `team_id`.

**Fora do modelo / escopo:** `Match`/`MatchEvent`, placar ou súmula ao vivo, publicações sociais, marketplace/busca pública, tabelas de Stripe/webhook/custódia, fila offline de RSVP ou dinheiro, convites por WhatsApp/e-mail automáticos e permissões granulares de tarefa.

## 5. Regras transversais preservadas

- **JWT Bearer:** todas as rotas `/api/...` sob `authHandler.AuthMiddleware`; identidade sempre de `auth.UserIDFromContext(ctx)` (claim `sub`), nunca de header/body de usuário. Resposta de erro JSON `{ "error": { "code": "<CODE>", "message": "<PT-BR curto>" } }`.
- **Multi-tenancy server-side:** toda rota com `teamId` verifica `SELECT role FROM memberships WHERE team_id = $1 AND user_id = $2`. Sem membership → `403` ou `404` (padrão deste projeto: `403` quando o recurso é da coleção do time e `404` quando ID de sub-recurso não pertence ao `teamId`, sempre sem vazar dados). Queries por `gameId`, `chargeId` e `taskId` **sempre incluem `AND team_id = $n`** — passar ID do time B sob path do time A retorna `404`.
- **RBAC (PRD D2 — substitui o rascunho `TREASURER_ADMIN`/`MEMBER` do roteiro):** um papel por membership: `presidente` (gerencia papéis de membros via `PATCH .../role`, além de ler tudo e operar como membro), `tesoureira` (exclusiva para gerar rateio, dar baixa manual Pix e estornar; `presidente` e `membro` recebem `403` nessas três ações) e `membro` (lê racha/saldo/extrato, faz RSVP próprio e de convidadas, cria jogos e gerencia tarefas). Criador do time nasce `presidente`; `POST /api/teams/join` entra como `membro` de forma idempotente (papel existente nunca rebaixado).
- **Tarefas não são RBAC:** `task_occurrences` usa `assignee_id` e `status` próprios; qualquer membra do time pode assumir/concluir/confirmar sem alterar `memberships.role`.
- **Frontend:** Angular 22 zoneless em `app/` (`app/src/app/`), sem `provideRouter` (shell por signals), `@Service()` + Signals + Signal Forms, reutilizando `AuthService` e interceptor JWT existentes.
