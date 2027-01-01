# PLANO / SPIKE — Lote 7: Melhorias UX/UI para Rachas Mensais (FUT-53 a FUT-68)

> Documento de definição para o Tech Lead (sessão de PO em 2027-01-01 — **zero código de aplicação implementado nesta sessão**).
> Padrão de execução: 1 issue por sessão/worktree nova (`kimi -w <worktree> --agent <go-developer|frontend-angular>`), `/model` = K3.2 Flash, `/effort` = `high`, sem subagentes.
> Prompts completos e autocontidos: `docs/arch/issues/fut-53-*.md` a `fut-68-*.md`. Histórias e tabela de lotes também em `docs/mvp/BACKLOG.md` ("Incremento Lote 7").
> Template de issue adotado: o **já existente** em `prompts/issue-template.md`, no formato consolidado de `docs/arch/issues/fut-44-create-form-mensal-multidia-modalidade.md` (não existe `.github/ISSUE_TEMPLATE/` no repo — verificado por Glob). Nenhum formato novo criado.

---

## 1. FATOs verificados no código (fontes lidas nesta sessão) vs escopo

- **Stack real:** Angular 22.3 zoneless em `app/` (`@Service()`, `inject()`, Signal Forms com regra NG8022, Vitest, Lucide literal, sem `provideRouter`) e Go 1.27+ em `gateway/` (`net/http` ServeMux com métodos, `pgx/v5`, migrations `//go:embed` em `gateway/internal/team/migrations.go` aplicadas em sequência em `gateway/cmd/api/main.go:117-124`). Auth JWT Bearer já implementada — reutilizar `AuthMiddleware`/`UserIDFromContext` sem refazer login.
- **Multi-dias já existe sem horário por dia (Lote 6):** `teams.weekdays text[]` (`007_mensal_config_audit.sql`) + `weekday` único + `start_time` único. `booking/calendar_multi.go:11` (`monthlyWindowTargetsMulti`) já engatilha mínimo 3 datas futuras para `weekdays`, mas usa o **mesmo `startTime`** em todos os dias. Form de criação (`create-racha-form`, FUT-44) já envia checkboxes `weekdays` e mantém `weekday`/`startTime`. `PATCH /teams/{id}` (FUT-39) já edita `weekdays` com RBAC de presidente. Falta: **pares dia + horário próprio** (`scheduleSlots`) e substituição visual de `dia da semana` por **`Dias da semana do racha`** no mensal.
- **Bola hoje é única:** `teams.ball_holder_user_id` e `teams.ball_holder_external_id` com check `<= 1` (`004_lote5_home_racha_jogos.sql:2-13`); endpoint legado `PATCH /api/teams/{teamId}/ball-holder` (`racha-detail-api.service.ts:51`). UI em `racha-detail.html:76-108` (`.ball-section`, select + "Salvar bola"), `canEditBall` = `presidente` ou `tesoureira` (`rachas.ts:129-132`). `PUT /api/teams/{teamId}/ball-holders` (plural, múltiplas bolas) **não existe**.
- **Externos:** `team_externals` com `POST /api/teams/{teamId}/externals` body `{ nickname }` (2–80 chars, permitido a qualquer membro) e `GET /externals` envelope `{ externals: [...] }`, `DELETE /externals/{externalId}` (`racha-detail-api.service.ts:41-70`). Hoje cadastro é form inline (`.externals-section`, `racha-detail.html:110-159`) dentro de `Detalhe do racha`; não há modal isolado. Linhas de externos na Home Racha já usam selo `Externo` e `role` fallback `membro` (`summary/racha-rows.ts:9-10,52-78`).
- **Posição e paginação da lista de membros:** em `rachas.html`, `<app-racha-detail>` (`:84-90`) renderiza **acima** de `.members-block` (`:92`). A lista é `<ul class="members-list">` com paginação local Anterior/Próxima (`pagedMembers()`, `.pagination-bar`, `:112-234`) e botões textuais `Dar baixa` (`:190`), `Estornar` (`:199`) e `Pagar com tarefa` (`:201-208`, aparece quando `current.mode === 'mensal' || taskGameId()`).
- **Baixa × tarefa × estorno hoje:** `paymenttasks` grava overlay em `payment_task_settlements` (`POST /payment-tasks` via `TaskPaymentModal` → `PaymentTasksApiService.create`), **não** altera `monthly_fees` para `PAID` e **não** gera `ledger_entries` — spec `rachas-task-payment.spec.ts:246,298` confirma que `Quanto falta` permanece intacto. `TaskPaymentModal` emite `saved(item: PaymentTaskItem)` **sem auto-fechar** (o pai fecha e recarrega — `task-payment-modal.ts:43-46,196-198`). Regras exatas de tarefa (`paymenttasks/service.go:115-122` e `task-payment.model.ts:40-46`): `taskKey` ∈ `lavar_coletes`, `costurar_coletes`, `levar_bola`, `sumula_caixa`, `outros`; `note` trim 3–200 quando `outros`, até 200 nas demais. Estorno de mensalidade em `fees/reverse.go:20-32,75-80` exige encontrar entrada original `monthly_fee_payment` no ledger (senão retorna `409 ALREADY_REVERSED`) e insere `reversal` negativo append-only.
- **Jogos:** `jogo.html:21-28` renderiza `<app-proximos-jogos>` e, **fora do card** e só se `nextPersistedGame()`, `<app-sortear-times>` e `<app-jogo-avulsos>`. `SortearTimes` é botão gatilho (`Sortear times`) + modal próprio (`sortear-times.html:1-18`), e `participants()` junta `(game.confirmed ?? []).map(p => p.name)` com avulsos (`sortear-times.ts:195`). `JogoAvulsos` tem header com botão `Adicionar avulso` (`lucideUserPlus`) e `openModal()` `protected` (`jogo-avulsos.ts:124`). `proximos-jogos.html:74-92` tem hoje dois botões: `Vou comparecer` e `Não vou`; `sendOwnRsvp` (`proximos-jogos.ts:147-155`) envia `POST /api/teams/{teamId}/games/{gameId}/rsvp` `{ status }` e bloqueia `'confirmed'` quando `currentListClosed(card)`. No mensal `closesAt = startsAt` (`booking/calendar.go:127-131`); RSVP `declined` é permitido após corte (hint em `proximos-jogos.html:68`).
- **Caixa:** `caixa.html:25-163` tem `<section class="charges-section">` (`Rateio do aluguel`) — no mensal já esconde botão `Gerar rateio` e mostra aviso, mas continua exibindo a section e cobranças históricas. `Extrato do caixa` (`caixa.html:165-185`, `.ledger-list`/`.ledger-item`) usa `CaixaApiService.getLedger(teamId)` → `GET /ledger` sem params. `GET /ledger` no Go (`ledger/handler.go:221-240`, `repo_tx.go:110-122`) aceita `limit` (default 50), ordena por `created_at` desc e **não** tem `offset` nem `hasMore`; `balanceCents` é `SUM(signed_amount_cents)` de todas as entradas do time. `<app-finance-logs />` (`caixa.html:187`) é section separada e estática (últimos 50) — fora do escopo de paginação.

