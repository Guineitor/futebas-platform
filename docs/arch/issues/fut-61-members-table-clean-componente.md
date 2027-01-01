# FUT-61 — `MembersTableComponent` isolado: tabela clean minimalista, `limit 10` + scroll infinito, ícones Lucide, bottom sheet mobile e bola inline

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-61-members-table --agent frontend-angular`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes.
> Requisito de ambiente Angular: Node 22.22.3+ (`nvm use`) e `app/node_modules` disponível (symlink ou `npm ci`).
> **Pré-condição obrigatória:** nenhuma além da base atual (componente 100% apresentacional com `input()`/`output()`, sem HTTP — testes não dependem de FUT-53/54 mergeadas). Pode rodar em paralelo com todas as issues da Wave 1 e Wave 2. Integração no `rachas.html` será feita depois por **FUT-65**.

Implemente SOMENTE a issue FUT-61 abaixo.

Leia apenas (PROIBIDO ler `docs/mvp/BACKLOG.md`, cronogramas ou varrer o repo): `app/AGENTS.md`, `app/src/app/features/rachas/charge-button/charge-button.ts` e `charge-button.html` (somente leitura para reusar `<app-charge-button>` — **não editar**), `app/src/app/features/rachas/rachas.html` linhas 92–235 (apenas referência de regras visuais atuais: selo Externo, cobrança, status Pago/Pendente, touch targets — **não editar**) e `app/src/app/features/rachas/task-payment/task-payment.model.ts` (não precisa importar; apenas referência se necessário — pode pular). Não leia outros componentes.

- Agente/papel desta sessão: `frontend-angular`
- ID: `FUT-61`
- Título: Componente `MembersTable` desacoplado com tabela clean, paginação por lotes de 10 em scroll infinito, ações Lucide com caption e bottom sheet mobile
- História: Como organizadora de um racha mensal, quero uma lista de mensalistas limpa, leve e fácil de ler com ações discretas em ícones e uma experiência confortável no celular, para fechar a lista e dar baixas sem poluição visual.
- Área de arquivos exclusiva: `app/` (para `frontend-angular`)
- Contexto: O épico é **exclusivo do mensal** e exige CSS **minimalista e de fácil componentização**. Este componente novo nasce autocontido em `members-table/` sem editar `rachas.ts/html/css`. A integração com dados reais será feita por FUT-65, passando rows já mapeadas. Decisão de baixa com tarefa: **não** existe botão `Pagar com tarefa` nesta tabela; quem decide abrir modal de baixa/tarefa é o pai via output `settleRequested`. Estorno aparece para qualquer linha `PAID` (o backend já reverte baixa comum e baixa por tarefa).

## Escopo (implemente exatamente isto)

1. **Modelo local (`members-table.model.ts` na pasta — sem importar tipos de `summary/` para evitar acoplamento):**
   ```ts
   export type MemberTableTargetType = 'member' | 'external';
   export type MemberTablePaymentStatus = 'PENDING' | 'PAID' | 'VOID' | string;

   export interface MemberTableRow {
     rowKey: string;                 // único estável, ex.: 'user:<id>' ou 'ext:<id>'
     targetType: MemberTableTargetType;
     targetId: string;               // userId (membro) ou externalId (externo)
     userId?: string | null;
     externalId?: string | null;
     name: string;
     isExternal: boolean;
     roleLabel: string;              // texto pronto: 'Presidente' | 'Tesoureira' | 'Membro' | 'Externo'
     roleValue?: 'presidente' | 'tesoureira' | 'membro'; // valor cru para select de papel (preservar gestão de role de épicos anteriores)
     amountCents?: number | null;
     paymentStatus?: MemberTablePaymentStatus | null;
     taskLabel?: string | null;      // apenas informativo (ex.: mostra label da tarefa ao lado do status)
     note?: string | null;
     hasBall: boolean;
   }

   export interface MemberTableAction {
     id: 'settle' | 'reverse' | 'toggle-ball' | 'invite-external' | 'remove-external';
     label: string;                  // caption/texto da ação (ex.: 'Dar baixa', 'Estornar', 'Dar bola' / 'Remover bola', etc.)
     ariaLabel: string;              // descritivo com nome da pessoa
   }
   ```
   Exportar também função pura testável `memberTableActionsFor(row: MemberTableRow, opts: { canManage: boolean; canEditBall: boolean; canManageExternals: boolean; locked: boolean }): MemberTableAction[]` usada tanto no desktop (para saber quais botões renderizar) quanto no bottom sheet mobile (renderizando a lista da função — fonte única de regras, sem divergência desktop/mobile!). Regras da função pura:
   - Se `!locked`:
     - `canEditBall` → ação `toggle-ball` (label `'Tirar bola'` quando `row.hasBall` senão `'Dar bola'`; `ariaLabel` ex.: `` `${row.hasBall ? 'Remover bola de' : 'Dar bola a'} ${row.name}` ``).
     - `row.paymentStatus === 'PENDING' && canManage` → ação `settle` (label `'Dar baixa'`, `ariaLabel` `` `Dar baixa na mensalidade de ${row.name}` ``).
     - `row.paymentStatus === 'PAID'` → ação `reverse` (label `'Estornar'`, `ariaLabel` `` `Estornar mensalidade de ${row.name}` ``). Independe de `canManage`? **Não**: estorno exige pres/tes (`canManage`) — incluir `canManage` na condição do `reverse` também (`canManage && row.paymentStatus === 'PAID'`).
     - `row.isExternal && canManageExternals` → ações `invite-external` (label `'Convidar para o Futebas'`) e `remove-external` (label `'Remover externo'`). (Cobrança WhatsApp usa `ChargeButton` separado ou também pode ser ação — manter `ChargeButton` embutido abaixo conforme item 2, sem duplicar no sheet se redundante: para o sheet mobile incluir cobrança via `<app-charge-button>` também ou item `charge` que dispara clique? Mais limpo: incluir o próprio `<app-charge-button>` dentro do sheet quando `canManage && row.paymentStatus === 'PENDING'` e fechar sheet ao clicar, OU deixar `ChargeButton` visível na linha em todos os tamanhos por ser só ícone. Escolher **manter `<app-charge-button>` visível como ícone na linha nos dois layouts quando `canManage && row.paymentStatus === 'PENDING' && !locked`** — `ChargeButton` já é compacto de ícone e com caption/ícone existente de FUT-21. Assim não precisa duplicar ação de cobrança no bottom sheet.)

2. **Componente (`members-table.ts`, selector `app-members-table`):**
   - Padrão Angular 22 do repo: `@Component({ selector: 'app-members-table', imports: [Lucide..., ChargeButton], templateUrl: './members-table.html', styleUrl: './members-table.css' })` (sem `standalone: true` explícito, sem `changeDetection` explícito — ver `app/AGENTS.md`).
   - Inputs (`input()` / `input.required()`):
     - `rows = input.required<readonly MemberTableRow[]>();`
     - `canManage = input<boolean>(false);` (presidente/tesoureira do racha ativo)
     - `canEditBall = input<boolean>(false);` (presidente/tesoureira)
     - `canManageExternals = input<boolean>(false);` (permissão de ver ações de convidar/remover externo na linha — pai decide)
     - `canManageRoles = input<boolean>(false);` (permissão de alterar papel de membros — pai passa true só para presidente do racha mensal)
     - `locked = input<boolean>(false);` (racha encerrado `lockedAt` — esconde ações de mutação)
     - `busyRowKey = input<string | null>(null);` (desabilita botões daquela linha enquanto POST em andamento)
     - `referenceDate = input<string>('');` (repassado ao `ChargeButton`)
     - `batchSize = input<number>(10);` (default exato **10** — carrega 10 por lote)
   - Outputs (`output<T>()`):
     - `settleRequested = output<MemberTableRow>();`
     - `reverseRequested = output<MemberTableRow>();`
     - `toggleBallRequested = output<MemberTableRow>();`
     - `inviteExternalRequested = output<MemberTableRow>();`
     - `removeExternalRequested = output<MemberTableRow>();`
     - `roleChangeRequested = output<{ row: MemberTableRow; role: 'presidente' | 'tesoureira' | 'membro' }>();` (emitido quando o `<select>` de papel muda para outro valor válido e `canManageRoles && !locked && !row.isExternal`; pai faz a chamada HTTP e atualiza)
   - **Select de papel (preservar promoção de tesoureiro do Lote 6/corr1):** na célula de Nome/Status (abaixo de `roleLabel` ou junto ao selo), quando `canManageRoles() && !locked() && !row.isExternal`: renderizar `<select class="role-select" [attr.aria-label]="'Papel de ' + row.name" [disabled]="busyRowKey() === row.rowKey" (change)="onRoleSelect(row, $event)">` com as 3 opções `presidente`/`tesoureira`/`membro` (`[selected]` conforme `row.roleValue`), estilo minimalista (`min-height: 44px` para touch target, fonte pequena, sem borda lateral pesada). Handler `onRoleSelect` lê valor tipado (`event.target instanceof HTMLSelectElement` e valor na união de roles), emite `roleChangeRequested` se diferente de `row.roleValue` e restaura `select.value = row.roleValue ?? 'membro'` imediatamente (o pai atualiza a row via input após reload real, evitando select otimista preso em erro — mesmo padrão de `rachas.ts` `onRoleChange`).

   - Estado interno de lotes + scroll infinito:
     - Signal privado `visibleCountState = signal(10)` inicializado/resetado para `batchSize()` sempre que `rows` mudar de identidade/lista ou `batchSize` mudar — usar `effect()` com `untracked` para resetar `visibleCountState.set(this.batchSize())` quando `this.rows()` muda de referência (ou `linkedSignal` com source `rows`/`batchSize` — `linkedSignal` é limpo e usado no projeto; escolher `linkedSignal` ou `computed` de chave de reset sem loop).
     - `visibleRows = computed(() => this.rows().slice(0, this.visibleCountState()))`.
     - `hasMore = computed(() => this.visibleRows().length < this.rows().length)`.
     - Método `loadMore()` → se `hasMore()`, `visibleCountState.update(n => Math.min(this.rows().length, n + this.batchSize()))`.
     - `IntersectionObserver`: usar `viewChild<ElementRef<HTMLElement>>('sentinel')` + `effect()` (ou `afterNextRender`) observando o sentinel quando `hasMore()` for true e `typeof IntersectionObserver !== 'undefined'`; callback chama `loadMore()` (protegido contra múltiplas chamadas síncronas antes do DOM atualizar — `loadMore` é síncrono em signal então já avança atomicamente). Desconectar observer antigo a cada re-configuração e no `DestroyRef.onDestroy`.
     - **Fallback determinístico obrigatório:** logo após a lista, quando `hasMore()` for true, renderizar também `<button type="button" class="load-more-fallback" (click)="loadMore()">Carregar mais</button>` (visível também para usuários sem scroll/AT e usado nos testes JSDOM onde `IntersectionObserver` pode não existir — se quiser escondê-lo visualmente apenas quando IO existir, use classe `.visually-subtle` mas **mantenha clicável no DOM** com `data-testid="load-more-members"` para testes determinísticos; mais simples: botão discreto sempre visível enquanto `hasMore()`, texto `Carregar mais`, estética minimalista, e IO também chama `loadMore` — ambos funcionam sem conflito). Exibir contador discreto `<p class="list-count">{{ visibleRows().length }} de {{ rows().length }} pessoas</p>` (ou `aria-live="polite"` no contador).
     - Estado vazio: quando `rows().length === 0`, `<p class="empty-state">Nenhum membro encontrado neste racha.</p>`.

3. **Markup da tabela clean (`members-table.html`) e CSS minimalista (`members-table.css`):**
   - Usar **tabela HTML semântica real** (`<table class="members-table">` com `<caption class="sr-only">Membros do racha</caption>` ou `aria-label="Membros do racha"`, `<thead>` com `<tr><th scope="col">Nome</th><th scope="col">Mensalidade</th><th scope="col">Status</th><th scope="col"><span class="sr-only">Ações</span></th></tr>` e `<tbody>` com `<tr class="member-row" ...>`) — atende literalmente "componente de tabela mais clean". Cada coluna limpa:
     - **Nome:** `<span class="member-name">{{ row.name }}</span>` + **bola inline ao lado do nome**: quando `row.hasBall` e linha NÃO for editável de bola, mostrar `<svg lucideVolleyball [size]="16" aria-label="Está com a bola" ...>` (ou `<span title="Está com a bola">` com ícone `aria-hidden` e `sr-only` text); quando `canEditBall && !locked`, a bola é um **botão de toggle** compacto ao lado do nome (ícone `LucideVolleyball`, com classe `.ball-active` quando `row.hasBall` e contorno/discreto quando false — pode sempre renderizar botão de bola quando editável para permitir marcar/desmarcar; `aria-pressed` = `row.hasBall`, `title` e `aria-label` descritivos). Logo após o nome (ou abaixo inline como selo discreto) quando `row.isExternal`: `<span class="external-tag">Externo</span>` ou papel (`roleLabel` — exibir `roleLabel` que para externo o pai passa `'Externo'`; garantir que papel textual apareça de forma discreta).
     - **Mensalidade:** `amountCents` formatado em BRL via `Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' })` (ou `—` se nulo).
     - **Status:** badge discreta (`Pago` se `PAID`, `Pendente` se `PENDING`, `VOID` → `Cancelado` — mapear strings conhecidas com fallback da string) + se `taskLabel` exibir `<small class="task-hint">{{ row.taskLabel }}</small>` (e `note` opcional).
     - **Ações:** `<td class="actions-cell">`:
       - Container `.desktop-row-actions`: renderiza conforme `memberTableActionsFor(...)` — botões de ícone:
         - `settle` → `<svg lucideCircleCheck [size]="18" aria-hidden="true"></svg>` (`LucideCircleCheck` importado literalmente em `imports`), `type="button"`, `[attr.title]="'Dar baixa'"`, `[attr.aria-label]="action.ariaLabel"`, `[disabled]="busyRowKey() === row.rowKey"`, `(click)="settleRequested.emit(row)"`.
         - `reverse` → `<svg lucideRotateCcw [size]="18" aria-hidden="true"></svg>` (`LucideRotateCcw`), `[attr.title]="'Estornar'"`, `aria-label` descritivo, emite `reverseRequested`.
         - `invite-external` → `<svg lucideUserPlus ...>` (`LucideUserPlus`), `title="Convidar para o Futebas"`, emite `inviteExternalRequested`.
         - `remove-external` → `<svg lucideX ...>` (`LucideX`), `title="Remover externo"`, emite `removeExternalRequested`.
       - Renderizar `<app-charge-button>` (importado de `../charge-button`) quando `canManage() && !locked() && row.paymentStatus === 'PENDING'` passando `[memberName]="row.name"`, `[amountCents]="row.amountCents ?? 0"` e `[referenceDate]="referenceDate()"` (o `ChargeButton` já tem UI de ícone própria — reutilizar sem editar). **Não** renderizar `ChargeButton` duplicado dentro do bottom sheet.
       - Container `.mobile-row-actions` (oculto no desktop via CSS): botão kebab `<button type="button" class="kebab-btn" ...>` com `<svg lucideEllipsisVertical [size]="20" aria-hidden="true"></svg>` (`LucideEllipsisVertical` importado literalmente), `[attr.aria-label]="'Ações de ' + row.name"`, `[attr.aria-expanded]="openMenuRowKey() === row.rowKey"`, `aria-haspopup="dialog"`, `(click)="openRowMenu(row)"`.
   - **Bottom sheet mobile (no próprio componente):** quando `openMenuRow()` (computed buscando row pelo `openMenuRowKey` em `rows()` para não ficar preso a referência velha) for não-nulo:
     - Backdrop (`<div class="sheet-backdrop" (click)="closeRowMenu()">` ou botão backdrop com aria-label Fechar menu) + `<section #sheetPanel class="bottom-sheet" role="dialog" aria-modal="true" aria-labelledby="row-sheet-title">` com `<h3 id="row-sheet-title">{{ openMenuRow()?.name }}</h3>` e botão Fechar (`LucideX`, `aria-label="Fechar ações"`).
     - Lista de botões grandes (texto + ícone correspondente à `id` da ação) para `memberTableActionsFor(openMenuRow()!, ...)` — sem usar non-null assertion solta se o linter implicar: usar `@if (openMenuRow(); as menuRow)` no template (padrão recomendado!). Cada botão chama handler único `runMenuAction(actionId, menuRow)` que emite o output correspondente e **fecha o sheet** (`openMenuRowKey.set(null)`).
     - Se `ChargeButton` deve estar acessível no mobile sem poluir: como ele já é um botão de ícone pequeno na célula de ações (visível ao lado do kebab no mobile), já está acessível — documentar no CSS que `.charge-slot` permanece visível ao lado do kebab.
     - Acessibilidade/foco: host listener `(document:keydown.escape)` fechando sheet quando aberto; ao abrir focar primeiro botão de ação ou fechar; ao fechar devolver foco ao botão kebab daquela linha (guardar `triggerElement: HTMLElement | null` capturado do evento ou `document.activeElement` em `openRowMenu(row, event)` — passar `$event` no click). Não bloquear scroll do body de forma complexa.
   - **CSS (`members-table.css`) — minimalista, fácil componentização, zero bordas laterais:**
     - Escopo local apenas classes do componente (encapsulamento Angular padrão). `:host { display: block; width: 100%; }`.
     - `table { width: 100%; border-collapse: collapse; border: 0; background: transparent; }`.
     - **Sem bordas laterais**: nenhum `border-left`/`border-right`; `th, td { border: 0; border-bottom: 1px solid #e5e7eb; padding: 0.65rem 0.5rem; text-align: left; vertical-align: middle; }`; `thead th { font-size: 0.8rem; font-weight: 600; color: #64748b; background: transparent; border-bottom-width: 1px; }`; última linha pode manter divisória fina ou remover via `tbody tr:last-child td { border-bottom: 0; }` (minimalista: remover na última). Linhas sem sombra, sem zebra agressiva (`background: transparent` e hover opcional sutil `rgba(0,0,0,0.02)`).
     - Botões de ícone desktop: aparência limpa (`background: transparent; border: 0; border-radius: 0.5rem; color: #334155; display: inline-flex; align-items: center; justify-content: center; min-width: 44px; min-height: 44px; padding: 0; cursor: pointer;`) com `:hover` discreto (`background: #f1f5f9`) e `:focus-visible` (`outline: 2px solid currentColor; outline-offset: 2px`). Bola inativa com menor opacidade (`.ball-btn:not(.is-active) { opacity: 0.45; }`), bola ativa destacada (`color: #b45309` ou `var(--color-primary, currentColor)`). Ícone `aria-label`/`title` em todos.
     - Badges minimalistas: texto pequeno com fundo suave neutro/verde suave para pago e âmbar suave para pendente, sem bordas duras.
     - Media query `@media (max-width: 767px)`: `.desktop-row-actions { display: none; } .mobile-row-actions { display: inline-flex; }`; esconder coluna textual de mensalidade se ficar apertado? Manter `Mensalidade` ou combinar valor abaixo do nome no mobile via CSS (`white-space: nowrap` cuidadoso, fonte 0.85rem, sem scroll horizontal a 375px — usar `table-layout: auto` e padding lateral 0.25rem no mobile).
     - `.bottom-sheet` fixa embaixo (`position: fixed; left: 0; right: 0; bottom: 0; z-index: 60; background: #fff; border-radius: 16px 16px 0 0; padding: 1rem; box-shadow: 0 -8px 24px rgba(15,23,42,0.16); max-height: 75dvh; overflow-y: auto;`), `.sheet-backdrop` fixa cobrindo tela (`position: fixed; inset: 0; background: rgba(15,23,42,0.35); z-index: 50;`). Itens do sheet com `min-height: 48px`, largura total, alinhamento à esquerda, ícone + texto, separados por linha fina `1px solid #f1f5f9`. Nota: no desktop também funcionar caso aberto, mas `.mobile-row-actions` só aparece no mobile.
     - Classe `.sr-only` padrão acessível definida localmente.

