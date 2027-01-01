# FUT-63 — `SettleConfirmModal` isolado (`dar baixa` com opção `dar baixa com tarefa`) + `monthlySettleMode` no `TaskPaymentModal`

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-63-settle-task-modal --agent frontend-angular`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes.
> Requisito de ambiente Angular: Node 22.22.3+ (`nvm use`) e `app/node_modules` disponível (symlink ou `npm ci`).
> **Pré-condição obrigatória:** **FUT-53** mergeada na `main` local (contrato `POST /api/teams/{teamId}/monthly-fees/task-settle` no OpenAPI; testes unitários Angular usarão `HttpTestingController`, sem precisar do backend rodando). Pode rodar em paralelo com todas as outras issues da Wave 2. Integração no `rachas.ts/html` será feita por **FUT-65**.

Implemente SOMENTE a issue FUT-63 abaixo.

Leia apenas (PROIBIDO ler `docs/mvp/BACKLOG.md`, cronogramas ou varrer o repo): `app/AGENTS.md`, `app/src/app/features/rachas/task-payment/task-payment-modal.ts`, `task-payment-modal.html`, `task-payment-modal.css`, `task-payment.model.ts`, `payment-tasks-api.service.ts`, `task-payment-modal.spec.ts` e `payment-tasks-api.service.spec.ts` (todos dentro de `task-payment/`), e em `docs/arch/openapi-slice1.yaml` apenas Grep `task-settle` + Read localizado do path e schema (leitura, não editar). Referência opcional de modal acessível simples: `task-payment-modal.ts` já é sua referência.

- Agente/papel desta sessão: `frontend-angular`
- ID: `FUT-63`
- Título: Modal de confirmação de baixa com opção "Dar baixa com tarefa" e modo transacional de tarefa no `TaskPaymentModal`
- História: Como presidente ou tesoureira de um racha mensal, quero clicar em Dar baixa e escolher entre confirmar o pagamento ou dar baixa com tarefa na mesma janela de confirmação, para registrar a baixa correta sem um botão separado confuso.
- Área de arquivos exclusiva: `app/` (para `frontend-angular`)
- Contexto: O botão `Pagar com tarefa` será removido da tabela mensal. O novo fluxo (ligado em FUT-65) é: `Dar baixa` → `SettleConfirmModal` → (1) `confirmMoney` → settle Pix atual do `monthly-fees` ou (2) `chooseTask` → abre o **`TaskPaymentModal` existente** com o novo input `monthlySettleMode=true`. Nesse modo, em vez do overlay legado `POST /payment-tasks`, o submit chama **um único POST atômico** `/api/teams/{teamId}/monthly-fees/task-settle` (FUT-56) que já marca mensalidade `PAID` + grava tarefa e retorna JSON no formato exato de `PaymentTaskItem`. Convenção atual do `TaskPaymentModal`: emite `saved(item)` e **não auto-fecha** (pai fecha e recarrega). Modo default `monthlySettleMode=false` preserva 100% do comportamento atual (usado pela diária e testes legados).

## Escopo (implemente exatamente isto)

### Parte 1 — Componente `SettleConfirmModal` isolado (pasta nova `settle-modal/`)

1. Criar `settle-modal.ts`, `settle-modal.html`, `settle-modal.css` e `settle-modal.spec.ts` em `app/src/app/features/rachas/settle-modal/`.
2. Componente Angular 22 padrão do repo (`selector: 'app-settle-confirm-modal'`, sem `standalone` manual, `imports: [LucideX]` se usar botão de fechar com ícone — `LucideX` importado de `@lucide/angular`, ou texto `Fechar` — manter simples):
   - Inputs:
     - `open = input<boolean>(false);`
     - `memberName = input<string>('');`
     - `amountCents = input<number>(0);`
     - `monthLabel = input<string>('');` (texto do mês/competência pronto para exibir, ex.: `'01/2027'` ou `'janeiro de 2027'` — exibido tal qual se não-vazio)
     - `canUseTask = input<boolean>(true);` (pai passa `true` só para presidente/tesoureiro)
     - `busy = input<boolean>(false);` (enquanto baixa em dinheiro está sendo enviada — desabilita botões e impede fechar)
   - Outputs:
     - `confirmMoney = output<void>();` (botão primário `Confirmar baixa` — **não fecha sozinho**: pai faz POST e fecha/recarrega; ou pai pode fechar imediatamente — deixar fechamento a cargo do pai via `open=false`)
     - `chooseTask = output<void>();` (botão secundário `Dar baixa com tarefa` — emite para o pai abrir o `TaskPaymentModal`)
     - `closed = output<void>();` (Cancelar, backdrop, botão fechar ou Esc)
   - Template:
     - `@if (open())` renderiza backdrop + painel com `role="dialog"`, `aria-modal="true"`, `aria-labelledby="settle-confirm-title"`.
     - Título `<h2 id="settle-confirm-title">Confirmar baixa</h2>`.
     - Texto corpo: `Confirmar recebimento da mensalidade de <strong>{{ memberName() }}</strong>` + valor formatado em BRL via `Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' })` (`formatBrl` helper/método público ou protegido do componente) + mês `@if (monthLabel()) { <span class="settle-month">Referência: {{ monthLabel() }}</span> }` (deve ficar claro e legível o **nome**, o **valor** e o **mês** — critério verificável no DOM).
     - Botões com `type="button"`:
       - `<button type="button" class="settle-primary-btn" [disabled]="busy()" (click)="confirmMoney.emit()">Confirmar baixa</button>`
       - `@if (canUseTask()) { <button type="button" class="settle-task-btn" [disabled]="busy()" (click)="chooseTask.emit()">Dar baixa com tarefa</button> }` — **texto exato** `Dar baixa com tarefa`.
       - `<button type="button" class="settle-cancel-btn" [disabled]="busy()" (click)="onClose()">Cancelar</button>` onde `onClose()` emite `closed` apenas se `!busy()`.
     - Host listener `(document:keydown.escape)` chamando `onClose()` (que só emite se `open() && !busy()`); click no backdrop (quando `event.target === event.currentTarget`) chama `onClose()`.
   - CSS minimalista: backdrop fixo (`z-index: 70`), card branco compacto sem bordas laterais pesadas, botões com `min-height: 44px` e `:focus-visible` claro; responsivo a 375px sem overflow.