---

## 2. Brainstorm — perguntas obrigatórias respondidas (decisões do usuário nesta sessão)

> Decisões fechadas 1–12 do enunciado foram mantidas sem reabertura. Perguntas de refinamento 1–15 foram apresentadas com recomendações do PO; o usuário respondeu **"ok, seguir padrão do projeto e para css considerar minimalista e de fácil componentização"** e depois **"seguir"**. Assunções derivadas das recomendações aprovadas estão marcadas como **[assunção aprovada]** e listadas na §2.1.

| # | Pergunta | Decisão final aplicada |
|---|---|---|
| 1 | Multi-dias com horários: formato, limite, conflito e próximas reservas | Seletor de **pares `dia + horário`** (linhas `select` 7 dias canônicos + `input type="time"`, botões adicionar/remover), label **`Dias da semana do racha`**. Limite **1 a 7 pares**, **sem repetir dia da semana** (não há dois horários no mesmo dia → sem conflito interno). Novo campo `scheduleSlots` (`[{ weekday, startTime }]`) em `teams.schedule_slots` jsonb, com sincronia de compatibilidade `weekdays`, `weekday = slots[0].weekday`, `start_time = slots[0].startTime`. Vale na **criação** e no **modal Configurar** (`PATCH`, RBAC de presidente igual a `weekdays`). `EnsureNext` mensal usa o horário de cada slot e mantém mínimo 3 datas futuras intercaladas e idempotência. |
| 2 | Ícones Lucide exatos e caption | `dar baixa` = **`circle-check`**, `estorno` = **`rotate-ccw`** (Lucide importado literalmente). Caption = **`aria-label` + `title` (tooltip no hover)** em todos os botões da lista; ícone puro minimalista no desktop; touch target ≥44px. |
| 3 | Padrão mobile | **Kebab (`ellipsis-vertical`) por linha abrindo bottom sheet** próprio, sem biblioteca nova (sem Material/PrimeNG), fechável por Esc e backdrop, ações com ícone + texto e alvos ≥44px. |
| 4 | Regra do ícone de bola | **Clique para marcar/desmarcar**; estado atual no racha (`has_ball` por membro/externo), **sem histórico** e **não por jogo**. Permissão: **presidente e tesoureiro** (mesmo `canEditBall` atual), `lockedAt` bloqueia (`409`). Posição: **inline ao lado do nome** na tabela. Múltiplas bolas simultâneas permitidas. Ícone legado `teams.ball_holder_*` e `PATCH /ball-holder` continuam intactos para diária/compat. |
| 5 | Modal de membro externo | **Modal novo isolado** (`external-modal/`), reutilizando `POST /externals` existente e campo mínimo **`nickname` (2–80)** (sem telefone — contrato não tem). Externo aparece na tabela com papel/selo **`Externo`**. Mantém ações de convite WhatsApp (`user-plus`) e remover externo conforme permissão atual, como ícones com caption. |
| 6 | Fluxo `dar baixa com tarefa` | Modal de confirmação mostra **nome, valor e mês**, botão **`Confirmar baixa`** (baixa Pix/dinheiro atual) e opção **`Dar baixa com tarefa`**, ambas visíveis apenas para **presidente/tesoureiro** (mesmo RBAC da baixa). Reutiliza **o mesmo `TaskPaymentModal` do épico Racha** (lista fixa + Outros + observação), em **modo novo opcional `monthlySettleMode`** (default `false` = legado intacto). **[assunção aprovada]** Conclusão da tarefa grava **baixa real da mensalidade (`PAID`) num único endpoint atômico do backend**, sem 2 POSTs no cliente. |
| 6b | Contabilização da baixa por tarefa | **[assunção aprovada]** Mensalidade fica **`PAID`** (sai das pendentes e **reduz `remainingCents`** — o novo label "Valor de mensalidades restante para receber"), mas **NÃO insere entrada positiva em `ledger_entries`**: `balanceCents` (saldo interno do Caixa) **não muda**, pois nenhum dinheiro entrou. |
| 7 | Estorno do fluxo com tarefa e auditoria | Estorno (pres/tes, motivo opcional com default) volta mensalidade para `PENDING` e **reverte/remove a tarefa associada** em `payment_task_settlements`. Para baixa feita por tarefa (sem entrada financeira original), **não** gera `reversal` de dinheiro (evita tirar valor que nunca entrou e evita `409` por falta de `origID`); para baixa em dinheiro mantém o `reversal` negativo append-only atual. **Log de auditoria (`team_finance_logs`) NUNCA é apagado**: cada baixa/estorno insere nova linha append-only com `actor_username` e motivo. |
| 8 | Estilo da tabela clean e bola | **Opção A: minimalista** — sem bordas laterais, divisórias horizontais finas 1px, header discreto, densidade compacta, CSS encapsulado no próprio componente para fácil componentização (escolha do usuário: "minimalista e de fácil componentização"). Bola **inline ao nome**. Scroll infinito com **`limit 10`** **[assunção aprovada]** em **lotes de 10 no client** via `IntersectionObserver` sobre a lista agregada mensal (que já vem de `monthly-fees` + `/members` + `/externals`), com fallback botão "Carregar mais" — evita novo endpoint agregador e não altera cálculos/totais de mensalidade. Sem paginador Anterior/Próxima no mensal. |
| 9 | Rename do card | **Somente texto no mensal:** label passa a **`Valor de mensalidades restante para receber`**, mantendo **exatamente o mesmo cálculo `current.remainingCents`** e o `monthlyTargetLabel` atual (zero mudança de fórmula). Na **diária** mantém `Quanto falta para pagar a quadra`. |
| 10 | `não vou comparecer` e presença no sorteio | No mensal substitui os 2 botões por **`Não vou comparecer`** com **toggle/desfazer** (voltando a `confirmed` via mesmo `POST /rsvp` enquanto `!listClosed`, isto é, antes do início do jogo; após o corte mantém a regra atual). **Mensalista e externo sem resposta = confirmado** no `confirmed`/`confirmedCount` da API e, por consequência, **contado no sorteio** (sorteio lê `game.confirmed`). **Avulso lançado = sempre confirmado** (não ganha botão de desconfirmar; continua podendo ser removido por pres/tes pelo controle já existente). Diária mantém `Vou comparecer` e `Não vou` e confirmação explícita atual. |
| 11 | `adicionar avulso` como botão | Fica **dentro do card do próximo jogo**, no **topo-direito (header/ações do card)** junto com o botão **`Sortear`**. Ícone Lucide `user-plus` + label **`Adicionar avulso`** (e gatilho `Sortear` com ícone `lucideShuffle`). Abre **o mesmo modal** de avulso (`nome` + `primeira vez jogando`) e o mesmo modal de sorteio — reutilizados via projeção, sem duplicar lógica. Lista de avulsos do jogo continua visível para pagamento/baixa, sem botão duplicado solto. Na diária tudo fica onde está. |
| 12 | Remoção de `Rateio do aluguel` no mensal | Section `Rateio do aluguel` **desaparece completamente** no mensal, **sem substituto** (conta da quadra já tem card próprio; mensalidades estão na Home Racha). **Diária mantém a section e seus fluxos 100% intactos.** |
| 13 | Histórico do Caixa com scroll infinito | Alvo = **`Extrato do caixa`** (`ledger_entries`), mantendo **mesma estética** (`ledger-list`/`ledger-item`). **Mesmo endpoint** `GET /api/teams/{teamId}/ledger` com `limit=10` e **`offset`** aditivo (e `hasMore` na resposta). Ordenação **mais recente primeiro** (`created_at DESC, id DESC` com desempate estável). Sem filtro por tipo neste lote. `FinanceLogsSection` não muda. Na diária a UI mantém o fetch atual. |
| 14 | Template de issue | **Usado o template existente**: `prompts/issue-template.md` no formato real de `docs/arch/issues/fut-XX-*.md` + entrada completa em `docs/mvp/BACKLOG.md`. `.github/ISSUE_TEMPLATE/` não existe — não foi criado formato novo nem pasta `.github`. Como o PO não tem Bash/`gh`, as issues são entregues como **arquivos markdown prontos para worktree + seções no backlog**. |
| 15 | Protótipo/Figma | Sem link externo (mantém regra Lote 5/6, confirmada em Lote 6 item 12). Referência visual = padrão atual do app + especificação CSS da §4. |