4. **Testes Vitest + JSDOM (`members-table.spec.ts` na pasta):**
   - Usar `TestBed` + `createComponent(MembersTable)` com `input` setado via `fixture.componentRef.setInput(...)` (padrão Angular signals) e DOM real (`await fixture.whenStable()`), sem HTTP (nenhum HttpClient necessário pois `ChargeButton` não faz HTTP no render — verificar `charge-button.ts`: não injeta HttpClient, só usa clipboard/window).
   - Casos obrigatórios:
     - Com 25 rows recebe exatamente 10 linhas renderizadas inicialmente (`tbody tr` length 10) e contém `Carregar mais`; clicar `Carregar mais` mostra 20 e depois 25, e quando chega a 25 `hasMore` esconde botão/carregamento. Testar `batchSize` default 10.
     - `tbody`/`table` sem bordas laterais verificado via classe/estrutura (CSS é encapsulado — verificar que `th`/`td` existem e regras de classe estão no template).
     - Bola inline: `hasBall=true` mostra indicador de bola junto ao nome; clicar botão de bola com `canEditBall=true` emite `toggleBallRequested` com a row correta; com `canEditBall=false` e `hasBall=true` mostra indicador somente leitura e sem botão clicável de toggle; duas linhas com `hasBall=true` simultaneamente renderizam 2 bolas.
     - Ações e captions: linha `PENDING` com `canManage=true` tem botão com `title="Dar baixa"`, `aria-label` contendo nome da pessoa e ícone Lucide, clique emite `settleRequested` (e **não** existe texto/botão `Pagar com tarefa` em lugar nenhum do HTML). Linha `PAID` tem botão `title="Estornar"` emitindo `reverseRequested` mesmo quando `taskLabel` presente (sem botão legado `Desfazer`).
     - Papel `Externo` visível para `isExternal` e ações `invite`/`remove` emitem os outputs correspondentes.
     - Mobile kebab/bottom sheet: mesmo em JSDOM (CSS media query não esconde do DOM se testarmos via query de classe `.kebab-btn`), clicar `.kebab-btn` abre `[role="dialog"]` `.bottom-sheet` listando as ações esperadas com texto (`Dar baixa`, etc.); clicar item `Dar baixa` do sheet emite `settleRequested` e fecha o dialog; Esc fecha o dialog.
     - Lista vazia mostra mensagem de estado vazio; sem scroll horizontal estrutural (sem larguras fixas > 100vw).

