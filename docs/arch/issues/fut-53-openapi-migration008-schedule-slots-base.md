# FUT-53 — Contrato OpenAPI do Lote 7, migration 008 (`schedule_slots`/`has_ball`) e `scheduleSlots` base no CRUD de `team`

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-53-ux-mensal-base --agent go-developer`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes (`Agent`/`AgentSwarm` proibidos).
> Pode rodar em paralelo na mesma base com: **FUT-58** (`frontend-angular` em `core/team`). **Pré-condição:** base `main` local limpa. Esta é a ÚNICA issue do Lote 7 que edita `docs/arch/openapi-slice1.yaml` e cria migration nova.

Implemente SOMENTE a issue FUT-53 abaixo.

Leia apenas (economia de tokens — PROIBIDO ler `docs/mvp/BACKLOG.md` inteiro, cronogramas ou varrer o repo): `gateway/internal/team/migrations.go`, `gateway/internal/team/migrations/007_mensal_config_audit.sql` (referência de estilo idempotente), `gateway/internal/team/migrations/003_payment_periodicity.sql` (referência `weekday`/`start_time`), `gateway/internal/team/models.go`, `gateway/internal/team/normalize.go`, `gateway/internal/team/repo.go`, `gateway/internal/team/service.go`, `gateway/internal/team/handler.go` (trechos de create/get team), `gateway/internal/team/mensal_create_test.go` (só para compatibilidade de testes), `gateway/cmd/api/main.go` (linhas 95–126 do `newPool`) e `gateway/cmd/api/main_test.go`. Em `docs/arch/openapi-slice1.yaml` use Grep + Read localizado apenas em `Team`, `CreateTeamRequest`, `UpdateTeamConfigRequest`, `LedgerResponse`, `Game` e rotas `/api/teams/{teamId}/members`, `/externals`, `/ledger`. Em `docs/arch/PLANO-LOTE7.md` leia apenas as seções `3.1` a `3.7` (Grep `## 3.` + Read localizado) — não leia o restante.

- Agente/papel desta sessão: `go-developer`
- ID: `FUT-53`
- Título: Contrato OpenAPI Lote 7 congelado, migration 008 e `scheduleSlots` por pares dia+horário no create/read de `team`
- História: Como organizadora de um racha mensal, quero cadastrar múltiplos dias com horários próprios persistidos em contrato único, para que todas as frentes de backend e frontend evoluam em paralelo sem conflito.
- Área de arquivos exclusiva: `gateway/` (para `go-developer`; exceção documentada e única desta issue: `docs/arch/openapi-slice1.yaml`, como em FUT-37)
- Contexto: Lote 6 já tem `teams.weekdays text[]` e `start_time` único; `POST /teams` e `GET` de `team` já sincronizam `weekday = weekdays[0]`. O Lote 7 exige horário por dia sem quebrar racha diária nem clientes antigos que mandam só `weekdays`. Migration 008 será também referenciada por nome exportado nos testes SQL de `booking`, `fees` e `ledger` (FUT-54..57).

## Escopo (implemente exatamente isto)

1. **Migration 008 (`gateway/internal/team/migrations/008_ux_mensal.sql`) + embed + boot:**
   - Criar o `.sql` **idempotente** (rodar 2x seguidas sem erro) contendo exatamente os 3 `ALTER TABLE ... ADD COLUMN IF NOT EXISTS`:
     - `ALTER TABLE teams ADD COLUMN IF NOT EXISTS schedule_slots jsonb NOT NULL DEFAULT '[]'::jsonb;`
     - `ALTER TABLE memberships ADD COLUMN IF NOT EXISTS has_ball boolean NOT NULL DEFAULT false;`
     - `ALTER TABLE team_externals ADD COLUMN IF NOT EXISTS has_ball boolean NOT NULL DEFAULT false;`
   - Não alterar nem remover `ball_holder_user_id`, `ball_holder_external_id`, `weekdays`, `weekday`, `start_time`, checks ou índices existentes; não criar tabelas novas; não editar os `.sql` 002–007.
   - Em `migrations.go` adicionar (sem tocar nas variáveis antigas): `//go:embed migrations/008_ux_mensal.sql` em `var Lote7UxMigrationSQL string` (comentário explicativo em Go doc).
   - Em `gateway/cmd/api/main.go` (`newPool`), logo após o bloco de `team.MensalConfigAuditMigrationSQL` (linhas 121–124), executar `pool.Exec(ctx, team.Lote7UxMigrationSQL)` com mesmo tratamento de erro (`pool.Close()`, `return nil, fmt.Errorf("aplicar migration ux mensal lote 7: %w", err)`). Não alterar registro de rotas nem qualquer outra linha de `main.go`.

