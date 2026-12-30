# FUT-31 — Componente `SortearTimes` com sorteio aleatório puro em 4/5/6/7, grupo Próximo e envio WhatsApp

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-31-sortear-times-ui --agent frontend-angular`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes (`Agent`/`AgentSwarm` proibidos).
> Requisito de ambiente Angular: Node 22.22.3+ (`nvm use`). Crie symlink `app/node_modules` para o `node_modules` do repo principal na worktree (ou rode `npm ci`) antes de testar.
> Pode rodar em paralelo na mesma base com: FUT-24, FUT-25, FUT-26, FUT-27, FUT-28, FUT-29, FUT-30 (arquivos permitidos disjuntos — não invada pastas dos vizinhos). **Pré-condição obrigatória antes de abrir a worktree:** ter FUT-19 mergeadas na `main` local (e fazer pull/atualizar a branch base local antes de `kimi -w`).

Implemente SOMENTE a issue FUT-31 abaixo.

Leia apenas: `app/AGENTS.md`, `docs/arch/openapi-slice1.yaml` (schemas `Game` e `GameAvulsosResponse`), `app/src/app/features/rachas/charge-button/charge-button.ts` (padrão `window.open` e fallback Clipboard — leitura), `app/src/app/core/team/team-context.ts` (leitura `activeTeamId`), `docs/mvp/BACKLOG.md` (só FUT-31). Não leia `AGENTS.md` da raiz (não existe), não releia cronogramas inteiros nem varra o repo; não leia pastas de outros domínios além do estritamente indicado para leitura de padrão.

- Agente/papel desta sessão: `frontend-angular`
- ID: `FUT-31`
- Título: Componente `SortearTimes` com sorteio aleatório puro em 4/5/6/7, grupo Próximo e envio WhatsApp
- História: Como pessoa de um racha, quero sortear na hora os confirmados e avulsos do próximo jogo em times de 4 a 7 pessoas e enviar o resultado no WhatsApp para agilizar a organização em quadra.
- Contexto:
  Não existe tabela nem endpoint de times/formações e a decisão do produto é manter o sorteio **local e efêmero no modal** (sem persistir). O resultado é enviado por texto fixo via `https://wa.me/?text=...` sem telefone.
  Os participantes são lidos de `GET /api/teams/{teamId}/games/{gameId}` (`confirmed` com `name`) + `GET /api/teams/{teamId}/games/{gameId}/avulsos` (`avulsos` com `name` — todos os avulsos entram, independente do status de pagamento).

## Escopo (implemente exatamente isto)