### 2.1 Assunções registradas (recomendações aprovadas pelo "ok" do usuário)
1. **Label do card:** inicial maiúscula por ser título de card — string exata **`Valor de mensalidades restante para receber`**.
2. **Compatibilidade de `scheduleSlots`:** rachas mensais já existentes e clientes antigos que enviarem só `weekdays` continuam válidos; o backend deriva os slots usando `start_time` como horário comum. `scheduleSlots` omitido ou `[]` → fallback `weekdays`×`start_time` → `weekday`×`start_time`.
3. **`weekdays` isolado no `PATCH`:** se um cliente antigo enviar apenas `weekdays` sem `scheduleSlots`, o backend preserva o horário já existente para dias mantidos e usa `start_time` para dias recém-adicionados (não destrói horários customizados).
4. **Baixa por tarefa em linha já `PAID`:** endpoint `task-settle` é idempotente se já `PAID` e sem tarefa diferente? Regra determinística fixada: lock `FOR UPDATE` na `monthly_fees`; se já `PAID` com `payment_entry_id IS NULL` (já paga por tarefa), faz upsert da tarefa e retorna `200` sem duplicar log/efeito; se já `PAID` com pagamento financeiro (`payment_entry_id` não-nulo), retorna `409 MONTHLY_FEE_ALREADY_PAID` (não sobrescreve pagamento em dinheiro por tarefa silenciosamente).
5. **Ordenação e duplicidade no extrato paginado:** inserções concorrentes durante o scroll podem deslocar `offset` — aceitável para o piloto; o front deduplica por `id` ao acumular páginas para nunca repetir linha visualmente.

