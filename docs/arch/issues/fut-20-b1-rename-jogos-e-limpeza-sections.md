# FUT-20 — Renomear sub-aba para "Jogos" e suprimir/remover sections conforme periodicidade (mensal vs diário)

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-20-jogos-limpeza-b1 --agent frontend-angular`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes (`Agent`/`AgentSwarm` proibidos).
> Requisito de ambiente Angular: Node 22.22.3+ (`nvm use`). Crie symlink `app/node_modules` para o `node_modules` do repo principal na worktree (ou rode `npm ci`) antes de testar.
> Pode rodar em paralelo na mesma base com: FUT-19, FUT-21, FUT-22, FUT-23 (arquivos permitidos disjuntos — não invada pastas dos vizinhos). **Pré-condição:** docs deste Lote 5 (`BACKLOG.md`, `PLANO-LOTE5.md` e `docs/arch/issues/*`) commitados na `main` local com `git add` explícito, árvore de código limpa.

Implemente SOMENTE a issue FUT-20 abaixo.

Leia apenas: `app/AGENTS.md`, `app/src/app/app.html`, `app/src/app/app.ts` (só label do nav), `app/src/app/features/jogo/jogo.ts`, `jogo.html`, `jogo.css`, `jogo.spec.ts`, `jogo-create.spec.ts`, `app/src/app/core/team/team.model.ts` (só leitura), `app/src/app/app.spec.ts` (só grep do texto Jogo), `docs/mvp/BACKLOG.md` (só FUT-20). Não leia `AGENTS.md` da raiz (não existe), não releia cronogramas inteiros nem varra o repo; não leia pastas de outros domínios além do estritamente indicado para leitura de padrão.

- Agente/papel desta sessão: `frontend-angular`
- ID: `FUT-20`
- Título: Renomear sub-aba para "Jogos" e suprimir/remover sections conforme periodicidade (mensal vs diário)
- História: Como pessoa que usa a Home, quero abrir a guia Jogos sem seções redundantes de boas-vindas ou criação manual indevida no modo mensal, e ainda poder usar o formulário de criação no modo diário.
- Contexto:
  A sub-aba aparece como `'Jogo'` na Home (`app.html`) e renderiza `<app-jogo/>` (`features/jogo/jogo.html`), cujos blocos são: card do jogo, `'Sua presença'`, `'Confirmadas'` (com form `'Levar convidada (sem conta)'`), form `'Criar jogo da semana'`/`'Nova data'` e `'Primeira vez jogando com a gente?'`.
  Não há router: o label visível é texto no template do shell (`app.html`), mantendo `homeSubTab = 'jogo'` e `<app-jogo>` inalterados.

## Escopo (implemente exatamente isto)

- Mudar o texto visível da sub-aba de navegação da Home de `"Jogo"` para `"Jogos"` em `app/src/app/app.html` (e em `app.ts` apenas se houver label string da aba lá — localizar a ocorrência exata antes de editar; **não renomear** a união de `homeSubTab` `'jogo'`, o seletor `<app-jogo>` nem a pasta `features/jogo`).
- Em `app/src/app/features/jogo/jogo.html` e `jogo.ts`/`jogo.css`:
- - Remover INCONDICIONALMENTE (para mensal e diário) a section `.welcome-block` cujo `<h2>` é `'Primeira vez jogando com a gente?'` (incluindo `<svg lucideHeart>` se não usado em outro ponto — limpar import `LucideHeart` em `jogo.ts` se ficar sem uso para não quebrar TS/lint). Remover classes CSS órfãs exclusivas dela (`.welcome-block`, `.welcome-text` etc., sem apagar classes compartilhadas como `.panel`).
- - Suprimir a section `'Criar jogo da semana'` (`#create-game-title`) **quando `activeTeam()?.paymentFrequency === 'mensal'`**, incluindo o botão externo `'Nova data'` (`openCreateForm`) que a abriria. Para `'diaria'` (ou `paymentFrequency` undefined/null — fallback `'diaria'`) manter o formulário e `'Nova data'` funcionando exatamente como hoje.
- - No estado vazio quando não há jogo futuro e `paymentFrequency === 'mensal'`: NÃO renderizar texto `'Crie o jogo da semana para começar a lista de presença.'` nem CTA de abrir criação manual — mostrar mensagem amigável curta como `'Nenhum jogo futuro agendado para este racha mensal no momento.'` (a criação automática chega na integração posterior; aqui não implementar chamadas novas).
- - Preservar intactos nesta issue: card do próximo jogo existente, painel `'Sua presença'`, `'Confirmadas'` com `'Levar convidada (sem conta)'` (inclusive em mensal nesta etapa — a substituição por `proximos-jogos` e avulsos só acontece na integração FUT-36), e toda lógica HTTP/RSVP/create existente.
- Atualizar `jogo.spec.ts` e `jogo-create.spec.ts` (e demais specs exclusivos da pasta `features/jogo` que já existam) para o comportamento novo: cobrir `paymentFrequency: 'mensal'` (sem `'Criar jogo da semana'`, sem botão `'Nova data'`, sem `'Primeira vez jogando com a gente'`, mesmo quando `game()` é null ou `showCreateForm()` true) e `paymentFrequency: 'diaria'`/undefined (form `'Criar jogo da semana'` e `'Nova data'` continuam funcionais e fazem POST `/games` como antes; section de boas-vindas ausente nos dois).
- Em `app/src/app/app.spec.ts`, ajustar SOMENTE asserções que verificam o texto exato do botão da sub-aba (`'Jogo'` → `'Jogos'`), mantendo as demais asserções de navegação/HTTP intactas.

### Regras invioláveis do papel (Lote 5)
- Angular 22.3 zoneless, OnPush implícito (omitir `standalone` e `changeDetection`), classe sem sufixo `Component`, `fileNameStyleGuide: "2025"` (`nome.ts`/`nome.html`/`nome.css`/`nome.spec.ts`), `@Service()` + `inject()` para serviços globais de pasta, signal privado + `asReadonly()`/`computed()` e atualizações imutáveis `.set()`/`.update()`.
- Signal Forms (`@angular/forms/signals`): `signal` de model + `form(model, schema)` + `FormField` em `imports`; em `[formField]` NUNCA escrever `name`/`maxlength`/`maxLength` no HTML (usar validação no schema — regra NG8022). Proibido `FormsModule`/`ngModel`, `*ngIf`/`*ngFor` (`@if`/`@for`), `any` (`unknown` + type guards/interfaces), emoji como ícone e `provideRouter`/`RouterOutlet`.
- Ícones de `@lucide/angular` importados literalmente como classe (ex.: `LucideHandCoins`) e declarados diretamente no `imports` do `@Component`, usados como `<svg lucideHandCoins [size]="20" aria-hidden="true"></svg>`.
- Roles no racha ativo lidas de `TeamContext.activeRole()` (`'presidente' | 'tesoureira' | 'membro'`) — nunca papel global nem inferido de outro time. `paymentFrequency` pode ser opcional em `Team` legado: usar fallback `'diaria'` quando ausente, sem `any`.
- Touch targets ≥44px (44x44px em botões só de ícone), `:focus-visible` visível, labels associados a inputs/selects, `type="button"` em botões de ação, layout sem scroll horizontal a 375px. Testes Vitest com `provideHttpClientTesting`, DOM real, `await fixture.whenStable()` e `httpMock.verify()` no `afterEach` (limpar mocks globais/`vi.restoreAllMocks()`).

## Fora de escopo

- Não criar componentes novos de `proximos-jogos`, `sortear-times` ou `avulsos` (ficam em outras pastas em FUT-30/31 e são integrados em FUT-36).
- Não remover ainda o painel `'Sua presença'` nem o form `'Levar convidada'` nem o card antigo — essa limpeza é da integração FUT-36 para não conflitar.
- Não editar `app.ts` para trocar tipos/signals (`'jogo'` permanece), `core/**`, `gateway/**`, `docs/**` nem `features/rachas/**`.
- Não editar nenhum arquivo de outra história em paralelo neste lote; não tocar `docs/**` (exceto onde explicitamente permitido acima).

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `app/src/app/app.html` (apenas label visível `"Jogo"` → `"Jogos"` da sub-aba)
- `app/src/app/app.ts` (apenas se houver label string `'Jogo'` da sub-aba — nunca tipo/valor `'jogo'` do signal)
- `app/src/app/app.spec.ts` (apenas asserções do rótulo `'Jogos'`)
- `app/src/app/features/jogo/jogo.ts`, `jogo.html`, `jogo.css`, `jogo.spec.ts`, `jogo-create.spec.ts` (e outros specs já existentes dentro de `app/src/app/features/jogo/` diretamente, sem subpastas)

## Critérios de Aceite verificáveis

- O botão da sub-aba no shell exibe `'Jogos'` e continua alternando `homeSubTab` para `'jogo'` renderizando `<app-jogo>` (testado em `app.spec.ts`).
- Com `paymentFrequency: 'mensal'`, `<app-jogo>` não contém `'Criar jogo da semana'`, `'Nova data'` nem `'Primeira vez jogando com a gente'` (inclusive sem jogo agendado e com `showCreateForm`); com `'diaria'` (ou campo ausente), o form de criação e `'Nova data'` aparecem e o submit cria o jogo via POST como antes, enquanto `'Primeira vez jogando com a gente'` nunca aparece.
- `lucideHeart` não fica importado sem uso; testes legados de RSVP, convidada e criação no diário seguem passando; `cd app && npm run test:run` e `cd app && npm run build` passam 100% sem `any`/`ngModel`.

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

Cuidado com specs existentes que usam factories de `Team` sem `paymentFrequency` (caem no default `'diaria'`, preservando os testes antigos de criação de jogo — mantenha esses casos e adicione um describe/contexto mensal explícito passando `paymentFrequency: 'mensal'`). Não altere a assinatura de `parseRentAmountToCents` nem testes que já o importam.
