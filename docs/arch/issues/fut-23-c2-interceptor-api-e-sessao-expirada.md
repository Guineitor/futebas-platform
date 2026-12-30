# FUT-23 — Interceptor trata `/api` com Bearer + refresh single-flight em 401 e redireciona à tela de login com aviso quando sessão expira

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-23-interceptor-api-expiracao --agent frontend-angular`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes (`Agent`/`AgentSwarm` proibidos).
> Requisito de ambiente Angular: Node 22.22.3+ (`nvm use`). Crie symlink `app/node_modules` para o `node_modules` do repo principal na worktree (ou rode `npm ci`) antes de testar.
> Pode rodar em paralelo na mesma base com: FUT-19, FUT-20, FUT-21, FUT-22 (arquivos permitidos disjuntos — não invada pastas dos vizinhos). **Pré-condição:** docs deste Lote 5 (`BACKLOG.md`, `PLANO-LOTE5.md` e `docs/arch/issues/*`) commitados na `main` local com `git add` explícito, árvore de código limpa.

Implemente SOMENTE a issue FUT-23 abaixo.

Leia apenas: `app/AGENTS.md`, `app/src/app/core/auth/auth.service.ts`, `auth.interceptor.ts` e specs existentes nessa pasta, `app/src/app/features/login/login.ts`, `login.html`, `login.css`, `login.spec.ts`, `app/src/app/app.config.ts` (leitura), `docs/arch/issues/p3-01-401-api-sem-refresh.md`, `docs/mvp/BACKLOG.md` (só FUT-23). Não leia `AGENTS.md` da raiz (não existe), não releia cronogramas inteiros nem varra o repo; não leia pastas de outros domínios além do estritamente indicado para leitura de padrão.

- Agente/papel desta sessão: `frontend-angular`
- ID: `FUT-23`
- Título: Interceptor trata `/api` com Bearer + refresh single-flight em 401 e redireciona à tela de login com aviso quando sessão expira
- História: Como pessoa usando o app, quero que chamadas da API renovem minha sessão automaticamente quando o access expira e só me levem de volta à tela de login quando a renovação falhar, com um aviso claro de sessão expirada.
- Contexto:
  Não há router: `<app-login/>` é renderizado pelo gate `!auth.isAuthenticated()` de `app.html`. `authInterceptor` já está registrado em `app.config.ts`, mas só trata `/auth/` não-público e ignora `/api/**` (causando o bug P3-01).
  `AuthService` já tem `refresh()` single-flight, `logout()`, `getAccessToken()`, `isAuthenticated()`, `user()` e restauração de sessão no construtor; services de domínio anexam Bearer manualmente com `setHeaders`/`headers` (`HttpRequest.clone` com `setHeaders` sobrescreve header homônimo).

## Escopo (implemente exatamente isto)

- Absorve integralmente **P3-01** (referência: `docs/arch/issues/p3-01-401-api-sem-refresh.md`). Ler `app/src/app/core/auth/auth.service.ts`, `auth.interceptor.ts`, testes existentes em `core/auth/**`, `features/login/login.ts`/`login.html`/`login.css`/`login.spec.ts` e `app.config.ts` (leitura; `app.config.ts` já tem `provideHttpClient(withInterceptors([authInterceptor]))` e NÃO precisa editar).
- Em `AuthService` (`core/auth/auth.service.ts`), adicionar signal público readonly para aviso de sessão expirada (ex.: private `sessionNoticeState = signal<string>('')`, public `readonly sessionNotice = this.sessionNoticeState.asReadonly()`), com constante exportada `SESSION_EXPIRED_MESSAGE = 'Sessão expirada. Faça login novamente.'`:
- - Distinguir expiração involuntária de logout voluntário: criar/usar método público específico para sessão expirada (ex.: `expireSession()`), que limpa `authTokens` e estado de usuário/autenticação de forma segura sem disparar loop de `POST /auth/logout` e seta `sessionNoticeState.set(SESSION_EXPIRED_MESSAGE)`.
- - `logout()` manual (botão Sair) NÃO pode deixar `sessionNotice` preenchido (limpar `sessionNoticeState` em logout manual); login/cadastro bem-sucedido e início de nova tentativa de autenticação também limpam `sessionNoticeState` para a mensagem sumir ao logar.
- - Preservar `restoreSession` do construtor e `refresh()` single-flight funcionando (não quebrar testes existentes de `core/auth`). Se o refresh da restauração inicial falhar por refresh inválido/expirado, pode exibir a mesma mensagem de sessão expirada ou manter comportamento silencioso — escolher UM comportamento e testá-lo explicitamente (recomendado: manter restauração inicial silenciosa quando usuário ainda não estava autenticado na tela, e exibir `SESSION_EXPIRED_MESSAGE` nas expirações involuntárias durante a sessão, inclusive 401 com refresh falho após sessão ativa — documentar a escolha no código/testes sem afetar aceite do interceptor).
- Em `core/auth/auth.interceptor.ts`:
- - Identificar URLs da própria API por path relativo (`req.url` começando com `'/api/'` ou `'/auth/'` após remover query string `req.url.split('?')[0]`; se `environment` tiver URL absoluta de API não é o padrão atual — cobrir `startsWith('/api/')` e URLs absolutas same-origin só se necessário, sem anexar Bearer em domínio externo).
- - Públicas que NUNCA levam Bearer nem passam por refresh em 401: `/auth/google`, `/auth/apple`, `/auth/email/register`, `/auth/email/login`, `/auth/refresh` (além de qualquer URL fora de `/api/` e `/auth/`).
- - Demais rotas `/api/...` e `/auth/...` protegidas: anexar/atualizar `Authorization: Bearer <token>` quando houver `auth.getAccessToken()` (usando `setHeaders` para sobrescrever token manual vencido que service tenha colocado).
- - Em `401` numa request protegida com `!req.context.get(RETRIED)`: chamar `from(auth.refresh())` (single-flight já existente em `AuthService`), dar `switchMap` para repetir a request original **1 vez** com `context` contendo `RETRIED: true` e header `Authorization: Bearer <novoToken>` via `setHeaders` (sobrescrevendo o header velho que estava em `req`).
- - Se `auth.refresh()` rejeitar/retornar erro (ex.: `401 INVALID_REFRESH_TOKEN`) ou o retry voltar `401`: chamar o método de sessão expirada do `AuthService` (`expireSession()` ou equivalente que limpa sessão local e seta a mensagem exata) e propagar o erro via `throwError` para a feature (sem unhandled rejection no interceptor). Não acionar refresh/expire em `401` de login com senha errada (`/auth/email/login` é pública).
- Em `features/login/login.html` e `login.css` (e `login.ts` se precisar expor `auth.sessionNotice` — `Login` já injeta `AuthService`? Verificar; expor getter/signal público readonly seguindo padrão da classe, sem mexer no `form` Signal Forms): renderizar banner visível no topo do card de login quando `sessionNotice()` não-vazio, ex.: `<p role="status" class="session-notice" data-testid="session-expired-banner">{{ sessionNotice() }}</p>` com contraste legível e sem alterar os inputs/botões de login/cadastro.
- Testes obrigatórios em `core/auth/auth.interceptor.spec.ts` (ou spec novo na pasta `core/auth/`): (1) request GET `/api/teams` anexa Bearer atual e NÃO altera URLs públicas `/auth/refresh` nem externas `https://example.com/x`; (2) `401` em `/api/teams` dispara 1 único `POST /auth/refresh` mesmo com 2 requests concorrentes ou sequenciais não-retry, repete a original com novo Bearer sobrescrevendo Bearer antigo e conclui `200`; (3) falha do `POST /auth/refresh` com 401 limpa tokens, faz `isAuthenticated()` virar `false` (tela cai no gate `<app-login/>`), seta `sessionNotice` igual a `'Sessão expirada. Faça login novamente.'` e não repete request original indefinidamente (máx. 1 retry); (4) logout manual não exibe banner e login bem-sucedido limpa `sessionNotice`. Testes em `features/login/login.spec.ts` verificando banner renderizado com texto exato quando `sessionNotice` setado e ausente após login/limpeza. Garantir que specs existentes de `core/auth` passam (atualizar apenas expectativas que assumiam explicitamente o bug antigo de não anexar Bearer em `/api` — se existir spec fora de `core/auth`/`features/login` quebrando por isso, NÃO editá-lo: reportar no handoff).

### Regras invioláveis do papel (Lote 5)
- Angular 22.3 zoneless, OnPush implícito (omitir `standalone` e `changeDetection`), classe sem sufixo `Component`, `fileNameStyleGuide: "2025"` (`nome.ts`/`nome.html`/`nome.css`/`nome.spec.ts`), `@Service()` + `inject()` para serviços globais de pasta, signal privado + `asReadonly()`/`computed()` e atualizações imutáveis `.set()`/`.update()`.
- Signal Forms (`@angular/forms/signals`): `signal` de model + `form(model, schema)` + `FormField` em `imports`; em `[formField]` NUNCA escrever `name`/`maxlength`/`maxLength` no HTML (usar validação no schema — regra NG8022). Proibido `FormsModule`/`ngModel`, `*ngIf`/`*ngFor` (`@if`/`@for`), `any` (`unknown` + type guards/interfaces), emoji como ícone e `provideRouter`/`RouterOutlet`.
- Ícones de `@lucide/angular` importados literalmente como classe (ex.: `LucideHandCoins`) e declarados diretamente no `imports` do `@Component`, usados como `<svg lucideHandCoins [size]="20" aria-hidden="true"></svg>`.
- Roles no racha ativo lidas de `TeamContext.activeRole()` (`'presidente' | 'tesoureira' | 'membro'`) — nunca papel global nem inferido de outro time. `paymentFrequency` pode ser opcional em `Team` legado: usar fallback `'diaria'` quando ausente, sem `any`.
- Touch targets ≥44px (44x44px em botões só de ícone), `:focus-visible` visível, labels associados a inputs/selects, `type="button"` em botões de ação, layout sem scroll horizontal a 375px. Testes Vitest com `provideHttpClientTesting`, DOM real, `await fixture.whenStable()` e `httpMock.verify()` no `afterEach` (limpar mocks globais/`vi.restoreAllMocks()`).

## Fora de escopo

- Não criar `provideRouter`, rotas URL, `/login` URL nem feature `'jogo login'` (tela de login é o gate `<app-login/>` existente).
- Não editar `app.ts`/`app.html` (gate já reage a `isAuthenticated()`), `app.config.ts` (interceptor já registrado), `core/team/**`, `gateway/**`, `package.json`.
- Não alterar TTL no backend Go (é FUT-22) nem a duração de refresh.
- Não editar nenhum arquivo de outra história em paralelo neste lote; não tocar `docs/**` (exceto onde explicitamente permitido acima).

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `app/src/app/core/auth/**` (incluindo `auth.interceptor.ts`, `auth.service.ts` e seus specs/novos specs na pasta)
- `app/src/app/features/login/**` (incluindo `login.ts`, `login.html`, `login.css`, `login.spec.ts`)

## Critérios de Aceite verificáveis

- Requests `/api/...` recebem `Authorization: Bearer` válido pelo interceptor (sem duplicar header inválido de services) e `401` em `/api/...` dispara exatamente 1 refresh compartilhado e 1 repetição com o novo token (`HttpContext` `RETRIED` impedindo loop); rotas públicas de auth e URLs externas não recebem Bearer nem refresh.
- Quando refresh falha por sessão inválida/expirada (ou retry retorna 401 de sessão expirada), tokens/sessão são limpos (`isAuthenticated()` false → gate `<app-login/>` renderiza login sem precisar de rota) e `<app-login>` exibe banner com o texto exato `'Sessão expirada. Faça login novamente.'`; logout manual pelo botão Sair não mostra esse banner e um novo login bem-sucedido limpa o aviso.
- `AuthService.refresh()` continua single-flight e a restauração de sessão com refresh válido continua funcionando; specs existentes de `core/auth` e `features/login` passam.
- `cd app && npm run test:run` e `cd app && npm run build` passam 100% sem `any`/`ngModel`/`provideRouter`.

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

Cuidado com o fluxo de `auth.refresh()` existente: verifique se `refresh()` já faz `logout`/limpa estado no catch e se retorna `Promise<string>` ou `Observable<string>` (leia `auth.service.ts` real antes de usar `from(...)` — se retornar Promise usa `from()`, se Observable usa direto). Se `refresh()` já limpa tokens no erro, apenas componha `expireSession()` para garantir `sessionNotice` setado sem causar dupla requisição de logout. Para simular expiração involuntária em testes unitários de `AuthService`, chame o método público específico e asserte tokens limpos + signal setado.