## Fora de escopo

- Editar `rachas.ts/html/css`, `summary/**`, `racha-detail/**`, `charge-button/**`, `core/**`, `gateway/**` ou fazer chamadas HTTP diretamente no componente.
- Adicionar botão `Pagar com tarefa` (removido por decisão do épico) ou paginador Anterior/Próxima.
- Biblioteca nova de tabela/modal (proibido adicionar Material/PrimeNG).

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `app/src/app/features/rachas/members-table/**` (criar `members-table.ts`, `members-table.html`, `members-table.css`, `members-table.model.ts`, `members-table.spec.ts` — nada fora desta pasta)

## Critérios de Aceite verificáveis

- Componente `app-members-table` em pasta própria e desacoplada (comunicação por `input()`/`output()` tipados), renderizando tabela semântica clean sem bordas laterais (só divisórias horizontais finas 1px, CSS minimalista encapsulado), exibindo os **10 primeiros** (`batchSize` default 10) e carregando de 10 em 10 por scroll infinito (`IntersectionObserver`) com fallback botão `Carregar mais` até o último membro.
- Ícone de bola inline ao nome suportando múltiplas bolas simultâneas e toggle clicável para quem tem permissão; selo/papel `Externo` para externos; botão `Pagar com tarefa` inexistente.
- Ações `Dar baixa` (`circle-check` Lucide) e `Estornar` (`rotate-ccw` Lucide) são ícones com `title` (caption/tooltip hover) e `aria-label` descritivos, com touch target ≥44px; no mobile há kebab (`ellipsis-vertical`) por linha abrindo bottom sheet acessível com as mesmas ações em texto + ícone, fechável por item, backdrop e Esc.
- Testes Vitest passando para lotes de 10/scroll até o fim, bola múltipla/clicável vs leitura, captions/aria-labels, ausência de `Pagar com tarefa`, abertura/ação/fechamento do bottom sheet; `cd app && npm run test:run` e `cd app && npm run build` passam sem `any`/`ngModel`/NG8022.
- **Racha diária mantém o comportamento atual**: o componente novo não é usado pela diária e não edita nenhum arquivo compartilhado existente (`rachas.*`, `ChargeButton`, `summary/**`).

