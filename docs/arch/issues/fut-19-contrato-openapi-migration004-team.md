# FUT-19 — Contrato OpenAPI único do Lote 5, migration 004 idempotente e campos `valorAvulsoCents`/`ballHolder` em `team`

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-19-contrato-lote5 --agent go-developer`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes (`Agent`/`AgentSwarm` proibidos).
> Pode rodar em paralelo na mesma base com: FUT-20, FUT-21, FUT-22, FUT-23 (arquivos permitidos disjuntos — não invada pastas dos vizinhos). **Pré-condição:** docs deste Lote 5 (`BACKLOG.md`, `PLANO-LOTE5.md` e `docs/arch/issues/*`) commitados na `main` local com `git add` explícito, árvore de código limpa.

Implemente SOMENTE a issue FUT-19 abaixo.

Leia apenas: `docs/arch/openapi-slice1.yaml`, `gateway/internal/team/**` (service.go, handler.go, models.go, migrations.go, migrations/003_payment_periodicity.sql), `gateway/cmd/api/main.go` (só newPool), `docs/mvp/BACKLOG.md` (só seção FUT-19 e regras do Lote 5) e `docs/arch/PLANO-LOTE5.md` (§3). Não leia `AGENTS.md` da raiz (não existe), não releia cronogramas inteiros nem varra o repo; não leia pastas de outros domínios além do estritamente indicado para leitura de padrão.

- Agente/papel desta sessão: `go-developer`
- ID: `FUT-19`
- Título: Contrato OpenAPI único do Lote 5, migration 004 idempotente e campos `valorAvulsoCents`/`ballHolder` em `team`
- História: Como Tech Lead e time de implementação, quero um contrato OpenAPI único e o schema SQL idempotente do Lote 5 prontos antes do paralelismo, para que backend Go e frontend Angular trabalhem em worktrees isoladas sem divergência de contrato ou conflito de schema.
- Contexto:
  `docs/arch/openapi-slice1.yaml` já documenta `/auth/*`, `/api/teams`, `/games`, `/charges`, `/ledger`, `/tasks` e `/monthly-fees` no estilo OpenAPI 3.0 com `nullable: true`.
  FUT-19 replica a doutrina de FUT-13: fixa todo o contrato do Lote 5 e a migration 004 antes de qualquer outra issue de domínio; absorve P3-03.

## Escopo (implemente exatamente isto)

- Ler `docs/arch/openapi-slice1.yaml` completo nas seções existentes de `Team`/`CreateTeamRequest`/`MonthlyFeeItem`/`Game`/`AuthResult` para preservar 100% do que já existe e inserir apenas o delta abaixo.


### Delta EXATO do OpenAPI (FUT-19 é a ÚNICA história que edita `docs/arch/openapi-slice1.yaml`)

Manter `openapi: 3.0.x` e o estilo atual do arquivo (`nullable: true`, `$ref` para `#/components/responses/...`, segurança `bearerAuth`). Não renomear nem remover nenhuma rota/schema anterior. Todas as novas rotas ficam sob `/api/...`, exigem `bearerAuth` e usam parâmetros `$ref: "#/components/parameters/TeamId"` (e `GameId` quando houver; adicionar `ExternalId` e `PaymentTaskId` e `AvulsoId` em `components.parameters` no mesmo formato de `TeamId`). Erros documentados usam `{ "error": { "code", "message" } }` via `components.responses`.

**1. `Team` e `CreateTeamRequest` e `AuthResult`:**
- `Team.required` passa a incluir `valorAvulsoCents` e `ballHolder` (além dos atuais). Properties novas:
  - `valorAvulsoCents: { type: integer, format: int64, minimum: 0 }`
  - `ballHolder: { $ref: "#/components/schemas/BallHolder", nullable: true }`
- `CreateTeamRequest.properties` adiciona `valorAvulsoCents: { type: integer, format: int64, minimum: 0, default: 0 }` (NÃO entra em `required`).
- Schema novo `BallHolder`: `type: object`, `required: [kind, id, name]`, properties `kind: { type: string, enum: [member, external] }`, `id: { type: string, format: uuid }` (userId quando `member`, externalId quando `external`), `name: { type: string }`.
- Schema novo `SetBallHolderRequest`: `type: object`, sem `required`, properties `userId: { type: string, format: uuid, nullable: true }`, `externalId: { type: string, format: uuid, nullable: true }`. Descrição: ambos omitidos ou `null` limpa o responsável; os dois preenchidos simultaneamente é `400 VALIDATION_ERROR`.
- Em `AuthResult` (ou schema equivalente que contém `expiresIn` na linha ~755), atualizar `expiresIn` para `description: Segundos de validade do access token (3600 = 1 hora)` e `example: 3600` (ou `default: 3600` sem quebrar exemplos).

**2. Ball holder:**
- `PATCH /api/teams/{teamId}/ball-holder` (tag `Teams`, `summary` em PT-BR indicando exclusividade de `presidente`/`tesoureira`):
  - Body obrigatório JSON `SetBallHolderRequest`. Respostas: `"200"` com schema `$ref` de `Team`; `"400"`, `"401"`, `"403"`, `"404"`, `"422"` (usar apenas refs de responses existentes; `422` = alvo não é membro ativo do time nem externo ativo do time — descrição explícita).

**3. Externos fixos do racha (A3):**
- Schemas novos:
  - `ExternalParticipant`: `required: [id, teamId, nickname, active, createdAt]`, properties `id` uuid, `teamId` uuid, `nickname` string, `active` boolean, `createdAt` date-time.
  - `ExternalsResponse`: `required: [externals]`, `externals` array items `$ref` `ExternalParticipant`.
  - `CreateExternalRequest`: `required: [nickname]`, `nickname` string `minLength: 2, maxLength: 80`.
- Rotas:
  - `GET /api/teams/{teamId}/externals` (todos os papéis com membership): `"200"` `ExternalsResponse` (somente externos `active = true`); `"401"`, `"403"`.
  - `POST /api/teams/{teamId}/externals` (todos os papéis com membership): body `CreateExternalRequest` → `"201"` `ExternalParticipant`; `"400"`, `"401"`, `"403"`, `"409"` (`409` código `EXTERNAL_EXISTS` para apelido duplicado case-insensitive entre ativos do mesmo racha).
  - `DELETE /api/teams/{teamId}/externals/{externalId}` (todos os papéis com membership): `"204"` sem body; `"401"`, `"403"`, `"404"` (`404` quando não existe, já inativo ou pertence a outro team).

**4. Mensalidades (`fees`):**
- `MonthlyFeeItem`:
  - `required` passa a ser `[userId, externalId, isExternal, name, role, amountCents, status, paidAt]`.
  - `userId` vira `{ type: string, format: uuid, nullable: true }`; `role` vira `{ type: string, enum: [presidente, tesoureira, membro], nullable: true }` (inline ou ref com nullable conforme formato do arquivo — garantir YAML válido; em OpenAPI 3.0 `$ref` com `nullable` ao lado não propaga em todos parsers, então para `role` usar inline `type: string, enum: [...], nullable: true` e `userId` inline).
  - Adicionar `externalId: { type: string, format: uuid, nullable: true }` e `isExternal: { type: boolean }` (descrição: `userId` preenchido/`isExternal=false` para membros; `externalId` preenchido/`isExternal=true`/`role=null`/`userId=null` para externos fixos).
- Em `/api/teams/{teamId}/monthly-fees/{userId}/settle`: **remover a chave `"422"`** das responses (absorve P3-03), mantendo `"200"`, `"400"`, `"401"`, `"403"`, `"404"`.
- Nova rota `POST /api/teams/{teamId}/monthly-fees/externals/{externalId}/settle` (somente `tesoureira`):
  - Body opcional JSON (aceita vazio) inline ou reutilizando `MonthlyFeeSettleRequest` (`month` opcional `YYYY-MM`). Resposta `"200"` inline object `required: [externalId, month, amountCents, status, paidAt]`: `externalId` uuid, `month` string, `amountCents` integer int64, `status` string `enum: [PAID]`, `paidAt` date-time. Responses permitidas SOMENTE: `"200"`, `"400"`, `"401"`, `"403"`, `"404"` (sem 422). Descrição: baixa idempotente preserva `paidAt` original; mensalidade de externo exige `external_id` ativo no time (se inativo após gerado e ainda PENDING, pode ter sido removida → `404`).

**5. Jogos/reservas (B2/B3):**
- `POST /api/teams/{teamId}/games/ensure-next` (qualquer papel com membership; body opcional vazio):
  - Resposta `"200"` inline object `required: [games]`, `games` array items `$ref` `#/components/schemas/Game`. Descrição detalhada: para `paymentFrequency='mensal'`, garante idempotentemente as 3 próximas ocorrências futuras de `weekday`+`startTime` e devolve os jogos futuros relevantes (ao menos os 3 garantidos, ordenados `startsAt ASC` — fixar contrato: devolve a lista dos 3 próximos jogos após garantir, `[games]` com até 3 itens ordenados; se weekday/startTime inválidos devolve `200 { "games": [] }` sem criar). Para `diaria`, NÃO persiste nada e devolve `200 { "games": [] }` (o cliente usa `GET /games?upcoming=true` e projeções locais). Para `mensal` com weekday/startTime inválidos devolve `200 { "games": [] }`. Erros: `"400"`, `"401"`, `"403"`.
  - Leitura de `proximos-jogos` em mensal (fixada): `ensure-next` devolve `200 { "games": [...] }` com os 3 próximos `Game` completos ordenados por `startsAt ASC` (criados ou reutilizados). O componente `proximos-jogos` (FUT-30) usa essa resposta diretamente (`slice(0, 2)` para exibir 2 cards) sem GET extra; após RSVP chama `ensure-next` novamente para recarregar do servidor. Fixar exatamente esse comportamento no OpenAPI e em FUT-26/FUT-30.
- `POST /api/teams/{teamId}/games/confirm-date` (SOMENTE `presidente` ou `tesoureira`):
  - Body obrigatório inline object `required: [startsAt]`, `startsAt: { type: string, format: date-time }`.
  - Resposta `"200"` com `$ref` `Game` (devolve o jogo recém-criado OU o já existente no mesmo `team_id` e `starts_at` — sempre HTTP `200`, sem duplicar, sem sobrescrever jogo existente). Erros: `"400"` (data inválida ou passada — `startsAt <= now` retorna `400 VALIDATION_ERROR`), `"401"`, `"403"` (`FORBIDDEN_ROLE` para `membro`), `"404"` (cross-team inexistente).

**6. Avulsos de jogo (B5 — racha mensal):**
- Schemas novos:
  - `GameAvulsoStatus`: string `enum: [PENDING, PAID]`.
  - `GameAvulso`: `required: [id, gameId, name, isFirstTime, amountCents, status, paidAt, createdAt]`; properties `id` uuid, `gameId` uuid, `name` string, `isFirstTime` boolean, `amountCents` integer int64 minimum 0, `status` `$ref GameAvulsoStatus`, `paidAt` `{ type: string, format: date-time, nullable: true }`, `createdAt` date-time.
  - `GameAvulsosResponse`: `required: [avulsos]`, `avulsos` array items `$ref GameAvulso`.
  - `CreateGameAvulsoRequest`: `required: [name]`, properties `name` string `minLength: 2, maxLength: 80`, `isFirstTime` boolean `default: false`.
  - `SettleGameAvulsoResponse`: `required: [id, gameId, amountCents, status, paidAt]`, `id` uuid, `gameId` uuid, `amountCents` integer int64, `status` string `enum: [PAID]`, `paidAt` date-time.
- Rotas:
  - `GET /api/teams/{teamId}/games/{gameId}/avulsos` (qualquer membro do time): `"200"` `GameAvulsosResponse` (`avulsos: []` quando nenhum; funciona para qualquer jogo pertencente ao time); `"401"`, `"403"`, `"404"` (jogo inexistente ou de outro time).
  - `POST /api/teams/{teamId}/games/{gameId}/avulsos` (qualquer membro do time, SOMENTE em racha `mensal`): body `CreateGameAvulsoRequest` → `"201"` `GameAvulso` (`amountCents` snapshot de `teams.valor_avulso_cents` no momento do insert); `"400"` (nome inválido), `"401"`, `"403"`, `"404"`, `"409"` (código `AVULSO_EXISTS` em duplicidade case-insensitive no mesmo jogo, OU `LIST_CLOSED` quando lista fechada 48h — descrever os 2 códigos no summary/description do 409), `"422"` (código `AVULSO_ONLY_MONTHLY` quando racha não é `mensal`, com cenário explícito — `422` documentado COM uso real).
  - `POST /api/teams/{teamId}/avulsos/{avulsoId}/settle` (**`presidente` OU `tesoureira`**, body opcional vazio): `"200"` `SettleGameAvulsoResponse` (idempotente, preserva `paidAt` original); `"401"`, `"403"` (membro comum recebe 403 `FORBIDDEN_ROLE`; cross-team 403/404), `"404"`. Sem `"422"`.

**7. Quitação por tarefa (A4):**
- Schemas novos:
  - `PaymentTaskKey`: string `enum: [lavar_coletes, costurar_coletes, levar_bola, sumula_caixa, outros]`.
  - `PaymentTaskTargetType`: string `enum: [member, external]`.
  - `PaymentTaskItem`: `required: [id, targetType, targetId, targetName, taskKey, taskLabel, note, confirmedBy, createdAt]` — `id` uuid, `targetType` `$ref PaymentTaskTargetType`, `targetId` uuid, `targetName` string, `taskKey` `$ref PaymentTaskKey`, `taskLabel` string, `note` string, `confirmedBy` uuid, `createdAt` date-time.
  - `PaymentTasksResponse`: `required: [items]`, `items` array items `$ref PaymentTaskItem`.
  - `CreatePaymentTaskRequest`: `required: [targetType, targetId, taskKey]`, properties `month` string pattern `^\\d{4}-\\d{2}$` (ou `example: "2027-01"` sem pattern complexo — usar `pattern: '^[0-9]{4}-(0[1-9]|1[0-2])$'` escapado corretamente no YAML com aspas simples), `gameId` uuid, `targetType` `$ref`, `targetId` uuid, `taskKey` `$ref`, `note` string `maxLength: 200`. Descrição: exatamente um de `month` ou `gameId` deve ser informado (senão `400`); `taskKey='outros'` exige `note` com 3..200 caracteres após trim (senão `400`); demais keys permitem `note` vazio.
- Rotas:
  - `GET /api/teams/{teamId}/payment-tasks` (qualquer membro): query params opcionais inline `month` (string `YYYY-MM`) e `gameId` (uuid) — exatamente um obrigatório na prática (`400` se ambos ou nenhum). Resposta `"200"` `PaymentTasksResponse`; `"400"`, `"401"`, `"403"`.
  - `POST /api/teams/{teamId}/payment-tasks` (**`presidente` ou `tesoureira`**): body `CreatePaymentTaskRequest` → **`"200"` `PaymentTaskItem`** (upsert idempotente por alvo+período: substitui tarefa/nota do mesmo alvo+período sem duplicar linha, sempre HTTP `200`). Erros: `"400"` (período ambíguo/formato ou `outros` sem nota válida), `"401"`, `"403"` (`FORBIDDEN_ROLE` para membro), `"404"` (gameId de outro team), `"422"` (código `TARGET_NOT_IN_TEAM` com cenário explícito: `targetId` não é membro ativo do time nem externo ativo do time).
  - `DELETE /api/teams/{teamId}/payment-tasks/{paymentTaskId}` (**`presidente` ou `tesoureira`**): `"204"` (idempotente — se ID não existir mas time for o do path, ou não existir globalmente, comportamento definido: `204` quando já inexistente e pertencente/ausente sem vazar cross-team? Para não vazar cross-team, definir: apaga filtrando por `team_id` e retorna **`204` sempre após checar membership e papel no `teamId` do path**, mesmo quando `paymentTaskId` não existe). Erros: `"401"`, `"403"`.


- Criar `gateway/internal/team/migrations/004_lote5_home_racha_jogos.sql` 100% idempotente (segundo EXEC consecutivo sem erro nem objetos duplicados), usando `ADD COLUMN IF NOT EXISTS`, `CREATE TABLE IF NOT EXISTS`, `CREATE [UNIQUE] INDEX IF NOT EXISTS` e constraints adicionadas via blocos `DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = ...) THEN ALTER TABLE ... ADD CONSTRAINT ...; END IF; END $$;` (escolher `conname` único e filtrar `conrelid` quando apropriado). Conteúdo exato:
- (a) Em `teams`: `valor_avulso_cents integer NOT NULL DEFAULT 0` com CHECK `valor_avulso_cents >= 0`; `ball_holder_user_id uuid NULL REFERENCES users(id)`; `ball_holder_external_id uuid NULL` (FK para `team_externals(id)` adicionada DEPOIS de criar `team_externals`, via bloco `DO $$` usando `REFERENCES team_externals(id)` ou constraint nomeada — garantir que re-execução funcione); CHECK nomeado garantindo no máximo 1 não-nulo: `(ball_holder_user_id IS NOT NULL)::int + (ball_holder_external_id IS NOT NULL)::int <= 1`.
- (b) Tabela `team_externals`: `id uuid PRIMARY KEY DEFAULT gen_random_uuid()`, `team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE`, `nickname text NOT NULL`, `active boolean NOT NULL DEFAULT true`, `created_by uuid NULL REFERENCES users(id)`, `created_at timestamptz NOT NULL DEFAULT now()`, `removed_at timestamptz NULL`. Criar `CREATE UNIQUE INDEX IF NOT EXISTS team_externals_active_nickname_idx ON team_externals (team_id, lower(nickname)) WHERE active;` e índice de consulta por `(team_id)` ativo.
- (c) FK de `teams.ball_holder_external_id REFERENCES team_externals(id)` via bloco `DO $$` idempotente (ou referência adicionada após criação da tabela na mesma migration, usando `ALTER TABLE ... ADD CONSTRAINT ... FOREIGN KEY ...` dentro do guard `pg_constraint`).
- (d) Em `game_rsvps`: `ADD COLUMN IF NOT EXISTS external_participant_id uuid NULL REFERENCES team_externals(id) ON DELETE CASCADE` e índice único parcial `CREATE UNIQUE INDEX IF NOT EXISTS game_rsvps_game_external_idx ON game_rsvps (game_id, external_participant_id) WHERE external_participant_id IS NOT NULL;`. NÃO remover nem alterar o CHECK existente `(user_id IS NULL) <> (guest_name IS NULL)` nem os índices únicos atuais de RSVP (externos serão gravados com `user_id=NULL`, `guest_name=nickname`, `external_participant_id` preenchido — passam no CHECK atual).
- (e) Em `monthly_fees`: `ALTER TABLE monthly_fees ALTER COLUMN user_id DROP NOT NULL;` (idempotente por natureza no Postgres), `ADD COLUMN IF NOT EXISTS external_id uuid NULL REFERENCES team_externals(id) ON DELETE CASCADE`; CHECK nomeado `((user_id IS NOT NULL) AND (external_id IS NULL)) OR ((user_id IS NULL) AND (external_id IS NOT NULL))` (compatível com todas as linhas antigas que têm `user_id` não-nulo); índice único parcial `CREATE UNIQUE INDEX IF NOT EXISTS monthly_fees_team_month_external_idx ON monthly_fees (team_id, reference_month, external_id) WHERE external_id IS NOT NULL;`. Manter índice único existente de `(team_id, reference_month, user_id)` (linhas com `user_id NULL` não colidem nesse índice no Postgres).
- (f) Tabela `game_avulsos`: `id uuid PRIMARY KEY DEFAULT gen_random_uuid()`, `game_id uuid NOT NULL REFERENCES game_sessions(id) ON DELETE CASCADE`, `name text NOT NULL`, `is_first_time boolean NOT NULL DEFAULT false`, `amount_cents integer NOT NULL CHECK (amount_cents >= 0)` (adicionar check via DO block nomeado em vez de inline se preferir uniformidade — inline em CREATE TABLE IF NOT EXISTS também é idempotente), `status text NOT NULL DEFAULT 'PENDING'` (CHECK `status IN ('PENDING','PAID')`), `paid_at timestamptz NULL`, `paid_by uuid NULL REFERENCES users(id)`, `created_by uuid NOT NULL REFERENCES users(id)`, `created_at timestamptz NOT NULL DEFAULT now()`. Índice único por expressão `CREATE UNIQUE INDEX IF NOT EXISTS game_avulsos_game_lower_name_idx ON game_avulsos (game_id, lower(name));` e índice por `(game_id)`.
- (g) Tabela `payment_task_settlements`: `id uuid PRIMARY KEY DEFAULT gen_random_uuid()`, `team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE`, `reference_month date NULL`, `game_id uuid NULL REFERENCES game_sessions(id) ON DELETE CASCADE`, `target_user_id uuid NULL REFERENCES users(id) ON DELETE CASCADE`, `target_external_id uuid NULL REFERENCES team_externals(id) ON DELETE CASCADE`, `task_key text NOT NULL` (CHECK `task_key IN ('lavar_coletes','costurar_coletes','levar_bola','sumula_caixa','outros')`), `task_label text NOT NULL`, `note text NOT NULL DEFAULT ''`, `confirmed_by uuid NOT NULL REFERENCES users(id)`, `created_at timestamptz NOT NULL DEFAULT now()`. CHECKs nomeados via DO block: exatamente um período (`(reference_month IS NOT NULL)::int + (game_id IS NOT NULL)::int = 1`), exatamente um alvo (`(target_user_id IS NOT NULL)::int + (target_external_id IS NOT NULL)::int = 1`). Criar 4 índices únicos parciais garantindo 1 linha por alvo+período: `(team_id, reference_month, target_user_id) WHERE game_id IS NULL AND target_user_id IS NOT NULL`, idem para `target_external_id`, e `(game_id, target_user_id) WHERE reference_month IS NULL AND target_user_id IS NOT NULL`, idem para `target_external_id`.
- Em `migrations.go` (ou novo `migrations_lote5.go` em `gateway/internal/team/`): exportar `Lote5MigrationSQL` embutido via `//go:embed migrations/004_lote5_home_racha_jogos.sql` sem alterar `MigrationSQL` nem `PaymentMigrationSQL`. Em `gateway/cmd/api/main.go`, editar SOMENTE `newPool` para executar `pool.Exec(ctx, team.Lote5MigrationSQL)` imediatamente após `team.PaymentMigrationSQL`, com mensagem de erro `fmt.Errorf(...)` contextualizada e fechando pool em caso de erro como as migrations anteriores fazem.
- Em `gateway/internal/team/` (Go): adicionar `ValorAvulsoCents int64` (json `valorAvulsoCents`) em `Team` e `CreateTeamInput`, validar `>= 0` em `CreateTeam` (`400 VALIDATION_ERROR` se negativo, default `0` quando omitido) e persistir/devolver em `INSERT` e todas as leituras (`GetForMember`, `ListByUser`, `FindByInviteCode`/`Join` e equivalentes — localizar todos os pontos que montam `Team` para não deixar `0` falso ou scan desalinhado).
- Em `Team` adicionar `BallHolder *BallHolderInfo` com `type BallHolderInfo struct { Kind string `json:"kind"`; ID string `json:"id"`; Name string `json:"name"` }` (json `ballHolder`, retorna `null` quando nenhum responsável). Preencher de forma consistente em todas as leituras de `Team` (ex.: subqueries escalares ou helper de hidratação que busque `users.name` quando `ball_holder_user_id` não-nulo e `team_externals.nickname` quando `ball_holder_external_id` não-nulo — cuidado para externo removido: se `active=false` ou inexistente, pode continuar exibindo nome histórico ou limpar; recomendado buscar `nickname` independentemente de `active` para exibição histórica e validar `active=true` só na escrita do PATCH).
- Implementar em `team` handler/service/rota `PATCH /api/teams/{teamId}/ball-holder` (já registrado via `team.RegisterRoutes` — não criar novo registrar em `domainRegistrars`): body `{ userId?: string|null, externalId?: string|null }`. Regras: exige membership e role `presidente` ou `tesoureira` naquele `team_id` (`403 FORBIDDEN_ROLE` para `membro`, `401` sem Bearer, `403`/`404` cross-team); ambos `userId` e `externalId` preenchidos → `400 VALIDATION_ERROR`; ambos nulos/omitidos limpa (`SET ball_holder_user_id=NULL, ball_holder_external_id=NULL`); `userId` preenchido exige membership desse usuário no `team_id` (`422` com código `BALL_HOLDER_NOT_IN_TEAM` quando inválido) e grava `ball_holder_user_id`/`external_id=NULL`; `externalId` preenchido exige linha em `team_externals` com mesmo `team_id` e `active=true` (`422` caso contrário) e grava `ball_holder_external_id`/`user_id=NULL`. Retorna `200` com o `Team` completo atualizado (`Team` já deve conter `role` do solicitante para esse time — conferir como `GetForMember` preenche `role`).
- Testes: unitários com fake repository (ou `httptest` com handler/service de repo fake) passando sem Postgres cobrindo `valorAvulsoCents` default/negativo, PATCH ball-holder por papel (`presidente` e `tesoureira` passam, `membro` 403, cross-team 403/404, ambos preenchidos 400, limpeza null, alvo de outro time 422, externo ativo aceito), e testes SQL de migration/CRUD com `TEST_DATABASE_URL` (`t.Skip` sem banco) provando 2x seguidas da migration 004 (após 001/002/003), defaults de rachas antigos, unicidade parcial de externo ativo, CHECK de `monthly_fees` XOR e `paid_at` não afetado. Garantir que o E2E existente `main_test.go` continua passando.

### Regras invioláveis do papel (Lote 5)
- Backend exclusivamente Go stdlib `net/http` (`http.ServeMux` com padrões `"MÉTODO /caminho/{param}"`) + `pgx` SQL parametrizado (`$1, $2...`); zero framework HTTP novo, zero dependência nova (`go.mod`/`go.sum` intocados).
- Toda rota `/api/...` fica sob `auth.AuthMiddleware` e checa membership via SQL em `memberships` com `auth.UserIDFromContext(ctx)`. Nunca confiar em `teamId`/`gameId`/`userId` do cliente sem filtrar por `team_id` na SQL. Cross-team retorna `403`/`404` sem vazar existência. Erro JSON `{ "error": { "code": "...", "message": "<PT-BR curto>" } }`.
- Papéis reais de `memberships.role`: `'presidente'`, `'tesoureira'`, `'membro'` (a string é `'tesoureira'`, mesmo quando o texto do produto diz tesoureiro).
- Pacotes de domínio não importam `internal/team`, `internal/fees`, `internal/ledger`, `internal/booking` entre si nem `internal/auth` além de `auth.AuthMiddleware`/`auth.UserIDFromContext` — ler/escrever tabelas vizinhas via SQL `pgx` direto parametrizado. Não importar `ledger` em domínio isolado.
- Migration existente `002_mvp_slice.sql` e `003_payment_periodicity.sql` intocadas. Toda mudança de banco do Lote 5 está na migration nova `004_lote5_home_racha_jogos.sql` (idempotente, criada na FUT-19); histórias posteriores NÃO editam migrations — se schema estiver divergente do contrato, parar e reportar bloqueio.
- Testes unitários de service/handler/repository fake DEVEM passar sem Postgres (`go test ./...` verde sem `TEST_DATABASE_URL`). Testes SQL adicionais usam `TEST_DATABASE_URL` com `t.Skip` somente quando ausente (seguindo o padrão de isolação de schema de `fees`).

## Fora de escopo

- Não implementar CRUD de `/externals` (FUT-25), lógica de `fees` (FUT-24), rotas novas de `booking` (FUT-26), `avulsos` (FUT-27) nem `paymenttasks` (FUT-32) — FUT-19 entrega OpenAPI + migration 004 + `valorAvulsoCents`/`ballHolder` em `team`.
- Não editar `002` nem `003`, `gateway/internal/fees/**`, `booking/**`, `ledger/**`, `token/**`, `auth/**`, `go.mod`/`go.sum` nem qualquer arquivo em `app/`.
- Não montar novos registros em `domainRegistrars` em `main.go` (novas rotas desta issue ficam em `team.RegisterRoutes`; `main.go` só muda em `newPool`).
- Não editar nenhum arquivo de outra história em paralelo neste lote; não tocar `docs/**` (exceto onde explicitamente permitido acima).

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `docs/arch/openapi-slice1.yaml`
- `gateway/internal/team/**` (incluindo `migrations/004_lote5_home_racha_jogos.sql` e `migrations.go`/novo arquivo de embed)
- `gateway/cmd/api/main.go` (SOMENTE função `newPool`)
- `gateway/cmd/api/main_test.go` (SOMENTE se indispensável para subida/isolamento da nova migration nos testes, sem alterar asserções de negócio existentes)

## Critérios de Aceite verificáveis

- `docs/arch/openapi-slice1.yaml` é YAML válido e contém todas as rotas/schemas anteriores inalterados (exceto o delta explícito de `Team`, `CreateTeamRequest`, `MonthlyFeeItem`, `expiresIn` e remoção do `422` em `/monthly-fees/{userId}/settle`) e exatamente as 11 novas rotas e schemas desta spec com envelopes/campos/códigos conforme `PLANO-LOTE5.md`.
- Aplicar `001`/`002`/`003` e rodar `004` **duas vezes seguidas** não gera erro nem objetos duplicados; rachas pré-existentes recebem `valor_avulso_cents=0` e `ballHolder=null`; constraints XOR de `monthly_fees` e `payment_task_settlements` e unicidade parcial funcionam em Postgres real.
- `POST /api/teams` sem `valorAvulsoCents` retorna `valorAvulsoCents: 0` (retrocompatível) e com `valorAvulsoCents: 2500` persiste/retorna `2500` (negativo → `400`); PATCH `/api/teams/{teamId}/ball-holder` aceita membro e externo ativo, limpa com null, bloqueia `membro` com `403` e rejeita alvo de outro time sem alterar o racha.
- Testes novos rodam sem Postgres (fakes/httptest) e os de integração SQL são pulados apenas com `t.Skip` quando `TEST_DATABASE_URL` está ausente; suíte completa Go passa (`go vet ./... && go test ./...`) e build Go passa.

## Comando de teste e aceite

- Comando(s) de aceite: `cd gateway && gofmt -l internal/team cmd/api (vazio) && go vet ./... && go build ./... && go test ./... (e com TEST_DATABASE_URL local quando disponível)` (no Linux/bash execute separadamente cada `cd ... && ...` necessário sem repetir `cd` redundante inválido).

## Regras de execução e handoff

1. Se precisar de alteração fora da sua lista de arquivos permitidos (contrato OpenAPI, migration já congelada, `main.go` fora da função permitida, arquivo de outro domínio), NÃO altere: pare, registre o bloqueio e sugira issue separada.
2. Backend reutiliza auth JWT (`auth.AuthMiddleware`, `auth.UserIDFromContext`) e `pgx` SQL parametrizado; frontend reutiliza `AuthService`/`TeamContext` existentes sem reescrevê-los. Não adicione dependências novas.
3. Durante o desenvolvimento, rode comandos focados (Go: `cd gateway && go test ./internal/<pacote>/...`; Angular: `cd app && npx ng test --include='...' --watch=false` ou `npx vitest run <arquivo>` conforme scripts de `app/package.json` — verifique `app/package.json` para o script correto). Não repita build completo/E2E inteiro a cada edição.
4. No final, rode UMA vez os comandos de aceite completos desta issue (`cd gateway && go vet ./... && go test ./... && go build ./...` para Go; `cd app && npm run test:run && cd app && npm run build` para Angular) e informe o resultado real. Nunca invente teste passando nem omita falha causada por fora do escopo — declare o que ficou bloqueado/não verificado com a saída real.
5. Proibido `git push`, merge em `main` ou commit em `main`. Não rode `git add -A` com `node_modules` symlinkado. Deixe as alterações na worktree para `qa-reviewer` e humano/Tech Lead revisarem.
6. Handoff final em até 15 linhas nos blocos: `Status` / `Entregue (testado e executado)` / `Escrito mas não verificado` / `Arquivos alterados/criados` / `Testes executados e resultado real` / `Decisão, assunção ou bloqueio`.

## Notas específicas de execução para esta issue

Você também absorve **P3-03** (`docs/arch/issues/p3-03-openapi-422-settle-sem-uso.md`): remover apenas a chave `"422"` do `POST /api/teams/{teamId}/monthly-fees/{userId}/settle` no OpenAPI (o backend de `fees` não emite 422) e garantir que o novo settle de externo e o settle de avulso NÃO declarem `422` (não têm cenário 422), enquanto `POST .../payment-tasks` e `PATCH .../ball-holder` e `POST .../games/{gameId}/avulsos` declaram `422` porque têm cenários 422 explícitos definidos neste prompt. Preserve o estilo YAML exato do arquivo e valide o YAML parseando com Go/Python disponível ou inspeção estrita de indentação.