### Parte 2 — `monthlySettleMode` no `TaskPaymentModal` e `PaymentTasksApiService` (`task-payment/`)

3. Em `payment-tasks-api.service.ts`:
   - Adicionar interface/método (sem alterar assinaturas de `list`, `create`, `remove` existentes):
     ```ts
     createMonthlySettle(
       teamId: string,
       input: {
         month: string;
         targetType: PaymentTaskTargetType;
         targetId: string;
         taskKey: PaymentTaskKey;
         note?: string;
       }
     ): Observable<PaymentTaskItem>
     ```
   - Implementação: `POST` em `` `/api/teams/${teamId}/monthly-fees/task-settle` `` (substitui base de `/payment-tasks` — usar `${this.baseUrl(teamId).replace('/payment-tasks', '')}/monthly-fees/task-settle` ou montar direto `/api/teams/${teamId}/monthly-fees/task-settle` — preferir URL explícita clara com base `/api/teams`), body `{ month: input.month, targetType: input.targetType, targetId: input.targetId, taskKey: input.taskKey, note: (input.note ?? '').trim() }` (**sem** `gameId`) e `headers: this.headers()`. Retorna `Observable<PaymentTaskItem>` direto (backend devolve objeto único com os campos de `PaymentTaskItem`).
4. Em `task-payment-modal.ts`:
   - Adicionar `readonly monthlySettleMode = input<boolean>(false);` junto aos demais inputs.
   - Em `onSubmit`, dentro do `action` de `submit(this.form, { action: ... })`:
     - Manter `this.submitting.set(true)` / `try / catch / finally` / `return undefined` e estrutura de validação de form existentes.
     - Se `this.monthlySettleMode()`:
       - Se `!month` → `this.errorMessage.set('Informe o mês para registrar a tarefa.')`, `return undefined;` (sem HTTP — modo mensal exige `month`, nunca manda `gameId`).
       - Montar `settleInput = { month, targetType: this.targetType(), targetId: this.targetId(), taskKey: value.taskKey as PaymentTaskKey, note: value.note.trim() }` e chamar `await firstValueFrom(this.api.createMonthlySettle(this.teamId(), settleInput))`; no sucesso `this.saved.emit(item)` (tipo `PaymentTaskItem` — mesmo output existente, **sem auto-fechar**, igual ao ramo atual).
     - Senão (`!monthlySettleMode()`): executar **exatamente** o caminho atual (`this.api.create(this.teamId(), input)` e `this.saved.emit(item)`).
   - Em `task-payment-modal.html`: **não** mudar título, labels, IDs, estrutura de lista de tarefas (`PAYMENT_TASK_OPTIONS` + Outros + observação) nem botões existentes. Apenas quando `monthlySettleMode()` for true, exibir logo abaixo do título um `<p class="task-settle-note">Esta tarefa dará baixa na mensalidade do mês, sem entrada de valor no Caixa.</p>` para deixar claro o efeito. Adicionar `.task-settle-note` discreto no `.css` local se quiser (opcional, fonte pequena).