## Comando de teste e aceite

- Foco durante o desenvolvimento: `cd app && npx ng test --include='src/app/features/rachas/members-table/*.spec.ts' --watch=false` (ou script vitest equivalente).
- Aceite final (rodar UMA vez): `cd app && npm run test:run` e `cd app && npm run build`.

## Regras de execução e handoff

1. Ler `app/AGENTS.md` antes de editar. Ícones Lucide importados literalmente em `imports`: verificados no pacote instalado — `LucideCircleCheck`, `LucideRotateCcw`, `LucideUserPlus`, `LucideEllipsisVertical`, `LucideVolleyball` (`<svg lucideVolleyball [size]="16">`), `LucideX` de `@lucide/angular`.
2. Não editar nenhum arquivo fora de `members-table/**` (nem `rachas.ts/html`, nem `charge-button`). Se achar necessário, pare e reporte bloqueio.
3. Sem `any`, `ngModel`, `FormsModule`, `*ngIf`, `provideRouter`, `standalone: true` manual. Sem commit/merge/push. Cuidado com symlink `node_modules`.
4. No final, rode UMA vez o aceite completo e reporte resultado real (nunca invente teste passando).
5. Handoff final em até 15 linhas nos blocos: `Status` / `Entregue (testado e executado)` / `Escrito mas não verificado` / `Arquivos alterados/criados` / `Testes executados e resultado real` / `Decisão, assunção ou bloqueio`.