---

## 3. Regras transversais e contratos determinísticos

### 3.1 NÃO-REGRESSÃO DA RACHA DIÁRIA (inviolável)
- Toda issue tem no `Critérios de Aceite` o item literal **"Racha diária mantém o comportamento atual"**.
- Na diária ficam **exatamente como estão hoje**:
  - Form de criação: select único `dia da semana` (`weekday`) e `startTime` (`create-racha-form` usa `@if` por periodicidade).
  - Painel Configurar: checkboxes/campos atuais de `weekdays`/`startTime` sem `scheduleSlots`.
  - Home Racha: ordem DOM com `<app-racha-detail>` **acima** de `.members-block`; `Detalhe do racha` contendo `.ball-section` (`PATCH /ball-holder`) e `.externals-section`; lista `<ul class="members-list">` com `.pagination-bar` Anterior/Próxima, botões textuais (`Dar baixa`, `Estornar`, `Pagar com tarefa` quando `taskGameId()`), label `Quanto falta para pagar a quadra` e cálculo atuais.
  - Jogos: botões `Vou comparecer` e `Não vou`; `confirmed` apenas com RSVPs explícitos `confirmed`; `<app-sortear-times>` fora do card e `guest-panel` no mesmo lugar de `jogo.html`.
  - Caixa: `<section class="charges-section">` com rateio/baixa/estorno e extrato carregado pelo método atual (`getLedger(teamId)` sem params).
- No backend, todos os branches novos checam `payment_frequency = 'mensal'` (ou campos novos exclusivos do mensal, nunca alterando colunas/valores lidos pela diária). Endpoints aditivos (`PUT /ball-holders`, `POST /monthly-fees/task-settle`) não substituem os legados. `GET /ledger` sem `offset`/`limit` explícito preserva default `50` e envelope atual com adição opcional `hasMore` (campo JSON novo não quebra consumidores antigos).

### 3.2 Migration única `008_ux_mensal.sql` (FUT-53, congelada depois)
- Caminho: `gateway/internal/team/migrations/008_ux_mensal.sql`; variável embed em `gateway/internal/team/migrations.go`:
  - `Lote7UxMigrationSQL` com `//go:embed migrations/008_ux_mensal.sql` (nome exato para testes SQL dos outros pacotes concatenarem em seus próprios helpers).
- Aplicada em `gateway/cmd/api/main.go` logo após `team.MensalConfigAuditMigrationSQL` (`main.go:121-124`), preservando fechamento do pool em erro.
- DDL idempotente mínima (zero DROP de colunas/índices existentes):
  - `ALTER TABLE teams ADD COLUMN IF NOT EXISTS schedule_slots jsonb NOT NULL DEFAULT '[]'::jsonb;`
  - `ALTER TABLE memberships ADD COLUMN IF NOT EXISTS has_ball boolean NOT NULL DEFAULT false;`
  - `ALTER TABLE team_externals ADD COLUMN IF NOT EXISTS has_ball boolean NOT NULL DEFAULT false;`
- Não cria tabela nova (contagem de tabelas de domínio permanece a mesma do Lote 6).

### 3.3 `scheduleSlots` — tipos, validação e sincronia
- JSON da API (camelCase):
  ```json
  "scheduleSlots": [
    { "weekday": "terça-feira", "startTime": "10:00" },
    { "weekday": "quinta-feira", "startTime": "22:00" }
  ]
  ```
- `weekday`: string canônica em pt-BR já usada em `weekdays` (`segunda-feira`, `terça-feira`, `quarta-feira`, `quinta-feira`, `sexta-feira`, `sábado`, `domingo` — usar parser/normalizador canônico existente `ParseRachaWeekday`/`normalize` para rejeitar inválidos e normalizar para forma longa canônica). `startTime`: `HH:MM` 24h válido (`ParseStartTimeHM` já existe em `booking`; em `team` validar com regex/parse estrito de `time` layout `15:04` e reformatar `15:04` sem `Z`).
- Regras mensal (`scheduleSlots` presente e não-vazio): `1 <= len <= 7`, sem `weekday` repetido (comparando `time.Weekday`), senão `400 VALIDATION_ERROR`. Mensal vazio/ausente → fallback de `weekdays` (se não-vazio) × `startTime` (ou `start_time` do banco no PATCH), e se ambos vazios → `weekday`×`startTime`; se resultado continuar vazio em criação mensal → `400` como já é hoje para agenda inválida.
- Sincronia obrigatória ao gravar `scheduleSlots` no banco: salvar JSON normalizado em `schedule_slots`, `weekdays` = lista ordenada na ordem enviada dos `weekday` canônicos, `weekday` = primeiro item, `start_time` = `startTime` do primeiro item. Assim `weekdays` legado continua coerente com `scheduleSlots`.
- Resposta `Team` inclui `scheduleSlots` sempre (array — derivado por fallback de `weekdays`/`start_time` quando coluna jsonb estiver `[]`). Em `diaria`, `scheduleSlots` pode ser omitido/`[]` e nunca altera `weekday`/`start_time` usados pela diária.
- Geração de datas em `booking` (`EnsureNext` mensal): para cada slot `s`, gerar ocorrências de `s.weekday` com `s.startTime` na janela até `nextDueDate` (`WindowOccurrences(s.weekday, s.startTime, windowEnd, now)`), ordenar crescente, deduplicar por timestamp exato e, se `< 3` datas futuras, completar com próximas ocorrências futuras de cada slot (`NextOccurrences(s.weekday, s.startTime, 8, now)` intercaladas por ordenação cronológica) até ter 3. Com 1 slot e horário único, preserva exatamente a janela de `monthlyWindowTargets`. Nunca sobrescreve jogos persistidos (`EnsureGames` já é idempotente por `(team_id, starts_at)`).

