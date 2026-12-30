# Futebas — Regras para agentes (Angular 22.3)

Antes de editar, leia `README.md` e consulte as regras deste arquivo. Este projeto adota o padrão **2025** do Angular 22, Signals, Signal Forms e zoneless. Não reproduza padrões antigos da era Angular 16–19.

## Stack travada

- Angular **22.3.4**, CLI **22.3.2**, TypeScript **6.0.3**, Node.js `^22.22.3` (`nvm use` antes de rodar comandos).
- **Zoneless:** não adicione `zone.js`, `provideZoneChangeDetection()` ou `polyfills` ZoneJS. A config já inclui `provideBrowserGlobalErrorListeners()`.
- **OnPush é o padrão v22:** não escreva `ChangeDetectionStrategy.Eager` (antigo Default). Omita `changeDetection` para OnPush; não marque `standalone: true` (standalone também já é default).
- **Nome de arquivos (`fileNameStyleGuide: "2025"`):** componentes `nome.ts`, `nome.html`, `nome.css` dentro de pasta `nome/`; classes `Nome` sem sufixo `Component`. Specs usam `.spec.ts` com dot.
- **Serviços globais:** use `@Service()` de `@angular/core` e `inject()` por campo. `@Service()` não usa DI por construtor nem provedores customizados. Reserve `@Injectable()` para escopo não-root, `useFactory`/`useClass` ou caso excepcional justificado.

## Estrutura e dependências

- Pastas por feature em `src/app/features/<feature>/`; infra compartilhada em `core/`; casca da UI em `layout/`; modelos/dados locais ficam perto da feature.
- Componentes standalone omitindo `standalone`; declare no array `imports` de cada componente apenas os componentes/diretivas **identificadores literais** que seu HTML usa. Nunca espalhe array dinâmico compartilhado (`...ICONS`) — o compilador Angular não analisa isso de forma confiável.
- Ícones Lucide: importe apenas as classes `LucideX` presentes no HTML e inclua-as diretamente em `imports`. Não use emoji como ícone.

## Signals e imutabilidade

- Em stores/serviços: signal mutável privado (`private readonly itemsState = signal<T[]>(...)`) e leitura pública `readonly items = this.itemsState.asReadonly()`. Componentes não escrevem diretamente em signals de outros componentes.
- Derivados com `computed()`. Estado derivado que precisa poder ser sobrescrito e ressincronizar usa `linkedSignal()`.
- Atualizações imutáveis com `.set()` ou `.update()` retornando novo objeto/array; nunca mutar `.push()` ou propriedades de objeto dentro de um signal.
- `effect()` é último recurso para integrar APIs imperativas externas; nunca para calcular valor derivado nem copiar estado entre signals.
- Leituras assíncronas podem usar `resource()`/`httpResource()` (estáveis). Callbacks de timers, `navigator.share`, leitura de arquivos e APIs de browser devem atualizar **Signals**, não propriedades simples de classe lidas pelo template.
- **Fatores de domínio diferentes continuam separados:** `profile.verified` (contato confirmado) não é o mesmo que `onboarding.completed` (fluxo concluído nesta sessão). Não funda estados só porque coincidem na maioria do tempo; teste cada transição.

## Signal Forms (`@angular/forms/signals`)

- Novos formulários usam `signal<Model>(...)` + `form(model, schema)` e diretiva `FormField` importada no componente. Não use `FormsModule`/`ngModel` em formulários novos.
- Template: `<input [formField]="form.email">`. Erros: leia `form.email().touched()`, `.invalid()` e `.errors()`.
- **Regra NG8022:** em elemento com `[formField]`, **não** escreva manualmente `name`, `[attr.name]`, `maxlength` ou `[maxlength]`. Coloque `maxLength`/`minLength` no schema; o Angular reflete os atributos permitidos.
- Validação condicional/cross-field com `validate(path, ({ value, valueOf }) => ...)` retornando `null` ou `{ kind, message }`.
- Envio com `submit(this.form, { onInvalid: () => ..., action: async (field) => { ...; return undefined; } })`. A `action` só roda se válida, impede submissão duplicada e deve devolver `undefined`/`null` em sucesso. Chame despachos de domínio nas stores e limpe o model só após sucesso.
- Preenchimento programático usa `model.set(...)` (e não manipulação direta de `.value` do DOM).

## Templates e acessibilidade

- Controle de fluxo nativo `@if`, `@else if`, `@for (item of items(); track item.id)` — sem `*ngIf`, `*ngFor`, `ngSwitch`.
- Para união exhaustiva com `@switch`, o narrowing TypeScript exige variável: `@let view = store.view(); @switch (view) { ... @default never; }`. Não use `@switch (store.view())` com `@default never`.
- Inputs com `input()` públicos e `readonly`; outputs com `output()` públicos; `viewChild()` no lugar de `@ViewChild`; injeção por `inject()`.
- Prefira bindings nativos `[class.foo]`, `[style.width.%]` e eventos tipados em método TypeScript (`event: Event` com cast para `HTMLInputElement` dentro do método) em vez de `$any($event.target)` ou `[ngClass]` sem necessidade.
- Garanta HTML **balanceado** (divs, sections e main fechados corretamente). Schematics de migração de HTML podem desalinhar tags e o navegador auto-corrigir silenciosamente.
- Botões com handler ou `type="submit"` real, labels associados, foco `:focus-visible`, modais fecháveis com Esc, touch targets >=44 px e zero scroll horizontal em 375 px. Sem `href="#"`.

## Testes e verificação

- Runner oficial `@angular/build:unit-test` com **Vitest 5 + JSDOM**, sem ZoneJS. Matchers Vitest: `toBe(false)`, `toHaveLength`, `toContain` (não use `toBeFalse` do Jasmine).
- Componentes zoneless: crie `fixture`, aguarde `await fixture.whenStable()`, interaja via DOM real (`input.value = ...; input.dispatchEvent(new Event('input', { bubbles: true }))`, clique em botão) e aguarde `whenStable()` novamente. Testes de lógica de domínio devem focar as stores via `TestBed.inject(Store)`.
- Sempre validar antes de entregar: `npm run build`, `npm run test:run` e, para fluxos críticos, E2E Playwright no build de produção com zero erros de console/página/HTTP e service worker PWA ativo.
- Para validação integrada local (frontend + gateway Go real + Postgres) sem tocar no stack do usuário, o orquestrador/QA roda `./scripts/qa-integration.sh` (ver `docs/arch/QA-INTEGRACAO.md`), que rebuilda a imagem do gateway e usa projeto Compose `futebas-qa-*` em portas efêmeras.
- No mount `drive9` do workspace `/mnt/agents`, use `npm run build` (script auxiliar compila em ext4 com Node 22). Fora desse ambiente (computador do usuário), Node 22 + `npm ci` roda tudo direto.

## Consulta oficial para agentes

- Se as ferramentas MCP do servidor `angular-cli` estiverem disponíveis, prefira `get_best_practices`, `search_documentation` e `run_target` antes de presumir sintaxe do Angular.
- Sem MCP, leia https://angular.dev/guide/signals, https://angular.dev/guide/forms/signals e https://angular.dev/guide/zoneless. Documentação do Kimi Code não substitui a API oficial do Angular.
