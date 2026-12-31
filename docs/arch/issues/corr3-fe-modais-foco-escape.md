# Issue CORR3-FE-MODAIS — Foco inicial, focus trap, Esc imediato e restauração de foco nos modais `TaskPaymentModal` e `SortearTimes`

- **ID:** `CORR3-FE-MODAIS` (executa `P3-08`)
- **Status:** Concluída (mergeada na `main` em 2026-12-31)
- **Severidade:** P3 (acessibilidade de teclado exigida por `app/AGENTS.md`: "modais fecháveis com Esc")
- **Agente responsável:** `frontend-angular`
- **Origem:** `docs/arch/issues/p3-08-foco-inicial-modais-tarefa-sorteio.md` + evidência E2E em Chromium real: após abrir `TaskPaymentModal`, `activeElement` ficou no botão acionador (`focusInsideDialogOnOpen: false`) e Escape imediato não fechou (`modalClosedByImmediateEscape: false`) porque `(keydown.escape)` está em `div.modal-panel` (`task-payment-modal.html:8`).

## História
Como usuária navegando por teclado, quero que ao abrir os modais de pagamento por tarefa e sorteio o foco entre no diálogo, Tab fique contido nele, Esc feche imediatamente (mesmo sem eu clicar dentro) e ao fechar o foco volte para o botão que abriu o modal.

## Escopo
1. **Foco inicial:** ao abrir cada modal (componente montado condicionalmente pelo pai ou aberto por signal — verificar como cada um é renderizado), mover `document.activeElement` para um elemento focável **dentro** do painel do diálogo (`[role="dialog"]` — botão Fechar com `aria-label` ou o primeiro controle interativo, ou o próprio título com `tabindex="-1"`). Implementar de forma compatível com zoneless (`afterNextRender`, ou `effect` + `viewChild` para elemento de painel — sem `setTimeout` arbitrário, sem `zone.js`). Para que funcione no JSDOM (Vitest) e em browser real, garantir que testes com `fixture.detectChanges()` + `await fixture.whenStable()` encontrem foco dentro de `[role="dialog"]` (em JSDOM pode ser necessário chamar `focus()` diretamente no elemento do `viewChild` em ciclo pós-render que execute tanto em browser quanto em teste — validar rodando spec).
2. **Escape imediato em qualquer ponto:** escutar `document:keydown.escape` (ex.: `@HostListener('document:keydown.escape')` no componente, ou listener de document) chamando `close()` / saída equivalente do modal — e **remover** dependência exclusiva do `(keydown.escape)` no `div.modal-panel` (pode remover o handler duplicado do painel para não chamar `close()` duas vezes no mesmo evento bolha). Só deve fechar quando o modal estiver realmente aberto (cada modal é instanciado só quando aberto, mas se houver input `open`/`visible` confira guarda).
3. **Focus trap (`Tab` / `Shift+Tab`):** manter foco contido nos elementos focáveis dentro do painel `[role="dialog"]` quando o usuário pressionar Tab/Shift+Tab a partir do último/primeiro elemento focável (selecionar via querySelectorAll dentro do `ElementRef`/`viewChild` do painel: `a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])` filtrando visíveis quando possível). Tratar wrap no último→primeiro (Tab) e primeiro→último (Shift+Tab) sem travar teclado. Touch targets já existentes preservados.
4. **Restauração de foco ao fechar:** capturar o elemento focado **antes** de mover foco (ex.: `private readonly triggerElement: HTMLElement | null = (typeof document !== 'undefined' ? document.activeElement as HTMLElement : null)` inicializado na criação da classe, antes do foco inicial ser aplicado no pós-render) e chamar `this.triggerElement?.focus()` ao fechar/limpar após fechar (também garantir que funcione quando o pai destrói o componente ao fechar — usar `DestroyRef.onDestroy` ou método `close()` para devolver foco, evitando restaurar para elemento removido do DOM: checar `document.contains(...)` quando possível).
5. **`SortearTimes` defensivo:** onde houver `game.confirmed.map` (ou `.map`/`length` direto de `game.confirmed`) sem fallback, usar `game.confirmed ?? []` para não lançar erro quando `confirmed` vier nulo/indefinido em teste ou payload parcial.
6. `aria-modal="true"` e `role="dialog"` preservados; não usar `*ngIf`/`ngModel`/`any`/`$any`.

## Fora de escopo
- Outros modais do app (ex.: `jogo-avulsos`), `rachas.ts/html` (componente pai — não editar; o modal deve se virar sozinho para capturar/restaurar foco e Esc), `proximos-jogos/**`, backend, `scripts/**`.

## Arquivos permitidos (pode criar/editar SOMENTE estes)
- `app/src/app/features/rachas/task-payment/**` (`task-payment-modal.ts`, `.html`, `.css`, `.spec.ts`)
- `app/src/app/features/jogo/sortear-times/**` (`sortear-times.ts`, `.html`, `.css`, `sortear-times.spec.ts` e demais `.spec.ts` desta pasta se necessário)