- Criar tudo em `app/src/app/features/jogo/sortear-times/`: `draw-teams.ts` (funções puras e tipos exportados), `draw-teams.spec.ts`, `sortear-times-api.service.ts` (service HTTP local `@Service()` com Bearer via `AuthService.getAccessToken()`), `sortear-times.ts`, `sortear-times.html`, `sortear-times.css` e `sortear-times.spec.ts`.
- Em `draw-teams.ts` exportar: `export type TeamSize = 4 | 5 | 6 | 7;`, `export interface DrawResult { size: TeamSize; teams: string[][]; nextGroup: string[]; participantCount: number; }`, constante `NEXT_GROUP_REMINDER = 'quem chegar primeiro joga (se atrasar, perde a vez)'` (e label visível do bloco `'Próximo'`).
- Funções puras em `draw-teams.ts`:
- - `shuffleNames(names: readonly string[], rng: () => number = Math.random): string[]` — copia array (`[...names]`) e aplica **Fisher–Yates** (`for (let i = arr.length - 1; i > 0; i--) { const j = Math.floor(rng() * (i + 1)); ... trocar }`) sem mutar o array de entrada; se `rng()` mockado retornar `0.99` ou valor limite, proteger com `Math.min(i, ...)` (ou clamp `Math.min(i, Math.max(0, Math.floor(rng() * (i + 1))))` para garantir índice válido).
- - `drawTeams(participantNames: readonly string[], size: TeamSize, rng?: () => number): DrawResult` — valida `size` (`4|5|6|7` — se chamado fora disso em runtime lançar `Error` ou normalizar? Lançar `Error` em helper puro testado) e calcula `k = size`, embaralha com Fisher–Yates, `fullCount = Math.floor(n / k)`, `teams` = `fullCount` arrays de exatamente `k` nomes cada um (`slice(j*k, (j+1)*k)`), e `nextGroup = shuffled.slice(fullCount * k)` (tamanho `< k`, único grupo da sobra). Exemplos exatos a testar: `n=11,k=5` → `teams.length===2` cada 5 e `nextGroup.length===1`; `n=14,k=6` → `teams.length===2` cada 6 e `nextGroup.length===2`; `n=10,k=5` → 2 times de 5 e `nextGroup.length===0`; `n=4,k=5` → `teams.length===0` e `nextGroup.length===4` (todos em Próximo). Não duplicar nem perder nomes: concatenar `teams.flat()` + `nextGroup` contém exatamente os mesmos nomes da entrada.
- - `formatGameDateTimeBr(iso: string): string` — `dd/MM HH:mm` via `Intl.DateTimeFormat('pt-BR', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' })` formatado limpo sem `,` extraído por `.formatToParts` (montar `dd/MM HH:mm` explícito a partir das partes `day`, `month`, `hour`, `minute` para garantir formato estável sem vírgula: ex. `'12/01 20:00'`).
- - `buildTeamsWhatsappMessage(result: DrawResult, startsAtIso: string): string` — retorna string exata seguindo **template fixo**: primeira linha `'Times do jogo de ' + formatGameDateTimeBr(startsAtIso) + ' (' + result.size + ' por time):'`, depois para cada time `j` (índice 0-based): linha em branco + `'*Time ' + (j + 1) + '*'` + cada nome em nova linha como `'• ' + nome`; e **somente quando `result.nextGroup.length > 0`** incluir após os times: linha em branco + `'*Próximo* — ' + NEXT_GROUP_REMINDER` + linhas `'• ' + nome` para `nextGroup`. Testar string completa exata com 2 casos (com e sem grupo Próximo).
- - `buildTeamsWhatsappUrl(message: string): string` → `'https://wa.me/?text=' + encodeURIComponent(message)` (sem telefone).
- Service local `sortear-times-api.service.ts`:
- - `getGame(teamId: string, gameId: string): Observable<{ startsAt: string; confirmed: Array<{ name: string }> }>` (tipado local mínimo sem `any`, respeitando `Game` do OpenAPI) → `GET /api/teams/${teamId}/games/${gameId}`.
- - `listAvulsos(teamId: string, gameId: string): Observable<Array<{ name: string }>>` → `GET /api/teams/${teamId}/games/${gameId}/avulsos`, tipando `{ avulsos: Array<{ name: string }> }` e mapeando `res.avulsos ?? []`.
- Componente `SortearTimes` (`selector: 'app-sortear-times'`, classe `SortearTimes`):
- - Inputs: `readonly gameId = input.required<string>();`. Injeta `TeamContext` (`activeTeamId()` para montar URL) — carregar dados do jogo e avulsos apenas quando abrir o modal (lazy load no clique `'Sortear times'` — mais rápido e evita requests em background desnecessários) e também manter recarregável ao clicar `'Atualizar lista e sortear'`/re-sortear? Simplificar: botão principal `'Sortear times'` abre modal e dispara carregamento (`getGame` + `listAvulsos` via forkJoin ou `Promise.all` com `firstValueFrom` — garantir 1 chamada de cada por abertura; se `gameId` mudar com modal aberto, recarregar). Buscar na abertura do modal garante que "avulsos até o momento" e confirmados atuais entram no sorteio.
- - Participantes = nomes de `game.confirmed.map(p => p.name)` + `avulsos.map(a => a.name)` (incluindo todos os avulsos independente de `status` `PENDING`/`PAID`). Guardar `startsAt` do jogo retornado.
- - Botão na linha/card (renderizado na raiz do componente): `<button type="button" class="draw-trigger">` com ícone **`LucideShuffle`** literal + texto visível `'Sortear times'`, `min-height: 44px`, abre modal (`modalOpen.set(true)` e carrega participantes).
- - Modal (`@if (modalOpen())` com `role="dialog"`, `aria-modal="true"`, `aria-labelledby` para título `'Sortear times'`, fechável por botão `'Fechar'` — Esc pode ser adicionado com listener no host `(document:keydown.escape)` apenas quando `modalOpen()` true):
- - Estado carregando participantes (`role="status"`) e erro `<p role="alert">` com botão `'Tentar novamente'` que recarrega sem fechar. Erro não deixa sortear lista velha.
- - Quando carregado: mostrar `'Participantes: {{ participants().length }}'` e seletor de tamanho Signal Forms: `<label for="draw-team-size">Tamanho do time</label>` + `<select id="draw-team-size" [formField]="form.size">` com opções `4`, `5` (default inicial `'5'` no model — manter `number` ou string `'5'` convertendo `Number(...)` para union `TeamSize`, garantindo validação `[4,5,6,7]`), `6`, `7` (sem `name`/`maxlength` manual em `[formField]`). Botão primário texto inicial `'Sortear'` (e `'Re-sortear'` quando já houver resultado gerado) chama `runDraw()` lendo `form` model válido → converte para `4|5|6|7` e executa `drawTeams(participants(), size)` salvando em signal `result = signal<DrawResult | null>(null)`. Trocar tamanho não sorteia sozinho; só ao clicar `'Sortear'`/`'Re-sortear'` (ou permitir botão explícito — fixar: clicar em `'Sortear'`/`'Re-sortear'` executa).
- - Exibição do resultado (quando `result()` não-nulo): seção por time com `<h3>Time {{ i + 1 }}</h3>` (`<ul><li>` nomes); bloco Próximo renderizado **somente se `result().nextGroup.length > 0`** com `<h3>Próximo</h3>`, `<p>` lembrete com texto contendo exatamente `'quem chegar primeiro joga (se atrasar, perde a vez)'` e lista `<ul>` dos nomes de `nextGroup`.
- - Quando `result()` já gerado: botão `'Enviar no WhatsApp'` (`type="button"`, abre `globalThis.open(buildTeamsWhatsappUrl(buildTeamsWhatsappMessage(result(), startsAt())), '_blank', 'noopener')` — desabilitado/sem efeito se `result()` null) e botão `'Copiar texto'` (`type="button"`, `navigator.clipboard.writeText(texto)` mostrando `<p role="status">` `'Texto copiado'`; em erro/indisponível mostra fallback com `<textarea readonly>` ou `<p>` contendo o texto completo sem lançar exceção — mesmo padrão de fallback do projeto, sem `ngModel`).
- - Se `participants().length === 0` após carregar: mensagem `'Nenhum participante confirmado ou avulso até o momento para sortear.'` e botões `'Sortear'`, `'Enviar no WhatsApp'` e `'Copiar texto'` desabilitados/ausentes (não gerar times vazios).
- - Resultado **nunca persiste em backend** (nenhum `POST`/`PUT`/`PATCH` — apenas os 2 `GET` iniciais para buscar nomes/data).
- Testes: unitários de `draw-teams.ts` com `rng` determinístico (função pseudo-aleatória seedada simples injetada — provar que mesmo seed gera mesmo resultado e outro seed pode mudar ordem; provar Fisher–Yates não muta input; provar todos exemplos 11/5, 14/6, 10/5, 4/5, `n=0` retorna `teams=[]` e `nextGroup=[]`, união exata dos nomes, `size` inválido rejeitado) e `buildTeamsWhatsappMessage` (texto exato com template `*Time 1*`, `• nome`, ausência de bloco Próximo quando vazio, presença exata do lembrete quando há Próximo, `buildTeamsWhatsappUrl` prefixo exato). Testes do componente via DOM + `HttpTestingController`: abrir modal dispara 1 GET game + 1 GET avulsos e junta confirmados+avulsos na contagem (incluindo avulso `PENDING` no total); default do select é 5; trocar para 4 sorteia grupos de 4; botão `'Re-sortear'` gera novo resultado; botão WhatsApp chama `window.open` com URL contendo texto decodificado igual ao renderizado (incluindo nomes de avulsos); copiar chama `writeText` com texto exato; 0 participantes desabilita sorteio/envio; nenhuma requisição de escrita (`POST`/`PUT`/`PATCH`) é feita; Esc/botão fechar fecha modal.