### 3.4 Bola múltipla — contrato HTTP
- `PUT /api/teams/{teamId}/ball-holders` (sob `AuthMiddleware`, membership do racha, papel `presidente` ou `tesoureira` — `membro` recebe `403 FORBIDDEN_ROLE`; cross-team `403`/`404`).
- Body: `{ "targetType": "member" | "external", "targetId": "<uuid>", "hasBall": true }`.
  - `targetType == "member"` → alvo existe em `memberships` com `team_id` + `user_id = targetId`, atualiza `memberships.has_ball`.
  - `targetType == "external"` → alvo existe em `team_externals` ativo com `team_id` + `id = targetId`, atualiza `team_externals.has_ball`.
  - Alvo inexistente/não pertencente ao racha → `422 TARGET_NOT_IN_TEAM` (ou `404 NOT_FOUND` — fixar **`422 TARGET_NOT_IN_TEAM`** igual ao padrão de `paymenttasks`).
  - `locked_at` não-nulo → `409 TEAM_LOCKED`. Não mexe em `teams.ball_holder_user_id`/`ball_holder_external_id`.
- Retorno `200` JSON `{ "targetType": ..., "targetId": ..., "hasBall": ... }`.
- `GET /api/teams/{teamId}/members`: cada item de `members` passa a incluir `"hasBall": bool` aditivo (`userId`, `name` preservados). `GET /api/teams/{teamId}/externals`: cada item de `externals` inclui `"hasBall": bool` aditivo (`id`, `nickname`, `active`, etc. preservados).

### 3.5 Baixa com tarefa e estorno — contrato e transação
- Nova rota em `fees` (já montado sob `/api/teams` com `AuthMiddleware` — registrar em `fees.RegisterRoutes` sem mexer em `main.go`):
  - `POST /api/teams/{teamId}/monthly-fees/task-settle`
  - Body: `{ "month": "YYYY-MM", "targetType": "member" | "external", "targetId": "<uuid>", "taskKey": "lavar_coletes" | ..., "note": "" }`.
  - RBAC: `presidente` ou `tesoureira` (`membro` → `403 FORBIDDEN_ROLE`); membership obrigatória; cross-team `403`/`404`; `month` formato `YYYY-MM` estrito → mês `reference_month` (1º dia, UTC); `taskKey` nas 5 chaves; `note` trim 3–200 para `outros` e ≤200 para demais (`400 VALIDATION_ERROR`); alvo válido no racha (`422 TARGET_NOT_IN_TEAM`); `locked_at` → `409 TEAM_LOCKED`.
  - Transação SQL (`pgx.Tx`) com `SELECT ... FOR UPDATE` em `teams` e na linha de `monthly_fees` correspondente (`reference_month`, `user_id` XOR `external_id`; garantir linha existente via `ensureMonthFees`/inserção idempotente conforme padrão já existente em `fees`):
    - Se `status == 'PAID'` e `payment_entry_id IS NOT NULL` → rollback e `409 MONTHLY_FEE_ALREADY_PAID`.
    - Caso contrário (`PENDING`, ou `PAID` de tarefa anterior para edição idempotente): atualiza `monthly_fees` para `status='PAID'`, `paid_at = COALESCE(paid_at, now)`, `paid_by = actorUserID`, **`payment_entry_id = NULL`**; faz `INSERT ... ON CONFLICT` (upsert pelos índices únicos parciais `payment_task_settlements_month_user_idx` / `payment_task_settlements_month_external_idx` com `WHERE` correspondente) em `payment_task_settlements` com `reference_month`, `game_id = NULL`, `target_user_id` XOR `target_external_id`, `target_name` (snapshot de `users.name` fallback `email` ou `team_externals.nickname`), `task_key`, `task_label`, `note`, `confirmed_by = actorUserID`; e insere log em `team_finance_logs` com `action = 'fee.settle_task'`, `field = 'monthlyFee'`, `old_value` (`status` anterior), `new_value` (`'PAID'`), `reference_month` `"YYYY-MM"`, `actor_user_id`, `actor_username` (`COALESCE(NULLIF(u.name,''), u.email)`), `applied_current_competence = false`, `note` com label da tarefa. **Zero INSERT em `ledger_entries`.**
  - Retorna `200` JSON **no formato exato de `PaymentTaskItem`** para o front emitir `saved(item)` sem mudança de tipo:
    `{ "id", "targetType", "targetId", "targetName", "taskKey", "taskLabel", "note", "confirmedBy", "createdAt" }` (`createdAt` RFC3339 string).