2. **`scheduleSlots` no modelo e CRUD de `team` (create/get/list):**
   - Definir tipo exportado `ScheduleSlot` em `models.go` (ou `schedule_slots.go` novo na pasta `team/`):
     ```go
     type ScheduleSlot struct {
         Weekday   string `json:"weekday"`
         StartTime string `json:"startTime"`
     }
     ```
   - `Team` passa a ter `ScheduleSlots []ScheduleSlot` com tag `json:"scheduleSlots"` (emissão sempre presente como array — nunca `null` quando vazio, usar `[]ScheduleSlot{}`). `CreateTeamRequest` (ou struct de input usada no create — conferir nome real em `models.go`) passa a aceitar `ScheduleSlots []ScheduleSlot` opcional (`json:"scheduleSlots,omitempty"`). Se `UpdateTeamConfigRequest` estiver em pacote `team`, pode adicionar campo opcional correspondente para compilar com o OpenAPI, **mas não implementar a lógica de PATCH** (fica para FUT-54).
   - Repositório (`repo.go` / helpers de scan): incluir `schedule_slots` nos SELECT/RETURNING/INSERT de `teams` de forma consistente (scan em `jsonb` via `[]byte`/`json.RawMessage` + `json.Unmarshal` tolerante: vazio/`null` → slice vazia). Em `INSERT` de create gravar o JSON normalizado dos slots (ou `'[]'::jsonb` quando diária/fallback — gravar sempre os slots efetivos no mensal facilita). Garantir que **todos** os pontos de scan de `Team` no pacote `team` continuam compilando e com a mesma quantidade de colunas.
   - Funções puras testáveis em `team` (ex.: `normalizeScheduleSlots(input []ScheduleSlot, weekdays []string, legacyWeekday, startTime string, isMonthly bool) (slots []ScheduleSlot, weekdaysOut []string, weekdayOut, startTimeOut string, err error)`):
     - Se `!isMonthly` (diária): ignora `input` e retorna slots vazios, preservando exatamente `weekdays`/`weekday`/`startTime` de hoje (não enviar `scheduleSlots` não pode mudar nenhum valor da diária).
     - No mensal: se `input` (lista não-vazia) vier no body: exigir `1 <= len <= 7`; validar cada `Weekday` com o normalizador canônico já existente (`ParseRachaWeekday` ou helper de `normalize.go` usado para `weekdays`) convertendo para forma longa canônica (`'segunda-feira'`…`'domingo'`); rejeitar dia repetido (pelo mesmo `time.Weekday`) e `StartTime` inválido (`HH:MM` 24h estrito — validar parse com `time.Parse("15:04", ...)` e exigir formato canônico `15:04` de 5 chars; normalizar com `.Format("15:04")`); erro → `400 VALIDATION_ERROR` com mensagem PT-BR curta. Retornar slots na ordem enviada e sincronizar `weekdaysOut` = weekdays canônicos em ordem, `weekdayOut = slots[0].Weekday`, `startTimeOut = slots[0].StartTime`.
     - Se `input` vier `nil`/vazio no mensal (fallback retrocompatível): montar a partir de `weekdays` (se não-vazio, deduplicando) ou `[legacyWeekday]` usando `startTime` efetivo do request/banco — sem exigir `scheduleSlots` de clientes antigos. Se não houver dia algum válido, manter o comportamento de validação atual do create mensal.
     - `Team.ScheduleSlots` em leitura: quando coluna `schedule_slots` estiver `[]`, calcular por esse mesmo fallback a partir de `weekdays`/`weekday` e `start_time` (sem fazer UPDATE no banco em GET).

