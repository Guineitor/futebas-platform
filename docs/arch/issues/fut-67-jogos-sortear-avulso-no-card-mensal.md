# FUT-67 — HOME → Jogos (mensal): `sortear` e `adicionar avulso` dentro do card do próximo jogo

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-67-jogos-card-actions --agent frontend-angular`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes.
> Requisito de ambiente Angular: Node 22.22.3+ (`nvm use`) e `app/node_modules` disponível (symlink para `node_modules` do repo principal ou `npm ci`).
> **Pré-condição obrigatória:** **FUT-66** mergeada na `main` local (`proximos-jogos/**` já com `Não vou comparecer` no mensal — não reverter isso). Pode rodar em paralelo com **FUT-65** (que só toca `features/rachas/**` e `app.spec.ts` — disjunto). Backend `FUT-55` recomendado mergeado para smoke real de sorteio com confirmados implícitos.

Implemente SOMENTE a issue FUT-67 abaixo.

Leia apenas (PROIBIDO ler `docs/mvp/BACKLOG.md`, cronogramas ou varrer o repo): `app/AGENTS.md` e arquivos em `app/src/app/features/jogo/`:
- `jogo.ts`, `jogo.html`, `jogo.css`, `jogo.spec.ts` e `jogo-create.spec.ts`
- `proximos-jogos/proximos-jogos.ts`, `proximos-jogos.html`, `proximos-jogos.css`, `proximos-jogos.spec.ts` (e demais specs dentro de `proximos-jogos/` se houver)
- `sortear-times/sortear-times.ts`, `sortear-times.html` e `sortear-times.spec.ts` (só o suficiente do spec para ajustar label default se necessário — default não muda)
- `avulsos/jogo-avulsos.ts`, `avulsos/jogo-avulsos.html` e `avulsos/jogo-avulsos.spec.ts`

Não ler `draw-teams.ts` para modificar (regra Fisher–Yates e tamanhos 4/5/6/7 são decisões fechadas — não mexer).

- Agente/papel desta sessão: `frontend-angular`
- ID: `FUT-67`
- Título: Botões `Sortear` e `Adicionar avulso` renderizados dentro do card do próximo jogo no mensal (modais existentes reutilizados)
- História: Como organizadora de um racha mensal, quero os botões de sortear times e adicionar avulso dentro do próprio card do próximo jogo, para ver e executar as ações do jogo no mesmo lugar em vez de procurá-los fora do card.
- Área de arquivos exclusiva: `app/` (para `frontend-angular`)
- Contexto verificado no código:
  - `jogo.html` hoje renderiza `<app-proximos-jogos (nextGameChange)="onNextGameChange($event)" />` (self-closing) e logo abaixo, dentro de `@if (nextPersistedGame(); as next)`, `<app-sortear-times [gameId]="next.id" />` (fora do card) e, no mensal, `<app-jogo-avulsos [gameId]="next.id" ... />` (que tem seu próprio card `.avulsos-panel` com botão `Adicionar avulso` no header).
  - `SortearTimes` (`app-sortear-times`) tem como template raiz o próprio botão gatilho `.draw-trigger` (`<span>Sortear times</span>` com `lucideShuffle`) + o modal de sorteio (`modalOpen()`). Reutilizar esse componente com label de gatilho configurável evita duplicar modal/lógica.
  - `JogoAvulsos` tem `protected openModal()` e `protected readonly modalOpen = signal(false)`. Podemos expor `public openModal()` e um input `hideAddButton` para esconder só o botão do card de avulsos quando o botão estiver dentro do card do jogo (a lista de avulsos e o modal continuam dentro de `JogoAvulsos`).
  - Para colocar conteúdo dentro do card renderizado em `@for` de `ProximosJogos` sem acoplar `ProximosJogos` a `JogoAvulsos`, usar **projeção de conteúdo** com `<ng-content select="[gameCardActions]">`.

## Escopo (implemente exatamente isto)

1. **`ProximosJogos` (`proximos-jogos/proximos-jogos.html` e `.css`):**
   - Dentro de `<article class="panel game-card">`, logo **no topo do card (antes ou dentro de `.game-info`, de modo a ficar no topo-direito do card)** e **apenas quando for o card do próximo jogo persistido** (usar `@if (isNextTarget(card))` ou posicionar dentro do ramo `@else if (isNextTarget(card))` — preferir posicionar no topo visual do card; para não duplicar `<ng-content>` em dois lugares — o Angular só renderiza um `<ng-content>` com o mesmo `select` uma vez — colocar **um único** `<div class="game-card-inline-actions"><ng-content select="[gameCardActions]"></ng-content></div>` no topo de `article.game-card` envolvido por `@if (isNextTarget(card)) { ... }` — lembrando que `isNextTarget` pode ser chamado antes da declaração no template? Métodos do componente podem ser chamados em qualquer ponto do template, sem problema).
     - Importante sobre ordenação visual vs DOM de presença: garantir que o `<ng-content select="[gameCardActions]">` apareça **exatamente uma vez** no template para não instanciar `SortearTimes` duplicado. Se colocá-lo logo acima de `.game-info` dentro de `@if (isNextTarget(card))`, a barra aparece no topo do card — para alinhar à direita usar CSS `.game-card-inline-actions { display: flex; justify-content: flex-end; flex-wrap: wrap; gap: 0.5rem; margin-bottom: 0.5rem; }` e `.game-card-inline-actions:empty { display: none; }`. (Em diária o slot projetado estará vazio → `:empty` oculta e não deixa buraco visual.)
     - Não mexer no restante do card de presença (`Não vou comparecer`/`Desfazer` do mensal de FUT-66 e botões da diária) nem em `.game-info`/contadores.

2. **`SortearTimes` (`sortear-times/sortear-times.ts` e `.html`):**
   - Adicionar input opcional `readonly triggerLabel = input<string>('Sortear times');` em `sortear-times.ts` (default idêntico ao texto atual → todos os testes atuais continuam passando sem mudança).
   - Em `sortear-times.html`, no botão `.draw-trigger` trocar `<span>Sortear times</span>` por `<span>{{ triggerLabel() }}</span>` (o `<h2>` do modal e demais labels continuam `Sortear times` — inalterados). Manter `LucideShuffle` já presente.

3. **`JogoAvulsos` (`avulsos/jogo-avulsos.ts` e `.html`):**
   - Tornar método de abertura público: mudar `protected openModal(): void` para `public openModal(): void` (manter corpo exatamente igual).
   - Adicionar input `readonly hideAddButton = input<boolean>(false);` em `jogo-avulsos.ts`.
   - Em `jogo-avulsos.html`, envolver o botão `<button type="button" class="btn-primary add-avulso-btn" ...>` (linhas 5–8) em `@if (!hideAddButton()) { ... }` — mantendo `<h2 id="avulsos-title">Avulsos do próximo jogo</h2>` e o restante do painel (lista de avulsos, `Dar baixa` de avulsos, modal de cadastro com campos nome e `primeira vez`) **exatamente iguais**. Assim nenhum modal de avulso é duplicado nem recriado.

4. **Integração em `jogo.ts` e `jogo.html`:**
   - Em `jogo.ts`: importar `LucideUserPlus` de `@lucide/angular` e adicionar ao array `imports` do `@Component` (manter imports atuais `FormField`, `ProximosJogos`, `SortearTimes`, `JogoAvulsos`). Adicionar `private readonly avulsosPanel = viewChild(JogoAvulsos);` (`viewChild` já importado em `jogo.ts:4`!) e método:
     ```ts
     protected openNextAvulsoModal(): void {
       this.avulsosPanel()?.openModal();
     }
     ```
     (`viewChild(JogoAvulsos)` encontra a instância renderizada independentemente de blocos `@if` aninhados — evita problema de escopo de `#templateRef`.)
   - Em `jogo.html`:
     - Trocar `<app-proximos-jogos (nextGameChange)="onNextGameChange($event)" />` (self-closing) por tag de abertura e fechamento `<app-proximos-jogos (nextGameChange)="onNextGameChange($event)"> ... </app-proximos-jogos>`.
     - **Dentro** de `<app-proximos-jogos>` (conteúdo projetado), apenas para mensal e quando houver próximo jogo persistido:
       ```html
       @if (isMonthly() && nextPersistedGame(); as next) {
         <div gameCardActions class="next-game-card-actions">
           <button
             type="button"
             class="btn-primary inline-add-avulso-btn"
             data-testid="card-add-avulso"
             (click)="openNextAvulsoModal()"
           >
             <svg lucideUserPlus [size]="20" aria-hidden="true"></svg>
             <span>Adicionar avulso</span>
           </button>
           <app-sortear-times [gameId]="next.id" triggerLabel="Sortear" />
         </div>
       }
       ```
       (Nota: `<div gameCardActions>` tem o atributo estático `gameCardActions` no elemento HTML projetado → `<ng-content select="[gameCardActions]">` seleciona esse `div` e projeta **todo** o grupo de botões dentro do card do próximo jogo. O `trackKey`/identificador de card selecionado pelo `isNextTarget(card)` corresponde ao próximo jogo persistido — o mesmo `next` de `nextPersistedGame()`.)
     - Logo abaixo de `</app-proximos-jogos>` no bloco `@if (nextPersistedGame(); as next)` existente:
       - Envolver `<app-sortear-times [gameId]="next.id" />` antigo (externo) em `@if (!isMonthly()) { <app-sortear-times [gameId]="next.id" /> }` → no mensal não há mais sortear fora do card; na diária continua exatamente onde estava.
       - No ramo `@if (isMonthly())` de `<app-jogo-avulsos>`: adicionar `[hideAddButton]="true"` (`<app-jogo-avulsos [gameId]="next.id" [referenceDate]="formatDateOnlyBr(next.startsAt)" [hideAddButton]="true" />`) → a lista de avulsos e baixas continuam visíveis logo abaixo, o modal continua sendo aberto (agora pelo botão dentro do card do jogo via `openNextAvulsoModal`), e não há botão `Adicionar avulso` duplicado no header do painel de avulsos.
       - Ramo `@else` (diária `guest-panel` de convidadas): manter exatamente como está.
   - Em `jogo.css` (arquivo permitido dentro de `features/jogo/**` — incluir `jogo.css` nos arquivos permitidos): adicionar `.next-game-card-actions { display: inline-flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: 0.5rem; }` e `.inline-add-avulso-btn { display: inline-flex; align-items: center; gap: 0.4rem; min-height: 44px; }` sem alterar classes existentes da diária. Verificar visual a 375px (flex-wrap evita estourar largura do card).

5. **Testes (somente specs dentro de `features/jogo/**`):**
   - Ajustar specs mensais em `jogo.spec.ts` e `proximos-jogos.spec.ts` (se verificavam `Sortear times` fora do card ou contagem de botões) — sem afrouxar testes da diária.
   - Novos/ajustados testes obrigatórios (`jogo.spec.ts` com `HttpTestingController` seguindo o setup de mocks existente de `jogo.spec.ts`/`proximos-jogos.spec.ts`):
     - **Mensal — `sortear` e `adicionar avulso` dentro do card:** montar `Jogo` com racha mensal e próximo jogo persistido (mockar chamadas iniciais conforme `jogo.spec.ts` já faz — `ensure-next`/`GET /games` e `avulsos`). Localizar o `article.game-card` do próximo jogo (`isNextTarget`); verificar que **dentro** dele existem botão com texto `Sortear` (ou `Sortear times` conforme triggerLabel passado — aqui passamos `Sortear` → texto `Sortear` visível no botão `.draw-trigger` do `app-sortear-times` projetado) e botão com texto `Adicionar avulso` (contendo ícone `svg`). Verificar que fora do card não há segundo gatilho `.draw-trigger` de sorteio e que o botão `.add-avulso-btn` do painel `JogoAvulsos` abaixo foi ocultado (`hideAddButton`).
     - **Mensal — modal de avulso preservado:** clicar no botão `Adicionar avulso` (`[data-testid="card-add-avulso"]`) **dentro** do card do jogo abre o **mesmo modal** de cadastro de avulso (`role="dialog"`/seletor de modal existente de `JogoAvulsos` — ler `jogo-avulsos.html` para usar o seletor real do modal) com os campos de nome e primeira vez (`isFirstTime`) existentes; preencher e submeter dispara `POST` de avulsos para o `next.id` exatamente como fazia o botão antigo (reutilizar fluxo de submit já testado — adicionar asserção no modal aberto e fechar/cancelar limpando mocks).
     - **Mensal — sorteio continua funcionando a partir do botão do card:** clicar no gatilho `Sortear` dentro do card abre o modal `app-sortear-times` e dispara o GET dos participantes para `next.id` (verificar URL/parâmetros que `SortearTimesApiService` usa — pode apenas verificar abertura do dialog `Sortear times` + request HTTP correspondente sem testar algoritmo de shuffle).
     - **Diária preservada:** montar `Jogo` com racha `diaria` e jogo persistido: `<app-sortear-times>` externo continua renderizado **fora** de `article.game-card` (assert `article.contains(drawHost) === false` para o externo e nenhum `[gameCardActions]` renderizado), label do gatilho externo continua `Sortear times`, painel de convidadas (`guest-panel`) continua no lugar e `app-jogo-avulsos` não renderiza na diária. Todos os testes legados da diária em `jogo.spec.ts` e `proximos-jogos.spec.ts` continuam passando (inclusive `Não vou comparecer` de FUT-66 intacto).

## Fora de escopo

- Editar `draw-teams.ts`/`draw-teams.spec.ts` (lógica de sorteio), `features/rachas/**`, `core/**`, `gateway/**`, `package.json` ou criar modal de avulso/sorteio paralelo.
- Reverter o botão `Não vou comparecer` do mensal de FUT-66.
- Remover lista de avulsos e seus botões `Dar baixa` (apenas o botão de adicionar sai do header do painel para ficar dentro do card do jogo no mensal).

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `app/src/app/features/jogo/jogo.ts`
- `app/src/app/features/jogo/jogo.html`
- `app/src/app/features/jogo/jogo.css`
- `app/src/app/features/jogo/jogo.spec.ts`
- `app/src/app/features/jogo/jogo-create.spec.ts` (somente se necessário ajustar mock/query — preferir não tocar)
- `app/src/app/features/jogo/proximos-jogos/proximos-jogos.html`
- `app/src/app/features/jogo/proximos-jogos/proximos-jogos.css`
- `app/src/app/features/jogo/proximos-jogos/proximos-jogos.ts` (somente se precisar helper `isNextTarget` já existente — não alterar lógica de RSVP)
- `app/src/app/features/jogo/proximos-jogos/proximos-jogos.spec.ts` (somente ajustes de seletor/estrutura do card)
- `app/src/app/features/jogo/sortear-times/sortear-times.ts` (apenas `triggerLabel`)
- `app/src/app/features/jogo/sortear-times/sortear-times.html` (apenas interpolação `triggerLabel()` no gatilho)
- `app/src/app/features/jogo/sortear-times/sortear-times.spec.ts` (somente se necessário — default preserva)
- `app/src/app/features/jogo/avulsos/jogo-avulsos.ts` (apenas `public openModal` e input `hideAddButton`)
- `app/src/app/features/jogo/avulsos/jogo-avulsos.html` (apenas `@if (!hideAddButton())` no botão)
- `app/src/app/features/jogo/avulsos/jogo-avulsos.spec.ts` (somente se necessário — default `false` preserva)
- Proibido editar qualquer outro arquivo (`draw-teams.ts`, `avulsos-api.service.ts`, etc.).

## Critérios de Aceite verificáveis

- Em racha mensal com próximo jogo persistido, o botão **`Sortear`** e o botão **`Adicionar avulso`** (ícone Lucide `user-plus` + label) estão **dentro do card do próximo jogo** (`article.game-card` do alvo), alinhados no topo/ações do card, sem gatilho de `Sortear` fora do card nem botão `Adicionar avulso` duplicado no painel de avulsos.
- Clicar `Adicionar avulso` dentro do card abre **exatamente o modal existente** de avulso (`JogoAvulsos`) com nome + primeira vez funcionando contra a API real; clicar `Sortear` dentro do card abre o modal de sorteio existente (`SortearTimes`) usando os participantes confirmados do jogo; lista de avulsos e baixas continuam visíveis.
- Layout com flex-wrap e touch targets ≥44px sem scroll horizontal a 375px; `cd app && npm run test:run` e `cd app && npm run build` passam sem `any`/`ngModel`/NG8022.
- **Racha diária mantém o comportamento atual**: na diária o gatilho `Sortear times` continua fora do card do jogo na posição original de `jogo.html` e o painel `Convidadas` (`guest-panel`) continua igual, e a presença diária (`Vou comparecer`/`Não vou`) não muda.

## Comando de teste e aceite

- Foco durante o desenvolvimento: `cd app && npx ng test --include='src/app/features/jogo/**/*.spec.ts' --watch=false` (ou script vitest equivalente de `app/package.json`).
- Aceite final (rodar UMA vez): `cd app && npm run test:run` e `cd app && npm run build`.

## Regras de execução e handoff

1. Ler `app/AGENTS.md` antes de editar: zoneless, `@if`/`@for`, Lucide literal (`LucideUserPlus` importado literalmente em `imports`), sem `any`/`ngModel`/NG8022.
2. Editar SOMENTE os arquivos listados em `Arquivos permitidos` (nenhum arquivo de `features/rachas/` nem `app.spec.ts` — `app.spec.ts` usa stub de `Jogo` conforme FATO do projeto, então não deve ser afetado; se por acaso houver exceção, reportar em vez de editar `app.spec.ts` para não conflitar com FUT-65).
3. Sem `git push`, merge ou commit em `main`. Cuidado com symlink `node_modules`. Deixar alterações na worktree.
4. No final, rode UMA vez o aceite completo e reporte resultado real. Nunca invente teste passando.
5. Handoff final em até 15 linhas nos blocos: `Status` / `Entregue (testado e executado)` / `Escrito mas não verificado` / `Arquivos alterados/criados` / `Testes executados e resultado real` / `Decisão, assunção ou bloqueio`.