## Fora de escopo

- Editar `rachas.ts/html/css` (integração é FUT-65), `members-table/**`, `external-modal/**`, `core/**`, `gateway/**` ou `package.json`.
- Mudar `PaymentTaskItem`, `PAYMENT_TASK_OPTIONS` ou o comportamento padrão (`monthlySettleMode=false`) do `TaskPaymentModal`.
- Fazer chamada dupla (chamar `api.create` de `/payment-tasks` E `createMonthlySettle`) — em `monthlySettleMode` é **um único POST** em `task-settle`.

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `app/src/app/features/rachas/settle-modal/**` (novos arquivos do modal de confirmação)
- Em `task-payment/`, somente estes arquivos:
  - `app/src/app/features/rachas/task-payment/task-payment-modal.ts`
  - `app/src/app/features/rachas/task-payment/task-payment-modal.html`
  - `app/src/app/features/rachas/task-payment/task-payment-modal.css`
  - `app/src/app/features/rachas/task-payment/payment-tasks-api.service.ts`
  - `app/src/app/features/rachas/task-payment/task-payment-modal.spec.ts`
  - `app/src/app/features/rachas/task-payment/payment-tasks-api.service.spec.ts`

## Critérios de Aceite verificáveis

- `SettleConfirmModal` abre por `[open]`, mostra nome da pessoa, valor formatado em BRL e mês/competência, botão `Confirmar baixa` e opção `Dar baixa com tarefa` (esta última renderizada apenas quando `canUseTask` for true); emite `confirmMoney`, `chooseTask` e `closed` corretamente, fechando por Cancelar/backdrop/Esc somente quando `!busy()` e com `role="dialog"`/`aria-modal`.
- `TaskPaymentModal` tem input `monthlySettleMode` com default `false`: quando false, submit continua fazendo exatamente o POST `/api/teams/{teamId}/payment-tasks` atual (retrocompatível com specs legados). Quando true e com `month` preenchido, faz **um único** POST `/api/teams/{teamId}/monthly-fees/task-settle` com `{ month, targetType, targetId, taskKey, note }` (sem `gameId`), emite `saved` com o `PaymentTaskItem` retornado e não emite `closed` automaticamente; quando `month` ausente não dispara HTTP e mostra erro.
- Todos os specs antigos de `task-payment/` continuam passando sem afrouxar asserções e novos specs cobrem os dois modos e o modal de confirmação; `cd app && npm run test:run` e `cd app && npm run build` passam sem `any`/`ngModel`/NG8022.
- **Racha diária mantém o comportamento atual**: `monthlySettleMode` default false garante que qualquer uso atual do `TaskPaymentModal` (inclusive fluxo de tarefa por `gameId` da diária) continua postando no endpoint e formato antigos sem mudar label nem fluxo.

## Comando de teste e aceite

- Foco durante o desenvolvimento: `cd app && npx ng test --include='src/app/features/rachas/settle-modal/*.spec.ts' --include='src/app/features/rachas/task-payment/*.spec.ts' --watch=false` (ou rodar cada `--include` separadamente conforme script do projeto).
- Aceite final (rodar UMA vez): `cd app && npm run test:run` e `cd app && npm run build`.

## Regras de execução e handoff

1. Ler `app/AGENTS.md` antes de editar. Sem `any`, `ngModel`, `FormsModule`, `standalone: true` manual, `provideRouter`. Botões `type="button"` exceto submit real.
2. Editar SOMENTE arquivos listados em `Arquivos permitidos`. Se outro spec fora da lista falhar por mudança de comportamento default (não deveria, pois default é `false`), NÃO editar: parar e reportar.
3. Sem `git push`, merge ou commit em `main`. Cuidado com symlink `node_modules`. Deixar alterações na worktree.
4. No final, rode UMA vez o aceite completo e informe resultado real. Nunca invente teste passando.
5. Handoff final em até 15 linhas nos blocos: `Status` / `Entregue (testado e executado)` / `Escrito mas não verificado` / `Arquivos alterados/criados` / `Testes executados e resultado real` / `Decisão, assunção ou bloqueio`.