3. **OpenAPI (`docs/arch/openapi-slice1.yaml`) — delta completo e congelado do Lote 7:**
   - Preservar 100% das rotas, schemas e chaves anteriores (Lote 6 inclusive). Adicionar:
     - Schema `ScheduleSlot` (`type: object`, `required: [weekday, startTime]`, propriedades `weekday: { type: string }`, `startTime: { type: string, pattern: '^([01]\\d|2[0-3]):[0-5]\\d$', example: "10:00" }`).
     - Em `Team`: `scheduleSlots` (`type: array`, `items: { $ref: '#/components/schemas/ScheduleSlot' }`, não-nullable, default `[]`, descrição resumindo fallback de `weekdays`). Em `CreateTeamRequest`: `scheduleSlots` opcional (mesmo array ref). Em `UpdateTeamConfigRequest` (ou schema do PATCH de config — usar nome real do YAML via Grep): `scheduleSlots` opcional (`minItems: 1`, `maxItems: 7`, `uniqueItems: false` — unicidade de `weekday` explicada em `description`), descrição de RBAC (`presidente`) e sincronia.
     - `PUT /api/teams/{teamId}/ball-holders` sob security Bearer existente: body `BallHolderFlagRequest` (`required: [targetType, targetId, hasBall]`, `targetType` enum `['member','external']`, `targetId` string uuid, `hasBall` boolean), `200` `BallHolderFlagResponse` (`targetType`, `targetId`, `hasBall`), erros `401`, `403`/`FORBIDDEN_ROLE`, `404` cross-team, `409 TEAM_LOCKED`, `422 TARGET_NOT_IN_TEAM`.
     - Em schemas de item de `GET /members` (`members` items) e de `externals` (`ExternalParticipant`/item usado em `GET /externals` — ver nome real no YAML): adicionar `hasBall: { type: boolean, default: false }` (opcional no YAML para compatibilidade de clients antigos, mas servidor envia sempre). Documentar que legado `PATCH /ball-holder` e `ballHolder` de `Team` permanecem inalterados.
     - `POST /api/teams/{teamId}/monthly-fees/task-settle`: body `TaskSettleMonthlyFeeRequest` (`required: [month, targetType, targetId, taskKey]`, `month` string pattern `^\d{4}-\d{2}$`, `targetType` enum `member|external`, `targetId` uuid, `taskKey` enum `lavar_coletes|costurar_coletes|levar_bola|sumula_caixa|outros`, `note` string opcional `maxLength: 200`); resposta `200` referenciando schema do item de pagamento por tarefa **já existente no OpenAPI** (encontrar via Grep `PaymentTaskItem` ou schema usado em `/payment-tasks`; se o nome for outro, referenciar o existente — NÃO criar schema duplicado conflitante). Erros `400 VALIDATION_ERROR`, `401`, `403 FORBIDDEN_ROLE`/`FORBIDDEN`, `404` cross-team, `409 TEAM_LOCKED` e `409 MONTHLY_FEE_ALREADY_PAID`, `422 TARGET_NOT_IN_TEAM`. Na descrição documentar regra: mensal-only, `PAID` com `payment_entry_id` NULL (sem entrada no Caixa), reduz `remainingCents`, upsert de `payment_task_settlements` por mês/alvo e log append-only; `/reverse` existentes passam a reverter também a tarefa associada (adicionar nota na `description` das rotas `/reverse` existentes sem mudar response schemas).
     - Em `GET /api/teams/{teamId}/ledger`: adicionar query parameter `offset` (`in: query`, `required: false`, schema `type: integer`, `minimum: 0`, `default: 0`) e documentar `limit` aceitando `1..100` (default `50` quando omitido) e ordenação `created_at DESC, id DESC`. Em `LedgerResponse` adicionar `hasMore: { type: boolean, default: false }` (não-remover `balanceCents` nem `entries`; adicionar `hasMore` em `required` se `required` já existir com `balanceCents`/`entries`, pois servidor sempre emite).
     - Na `description` do schema da resposta de jogos (`Game`/`confirmed` ou rota `GET /games`): documentar que em racha `mensal` a lista `confirmed` e `confirmedCount` projetam membros e externos ativos que não marcaram `declined` (além de confirmados explícitos), sem gravar RSVP fictício, enquanto `diaria` mantém RSVP explícito.

