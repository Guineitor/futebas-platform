# FUT-59 — Criar racha mensal: `Dias da semana do racha` com múltiplos pares dia + horário

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-59-create-slots --agent frontend-angular`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes.
> Requisito de ambiente Angular: Node 22.22.3+ (`nvm use`) e `app/node_modules` disponível (symlink para `node_modules` do repo principal ou `npm ci`).
> **Pré-condição obrigatória:** **FUT-58** mergeada na `main` local (`ScheduleSlot` e `scheduleSlots?` em `core/team/team.model.ts`). Pode rodar em paralelo com todas as demais issues da Wave 2 (FUT-60..64, FUT-66, FUT-68 e Go restantes) — nenhuma toca `create-racha-form/**`.

Implemente SOMENTE a issue FUT-59 abaixo.

Leia apenas (PROIBIDO ler `docs/mvp/BACKLOG.md`, cronogramas ou varrer o repo): `app/AGENTS.md`, `app/src/app/features/rachas/create-racha-form/create-racha-form.ts`, `create-racha-form.html`, `create-racha-form.css` e `create-racha-form.spec.ts`, e leitura somente-leitura de `app/src/app/core/team/team.model.ts` (tipos `ScheduleSlot`, `CreateTeamRequest`, `Modality`). Não editar `team.model.ts`.

- Agente/papel desta sessão: `frontend-angular`
- ID: `FUT-59`
- Título: Formulário de criação mensal substitui dia/horário único por `Dias da semana do racha` (pares dia + horário)
- História: Como organizadora de um racha mensal, quero escolher mais de um dia da semana e definir o horário reservado de cada dia (por exemplo terça 10:00 e quinta 22:00), para criar a agenda real da minha quadra sem ficar presa a um único horário.
- Área de arquivos exclusiva: `app/` (para `frontend-angular`)
- Contexto: Após Lote 6 (`FUT-44`), `CreateRachaForm` já inicia em `'mensal'`, tem checkboxes `weekdays: string[]` e envia `weekdays` + `weekday` + `startTime` único. Backend do Lote 7 (`FUT-53`/`FUT-55`) aceita `scheduleSlots: Array<{ weekday: string; startTime: string }>` e usa o horário de cada par no engatilhamento de reservas, sincronizando `weekdays`/`weekday`/`start_time`. Racha diária precisa manter campo único e body atuais.

## Escopo (implemente exatamente isto)

1. **Modelo Signal Forms e constantes (`create-racha-form.ts`):**
   - Adicionar ao model (`CreateRachaFormModel` e `INITIAL_CREATE_MODEL`) campo `scheduleSlots: ScheduleSlot[]` inicializado com **1 linha default válida** a partir do `weekday` e `startTime` iniciais atuais do form (ex.: `[{ weekday: <weekday default do model>, startTime: <startTime default do model, fallback '20:00' se vazio> }]`).
   - Reutilizar a lista de 7 dias canônicos já existente no arquivo (ou defini-la com exatamente estes pares `{ value, label }`, sem acento no `value` NÃO — `value` **canônico com acento normal** como FUT-44 exige: `'segunda-feira'`, `'terça-feira'`, `'quarta-feira'`, `'quinta-feira'`, `'sexta-feira'`, `'sábado'`, `'domingo'` e labels `'Segunda-feira'`…`'Domingo'`).
   - Manter `weekday` e `startTime` no model e `INITIAL_CREATE_MODEL` **para uso exclusivo da diária** (não apagar IDs antigos da diária). Os checkboxes `weekdays` atuais no mensal são **substituídos** pelo novo editor de pares (podem sair do HTML mensal; manter lógica auxiliar apenas se usada na diária — na diária hoje é select único `weekday`, não checkboxes, conforme FUT-44: diária mantém select único `weekday`).
   - Métodos públicos/protegidos no componente para manipular `scheduleSlots` imutavelmente via `model.update(m => ({ ...m, scheduleSlots: ... }))` (sem `ngModel`):
     - `addScheduleSlot()` → se `slots.length < 7`, acrescenta `{ weekday: <primeiro dia canônico ainda não usado ou ''>, startTime: '20:00' }`.
     - `removeScheduleSlot(index: number)` → remove o índice se `slots.length > 1` (mínimo 1 linha permanece).
     - `setScheduleSlotWeekday(index: number, weekday: string)` e `setScheduleSlotTime(index: number, startTime: string)` → atualizam apenas a linha `index` imutavelmente e marcam flag signal local `slotsTouchedState` (ou usam touched do form) para exibir validação após interação/submit.
   - Funções puras exportadas em `create-racha-form.ts` (ou `schedule-slots.util.ts` dentro de `create-racha-form/`) e testadas unitariamente:
     - `isValidScheduleSlots(slots: readonly ScheduleSlot[]): boolean` → `1 <= length <= 7`, toda linha com `weekday` dentro dos 7 canônicos, sem `weekday` duplicado (2 linhas com mesmo dia são inválidas — regra de dia único por racha), `startTime` casando `/^([01]\d|2[0-3]):[0-5]\d$/`.
     - `scheduleSlotsError(slots: readonly ScheduleSlot[]): string | null` → mensagem curta PT-BR para vazio (mínimo 1 dia), dia inválido/vazio, dia repetido (`"Escolha dias da semana diferentes para cada horário."`) ou horário vazio/inválido.
     - `buildCreateSchedulePayload(...)` (ou lógica equivalente pura) derivando `weekdays = slots.map(s => s.weekday)`, `weekday = slots[0].weekday`, `startTime = slots[0].startTime`.

2. **Template mensal (`create-racha-form.html`):**
   - No bloco `@if` de mensal, **no lugar** dos checkboxes `weekdays` (e ocultando os campos únicos `weekday`/`startTime` nesse modo): renderizar `<fieldset class="schedule-slots-group">` com `<legend>Dias da semana do racha</legend>` (texto exato do título visível **`Dias da semana do racha`**) e texto curto de apoio (`Cada dia tem seu próprio horário de reserva. A mensalidade única cobre todos os dias.`).
   - Para cada linha em `@for (slot of createForm.scheduleSlots().value(); track $index)` — cuidado com reatividade de `.value()` em Signal Forms: o template já lê `createForm.<campo>().value()` reativamente; para atualizações imutáveis via `model.update`, Angular Signal Forms reflete o novo array. Para máxima segurança de detecção em OnPush/zoneless, expor também `protected readonly scheduleSlotsList = computed(() => this.model().scheduleSlots)` (lendo signal `model` diretamente) e iterar sobre `scheduleSlotsList()` no `@for`:
     - `<select>` com `<label>` visível ou `aria-label` único por linha (ex.: `Dia da semana 1`, `Horário do dia 1`) + `id` único `schedule-weekday-{{ $index }}` e `schedule-time-{{ $index }}` e `<label for="...">` associado — usar labels associadas reais (podem ser visualmente compactas/classe sr-only apenas se necessário, mas label associada obrigatória). `<option value="">Selecione</option>` (apenas para linha recém-adicionada ainda sem dia) + as 7 opções.
     - Binding manual **sem `formField` e sem `name`** nos controles da linha: `<select [value]="slot.weekday" (change)="onSlotWeekdayChange($index, $event)" ...>` e `<input type="time" [value]="slot.startTime" (change)="onSlotTimeChange($index, $event)" ...>` onde handlers leem `(event.target as HTMLSelectElement/HTMLInputElement).value` (ou `$any` NÃO — usar função helper `targetValue(event: Event): string` com `instanceof HTMLInputElement || instanceof HTMLSelectElement` tipado, sem `any`) chamando `setScheduleSlotWeekday`/`setScheduleSlotTime`.
     - Botão remover por linha (`type="button"`, ícone Lucide `LucideX` importado literalmente + `title="Remover dia"` + `[attr.aria-label]="'Remover dia da semana ' + ($index + 1)"`, `[disabled]="scheduleSlotsList().length <= 1"`, touch target ≥44px).
   - Abaixo das linhas: `<button type="button" class="add-slot-btn" [disabled]="scheduleSlotsList().length >= 7" (click)="addScheduleSlot()">` com ícone `LucidePlus` (`title` e label visível `Adicionar dia da semana`).
   - Mensagem de erro `<p class="field-error" role="alert">` exibida quando `slotsTouched()` (signal local ligado ao primeiro blur/change dos controles) **ou** tentativa de submit do form (`submitted` já existente ou signal local marcado no início de `onSubmit`) e `scheduleSlotsError(...)` for não-nulo. **Bloquear envio POST** quando mensal tiver slots inválidos (antes de chamar `api.createTeam`).
   - Garantir que os inputs únicos `weekday` (`#team-weekday` ou id real atual) e `startTime` (`#team-start-time` ou id real atual) apareçam **somente quando diária** (`@if (isDaily())` — usar getter/computed já existente ou expressão `paymentFrequency().value() === 'diaria'`), preservando IDs, labels e validações atuais da diária. Não remover IDs antigos do mensal além do que foi substituído (`#team-weekday` deixa de aparecer no mensal conforme decisão "campo dia da semana substituído no mensal").

3. **Submit e body `POST /api/teams`:**
   - Mensal: montar `slotsValidos` de `value.scheduleSlots`; enviar body com todos os campos mensais atuais (`paymentFrequency: 'mensal'`, `paymentDueDay`, `rentAmountCents`, `memberMonthlyFeeCents`, `expectedMembers`, `modality`, `valorAvulsoCents` se já existente no body atual — preservar o que o código atual envia) **mais** `scheduleSlots: slotsNormalizados` (trim, `weekday` canônico, `startTime` `'HH:MM'`), `weekdays: slotsNormalizados.map(s => s.weekday)`, `weekday: slotsNormalizados[0].weekday` e `startTime: slotsNormalizados[0].startTime`.
   - Diária: enviar body **exatamente como hoje** (`weekday`, `startTime`, `paymentFrequency: 'diaria'`, `paymentDueDay: null`, `rentAmountCents`, `modality`, etc.) **sem** incluir chave `scheduleSlots` no objeto literal do POST (para não quebrar testes de body exato da diária — verificar `toEqual` em `create-racha-form.spec.ts`).
   - Reset após `201` (`created`): voltar `INITIAL_CREATE_MODEL` e limpar `slotsTouched`/`submitAttempted` (reset atual já restaura model; adicionar limpeza das flags locais).

4. **Testes em `create-racha-form.spec.ts` (somente specs dentro da pasta):**
   - Atualizar specs antigos do mensal que procuravam checkboxes `weekdays` (agora substituídos) — ajustar **somente cenários do mensal**, mantendo todos os testes da diária passando sem afrouxar asserções da diária.
   - Novos testes via DOM real (`await fixture.whenStable()`): em mensal (default) não aparece select único `#team-weekday`; aparece `Dias da semana do racha` com 1 linha inicial; clicar em `Adicionar dia da semana` e escolher `'terça-feira'` 10:00 na linha 0 e `'quinta-feira'` 22:00 na linha 1 envia POST com `scheduleSlots` exato `[{weekday:'terça-feira',startTime:'10:00'},{weekday:'quinta-feira',startTime:'22:00'}]` e `weekdays: ['terça-feira','quinta-feira']`, `weekday: 'terça-feira'`, `startTime: '10:00'`.
   - Duas linhas com mesmo dia (ex.: duas `'terça-feira'`) ou `time` vazio bloqueiam POST e exibem mensagem de erro após interação/submit; máximo 7 linhas desabilita botão adicionar; remover linha funciona (e não deixa ficar 0).
   - Selecionar periodicidade `'diaria'` mostra campo único de dia (`weekday`) e horário (`startTime`) e POST envia body diário legado sem `scheduleSlots`.

## Fora de escopo

- Editar `core/team/**` (`team.model.ts` já tem tipos por FUT-58), `team-config/**`, `rachas.ts/html/css`, `gateway/**` ou `package.json`.
- Adicionar máscara/lib externa de horário, permitir dois horários no mesmo dia da semana, ou alterar defaults/validações da diária.

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `app/src/app/features/rachas/create-racha-form/**` (ts, html, css e specs dentro desta pasta; nada fora)

## Critérios de Aceite verificáveis

- No modo mensal, o campo único `dia da semana` (`weekday`) não é exibido e é substituído pelo grupo **`Dias da semana do racha`**: permite de 1 a 7 pares `dia + horário` próprios, impede dia repetido e exige horário `HH:MM` válido com erro visível e sem POST quando inválido; botão `Adicionar dia da semana` e remoção funcionam.
- Submit mensal envia `scheduleSlots` com os pares escolhidos (ex.: terça 10:00 e quinta 22:00) e `weekdays`/`weekday`/`startTime` sincronizados com o primeiro par, além dos demais campos mensais atuais preservados (`rentAmountCents`, `memberMonthlyFeeCents`, `expectedMembers`, `paymentDueDay`, `modality`).
- Controles têm labels associadas e touch targets ≥44px, sem `ngModel`/`FormsModule`/`any`/NG8022, touch targets em telas de 375px sem scroll horizontal; `cd app && npm run test:run` e `cd app && npm run build` passam.
- **Racha diária mantém o comportamento atual**: ao selecionar `diaria` o formulário exibe o campo único de dia da semana e horário como antes e o POST envia os mesmos campos/valores de hoje (sem `scheduleSlots`), com validações atuais intactas.

## Comando de teste e aceite

- Foco durante o desenvolvimento: `cd app && npx ng test --include='src/app/features/rachas/create-racha-form/*.spec.ts' --watch=false` (ou script vitest equivalente).
- Aceite final (rodar UMA vez): `cd app && npm run test:run` e `cd app && npm run build`.

## Regras de execução e handoff

1. Ler `app/AGENTS.md` antes de editar. Regra NG8022: em elemento com `[formField]` nunca escrever `name`, `maxlength` manual — nos controles das linhas de slots usamos binding manual `[value]` + `(change)` sem `[formField]`.
2. Se precisar editar arquivo fora de `create-racha-form/**`, NÃO altere: pare, registre bloqueio e sugira issue separada. Sem `provideRouter`, sem emoji como ícone (Lucide literal em `imports`), sem `any`.
3. Rode testes focados durante o desenvolvimento; no fim rode UMA vez o aceite completo e reporte resultado real. Nunca invente teste passando.
4. Proibido `git push`, merge em `main` ou commit em `main` (não incluir symlink `node_modules` no git). Deixar alterações na worktree.
5. Handoff final em até 15 linhas nos blocos: `Status` / `Entregue (testado e executado)` / `Escrito mas não verificado` / `Arquivos alterados/criados` / `Testes executados e resultado real` / `Decisão, assunção ou bloqueio`.