- Estorno existente (`POST /monthly-fees/{userId}/reverse` e `/monthly-fees/externals/{externalId}/reverse` em `fees/reverse.go`):
  - Mantém RBAC pres/tes, `lockedAt` `409 TEAM_LOCKED`, `PENDING` → `409 MONTHLY_FEE_NOT_PAID`.
  - Se `payment_entry_id` não-nulo e entrada original `monthly_fee_payment` vigente encontrada → insere `ledger_entries` `kind='reversal'` com `-amount_cents` e `reverses_entry_id` (como hoje).
  - Se não houver entrada financeira original a estornar (caso da baixa por tarefa, `payment_entry_id IS NULL`): **não** retorna `ALREADY_REVERSED` nem insere `reversal` financeiro; apenas reverte o estado.
  - Em **ambos** os casos: remove da tabela `payment_task_settlements` a linha de `reference_month` do mês e do alvo (`target_user_id` ou `target_external_id`) correspondente (revertendo lançamento da tarefa) e atualiza `monthly_fees` para `PENDING` (`status='PENDING', paid_at=NULL, paid_by=NULL, payment_entry_id=NULL`, igual a `fees/reverse.go:93`). Insere **nova** linha em `team_finance_logs` (`action='fee.reverse'` ou `'fee.reverse_task'`, motivo em `note` com default `"Estorno de baixa equivocada"`, `actor_username`). Nunca faz `DELETE`/`UPDATE` em `ledger_entries` nem em `team_finance_logs`.
  - Resposta do reverse: manter o mesmo shape atual `ReverseMonthlyFeeResponse` (`userId`, `externalId`, `isExternal`, `month`, `amountCents`, `status: 'PENDING'`, `paidAt: null`).
  - Re-baixa após estorno: ciclo settle/tarefa → reverse → settle/tarefa ou settle Pix funciona (índice único de `monthly_fee_payment` só existe quando há entrada de dinheiro; após reverse Pix anterior o índice de re-baixa já foi tratado na migration 007).

### 3.6 Presença mensal — projeção `confirmed` e RSVP
- Em `booking` (`GET /api/teams/{teamId}/games`, `GET .../games/{gameId}`, e `POST .../games/ensure-next` retorno de jogos persistidos quando aplicável): para jogos cujo time tem `payment_frequency = 'mensal'`, montar `confirmed` deduplicado por pessoa como:
  1. Todos os membros ativos de `memberships` (id `user_id`, nome `COALESCE(NULLIF(u.name,''), u.email)`) **e** externos ativos de `team_externals` (`id`, `nickname`) **que NÃO possuam `game_rsvps.status = 'declined'`** para esse `game_id` (para membro: `user_id` bate e `game_id` bate; para externo: `external_participant_id` bate e `game_id` bate — `game_rsvps.external_participant_id` existe na migration 004).
  2. Mais os RSVPs `status = 'confirmed'` existentes (convidados com conta fora de memberships, se houver, deduplicando por `user_id`; convidados por `guest_name` com `confirmed` explícito preservados).
  - Linhas sintetizadas de implicit confirmação têm `rsvpId: ""`, `isFirstTime: false`, `userId` (ou `null` para externo) e `name`. Entradas explícitas `confirmed` preservam seu `rsvpId`/`isFirstTime` reais. `confirmedCount = len(confirmed)` deduplicado.
  - **Não** inserir RSVP automático no banco (projeção calculada; `Não vou comparecer` grava apenas `declined` real).
  - Avulsos lançados: continuam na fonte de avulsos e somados em `SortearTimes` (não têm desconfirmação nova). Presença em diária: `decorateGame`/query de `confirmed` usa exatamente o caminho atual para `payment_frequency = 'diaria'`.

### 3.7 Paginação do `GET /ledger`
- Query params: `limit` (opcional, inteiro `1..100`; omitido → `50` como hoje; inválido ou `>100` → `400 VALIDATION_ERROR`), `offset` (opcional, inteiro `>= 0`; omitido → `0`; negativo/não-numérico → `400 VALIDATION_ERROR`).
- Ordenação SQL: `ORDER BY e.created_at DESC, e.id DESC` (estável). Buscar `limit + 1` linhas para calcular `hasMore = (len(rows) > limit)` e retornar fatia de `limit` (ou contar total separadamente — preferir `limit+1` simples).
- `LedgerResponse` passa a incluir `HasMore bool \`json:"hasMore"\`` (sempre serializado; chamadas antigas ignoram chave extra). `BalanceCents` continua `SELECT COALESCE(SUM(signed_amount_cents),0) FROM ledger_entries WHERE team_id=$1` sobre **todo** o ledger do time, nunca só da página. `offset` propagado ao `GetLedger` (assinatura interna de `repo`/`service` pode ganhar parâmetro `offset int` ajustando fakes/testes do próprio pacote `ledger`).

