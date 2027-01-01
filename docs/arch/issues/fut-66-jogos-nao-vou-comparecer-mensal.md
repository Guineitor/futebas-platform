# FUT-66 — HOME → Jogos (mensal): botão `Não vou comparecer` substituindo `Vou comparecer` com desfazer

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-66-nao-vou-mensal --agent frontend-angular`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes.
> Requisito de ambiente Angular: Node 22.22.3+ (`nvm use`) e `app/node_modules` disponível (symlink ou `npm ci`).
> **Pré-condição obrigatória:** nenhuma de código mergeado para codar (testes Angular usam `HttpTestingController`). Regra de contrato: em racha `mensal` o backend do Lote 7 (`FUT-55`) inclui em `game.confirmed` todos os membros/externos que **não** marcaram `declined`. Pode rodar em paralelo com FUT-55 (Go) e todas as outras issues da Wave 2 (ninguém mais toca `proximos-jogos/**`). Integração de posição dos botões `Sortear`/`Adicionar avulso` será em **FUT-67** depois de você.

Implemente SOMENTE a issue FUT-66 abaixo.

Leia apenas (PROIBIDO ler `docs/mvp/BACKLOG.md`, cronogramas ou varrer o repo): `app/AGENTS.md` e arquivos em `app/src/app/features/jogo/proximos-jogos/` (`proximos-jogos.ts`, `proximos-jogos.html`, `proximos-jogos.css`, `proximos-jogos.model.ts`, `proximos-jogos-api.service.ts`, `jogos-schedule.ts`, `jogos-schedule.spec.ts` e `proximos-jogos.spec.ts` — ler `proximos-jogos.ts` completo pois é pequeno ~210 linhas para entender `cardsState`, `isNextTarget`, `isOwnConfirmed`, `currentListClosed`, `sendOwnRsvp` e reload após ação). Não ler `jogo.ts/html` nem `sortear-times/**` (são de FUT-67).

- Agente/papel desta sessão: `frontend-angular`
- ID: `FUT-66`
- Título: Presença no próximo jogo mensal: `Não vou comparecer` com não-resposta = confirmado e botão Desfazer
- História: Como mensalista de um racha mensal, quero já aparecer confirmada por padrão e só precisar clicar em "Não vou comparecer" quando não for (podendo desfazer), para confirmar presença com um clique a menos e mais clareza.
- Área de arquivos exclusiva: `app/` (para `frontend-angular`)
- Contexto: Hoje o card do próximo jogo (`isNextTarget(card)`) mostra badge `Presença confirmada` quando `isOwnConfirmed(card)` (que testa `card.confirmed.some(p => p.userId === userId)`) e dois botões: `Vou comparecer` (`confirmed`) e `Não vou` (`declined`). `sendOwnRsvp(card, status)` chama `api.sendRsvp(teamId, gameId, status)` (`POST /api/teams/{teamId}/games/{gameId}/rsvp` body `{ status }`) e hoje tem guarda `if (status === 'confirmed' && this.currentListClosed(card)) return;`. No mensal `listClosed` acontece no início do jogo (`closesAt = startsAt`). Como a API mensal passa a colocar em `confirmed` todos que não estão `declined`, **para usuário membro do racha `isOwnConfirmed(card) === false` equivale a ter marcado `declined`** — não é preciso campo extra de contrato.

## Escopo (implemente exatamente isto)

1. **Computado de modo mensal (`proximos-jogos.ts`):**
   - Adicionar `protected readonly isMonthly = computed(() => this.teamContext.activeTeam()?.paymentFrequency === 'mensal');` (se já existir método/computed equivalente no arquivo — verificar — reutilizar sem duplicar). Não alterar `jogos-schedule.ts` nem `buildDailyCards` (manter lógica de projeção/criação de cards exatamente como está).

2. **Template (`proximos-jogos.html`) — branch `@else if (isNextTarget(card))`:**
   - Manter intacto o `<p class="closed-hint">` existente (que já tem textos específicos para mensal e diária). Manter também `<span class="badge badge-confirmed">Presença confirmada</span>` quando `isOwnConfirmed(card)` (ele já existe logo acima dentro do `card-actions` — deixá-lo onde está ou manter no mesmo lugar visual; não duplicar o badge).
   - Envolver o bloco `.rsvp-buttons` atual por `@if (isMonthly()) { ... } @else { ... }`:
     - **Ramo mensal (`isMonthly()` true):**
       - Se `isOwnConfirmed(card)` for **true**: exibir botão único `<button type="button" class="btn-secondary decline-button" [disabled]="submittingId() !== null" (click)="sendOwnRsvp(card, 'declined')">Não vou comparecer</button>` (**texto exato `Não vou comparecer`**). Não exibir botão `Vou comparecer` nem `Não vou` no ramo mensal (o `Não vou comparecer` tem label próprio — evitar dois botões).
       - Se `isOwnConfirmed(card)` for **false** (usuário marcou `declined`): exibir `<p class="own-declined-note">Você marcou que não vai comparecer.</p>` (ou `span` com `role="status"`) + botão `<button type="button" class="btn-secondary undo-decline-button" [disabled]="currentListClosed(card) || submittingId() !== null" (click)="sendOwnRsvp(card, 'confirmed')">Desfazer</button>` (`type="button"`, texto `Desfazer`). Manter o `<p class="closed-hint">` já existente explicando que a lista está fechada quando aplicável (o botão `Desfazer` fica desabilitado quando `currentListClosed(card)`, pois `sendOwnRsvp` já bloqueia `'confirmed'` após corte — preservar essa regra atual do backend).
     - **Ramo `@else` (diária):** manter exatamente o HTML atual de `.rsvp-buttons` (`Vou comparecer` com `lucideCalendarCheck` e `Não vou`), mesmas classes, ordem, condições de `disabled` e chamadas `sendOwnRsvp(card, 'confirmed')`/`sendOwnRsvp(card, 'declined')`. Não alterar nada no ramo `!card.isPersisted` (previsão / `Confirmar data` / `A confirmar pela gestão`).

3. **Regra de desfazer e recarga:**
   - `sendOwnRsvp` já chama `runAction` → `api.sendRsvp` → recarrega cards (`reload` interno — confirmar em `runAction` lendo resto do arquivo: ele já recarrega após sucesso para refletir novo estado). Se `sendOwnRsvp` mantiver guarda `if (status === 'confirmed' && this.currentListClosed(card)) return;`, está correto e consistente com botão desabilitado — **não remover** essa proteção da diária.
   - Externo mensalista: a regra "externo sem resposta = confirmado" já vale na projeção `confirmed` do backend FUT-55 (`game.confirmed` inclui externos ativos sem `declined`); este componente cuida do RSVP da própria usuária logada (como o botão atual faz) — não criar UI para marcar presença de terceiros.

4. **Testes em `proximos-jogos.spec.ts` (na pasta — ajustar apenas casos mensais que esperavam os 2 botões antigos):**
   - Usar setup existente com `provideHttpClientTesting`/`HttpTestingController` (ver padrão de mocks de `ensure-next`/`GET /games` do spec atual — reutilizar helpers existentes). Para mensal com usuário não-declined, mockar `game.confirmed` contendo `{ rsvpId: 'r1', name: '...', isFirstTime: false, userId: <id do usuário mockado em AuthService> }` (espelhando o contrato FUT-55 onde quem não recusou vem em `confirmed`).
   - Testes obrigatórios:
     - **Mensal (usuário em `confirmed`):** aparece `Presença confirmada` e botão com texto exato `Não vou comparecer`; **não** aparece botão de texto `Vou comparecer` nem botão cujo texto seja exatamente `Não vou`. Clicar `Não vou comparecer` envia `POST .../games/{id}/rsvp` com body `{ status: 'declined' }`; ao responder e recarregar a lista com o usuário fora de `confirmed` (simulando RSVP `declined` persistido), aparece `Desfazer` e a nota de não comparecimento.
     - **Mensal (`Desfazer` com lista aberta):** card mensal com usuário fora de `confirmed` e `listClosed: false` (e `closesAt` futuro) mostra `Desfazer` habilitado; clicar dispara `POST .../rsvp` com `{ status: 'confirmed' }` e recarrega voltando ao botão `Não vou comparecer`.
     - **Mensal (`Desfazer` com lista fechada / após início):** `listClosed: true` mantém `Desfazer` desabilitado (e hint existente visível).
     - **Diária:** card diário do próximo jogo mostra `Vou comparecer` e `Não vou` exatamente como antes, não mostra `Não vou comparecer`, e clicar `Vou comparecer` envia `{ status: 'confirmed' }` e clicar `Não vou` envia `{ status: 'declined' }` conforme comportamento atual. Todos os testes legados da diária continuam passando.

## Fora de escopo

- Editar `jogo.ts/html/css`, `sortear-times/**`, `avulsos/**`, `core/**`, `gateway/**` ou `package.json` (a mudança de posição de `Sortear`/`Adicionar avulso` é da FUT-67, que rodará **depois** desta).
- Alterar regra de fechamento de lista (`listClosed`/`closesAt`) ou de sorteio (`draw-teams.ts`) ou inserir RSVP automático.

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `app/src/app/features/jogo/proximos-jogos/**` (ts, html, css e specs dentro desta pasta; nada fora)

## Critérios de Aceite verificáveis

- Em racha mensal, o card do próximo jogo persistido não exibe mais os botões `Vou comparecer` e `Não vou`: exibe **`Não vou comparecer`** quando a usuária está confirmada (ou confirmada por padrão sem `declined`) e exibe estado de não comparecimento + botão **`Desfazer`** quando já marcou `declined` (desabilitado para desfazer após fechamento da lista no início do jogo, conforme regra atual).
- Ações continuam usando `POST /api/teams/{teamId}/games/{gameId}/rsvp` com `{ status: 'declined' }` e `{ status: 'confirmed' }`, com bloqueio de duplo clique por `submittingId()` e recarga real dos cards após sucesso (sem estado otimista).
- Testes Vitest cobrem mensal (não vou + desfazer aberto/fechado) e diária; `cd app && npm run test:run` e `cd app && npm run build` passam sem `any`/NG8022.
- **Racha diária mantém o comportamento atual**: em racha `diaria` os botões `Vou comparecer` (com ícone) e `Não vou` permanecem com mesmos textos, classes, guards de lista fechada e chamadas de API, e a lista de confirmados diária não recebe confirmação implícita.

## Comando de teste e aceite

- Foco durante o desenvolvimento: `cd app && npx ng test --include='src/app/features/jogo/proximos-jogos/*.spec.ts' --watch=false` (ou script vitest equivalente).
- Aceite final (rodar UMA vez): `cd app && npm run test:run` e `cd app && npm run build`.

## Regras de execução e handoff

1. Ler `app/AGENTS.md` antes de editar: `@if`/`@for`, Lucide literal em `imports` (`LucideCalendarCheck` já importado), botões `type="button"`, touch targets ≥44px, sem `any`/`ngModel`.
2. Editar SOMENTE dentro de `app/src/app/features/jogo/proximos-jogos/**`. Se necessário alterar `jogo.html` ou `sortear-times`, NÃO editar — é escopo de FUT-67; deixe registrado no handoff se relevante.
3. Sem `git push`, merge ou commit em `main`. Cuidado com symlink `node_modules`. Deixar alterações na worktree.
4. No final, rode UMA vez o aceite completo e reporte resultado real. Nunca invente teste passando.
5. Handoff final em até 15 linhas nos blocos: `Status` / `Entregue (testado e executado)` / `Escrito mas não verificado` / `Arquivos alterados/criados` / `Testes executados e resultado real` / `Decisão, assunção ou bloqueio`.
