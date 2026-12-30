# FUT-33 — Campo `valorAvulso` em BRL no formulário de criação de racha (`teams.valor_avulso_cents`) + ajuste `.touched()` de `paymentDueDay`

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-33-valor-avulso-form --agent frontend-angular`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes (`Agent`/`AgentSwarm` proibidos).
> Requisito de ambiente Angular: Node 22.22.3+ (`nvm use`). Crie symlink `app/node_modules` para o `node_modules` do repo principal na worktree (ou rode `npm ci`) antes de testar.
> Pode rodar em paralelo na mesma base com: FUT-32, FUT-34 (arquivos permitidos disjuntos — não invada pastas dos vizinhos). **Pré-condição obrigatória antes de abrir a worktree:** ter FUT-19 mergeadas na `main` local (e fazer pull/atualizar a branch base local antes de `kimi -w`).

Implemente SOMENTE a issue FUT-33 abaixo.

Leia apenas: `app/AGENTS.md`, `app/src/app/core/team/team.model.ts`, `app/src/app/features/rachas/create-racha-form/create-racha-form.ts`, `create-racha-form.html`, `create-racha-form.spec.ts`, `docs/arch/issues/p3-04-paymentdueday-erro-sem-touched.md`, `docs/arch/openapi-slice1.yaml` (schemas `Team`/`CreateTeamRequest` com `valorAvulsoCents`), `docs/mvp/BACKLOG.md` (só FUT-33). Não leia `AGENTS.md` da raiz (não existe), não releia cronogramas inteiros nem varra o repo; não leia pastas de outros domínios além do estritamente indicado para leitura de padrão.

- Agente/papel desta sessão: `frontend-angular`
- ID: `FUT-33`
- Título: Campo `valorAvulso` em BRL no formulário de criação de racha (`teams.valor_avulso_cents`) + ajuste `.touched()` de `paymentDueDay`
- História: Como organizadora de um racha mensal, quero informar na criação o valor fixo por avulso com formatação em reais para que a cobrança de avulsos use um valor predefinido correto em centavos.
- Contexto:
  `CreateRachaForm` (`app/src/app/features/rachas/create-racha-form/`) já tem `rentAmount` texto convertido por `parseRentAmountToCents` (que já trata milhar `'20.000'`). O campo valor de avulso persiste em **`teams.valor_avulso_cents`** (`Team.valorAvulsoCents`), não em `game_sessions`.
  Absorve **P3-04**: `create-racha-form.html` hoje exibe erro de `paymentDueDay` sem checar `.touched()`.

## Escopo (implemente exatamente isto)

- Em `app/src/app/core/team/team.model.ts` (editar SOMENTE adições mínimas): adicionar `valorAvulsoCents?: number;` (opcional — não quebra factories literais de testes legados) em `Team` e em `CreateTeamRequest`. Não editar `team-api.service.ts` (já envia `CreateTeamRequest` tipado no POST).
- Em `app/src/app/features/rachas/create-racha-form/` (`create-racha-form.ts` e `create-racha-form.html`):
- - Adicionar ao model (`CreateRachaFormModel` e `INITIAL_CREATE_MODEL`) campo `valorAvulso: string` com inicial **`'0,00'`**, incluído no reset pós-criação via `{ ...INITIAL_CREATE_MODEL }`.
- - Validação Signal Forms do campo `valorAvulso` no mesmo estilo de `rentAmount` (ver como `rentAmount` valida com `parseRentAmountToCents` no schema — validação customizada aceitando string que o parser converte em inteiro `>= 0` finito; `'0,00'`/`'0'` é válido porque avulso é **opcional com default 0,00**; string inválida como `'abc'` ou negativa é inválida). Reutilizar o **mesmo parser `parseRentAmountToCents` exportado do próprio arquivo** — não criar parser paralelo divergente.
- - Campo visual junto ao aluguel (antes ou logo depois do bloco de aluguel, mantendo `two-cols` íntegro): `<label for="team-avulso-amount">Valor de avulso (R$)</label>` + `<input id="team-avulso-amount" type="text" inputmode="decimal" placeholder="0,00" [formField]="createForm.valorAvulso">` e mensagem `<p class="field-error">` exibida apenas com `.touched() && .invalid()` (como `name`/`rentAmount`). Label também claro explicando que fica em reais (texto da label já traz `(R$)`). Sem `name`/`maxlength` manual.
- - Body do `submit` envia `valorAvulsoCents: parseRentAmountToCents(value.valorAvulso) ?? 0` (conferir assinatura real de `parseRentAmountToCents` em `create-racha-form.ts` — retorna `number | null`: se parser retorna `number | null`, usar fallback só após a validação ter garantido não-nulo; nunca deixar `null` passar para o JSON). Preservar `paymentFrequency`, `paymentDueDay`, `rentAmountCents` e demais campos do body exatamente como estão.
- **Absorver P3-04 (referência `docs/arch/issues/p3-04-paymentdueday-erro-sem-touched.md`):** em `create-racha-form.html` linha do erro de `paymentDueDay` (hoje `@if (createForm.paymentDueDay().invalid())`), trocar a condição para `createForm.paymentDueDay().touched() && createForm.paymentDueDay().invalid()` — e garantir que tentativa de submit inválido marque touched (verificar se o `submit` padrão do Signal Forms usado no componente já marca todos touched ao submeter; se não marcar, marcar `form` touched no início do submit handler ou seguir exatamente o mecanismo que `name`/`rentAmount` já usam para aparecer após submit inválido — inspecionar testes atuais de submit inválido para garantir consistência).
- Criar ou ampliar `create-racha-form/create-racha-form.spec.ts` (arquivo dentro de `create-racha-form/**` permitido) testando via DOM real + `provideHttpClientTesting`:
- - Default `valorAvulso` `'0,00'` visível com label associada `#team-avulso-amount`, input `type="text"` `inputmode="decimal"`, sem atributo `name` manual.
- - Criar racha sem mexer em `valorAvulso` envia no POST body `valorAvulsoCents: 0` (além dos campos anteriores); após `201` emite `created` e reseta form para `'0,00'`.
- - Digitar `'25,50'` envia `valorAvulsoCents: 2550`; digitar `'1.250,00'` (ou `'20.000'`) usa a mesma regra de `parseRentAmountToCents` enviando centavos corretos (`125000` e `2000000` conforme parser); valores `'abc'` e `'-5,00'` bloqueiam submit sem disparar POST e mostram erro apenas após touched/submit.
- - **P3-04:** com periodicidade `'mensal'`, editar `paymentDueDay` para `'29'` ou limpar sem blur (`input` event apenas, campo ainda `untouched`) **não** mostra `.field-error` de vencimento; após blur/submit inválido (`touched`) mostra a mensagem de erro e bloqueia POST.
- - Garantir que todos os IDs antigos (`team-name`, `team-rent`, `team-weekday`, etc.) e testes legados de `create-racha-form` continuam passando sem editar specs fora de `create-racha-form/**` (specs de `settings`/`app` usam `toMatchObject` ou fixtures de resposta — rodar suite completa). Não editar `team.model.ts` além dos 2 campos opcionais `valorAvulsoCents?` para não conflitar com integrações.

### Regras invioláveis do papel (Lote 5)
- Angular 22.3 zoneless, OnPush implícito (omitir `standalone` e `changeDetection`), classe sem sufixo `Component`, `fileNameStyleGuide: "2025"` (`nome.ts`/`nome.html`/`nome.css`/`nome.spec.ts`), `@Service()` + `inject()` para serviços globais de pasta, signal privado + `asReadonly()`/`computed()` e atualizações imutáveis `.set()`/`.update()`.
- Signal Forms (`@angular/forms/signals`): `signal` de model + `form(model, schema)` + `FormField` em `imports`; em `[formField]` NUNCA escrever `name`/`maxlength`/`maxLength` no HTML (usar validação no schema — regra NG8022). Proibido `FormsModule`/`ngModel`, `*ngIf`/`*ngFor` (`@if`/`@for`), `any` (`unknown` + type guards/interfaces), emoji como ícone e `provideRouter`/`RouterOutlet`.
- Ícones de `@lucide/angular` importados literalmente como classe (ex.: `LucideHandCoins`) e declarados diretamente no `imports` do `@Component`, usados como `<svg lucideHandCoins [size]="20" aria-hidden="true"></svg>`.
- Roles no racha ativo lidas de `TeamContext.activeRole()` (`'presidente' | 'tesoureira' | 'membro'`) — nunca papel global nem inferido de outro time. `paymentFrequency` pode ser opcional em `Team` legado: usar fallback `'diaria'` quando ausente, sem `any`.
- Touch targets ≥44px (44x44px em botões só de ícone), `:focus-visible` visível, labels associados a inputs/selects, `type="button"` em botões de ação, layout sem scroll horizontal a 375px. Testes Vitest com `provideHttpClientTesting`, DOM real, `await fixture.whenStable()` e `httpMock.verify()` no `afterEach` (limpar mocks globais/`vi.restoreAllMocks()`).

## Fora de escopo

- Não adicionar valor de avulso no formulário de criar jogo de `features/jogo` nem em `game_sessions` (decisão do usuário: coluna em `teams`).
- Não editar `rachas.ts`/`summary/**` nem arquivos fora de `team.model.ts` e `create-racha-form/**`.
- Não usar máscara de deslocamento de centavos nem dependência de input-mask.
- Não editar nenhum arquivo de outra história em paralelo neste lote; não tocar `docs/**` (exceto onde explicitamente permitido acima).

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `app/src/app/core/team/team.model.ts` (SOMENTE adicionar `valorAvulsoCents?: number` em `Team` e `CreateTeamRequest`)
- `app/src/app/features/rachas/create-racha-form/**`

## Critérios de Aceite verificáveis

- `CreateRachaForm` exibe campo `Valor de avulso (R$)` (`#team-avulso-amount`) com default `'0,00'`, `inputmode="decimal"`, usando `parseRentAmountToCents` e enviando `valorAvulsoCents` inteiro em centavos no body do `POST /api/teams` (`0` quando `'0,00'`, `2550` quando `'25,50'`), opcionalmente para ambos os modos de periodicidade.
- Valores inválidos/negativos são rejeitados pelo form sem POST com mensagem de campo apenas após touched/submit; sucesso `201` emite `created` e reseta `valorAvulso` para `'0,00'`.
- P3-04 resolvido: erro de `paymentDueDay` só aparece quando `touched() && invalid()`, mas continua aparecendo após submit inválido e bloqueando POST com dias fora de 1–28.
- Campos opcionais em `team.model.ts` não quebram literais `Team`/`CreateTeamRequest` existentes nos specs legados de `settings`, `app` e `rachas` (todos passam sem edição fora dos arquivos permitidos).
- `cd app && npm run test:run` (100%) e `cd app && npm run build` passam sem `any`/`ngModel`/`name` manual com `[formField]`.

## Comando de teste e aceite

- Comando(s) de aceite: `cd app && npm run test:run && cd app && npm run build` (no Linux/bash execute separadamente cada `cd ... && ...` necessário sem repetir `cd` redundante inválido).

## Regras de execução e handoff

1. Se precisar de alteração fora da sua lista de arquivos permitidos (contrato OpenAPI, migration já congelada, `main.go` fora da função permitida, arquivo de outro domínio), NÃO altere: pare, registre o bloqueio e sugira issue separada.
2. Backend reutiliza auth JWT (`auth.AuthMiddleware`, `auth.UserIDFromContext`) e `pgx` SQL parametrizado; frontend reutiliza `AuthService`/`TeamContext` existentes sem reescrevê-los. Não adicione dependências novas.
3. Durante o desenvolvimento, rode comandos focados (Go: `cd gateway && go test ./internal/<pacote>/...`; Angular: `cd app && npx ng test --include='...' --watch=false` ou `npx vitest run <arquivo>` conforme scripts de `app/package.json` — verifique `app/package.json` para o script correto). Não repita build completo/E2E inteiro a cada edição.
4. No final, rode UMA vez os comandos de aceite completos desta issue (`cd gateway && go vet ./... && go test ./... && go build ./...` para Go; `cd app && npm run test:run && cd app && npm run build` para Angular) e informe o resultado real. Nunca invente teste passando nem omita falha causada por fora do escopo — declare o que ficou bloqueado/não verificado com a saída real.
5. Proibido `git push`, merge em `main` ou commit em `main`. Não rode `git add -A` com `node_modules` symlinkado. Deixe as alterações na worktree para `qa-reviewer` e humano/Tech Lead revisarem.
6. Handoff final em até 15 linhas nos blocos: `Status` / `Entregue (testado e executado)` / `Escrito mas não verificado` / `Arquivos alterados/criados` / `Testes executados e resultado real` / `Decisão, assunção ou bloqueio`.

## Notas específicas de execução para esta issue

Abra `create-racha-form.ts` e copie o padrão exato de validação do `rentAmount` (inclusive como chama `parseRentAmountToCents`) e o padrão de submit (`submit(createForm, { action: ... })`) para marcar touched — assim o teste de P3-04 reflete o comportamento real do form. Não altere `parseRentAmountToCents` em si.