### 3.8 CSS e componentização (Angular)
- CSS encapsulado por componente (`styleUrl` local, ViewEncapsulation padrão), variáveis/valores simples, **sem bordas laterais**, divisória horizontal `1px solid` em tom neutro (`#e5e7eb`), sem sombras pesadas, `:focus-visible` visível, touch targets ≥44px, sem scroll horizontal a 375px.
- Componentes isolados novos em pastas próprias (`members-table/`, `external-modal/`, `settle-modal/`) com `input()`/`output()` tipados, `signal` privado + `asReadonly()`/`computed()`, sem acoplamento direto a store global (exceção de leitura de contexto onde já for padrão local e testável) e sem editar arquivos de outras pastas.
- Scroll infinito: usar `IntersectionObserver` num sentinel após a última linha, desconectando em `DestroyRef.onDestroy` e reconectando/guardando contra chamadas concorrentes (`loadingMore` signal). Como JSDOM de testes pode não ter `IntersectionObserver`, tratar ausência de forma segura (`typeof IntersectionObserver !== 'undefined'`) e prover **fallback determinístico** (botão `Carregar mais` acessível visível quando `hasMore`/há mais itens, que também pode ser usado nos testes via DOM real).
- Modais seguem o padrão acessível do repo: `role="dialog"`, `aria-modal="true"`, `aria-labelledby`, foco inicial no painel/botão fechar, trap simples de Tab, restauração de foco no fechamento, Esc fechando quando `!submitting()` (`task-payment-modal.ts` é referência viva desse padrão).

---

## 4. Issues do Lote 7 e responsabilidades (áreas exclusivas)

| ID | Agente | Área exclusiva | Entrega curta | Depende de | Paralelizável com (sem overlap) |
|---|---|---|---|---|---|
| FUT-53 | `go-developer` | `gateway/` | OpenAPI Lote 7, migration 008, embed/boot e `scheduleSlots` no POST/GET de `team` | nenhuma | FUT-58 |
| FUT-54 | `go-developer` | `gateway/` | `PATCH` com `scheduleSlots` e múltiplas bolas (`PUT /ball-holders` + `hasBall` em members/externals) em `team` | FUT-53 | FUT-55..64, FUT-66, FUT-68 |
| FUT-55 | `go-developer` | `gateway/` | `booking`: agenda por slot (dia+hora) e projeção `confirmed` mensal com não-respondidos | FUT-53 | FUT-54, FUT-56..64, FUT-66, FUT-68 |
| FUT-56 | `go-developer` | `gateway/` | `fees`: `task-settle` atômico e `reverse` revertendo tarefa | FUT-53 | FUT-54, FUT-55, FUT-57..64, FUT-66, FUT-68 |
| FUT-57 | `go-developer` | `gateway/` | `ledger`: `offset`/`limit`/`hasMore` em `GET /ledger` | FUT-53 | FUT-54..56, FUT-58..64, FUT-66, FUT-68 |
| FUT-58 | `frontend-angular` | `app/` | Tipos `ScheduleSlot`/`scheduleSlots` em `core/team` | nenhuma | FUT-53 |
| FUT-59 | `frontend-angular` | `app/` | Criar racha mensal com `Dias da semana do racha` (pares dia+hora) | FUT-58 | FUT-54..57 (se ainda abertas), FUT-60..64, FUT-66, FUT-68 |
| FUT-60 | `frontend-angular` | `app/` | `TeamConfigPanel` editando `scheduleSlots` no mensal | FUT-58, FUT-53 | FUT-59, FUT-61..64, FUT-66, FUT-68 |
| FUT-61 | `frontend-angular` | `app/` | `MembersTableComponent` isolado (clean, 10+scroll infinito, Lucide, mobile bottom sheet, bola) | FUT-53 (contrato) | FUT-54..57, FUT-59, FUT-60, FUT-62..64, FUT-66, FUT-68 |
| FUT-62 | `frontend-angular` | `app/` | `ExternalMemberModalComponent` isolado + service próprio (`POST /externals`) | FUT-53 (contrato) | FUT-54..57, FUT-59..61, FUT-63, FUT-64, FUT-66, FUT-68 |
| FUT-63 | `frontend-angular` | `app/` | `SettleConfirmModal` isolado + `monthlySettleMode` no `TaskPaymentModal` | FUT-53 (contrato) | FUT-54..57, FUT-59..62, FUT-64, FUT-66, FUT-68 |
| FUT-64 | `frontend-angular` | `app/` | `RachaDetail` sem bola/externos no mensal (preservando diária e inputs compatíveis) | nenhuma | Todas da Wave 2 e FUT-53/58 |
| FUT-66 | `frontend-angular` | `app/` | Jogos mensal: `Não vou comparecer` + `Desfazer` (diária com 2 botões intacta) | FUT-53 (contrato) | FUT-54..64 (exceto outras em `jogo/**` — nenhuma), FUT-68 |
| FUT-68 | `frontend-angular` | `app/` | Caixa mensal sem `Rateio do aluguel` + Extrato scroll infinito `limit 10` | FUT-53 (contrato) | FUT-54..64, FUT-66 |
| FUT-65 | `frontend-angular` | `app/` | Integração Home Racha mensal em `rachas.ts/html/css` (tabela, modais, ordem, rename, fluxos) | FUT-61, FUT-62, FUT-63, FUT-64 | FUT-67 (após FUT-66) e qualquer backend ainda não integrado localmente |
| FUT-67 | `frontend-angular` | `app/` | Jogos mensal: `sortear` e `adicionar avulso` dentro do card do próximo jogo | FUT-66 | FUT-65 (e backend Go) |

---

## 5. Lotes paralelizáveis (waves executáveis em worktrees)

> Regra de worktree do repo: abrir a partir do `HEAD` commitado da `main` local com a issue de dependência **já mergeada** (conforme precondição de cada prompt). Nenhuma dupla na mesma wave compartilha arquivo permitido de escrita.

