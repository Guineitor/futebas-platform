# FUT-54 — `PATCH` com `scheduleSlots` e múltiplas bolas por membro/externo em `team` Go

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-54-slots-patch-bolas --agent go-developer`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes.
> **Pré-condição obrigatória:** **FUT-53** mergeada na `main` local (migration 008, `Lote7UxMigrationSQL`, tipo `ScheduleSlot` e contrato OpenAPI já existentes). Pode rodar em paralelo com: **FUT-55, FUT-56, FUT-57** e as issues Angular do Lote 7.

Implemente SOMENTE a issue FUT-54 abaixo.

Leia apenas (PROIBIDO ler `BACKLOG.md` inteiro ou varrer o repo): `gateway/internal/team/config_update.go`, `gateway/internal/team/config_update_repo.go`, `gateway/internal/team/models.go`, `gateway/internal/team/handler.go`, `gateway/internal/team/service.go`, `gateway/internal/team/externals.go`, `gateway/internal/team/externals_repo.go`, `gateway/internal/team/externals_handler.go`, `gateway/internal/team/schedule_slots.go` (criado em FUT-53) e os testes correspondentes `config_update*_test.go`, `externals*_test.go` na mesma pasta. Em `gateway/internal/team/handler.go`/`service.go` onde estiver `setBallHolder`/`PATCH /ball-holder`, leia só a função correspondente (Grep localizado) para **não** alterá-la. Em `docs/arch/openapi-slice1.yaml`, Grep apenas `ball-holders` e `scheduleSlots` (leitura, não editar). Em `docs/arch/PLANO-LOTE7.md` leia apenas `3.3` e `3.4`.

- Agente/papel desta sessão: `go-developer`
- ID: `FUT-54`
- Título: `PATCH` de configuração com `scheduleSlots` e múltiplas bolas (`PUT /ball-holders` + `hasBall`) no pacote `team` Go
- História: Como presidente ou tesoureira, quero atualizar os dias/horários do mensal e marcar várias pessoas com a bola diretamente por flag por pessoa, para refletir a logística real sem apagar o comportamento da diária.
- Área de arquivos exclusiva: `gateway/` (para `go-developer`)
- Contexto: FUT-53 criou `teams.schedule_slots`, `memberships.has_ball`, `team_externals.has_ball`, o tipo `ScheduleSlot` e o contrato no OpenAPI (congelado — divergência real é bloqueio para Tech Lead). `PATCH /api/teams/{teamId}` já existe em `config_update.go` com RBAC por campo, `lockedAt` 409 e log em `team_finance_logs`. `PUT /ball-holders` é aditivo e não substitui `PATCH /ball-holder` legado.

## Escopo (implemente exatamente isto)

1. **`PATCH /api/teams/{teamId}` aceitando `scheduleSlots`:**
   - Quando `scheduleSlots` for enviado no body (distinguir ausente de enviado: usar ponteiro `*[]ScheduleSlot` no struct de request de PATCH ou checar campo correspondente):
     - Aplicar **exatamente o mesmo RBAC de `weekdays`** (somente `presidente`; `tesoureira` recebe `403` sem efeito — nem `memberMonthlyFeeCents` junto pode vazar alteração se campo alheio estiver presente; `membro` recebe `403`).
     - Racha diária (`payment_frequency = 'diaria'`): recusar `scheduleSlots` não-vazio com `400 VALIDATION_ERROR` (ou ignorar mantendo diária — **fixar `400`** para não gravar lixo em diária, sem alterar `weekday`/`start_time`). Racha `locked_at` → `409 TEAM_LOCKED` (checagem antes da mutação, como já existe).
     - Validar/normalizar reutilizando a função pura criada em FUT-53 (`1..7`, dia canônico único sem repetir, `HH:MM` estrito) → inválido `400 VALIDATION_ERROR`.
     - Na **mesma transação** de `config_update_repo.go` (lock `FOR UPDATE` em `teams`): atualizar `schedule_slots` jsonb + colunas sincronizadas `weekdays` (array de weekdays canônicos em ordem), `weekday` (primeiro slot) e `start_time` (`startTime` do primeiro slot).
     - Inserir log em `team_finance_logs` seguindo o padrão da FUT-39 (`action='team.update_config'`, `field='scheduleSlots'`, `old_value`/`new_value` em JSON string compacta, `actor_username` snapshot, `reference_month` corrente `"YYYY-MM"`, `note` vazio/opcional conforme padrão local — usar helpers já existentes em `config_update*.go`).
   - **Compatibilidade quando `PATCH` vier só com `weekdays` (sem `scheduleSlots`):** antes de gravar os novos `weekdays`, ler `schedule_slots` atual efetivo; para cada dia mantido que já tinha slot com horário próprio, preservar seu `startTime`; para dia recém-adicionado, usar `start_time` atual do racha; montar novos slots e salvar `schedule_slots` + `weekdays` + `weekday`/`start_time` sincronizados no mensal (na diária manter o comportamento atual exato de FUT-39).
   - `GET /teams/{id}` e demais leituras já emitem `scheduleSlots` de FUT-53 refletindo o novo valor.

2. **Múltiplas bolas por membro/externo (`PUT /api/teams/{teamId}/ball-holders`):**
   - Registrar rota `PUT /api/teams/{teamId}/ball-holders` dentro de `team.RegisterRoutes` (sem tocar `main.go`).
   - Middleware de autenticação/membership no mesmo padrão das demais rotas de `team`: sem Bearer → `401`; usuário fora do time ou de outro time → `403` ou `404` sem vazar existência (cross-team testado).
   - RBAC: somente `presidente` e `tesoureira` (buscar role em `memberships` por SQL parametrizado ou helper existente); `membro` → `403 FORBIDDEN_ROLE` sem alterar nada.
   - `locked_at` do time não-nulo → `409 TEAM_LOCKED` (mesma guarda de `updateRole`/`setBallHolder`).
   - Body `{ targetType, targetId, hasBall }`: `targetType` deve ser `"member"` ou `"external"` e `targetId` UUID não-vazio, senão `400 VALIDATION_ERROR`.
     - `"member"`: verificar `SELECT 1 FROM memberships WHERE team_id=$1 AND user_id=$2` — se inexistente retornar `422 TARGET_NOT_IN_TEAM`; atualizar `UPDATE memberships SET has_ball=$3 WHERE team_id=$1 AND user_id=$2` (sem tocar `has_ball` de outras pessoas → múltiplas bolas simultâneas OK).
     - `"external"`: verificar `SELECT 1 FROM team_externals WHERE team_id=$1 AND id=$2 AND active = true` (conferir nome exato da coluna de ativo em `004`/`externals_repo.go` — usar a coluna real do repo) — inexistente/inativo → `422 TARGET_NOT_IN_TEAM`; atualizar `team_externals.has_ball`.
     - Não alterar `teams.ball_holder_user_id` nem `teams.ball_holder_external_id`. Retornar `200` `{ "targetType": ..., "targetId": ..., "hasBall": ... }`.
   - **`hasBall` nas listagens existentes:**
     - `GET /api/teams/{teamId}/members` (rota existente que retorna `{ "members": [...] }`): cada item de `members` passa a incluir `hasBall` (lido de `memberships.has_ball`), mantendo `userId` e `name` intactos e envelope `{ "members": [...] }`.
     - `GET /api/teams/{teamId}/externals` (retorna `{ "externals": [...] }`): cada item passa a incluir `hasBall` (de `team_externals.has_ball`), preservando todos os campos atuais (`id`, `nickname`, `active`, etc.) e o envelope. Atualizar structs de resposta/DTO e `SELECT` correspondentes no pacote `team` sem quebrar desserialização de testes antigos (campo novo aditivo).
   - Testes unitários com fakes/handlers `httptest` e testes SQL com `TEST_DATABASE_URL` (`t.Skip` quando ausente) para: RBAC pres/tes OK, `membro` 403, cross-team 403/404, `lockedAt` 409, alvo inexistente 422, 2 membros/externos com `hasBall=true` simultaneamente, `GET /members` e `GET /externals` retornando `hasBall`, e `PATCH` `scheduleSlots` persistindo horários distintos + sincronizando `weekday`/`start_time`.

## Fora de escopo

- Editar `main.go`, OpenAPI, `migrations.go`, qualquer `.sql` de `migrations/` (incluindo `008`), `booking/**`, `fees/**`, `ledger/**`, `app/**`.
- Remover/alterar `PATCH /ball-holder` legado ou `ballHolder`/`ball_holder_*` (usados pela diária).
- Lógica de agenda `booking` ou tarefa/estorno financeiro.

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `gateway/internal/team/**` (proibido editar qualquer `.sql` em `migrations/` e proibido alterar strings/blocos antigos de `migrations.go`; pode criar `ball_holders.go`, `ball_holders_test.go` e ajustar specs da pasta)

## Critérios de Aceite verificáveis

- `PATCH` mensal com `scheduleSlots` de terça 10:00 e quinta 22:00 grava ambos, retorna `scheduleSlots` correspondente e sincroniza `weekdays`/`weekday`/`start_time`; RBAC igual a `weekdays` (só presidente), inválidos/repetidos → `400` e `lockedAt` → `409`. `PATCH` só com `weekdays` preserva horários dos dias mantidos. Teste cross-team `403`/`404` presente e passando.
- `PUT /ball-holders` marca/desmarca individualmente membros e externos permitindo **várias bolas ao mesmo tempo**, só pres/tes (`membro` 403), alvo de outro time/inexistente 422, cross-team 403/404 e `lockedAt` 409; `GET /members` e `GET /externals` expõem `hasBall` correto; colunas `ball_holder_*` não são alteradas.
- `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...` passam.
- **Racha diária mantém o comportamento atual**: `PATCH /ball-holder` legado, campo `ballHolder` de `Team`, `weekday`/`start_time` únicos e edição de config da diária continuam idênticos e cobertos por testes.

## Comando de teste e aceite

- Foco durante o desenvolvimento: `cd gateway && go test ./internal/team/...` (e com `TEST_DATABASE_URL` quando disponível para SQL real).
- Aceite final (rodar UMA vez): `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...`.

## Regras de execução e handoff

1. Se precisar de alteração fora de `gateway/internal/team/**` (ou fora das proibições acima, como `.sql`/`migrations.go`), NÃO altere: pare, registre bloqueio e sugira issue separada/Tech Lead.
2. Reutilizar SQL `pgx` parametrizado, `AuthMiddleware`/`UserIDFromContext` e padrão `{ "error": { "code", "message" } }`. Não adicionar dependências. Contrato OpenAPI congelado.
3. Sem `git push`, merge ou commit em `main`. Não commitar secrets. Deixar alterações na worktree para `qa-reviewer` e humano.
4. No final, rode UMA vez o aceite completo e reporte resultado real (nunca invente teste passando ou Postgres).
5. Handoff final em até 15 linhas nos blocos: `Status` / `Entregue (testado e executado)` / `Escrito mas não verificado` / `Arquivos alterados/criados` / `Testes executados e resultado real` / `Decisão, assunção ou bloqueio`.