## Fora de escopo

- Implementar lógica de `PATCH /teams/{id}` para `scheduleSlots` (FUT-54), rota `PUT /ball-holders` (FUT-54), `booking`/`EnsureNext`/`confirmed` (FUT-55), handlers `task-settle`/`reverse` (FUT-56), `limit`/`offset` reais no `ledger` (FUT-57).
- Editar `gateway/internal/auth/**`, `token/**`, `booking/**`, `fees/**`, `ledger/**`, migrations `002`–`007`, `app/**` ou criar dependência em `go.mod`.

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `gateway/internal/team/**` (permitido criar `migrations/008_ux_mensal.sql`, `schedule_slots.go` e specs novos; proibido editar qualquer `.sql` de `migrations/` existente e blocos antigos de `migrations.go`)
- `gateway/cmd/api/main.go` (somente o bloco `pool.Exec` de `team.Lote7UxMigrationSQL` em `newPool`), `gateway/cmd/api/main_test.go`
- `docs/arch/openapi-slice1.yaml`

## Critérios de Aceite verificáveis

- Migration `008_ux_mensal.sql` aplica via `newPool`/boot após 007 e roda 2x seguidas sem erro (testado com `TEST_DATABASE_URL` quando disponível, com `t.Skip` quando ausente); `Lote7UxMigrationSQL` exportado e contém as 3 colunas; nenhuma tabela nova; `.sql` anteriores inalterados.
- `POST /api/teams` mensal com `scheduleSlots` `[{weekday:"terça-feira",startTime:"10:00"},{weekday:"quinta-feira",startTime:"22:00"}]` persiste e devolve os 2 slots com horários próprios e sincroniza `weekdays`/`weekday`/`start_time`; body antigo só com `weekdays` continua aceito com fallback; `weekday` repetido, `startTime` inválido ou mais de 7 dias retornam `400`. GET devolve `scheduleSlots` preenchido por fallback mesmo para time pré-008 (coluna `[]`).
- OpenAPI é YAML válido e contém todos os schemas/rotas/params do Lote 7 listados acima sem remover nenhum endpoint/schema anterior; `PUT /ball-holders`, `/monthly-fees/task-settle`, `hasBall` e `offset`/`hasMore` presentes.
- `POST /api/teams` sem Bearer retorna `401` (rotas `/auth/...` preservadas); `go vet ./...` e `go test ./...` passam com testes legados de `team`/`main` verdes.
- **Racha diária mantém o comportamento atual**: criar racha `diaria` com `weekday` e `startTime` atuais envia/responde `scheduleSlots: []` (ou vazio) sem alterar `weekday`, `start_time`, `weekdays`, `payment_due_day` nem qualquer fluxo/valor da diária.

## Comando de teste e aceite

- Foco durante o desenvolvimento: `cd gateway && go test ./internal/team/... ./cmd/api/...` (com `TEST_DATABASE_URL` se Postgres de teste estiver autorizado/disponível; sem inventar passagem).
- Aceite final (rodar UMA vez no final): `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...`.

## Regras de execução e handoff

1. Se precisar de alteração fora de `Arquivos permitidos` (ex.: outro pacote Go, `go.mod`), NÃO altere: pare, registre o bloqueio e sugira issue separada.
2. Migrations SQL via `//go:embed` idempotentes; SQL parametrizado `$1, $2` com `pgx`; `AuthMiddleware` e `UserIDFromContext` existentes reutilizados; erros JSON `{ "error": { "code": "<CODE>", "message": "<PT-BR>" } }`.
3. Não alterar `002`–`007` nem reescrever auth. Sem `git push`, merge ou commit em `main`. Deixar alterações na worktree para `qa-reviewer` e humano.
4. No final, rode UMA vez o comando de aceite completo e informe resultado real; nunca invente teste passando nem Postgres disponível.
5. Handoff final em até 15 linhas nos blocos: `Status` / `Entregue (testado e executado)` / `Escrito mas não verificado` / `Arquivos alterados/criados` / `Testes executados e resultado real` / `Decisão, assunção ou bloqueio`.