| Wave | Condição para abrir | Issues que rodam em paralelo | Por que não colidem |
|---|---|---|---|
| **Wave 1** | Base atual (`main` limpa) | **FUT-53** (`go-developer`), **FUT-58** (`frontend-angular`) | FUT-53 só toca `gateway/**` e `docs/arch/openapi-slice1.yaml`; FUT-58 só toca `app/src/app/core/team/**`. |
| **Wave 2** | **FUT-53 e FUT-58 mergeadas na `main`** | **12 issues em paralelo:** FUT-54, FUT-55, FUT-56, FUT-57 (Go) e FUT-59, FUT-60, FUT-61, FUT-62, FUT-63, FUT-64, FUT-66, FUT-68 (Angular) | Go: 4 pacotes Go distintos (`team`, `booking`, `fees`, `ledger`); nenhum toca `main.go`, OpenAPI ou `.sql`. Angular: cada uma tem glob exclusivo — `create-racha-form/**`, `team-config/**`, `members-table/**` (novo), `external-modal/**` (novo), `settle-modal/**`+`task-payment/**`, `racha-detail/**`, `proximos-jogos/**`, `caixa/**`. Imports entre pastas são somente leitura. |
| **Wave 3** | **Wave 2 mergeada na `main`** (no mínimo: para FUT-65 → FUT-61, 62, 63, 64; para FUT-67 → FUT-66) | **FUT-65** (`rachas.ts/html/css` + specs raiz de `rachas/`), **FUT-67** (`features/jogo/**`) | FUT-65 só toca arquivos na raiz de `features/rachas/` (+ `app.spec.ts` só se precisar); FUT-67 só toca `features/jogo/**`. Disjuntas. |

- **Backend recomendado mergeado antes de homologação integrada da Wave 3:** FUT-54 e FUT-56 para o fluxo completo de tabela/bola/tarefa; FUT-55 para sorteio com confirmados implícitos; FUT-57 para scroll infinito real do Caixa. Para **codar** os testes unitários Angular usa-se `HttpTestingController` (contrato já congelado em FUT-53).
- **Mapeamento dos lotes A–I sugeridos no enunciado → issues reais:**
  - Lote A (multi-dias backend): FUT-53 + FUT-54 (`PATCH`) + FUT-55 (agenda).
  - Lote B (bola + externo + tarefa/estorno backend): FUT-53 (schema/contrato externo já existente) + FUT-54 (bola) + FUT-56 (tarefa/estorno).
  - Lote C (paginação backend): FUT-57 (Caixa) + decisão de lotes no client para membros em FUT-61 (agregação multi-fonte).
  - Lote D (criar racha FE): FUT-58 + FUT-59 (+ FUT-60 para Configurar).
  - Lote E (Home Racha UI): FUT-61 + FUT-62 + FUT-64 + integração FUT-65.
  - Lote F (fluxos Home Racha): FUT-56 (Go) + FUT-63 + integração FUT-65.
  - Lote G (Jogos): FUT-55 (`confirmed` implícito Go) + FUT-66 + FUT-67.
  - Lote H (Caixa): FUT-57 + FUT-68.
  - Lote I (Tech lead/spike): este documento (`docs/arch/PLANO-LOTE7.md`) — concluído nesta sessão.

---

## 6. Riscos e pontos de atenção para o Tech Lead

1. **Specs legados que assumem UI única para diária e mensal:** vários specs em `rachas.spec.ts`, `rachas-mensal-lote6.spec.ts`, `rachas-task-payment.spec.ts` e `proximos-jogos.spec.ts` foram escritos quando ambos os modos compartilhavam markup. A regra de não-regressão proíbe mudar a diária; os agentes de FUT-64, FUT-65 e FUT-66 devem ajustar **apenas expectativas do modo mensal** nos specs permitidos, mantendo (e adicionando) asserções que provam a diária intacta. Nunca deletar teste de não-regressão para fazê-lo passar.
2. **Fonte de rows com `hasBall` em FUT-65:** `monthly-fees` devolve as linhas mensais com pagamento, mas não tem `hasBall`. FUT-65 combina por chave `userId` (membros de `GET /members`) e `externalId` (externos de `GET /externals`) para preencher `hasBall` nas rows de `mapMonthlyFeeRow`. `MembersTable` também pode receber `hasBall` já resolvido por `input` row.
3. **`TaskPaymentModal` após `saved`:** convenção atual é **não auto-fechar** — FUT-65 deve fechar (`activeTaskTarget.set(null)` ou signal dedicado) e disparar reload real de `monthly-fees`/`payment-tasks` no `(saved)`, como `onTaskSaved` já faz hoje.
4. **Colunas verificadas no schema:** `monthly_fees` usa `status`, `paid_at`, `paid_by`, `payment_entry_id` (confirmado em `fees/settle.go:22` e `fees/reverse.go:93`). `team_finance_logs` (`007_mensal_config_audit.sql:90-103`) tem exatamente `id, team_id, actor_user_id, actor_username, action, field, old_value, new_value, reference_month (text 'YYYY-MM'), applied_current_competence, note, created_at`. Usar `old_value`/`new_value` em string (`'PENDING'`/`'PAID'`) e `reference_month` `'YYYY-MM'` nos inserts de log.
5. **Não-regressão da diária em `RachaDetail`:** FUT-64 esconde `.ball-section` e `.externals-section` só quando `team().paymentFrequency === 'mensal'`; como na diária o externo cadastrado hoje não aparece na `<ul class="members-list">` de `summary` da mesma forma que na mensal, remover na diária quebraria cadastro de externos — por isso a section de externos da diária fica intocada.