### Regras invioláveis do papel (Lote 5)
- Angular 22.3 zoneless, OnPush implícito (omitir `standalone` e `changeDetection`), classe sem sufixo `Component`, `fileNameStyleGuide: "2025"` (`nome.ts`/`nome.html`/`nome.css`/`nome.spec.ts`), `@Service()` + `inject()` para serviços globais de pasta, signal privado + `asReadonly()`/`computed()` e atualizações imutáveis `.set()`/`.update()`.
- Signal Forms (`@angular/forms/signals`): `signal` de model + `form(model, schema)` + `FormField` em `imports`; em `[formField]` NUNCA escrever `name`/`maxlength`/`maxLength` no HTML (usar validação no schema — regra NG8022). Proibido `FormsModule`/`ngModel`, `*ngIf`/`*ngFor` (`@if`/`@for`), `any` (`unknown` + type guards/interfaces), emoji como ícone e `provideRouter`/`RouterOutlet`.
- Ícones de `@lucide/angular` importados literalmente como classe (ex.: `LucideHandCoins`) e declarados diretamente no `imports` do `@Component`, usados como `<svg lucideHandCoins [size]="20" aria-hidden="true"></svg>`.
- Roles no racha ativo lidas de `TeamContext.activeRole()` (`'presidente' | 'tesoureira' | 'membro'`) — nunca papel global nem inferido de outro time. `paymentFrequency` pode ser opcional em `Team` legado: usar fallback `'diaria'` quando ausente, sem `any`.
- Touch targets ≥44px (44x44px em botões só de ícone), `:focus-visible` visível, labels associados a inputs/selects, `type="button"` em botões de ação, layout sem scroll horizontal a 375px. Testes Vitest com `provideHttpClientTesting`, DOM real, `await fixture.whenStable()` e `httpMock.verify()` no `afterEach` (limpar mocks globais/`vi.restoreAllMocks()`).

