# FUT-56 — `fees` Go: baixa atômica com tarefa (`task-settle`) e estorno revertendo tarefa

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-56-fees-task-settle --agent go-developer`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes.
> **Pré-condição obrigatória:** **FUT-53** mergeada na `main` local (contrato OpenAPI de `/monthly-fees/task-settle` e migration 008 disponíveis). Pode rodar em paralelo com: **FUT-54, FUT-55, FUT-57** e todas as issues Angular da Wave 2 (inclusive FUT-63).

Implemente SOMENTE a issue FUT-56 abaixo.

Leia apenas (PROIBIDO ler `BACKLOG.md` inteiro ou varrer o repo): `gateway/internal/fees/handler.go`, `gateway/internal/fees/service.go`, `gateway/internal/fees/settle.go`, `gateway/internal/fees/reverse.go`, `gateway/internal/fees/external_settle.go`, `gateway/internal/fees/generation.go` (função `ensureMonthFees` ou equivalente), `gateway/internal/fees/fee_logs.go`, `gateway/internal/fees/model.go` e `gateway/internal/fees/repository.go` (interface do repositório). Testes: `gateway/internal/fees/reverse_test.go`, `reverse_pg_test.go` (só para compatibilidade), `fake_test.go` e `handler_test.go` (trechos de setup). Em `gateway/internal/team/migrations/004_lote5_home_racha_jogos.sql` ler apenas linhas 60–96 (DDL de `payment_task_settlements`); em `007_mensal_config_audit.sql` apenas linhas 88–105 (`team_finance_logs`). Em `gateway/internal/paymenttasks/service.go` ler apenas linhas 13–21 e 110–125 (referência das 5 labels e validação de `note` — **proibido importar `paymenttasks`**). Em `docs/arch/openapi-slice1.yaml` usar Grep `task-settle` (leitura, não editar) e em `docs/arch/PLANO-LOTE7.md` ler apenas `3.5`.

- Agente/papel desta sessão: `go-developer`
- ID: `FUT-56`
- Título: Endpoint atômico `POST /monthly-fees/task-settle` e `reverse` revertendo baixa + tarefa associada com log append-only
- História: Como presidente ou tesoureira, quero dar baixa na mensalidade por uma tarefa dentro de um único fluxo transacional e conseguir estornar tudo junto se errei, para manter a lista de mensalidades e o Caixa coerentes sem retrabalho.
- Área de arquivos exclusiva: `gateway/` (para `go-developer`)
- Contexto: Hoje `paymenttasks` só grava overlay em `payment_task_settlements` sem dar baixa em `monthly_fees` e sem mexer no Caixa. `fees` já tem settle de dinheiro (`monthly_fees` `PAID` + `monthly_fee_payment` positivo em `ledger_entries` + `payment_entry_id`) e `reverseFee` (`reverse.go`). Para baixa por tarefa decidimos: **mensalidade fica `PAID` (reduz `remainingCents`), NÃO gera entrada positiva no Caixa (`balanceCents` não muda)**, grava/atualiza a linha em `payment_task_settlements` do mês/alvo e loga em `team_finance_logs`. O pacote `fees` fará SQL direto nessas tabelas sem importar `paymenttasks`/`ledger`/`team` (padrão de isolamento do repo). Contrato OpenAPI congelado.

## Escopo (implemente exatamente isto)

1. **Rota `POST /api/teams/{teamId}/monthly-fees/task-settle` (em `fees`):**
   - Registrar em `RegisterRoutes` de `fees` (`handler.go`) e expor método no `Handler`/`Service`/`Repository` conforme padrão existente (não mexer em `main.go` nem assinaturas exportadas usadas por outros pacotes — se `fees` for montado via `RegisterRoutes` existente, a rota nova sobe automaticamente).
   - Request JSON:
     ```json
     { "month": "2027-01", "targetType": "member", "targetId": "<uuid>", "taskKey": "levar_bola", "note": "" }
     ```
     - `targetType` = `'member'` usa `targetId` como `user_id`; `'external'` usa `targetId` como `external_id`.
   - Validações e RBAC (mesmo estilo/códigos de `fees`):
     - Sem auth → `401` (middleware existente); usuário não membro do time → `403`/`404` padrão `fees` (cross-team testado); papel diferente de `presidente` e `tesoureira` (`membro`) → `403 FORBIDDEN_ROLE` (seguir helper de role já usado em `settle`).
     - Só se aplica a racha **mensal**: verificar `payment_frequency` do time (ou garantir linha de `monthly_fees` — para racha diário retornar `400 VALIDATION_ERROR` com mensagem de que baixa por tarefa mensal exige racha mensal, sem tocar cobranças da diária).
     - `month` `YYYY-MM` estrito (`time.Parse("2006-01", ...)` e reformatar igual) → `reference_month` date no dia 1 em UTC; inválido → `400 VALIDATION_ERROR`.
     - `taskKey` nas 5 chaves exatas com labels exatas (mapa local em `fees`, espelhando `taskLabels` de `paymenttasks`):
       - `lavar_coletes` → `"Lavar coletes"`
       - `costurar_coletes` → `"Costurar / remendar coletes"`
       - `levar_bola` → `"Levar a bola"`
       - `sumula_caixa` → `"Fazer a lista / súmula ou levar o caixa"`
       - `outros` → `"Outros"`
     - `note` trim: para `outros` exigir 3..200 caracteres (`utf8.RuneCountInString`), para demais máximo 200 → inválido `400 VALIDATION_ERROR`.
     - `targetId` UUID válido e alvo existente no time: para `member` linha em `memberships` (`team_id`, `user_id`); para `external` linha ativa em `team_externals` (`team_id`, `id`, coluna de ativo real — conferir em SQL de `fees/external_settle.go`). Nome snapshot `target_name` = `COALESCE(NULLIF(u.name,''), u.email)` para membro (via join `users`) ou `nickname` para externo. Inexistente/outro time → `422 TARGET_NOT_IN_TEAM`.
   - **Transação atômica SQL (`pgx.Tx` + `SELECT ... FOR UPDATE`):**
     - Lock na linha de `teams` (`FOR UPDATE`) checando `locked_at`: não-nulo → rollback e `409 TEAM_LOCKED` (mesmo código atual de `reverse.go`).
     - Garantir linha de `monthly_fees` do alvo no mês com o mesmo valor/regra do gerador de `fees` (reutilizar lógica de ensure existente ou executar o ensure antes da tx / dentro da tx conforme padrão atual de `settle` — linha `amount_cents` correta, `ON CONFLICT` seguro contra duplicidade) e travá-la com `SELECT id, amount_cents, status, payment_entry_id FROM monthly_fees ... FOR UPDATE`.
     - Se `status == 'PAID'` e `payment_entry_id` não-nulo (já paga em dinheiro): rollback e `409 MONTHLY_FEE_ALREADY_PAID` (não sobrescrever dinheiro por tarefa).
     - Caso contrário (estava `PENDING` ou já era `PAID` por tarefa com `payment_entry_id` NULL — reenvio/edição idempotente da tarefa):
       - `UPDATE monthly_fees SET status='PAID', paid_at=COALESCE(paid_at, $2), paid_by=$3, payment_entry_id=NULL WHERE id=$1` (usar `now` injetado se o service tiver clock, senão `now()`/`paidAt` consistente com `settle.go`).
       - Fazer upsert em `payment_task_settlements` **sem depender de predicado de índice parcial no `ON CONFLICT`** (mais robusto): dentro da mesma tx, buscar `SELECT id FROM payment_task_settlements WHERE team_id=$1 AND reference_month=$2 AND game_id IS NULL AND target_user_id IS NOT DISTINCT FROM $3 AND target_external_id IS NOT DISTINCT FROM $4 FOR UPDATE` (ou query equivalente com coluna de target preenchida e outra `IS NULL` — checar constraints de `004`: `reference_month IS NOT NULL`, `game_id IS NULL`, `target_user_id` XOR `target_external_id`). Se existir `id` → `UPDATE payment_task_settlements SET task_key=$..., task_label=$..., note=$..., confirmed_by=$..., target_name=$... WHERE id=$1`; senão `INSERT` com todos os campos obrigatórios de `004` (`team_id`, `reference_month`, `game_id` NULL, `target_user_id` ou `target_external_id`, `target_name`, `task_key`, `task_label`, `note`, `confirmed_by` — conferir nomes exatos das colunas na DDL lida de `004` linhas 66–80 antes de escrever o SQL!). Capturar `id` e `created_at` resultantes.
       - **Não inserir nenhuma linha em `ledger_entries`** (`balanceCents` inalterado). `payment_entry_id` fica `NULL`.
       - Inserir **uma** linha em `team_finance_logs` com colunas exatas: `team_id`, `actor_user_id`, `actor_username` (snapshot `COALESCE(NULLIF(u.name,''), u.email)` consultado na tx ou reutilizando helper de `fee_logs.go`), `action='fee.settle_task'`, `field='monthlyFee'`, `old_value` = status anterior (`'PENDING'` ou `'PAID'`), `new_value='PAID'`, `reference_month` string `"YYYY-MM"` (`month` do request), `applied_current_competence=false`, `note` contendo `task_label` (e nota curta se houver). Reutilizar função de insert de `fee_logs.go` se ela já encapsular esses campos — ajustar/estender helper localmente em `fees` sem quebrar chamadores antigos.
     - Commit da tx. Retornar `200` JSON **exatamente no shape de `PaymentTaskItem`** (para o Angular emitir `saved(item)` com o mesmo tipo atual):
       ```json
       { "id": "<id de payment_task_settlements>", "targetType": "member", "targetId": "<uuid alvo>", "targetName": "...", "taskKey": "levar_bola", "taskLabel": "Levar a bola", "note": "", "confirmedBy": "<actor uuid>", "createdAt": "RFC3339" }
       ```
       Definir struct local de resposta com essas tags JSON exatas.

2. **Estorno (`reverseFee` em `fees/reverse.go` — membro e externo) revertendo também a tarefa:**
   - Manter lock `FOR UPDATE` em `teams`, `lockedAt` → `409 TEAM_LOCKED`, linha `FOR UPDATE`, `status != 'PAID'` → `409 MONTHLY_FEE_NOT_PAID` e motivo com default atual (`"Estorno de baixa equivocada"` quando vazio).
   - Ordem determinística para o lançamento financeiro (preserva `reverse_pg_test.go` que zera `payment_entry_id` manualmente):
     - Primeiro tentar localizar entrada financeira original vigente `monthly_fee_payment` com a lógica existente (`findOriginalPaymentEntry`, que olha `payment_entry_id` e faz fallback por `monthly_fee_id` não revertido).
     - Se encontrou entrada financeira original (`origID != ""`) → manter fluxo atual de `reversal` negativo (`-amount_cents`, `reverses_entry_id`, proteção contra duplo estorno).
     - Se `origID == ""` (não há pagamento financeiro vigente — caso da baixa por tarefa): verificar se existe linha de tarefa do mês/alvo em `payment_task_settlements` (ou se o pagamento era por tarefa). Se **não** existir tarefa associada → manter `409 ALREADY_REVERSED` atual (não afrouxar comportamento legado). Se existir tarefa → **não** inserir `reversal` em `ledger_entries` e **não** retornar erro; seguir para reversão de estado/tarefa.
   - Em **todos** os estornos válidos (financeiro normal ou por tarefa): dentro da mesma tx:
     - `UPDATE monthly_fees SET status='PENDING', paid_at=NULL, paid_by=NULL, payment_entry_id=NULL WHERE id=$1` (idêntico ao atual).
     - `DELETE FROM payment_task_settlements WHERE team_id=$1 AND reference_month=$2 AND game_id IS NULL AND target_user_id IS NOT DISTINCT FROM $3 AND target_external_id IS NOT DISTINCT FROM $4` (usa o `reference_month` da linha `monthly_fees` e o alvo `user_id`/`external_id` do alvo) — remove o lançamento da tarefa associado. Apenas `payment_task_settlements` é deletado; `ledger_entries` e `team_finance_logs` são **strictamente append-only**.
     - Log em `team_finance_logs` via helper existente de `fee_logs.go`: `action` = `'fee.reverse_task'` quando era baixa de tarefa sem lançamento financeiro, `'fee.reverse'` (ou o action atual já usado no reverse financeiro — manter o atual nesse caso) quando financeiro; `old_value='PAID'`, `new_value='PENDING'`, `note` com motivo (e indicando reversão de tarefa quando aplicável), `actor_username` real de quem estornou, `reference_month` `"YYYY-MM"`.
   - Resposta: manter o struct/JSON exato de `ReverseMonthlyFeeResponse` atual (`status: 'PENDING'`, `paidAt: null`, etc.).
   - Re-baixa posterior: após estorno por tarefa, alvo pode receber nova baixa por tarefa ou por Pix normalmente sem conflito de índice (testar ciclo tarefa → reverse → tarefa e tarefa → reverse → Pix e Pix → reverse → tarefa).
   - Atualizar `fake_test.go` e demais fakes/implementações do repositório em `fees` para cobrir os métodos novos (sem alterar comportamento financeiro antigo).

3. **Testes obrigatórios em `fees`:** handler `httptest` + fake + testes SQL com `TEST_DATABASE_URL` (`t.Skip` quando ausente):
   - `task-settle` cria `PAID` + `payment_task_settlements` e **não** adiciona linha em `ledger_entries` (`balanceCents` antes == depois), mas `monthly_fees` fica `PAID` (e `remainingCents` do summary cai pelo valor da mensalidade — testar summary).
   - RBAC `membro` `403 FORBIDDEN_ROLE`, cross-team `403`/`404`, `lockedAt` `409 TEAM_LOCKED`, `taskKey`/`note`/`month` inválidos `400`, alvo inexistente `422`.
   - Estorno de baixa por tarefa volta `PENDING`, remove linha de `payment_task_settlements`, não gera débito no ledger e grava log append-only com motivo/`actor_username`; `GET /finance-logs` (de `ledger`, não editar — apenas verificar tabela `team_finance_logs` via query) contém as 2 linhas (settle_task e reverse_task).
   - Se houver linha `PAID` com entrada financeira e tarefa residual, reverse insere `reversal` financeiro e também remove a tarefa.

## Fora de escopo

- Editar `main.go`, OpenAPI, migrations, `gateway/internal/paymenttasks/**`, `ledger/**`, `team/**`, `booking/**` ou `app/**`.
- Alterar endpoint ou regra de `POST /payment-tasks` legado (continua existindo para overlay diário/legado), mudar valor de mensalidade ou criar lançamento positivo de tarefa no Caixa.

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `gateway/internal/fees/**` (código e testes deste pacote; criar `task_settle.go`, `task_settle_test.go` etc. se útil)

## Critérios de Aceite verificáveis

- `POST /api/teams/{teamId}/monthly-fees/task-settle` (só pres/tes, mensal, `month` `YYYY-MM` válido) grava atomicamente `monthly_fees` `PAID` (`payment_entry_id` NULL), upsert em `payment_task_settlements` do mês/alvo e log `fee.settle_task` em `team_finance_logs`, retornando `200` com JSON nos campos exatos `id, targetType, targetId, targetName, taskKey, taskLabel, note, confirmedBy, createdAt`; não cria `ledger_entries` e mantém `balanceCents` do Caixa inalterado, reduzindo `remainingCents` das mensalidades restantes.
- `reverse` reverte mensalidade para `PENDING` e **apaga a tarefa associada** em `payment_task_settlements` com nova linha de log append-only (motivo + `actor_username`), sem apagar histórico financeiro/log: quando houve entrada financeira original gera `reversal` negativo como antes; quando foi baixa por tarefa não insere débito financeiro. Ciclo tarefa→reverse→Pix e Pix→reverse→tarefa funciona; duplo estorno retorna `409` sem duplicar efeito; teste cross-team `403/404` e `membro` `403` passam.
- Todos os testes anteriores de `fees` continuam passando (`reverse_pg_test.go` incluso) e `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...` passam.
- **Racha diária mantém o comportamento atual**: racha `diaria` não tem mensalidades mensais alteradas (e `task-settle` nele retorna `400` sem efeito financeiro), `settle`/`reverse` de cobranças `charges` da diária e overlay legado `/payment-tasks` não são modificados.

## Comando de teste e aceite

- Foco durante o desenvolvimento: `cd gateway && go test ./internal/fees/...` (com `TEST_DATABASE_URL` quando disponível para os testes transacionais SQL).
- Aceite final (rodar UMA vez): `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...`.

## Regras de execução e handoff

1. Se precisar de alteração fora de `gateway/internal/fees/**` (ex.: `main.go` porque rotas de `fees` não usam `RegisterRoutes` dinâmico — nesse caso parar e reportar, pois `fees` já usa `RegisterRoutes`/`domainRegistrars` conforme FUT-14/40), NÃO altere: registre bloqueio com evidência de arquivo/linha.
2. SQL `pgx` parametrizado, transações com rollback em defer, sem importar `paymenttasks`/`ledger`/`team`/`booking`. Sem dependências novas em `go.mod`. OpenAPI congelado.
3. Sem `git push`, merge ou commit em `main`. Deixar alterações na worktree para `qa-reviewer` e humano.
4. No final, rode UMA vez o aceite completo e reporte resultado real (nunca invente teste passando nem banco Postgres).
5. Handoff final em até 15 linhas nos blocos: `Status` / `Entregue (testado e executado)` / `Escrito mas não verificado` / `Arquivos alterados/criados` / `Testes executados e resultado real` / `Decisão, assunção ou bloqueio`.