Leitura permitida (não editar): `rachas.ts` / `rachas.html` (apenas trecho onde `<app-task-payment-modal>` é usado) e `jogo.ts`/`jogo.html` (onde `<app-sortear-times>` é usado) para saber se os modais ficam montados só quando abertos ou ficam sempre no DOM.

## Critérios de Aceite
1. Specs Vitest/JSDOM nos dois componentes verificando: ao abrir, `document.activeElement` está dentro de `[role="dialog"]` (`contains` true) e **Esc imediato** (dispatch `KeyboardEvent('keydown', { key: 'Escape', bubbles: true })` em `document`) emite saída/fecha o modal **sem clicar dentro antes**.
2. Specs verificando wrap de Tab/Shift+Tab nos extremos (focus trap) e devolução de foco ao botão acionador (criar um `<button>` real no DOM, focá-lo antes de criar o fixture do modal, abrir, fechar e conferir foco de volta nele).
3. Nenhum listener Esc duplicado causando `close()` emitido 2 vezes num único Escape (teste contando emissões com spy/vi.fn()).
4. `cd app && npm run test:run` e `cd app && npm run build` passam reais, sem `zone.js`, sem `any`/`$any`/`ngModel` e HTML balanceado.

## Prompt para o agente
```text
Implemente SOMENTE a issue CORR3-FE-MODAIS descrita em docs/arch/issues/corr3-fe-modais-foco-escape.md (leia este arquivo primeiro e leia app/AGENTS.md + README.md do app conforme manda app/AGENTS.md).
Leia apenas: issue, app/AGENTS.md, app/package.json, arquivos de app/src/app/features/rachas/task-payment/ e app/src/app/features/jogo/sortear-times/ (e leitura pontual em rachas.html/rachas.ts e jogo.html/jogo.ts apenas para ver como os modais são montados/abertos — NÃO editar esses arquivos pais).

Agente/papel: frontend-angular (Angular 22 zoneless, Signals, viewChild(), sem zone.js/ngModel/any/$any).
Causa confirmada em E2E Chromium: TaskPaymentModal tem (keydown.escape) só no div.modal-panel e não move foco ao abrir — então activeElement fica no botão de fora e Escape imediato não fecha. Correção exigida: mover para @HostListener('document:keydown.escape') (removendo o binding duplicado do painel), foco inicial dentro do [role="dialog"] após render de forma que funcione no JSDOM (Vitest) e no Chromium real (ex.: afterNextRender com viewChild panel focus, testando de fato no spec; se afterNextRender não rodar em JSDOM sem ApplicationRef.tick, use ngAfterViewInit ou microtask controlada compatível com fixture.whenStable() — valide empiricamente nos specs), focus trap Tab/Shift+Tab e restauração de foco ao elemento que estava em document.activeElement antes de abrir (capture no field initializer ou constructor). Não usar setTimeout sem necessidade; se usar microtask, garantir limpeza/cancelamento se destruído antes de disparar.
SortearTimes: garantir (game.confirmed ?? []) onde houver acesso a confirmed sem fallback. Verifique como SortearTimes abre (input open/modal dentro do mesmo componente vs componente separado) e aplique foco/Esc/focus-trap corretamente quando o diálogo estiver visível (se SortearTimes fica sempre montado e só alterna @if do diálogo, use effect() com viewChild para mover foco quando abrir e guardar activeElement no momento em que passa a abrir — adaptar ao padrão real do arquivo, lendo sortear-times.ts primeiro!). Faça o mesmo check para TaskPaymentModal (se também alterna @if interno, capturar foco do acionador quando open passa para true, não só no constructor). Isso é importante para spec e E2E passarem.
Mantenha labels/aria-labels existentes (E2E procura button[aria-label="Fechar modal"] em TaskPaymentModal — NÃO remover nem renomear esse aria-label!). Confira também selector de diálogo [role="dialog"] e classes atuais pois e2e_browser.mjs depende deles.

Arquivos permitidos: SOMENTE app/src/app/features/rachas/task-payment/** e app/src/app/features/jogo/sortear-times/**. Se precisar tocar em componente pai, NÃO edite — reporte no final.
Testes: node 22 disponível, sem npm install. Focado em dev: cd app && npx ng test --include='src/app/features/rachas/task-payment/*.spec.ts' --include='src/app/features/jogo/sortear-times/*.spec.ts' --watch=false (ou npx vitest run dos caminhos se script usar vitest — confira package.json scripts). No fim UMA vez: cd app && npm run test:run && npm run build. Informe resultado real.
PROIBIDO git commit/push/merge. Deixar alterações na worktree. Responder com arquivos alterados, abordagem usada para foco/Esc/focus-trap e resultado real dos testes/build.
```