## Fora de escopo

- Não editar `jogo.ts`, `jogo.html` nem specs fora de `sortear-times/**` (integração em FUT-36).
- Não salvar times em tabela nem criar endpoints de backend.
- Não balancear por nível de habilidade (não existe campo de nível e usuário escolheu aleatório puro) nem incluir número de telefone no link.
- Não editar nenhum arquivo de outra história em paralelo neste lote; não tocar `docs/**` (exceto onde explicitamente permitido acima).

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `app/src/app/features/jogo/sortear-times/**` (somente esta pasta nova)

## Critérios de Aceite verificáveis

- Botão `'Sortear times'` com `LucideShuffle` abre modal acessível (`role="dialog"`, `aria-modal="true"`), carrega confirmados do jogo + todos os avulsos daquela partida (incluindo PENDING/PAID) e mostra total de participantes.
- Modal permite escolher tamanho 4, 5, 6 ou 7 (default 5) antes/durante a execução; sorteio é Fisher–Yates puro (com RNG injetável nos testes), gera `floor(n/k)` times fechados de `k` e um único grupo `'Próximo'` com a sobra quando sobra > 0, exibindo o lembrete fixo `'quem chegar primeiro joga (se atrasar, perde a vez)'` (ocultando o bloco quando `nextGroup` vazio).
- `buildTeamsWhatsappMessage` produz exatamente o template fixo em PT-BR (`Times do jogo de dd/MM HH:mm (k por time):`, `*Time N*` com `• nome`, bloco `*Próximo* — ...` só quando houver sobra); `'Enviar no WhatsApp'` abre `https://wa.me/?text=<encodeURIComponent>` em `_blank`/`noopener` sem telefone e `'Copiar texto'` copia com feedback/fallback.
- 0 participantes impede sorteio/envio com mensagem amigável; resultado fica apenas local (zero `POST`/`PUT`/`PATCH` para sortear); qualquer membro autenticado pode usar (componente não restringe por role).
- `cd app && npm run test:run` e `cd app && npm run build` passam 100% sem editar arquivos fora de `sortear-times/**`, sem `any`/`ngModel`/emoji.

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

Para combinar `getGame` e `listAvulsos`, pode usar `forkJoin` do `rxjs` (já instalado no projeto — confira import em `auth.service.ts` que usa rxjs) com `Observable` e controlar inscrito/estado com signals simples e `Subscription` limpa em `DestroyRef` ou `takeUntilDestroyed`, sem deixar request pendente no `httpMock.verify()`. No select de tamanho, se usar model `string` (`'5'`) com `[formField]`, converta com `Number(value)` e valide que está em `[4,5,6,7]` antes de chamar `drawTeams` (cast explícito para `TeamSize` após validação por type guard `isTeamSize(n: number): n is TeamSize` — sem `any`).
