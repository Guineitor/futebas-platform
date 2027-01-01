# FUT-68 — HOME → Caixa (mensal): remover `Rateio do aluguel` e scroll infinito paginado (`limit 10`) no Extrato

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-68-caixa-infinite --agent frontend-angular`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes.
> Requisito de ambiente Angular: Node 22.22.3+ (`nvm use`) e `app/node_modules` disponível (symlink ou `npm ci`).
> **Pré-condição obrigatória:** **FUT-53** mergeada na `main` local (contrato OpenAPI `GET /ledger` com `offset`/`hasMore` congelado). Para codar e testar usa-se `HttpTestingController` — pode rodar em paralelo com **FUT-57** (backend Go de `ledger`). Recomenda-se que **FUT-57** já esteja mergeada antes da homologação manual do fluxo real. Pode rodar em paralelo com todas as outras issues da Wave 2 (nenhuma outra toca `caixa/**`).

Implemente SOMENTE a issue FUT-68 abaixo.

Leia apenas (PROIBIDO ler `docs/mvp/BACKLOG.md`, cronogramas ou varrer o repo): `app/AGENTS.md` e arquivos diretamente em `app/src/app/features/caixa/` (`caixa.ts`, `caixa.html`, `caixa.css`, `caixa.model.ts`, `caixa-api.service.ts`, `caixa.spec.ts`, `caixa-actions.spec.ts`, `caixa-test-utils.ts` — ler para reutilizar helpers de teste; `caixa-finance-logs.spec.ts` só leitura se precisar entender mocks de `finance-logs`, **não editar**). Não editar nem precisa ler arquivos da subpasta `app/src/app/features/caixa/finance-logs/**` (componente `<app-finance-logs>` renderizado no final do `caixa.html` continua intocado). Em `docs/arch/openapi-slice1.yaml` usar Grep `/ledger` + Read localizado do bloco `getLedger` (leitura).

- Agente/papel desta sessão: `frontend-angular`
- ID: `FUT-68`
- Título: Caixa mensal sem seção `Rateio do aluguel` e `Extrato do caixa` com scroll infinito `limit=10` (diária inalterada)
- História: Como organizadora ou mensalista de um racha mensal, quero ver no Caixa o saldo e o extrato carregando aos poucos conforme rolo a página sem uma seção de rateio que não se aplica ao mensal, para acompanhar o caixa sem distração.
- Área de arquivos exclusiva: `app/` (para `frontend-angular`)
- Contexto: Hoje `caixa.html` renderiza `<section class="charges-section">` (`Rateio do aluguel`, linhas 25–163) nos dois modos (no mensal já sem botão `Gerar rateio`, só aviso e cobranças antigas). `Extrato do caixa` (`.ledger-section`, linhas 165–185) usa `loadLedger` (`caixa.ts:227-234`) que chama `api.getLedger(teamId)` (`GET /api/teams/{teamId}/ledger` sem query params) e faz `entriesState.set(ledger.entries)`. Backend do Lote 7 (FUT-57) passa a aceitar `limit` (`1..100`) e `offset` (`>=0`) e retornar `hasMore` no mesmo envelope `{ balanceCents, entries, hasMore }`, com `balanceCents` sempre total do time e ordenação mais recente primeiro.

## Escopo (implemente exatamente isto)

1. **Remoção visual da section `Rateio do aluguel` só no mensal (`caixa.html`):**
   - Envolver toda a `<section class="charges-section" aria-labelledby="charges-title">...</section>` em `@if (!isMonthly()) { ... }` (o método/computed `isMonthly()` já existe em `caixa.ts` — confirmar nome usado no template atual, que já usa `@if (isMonthly())` na linha 28). Manter o conteúdo interno da section **exatamente como está** dentro do ramo `@if (!isMonthly())` para que a diária renderize DOM idêntico ao de hoje (incluindo select `Jogo do rateio`, botão `Gerar rateio`, baixa Pix, estorno, `confirm-card` quando `pending` não-nulo).
   - Não substituir por nenhuma section nova de rateio/mensalidades no lugar.
   - Manter `.balance-card`, `.permission-notice`, `<section class="ledger-section">` (título `Extrato do caixa`, lista `.ledger-list` e itens `.ledger-item` com mesmas classes e estrutura de `<time>`, `.ledger-kind`, `.ledger-person`, `.ledger-amount`) e `<app-finance-logs />` como estão.

2. **Modelo e API (`caixa.model.ts` e `caixa-api.service.ts`):**
   - Em `caixa.model.ts`, interface `LedgerResponse` (nome exato no arquivo — usar o nome real que `caixa-api.service.ts` retorna) passa a incluir `hasMore?: boolean` opcional (aditivo — não quebrar objetos literais de mock nos testes antigos).
   - Em `caixa-api.service.ts`, alterar assinatura de `getLedger` para:
     ```ts
     getLedger(teamId: string, page?: { limit: number; offset: number }): Observable<LedgerResponse>
     ```
     - Quando `page` for `undefined`: chamar `this.http.get<LedgerResponse>(`${this.baseUrl}/${teamId}/ledger`, { headers: this.headers() })` **exatamente sem `params`** (idêntico a hoje — preserva testes antigos que verificam ausência de query string na diária).
     - Quando `page` for informado: passar `params: new HttpParams().set('limit', page.limit).set('offset', page.offset)` (`HttpParams` importado de `@angular/common/http`).

3. **Paginação por lotes de 10 + scroll infinito no `caixa.ts`:**
   - Novos signals privados + leituras `readonly` no componente:
     - `private readonly ledgerHasMoreState = signal(false); readonly ledgerHasMore = this.ledgerHasMoreState.asReadonly();`
     - `private readonly ledgerLoadingMoreState = signal(false); readonly ledgerLoadingMore = this.ledgerLoadingMoreState.asReadonly();`
   - Atualizar `loadLedger(teamId: string, silent: boolean)` (método privado atual):
     - Se `!this.isMonthly()` (**diária**): comportamento idêntico ao atual (`this.api.getLedger(teamId)` sem page → `balanceState.set` e `entriesState.set(ledger.entries)`); garantir `ledgerHasMoreState.set(false)` para não mostrar botões de scroll na diária.
     - Se mensal: chamar `this.api.getLedger(teamId, { limit: 10, offset: 0 })` e em sucesso (verificando que o `activeTeamId` ainda é o mesmo `teamId` antes de aplicar — proteção simples contra resposta obsoleta) fazer `balanceState.set(ledger.balanceCents)`, `entriesState.set(ledger.entries ?? [])`, `ledgerHasMoreState.set(ledger.hasMore ?? ((ledger.entries ?? []).length === 10))`. Em erro manter tratamento atual (`if (!silent) this.errorMessage.set('Não foi possível carregar o saldo e o extrato do caixa.')`).
     - Quando `teamId` for nulo (ramo já existente em `loadAll` que zera `entriesState`/`balanceState`), zerar também `ledgerHasMoreState.set(false)`.
   - Novo método `protected loadMoreLedger(): void` (ou `async loadMoreLedger(): Promise<void>`):
     - Guardas: `if (!this.isMonthly() || !this.ledgerHasMore() || this.ledgerLoadingMore()) return;` e `const teamId = this.teamContext.activeTeamId()` (usar nome real do signal de teamId já usado no arquivo — conferir em `caixa.ts` se é `this.teamContext.activeTeamId()`; ler linhas 1–90 de `caixa.ts` para confirmar) — se ausente, `return`.
     - `const offset = this.entriesState().length;` setar `ledgerLoadingMoreState.set(true)`; buscar `this.api.getLedger(teamId, { limit: 10, offset })` via `firstValueFrom` em `try/catch/finally`.
     - No sucesso: se `this.teamContext.activeTeamId() !== teamId` ainda assim apenas limpar loading no `finally` sem aplicar estado; senão atualizar `balanceState.set(res.balanceCents)` (saldo fresco) e **acrescentar apenas itens cujo `id` ainda não esteja** em `this.entriesState()` (dedup por `id` contra itens concorrentes novos no topo — manter ordem existente seguida dos novos itens na ordem recebida, ou reordenar? Manter acumulada em ordem de chegada paginada é suficiente, dedup evita duplicar chaves `@for track entry.id`). Atualizar `ledgerHasMoreState.set(res.hasMore ?? ((res.entries?.length ?? 0) === 10))` (se `entries` vier `undefined`, tratar como `[]` — `(res.entries ?? []).length`).
     - No erro: não derrubar extrato já carregado; setar `errorMessage` apenas se não houver nada carregado ou mensagem discreta — usar mensagem simples existente de erro do extrato sem limpar `entriesState`. Em `finally` `ledgerLoadingMoreState.set(false)`.
   - Scroll infinito via `IntersectionObserver` (sem polling/timer):
     - Adicionar `<div #ledgerSentinel class="ledger-sentinel" aria-hidden="true"></div>` logo após a `</ul>` (ou dentro de um bloco `@if (isMonthly())`) no template e `private readonly ledgerSentinel = viewChild<ElementRef<HTMLElement>>('ledgerSentinel')` + `effect` (ou `afterNextRender`) que, quando `ledgerSentinel()` existir e `ledgerHasMore()` for true e `typeof IntersectionObserver !== 'undefined'`, cria um `IntersectionObserver` com callback chamando `this.loadMoreLedger()` (protegido pela guarda `ledgerLoadingMore`) e o desconecta antes de recriar (`DestroyRef` cleanup ou cleanup callback do `effect(onCleanup => ...)` — preferir `effect((onCleanup) => { ... onCleanup(() => observer.disconnect()); })` se Angular 22 suporta `onCleanup` no callback do `effect` — sim, `effect((onCleanup) => {...})` é API padrão Angular signals).
     - Botão de fallback sempre disponível quando há mais páginas (acessibilidade + testes determinísticos em JSDOM sem `IntersectionObserver`): logo abaixo da lista/sentinel no bloco mensal:
       `@if (isMonthly() && ledgerHasMore()) { <div class="ledger-more-wrap"><button type="button" class="btn btn-secondary ledger-load-more-btn" data-testid="load-more-ledger" [disabled]="ledgerLoadingMore()" (click)="loadMoreLedger()">{{ ledgerLoadingMore() ? 'Carregando...' : 'Carregar mais' }}</button></div> }`
     - Não mostrar paginador Anterior/Próxima no extrato.

4. **Testes (atualizar `caixa.spec.ts` / `caixa-actions.spec.ts` só no que diz respeito ao mensal + criar `caixa-infinite-scroll.spec.ts` na pasta `caixa/`):**
   - Reutilizar helpers de `caixa-test-utils.ts` (leitura) para montar componente com racha mensal vs diário e responder `GET`s iniciais (`ledger`, `games`/`charges` conforme o que o componente busca no modo mensal — **atenção**: verificar em `caixa.ts` se em modo mensal ele ainda chama `listGames`/`loadGames` no init; manter o init chamando o que já chama para não quebrar outros fluxos, a menos que seja seguro — **não mudar** chamadas de `games`/`charges` do init, só deixar a section escondida no template e o ledger paginado).
   - Testes obrigatórios:
     - **Mensal:** `GET` de `/ledger` recebe query params `limit=10` e `offset=0` (verificar `req.request.params.get('limit') === '10'` e `offset === '0'`); `<section class="charges-section">` e texto `Rateio do aluguel` **ausentes** do DOM; `.ledger-section` e `Extrato do caixa` presentes com estética (classes `ledger-list`/`ledger-item`) preservada; primeira resposta com 10 `entries` e `hasMore: true` renderiza 10 `.ledger-item` e botão `Carregar mais`.
     - **Mensal — scroll/paginação até o fim:** clicar `Carregar mais` (ou simular callback do observer) dispara `GET /ledger` com `limit=10` e `offset=10`; responder com mais 10 itens (`hasMore: true`) e repetir para a 3ª página com `offset=20` retornando 3 itens e `hasMore: false` → total renderizado 23 itens sem IDs repetidos (testar também sobreposição de 1 item repetido entre páginas — dedup por `id` não duplica no DOM) e botão de `Carregar mais` some quando `hasMore=false`.
     - **Diária (não-regressão):** `<section class="charges-section">` com título `Rateio do aluguel`, select de jogo e botão `Gerar rateio` (quando pres/tes) continuam presentes como antes; `GET /ledger` inicial é feito **sem** `limit` nem `offset` (params vazio) e botão `Carregar mais` da paginação infinita **não** aparece. Ajustar mocks de testes legados mensais que faziam `expectOne` de `/ledger` sem params para responderem o URL com `limit=10&offset=0` — nunca apagar teste de diária nem enfraquecer `req.method`/`req.url`.

## Fora de escopo

- Editar `finance-logs/**` (`FinanceLogsSection` continua mostrando últimos 50 sem paginação) ou alterar `caixa-finance-logs.spec.ts`.
- Editar `gateway/**`, `core/**`, outras features, `package.json` ou adicionar filtro de entrada/saída no extrato.
- Mudar cálculo de `balanceCents` ou fazer otimismo de saldo.

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `app/src/app/features/caixa/caixa.ts`
- `app/src/app/features/caixa/caixa.html`
- `app/src/app/features/caixa/caixa.css`
- `app/src/app/features/caixa/caixa.model.ts`
- `app/src/app/features/caixa/caixa-api.service.ts`
- `app/src/app/features/caixa/caixa.spec.ts`
- `app/src/app/features/caixa/caixa-actions.spec.ts`
- `app/src/app/features/caixa/caixa-test-utils.ts` (somente se estritamente necessário para mock dos novos params — preferir não tocar)
- `app/src/app/features/caixa/caixa-infinite-scroll.spec.ts` (novo)
- Proibido tocar em `app/src/app/features/caixa/finance-logs/**` e `caixa-finance-logs.spec.ts` (e qualquer arquivo fora desta lista).

## Critérios de Aceite verificáveis

- Em racha mensal, a section `Rateio do aluguel` (`charges-section`) não é renderizada (sem texto nem select de rateio), sem seção substituta; saldo interno (`balance-card`) e `Extrato do caixa` (`ledger-section`) continuam exibidos.
- No mensal, `Extrato do caixa` mantém exatamente a estrutura/estética atual (`ledger-list`, `ledger-item`, kind/data/pessoa/valor formatado) e carrega inicialmente `GET /ledger?limit=10&offset=0`, buscando próximas páginas de 10 por `offset` via `IntersectionObserver` (com botão `Carregar mais` acessível de fallback) até `hasMore === false`, acumulando sem duplicar `entry.id` e resetando corretamente ao trocar de racha; `balanceCents` continua vindo do servidor (saldo total).
- `FinanceLogsSection` e `finance-logs/` permanecem inalterados; `cd app && npm run test:run` e `cd app && npm run build` passam sem `any`/`ngModel`/NG8022.
- **Racha diária mantém o comportamento atual**: racha diário mantém a section `Rateio do aluguel` completa (gerar rateio, baixa Pix, estorno, lista de cobranças e avisos), `GET /ledger` sem `limit`/`offset` e extrato exibido como hoje, sem botão de scroll infinito adicional.

## Comando de teste e aceite

- Foco durante o desenvolvimento: `cd app && npx ng test --include='src/app/features/caixa/*.spec.ts' --watch=false` (pode especificar arquivos individualmente se `finance-logs` tiver spec separado lento).
- Aceite final (rodar UMA vez): `cd app && npm run test:run` e `cd app && npm run build`. Se `caixa-finance-logs.spec.ts` (não permitido editar) falhar exclusivamente porque o setup HTTP mockado dele não esperava os query params do `/ledger` no mensal, ajuste a chamada de mock no seu código para compatibilidade ou reporte com precisão — mas verifique antes: em `caixa-finance-logs.spec.ts` o fixture pode ser mensal ou diário; se for mensal e o `expectOne` usar match exato de URL, é permitido editar **somente** `caixa-finance-logs.spec.ts` **para ajustar apenas a URL/params do mock de `/ledger`** (adicionar `caixa-finance-logs.spec.ts` como exceção estritamente limitada a ajuste de mock de URL de `/ledger`, sem alterar nenhum teste de `FinanceLogsSection`). Essa exceção está **autorizada** aqui para não deixar suite vermelha.

## Regras de execução e handoff

1. Ler `app/AGENTS.md` antes de editar: `@if`/`@for`, `effect` com cleanup, `viewChild`, `signal`, sem `any`/`ngModel`/NG8022, botões `type="button"`, touch targets ≥44px.
2. Não editar arquivos fora de `Arquivos permitidos` (nem `finance-logs/**` de produção). Qualquer outra necessidade → parar e reportar bloqueio.
3. Sem `git push`, merge ou commit em `main`. Cuidado com symlink `node_modules`. Deixar alterações na worktree.
4. No final, rode UMA vez o aceite completo e reporte resultado real (nunca invente teste passando).
5. Handoff final em até 15 linhas nos blocos: `Status` / `Entregue (testado e executado)` / `Escrito mas não verificado` / `Arquivos alterados/criados` / `Testes executados e resultado real` / `Decisão, assunção ou bloqueio`.
