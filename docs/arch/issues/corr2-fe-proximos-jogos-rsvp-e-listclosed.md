# Issue CORR2-FE — `ProximosJogos` mostra RSVP no alvo real (`nextGameChange`) e textos de fechamento coerentes por frequência

- **ID:** `CORR2-FE` (executa `P2-01` + alinhamento de rótulos ao corte mensal decidido pelo PO)
- **Status:** Concluída (mergeada na `main` em 2026-12-31)
- **Severidade:** P2
- **Agente responsável:** `frontend-angular`
- **Origem:** `docs/arch/issues/p2-01-rsvp-diario-sumiu-projecao-antes-persistido.md` (reproduzido em Chromium real com `attendButtonsPerCard: [0, 0]`) e decisão PO: mensal fecha lista em `startsAt`, diária mantém 48h.

## História
Como membro de um racha diário ou mensal, quero ver os botões "Vou comparecer"/"Não vou" no card do próximo jogo persistido mesmo quando o primeiro card é uma previsão ainda não confirmada, e entender corretamente quando a lista fecha.

## Escopo
1. **Alinhar critério do template com `emitNext()` (`proximos-jogos.ts` e `proximos-jogos.html`):**
   - Hoje `emitNext()` (linha ~182) emite `nextGameChange` com o primeiro card que satisfaz `card.isPersisted && card.gameId !== null` (pode estar em qualquer índice), enquanto o template (`proximos-jogos.html` linha ~46) só mostra os botões RSVP em `@else if (i === 0)`. Quando `cards` é `[projeção (i=0), jogo persistido (i=1)]`, nenhum card renderiza RSVP (`[0, 0]`) e sorteio/convidadas apontam para o jogo persistido.
   - Criar predicado único (ou computed `nextTargetGameId = computed(() => this.cards().find((c) => c.isPersisted && c.gameId !== null)?.gameId ?? null)` + método `isNextTarget(card: DailyCardModel): boolean` — ou computed do próprio objeto — sem duplicar critérios divergentes) usado tanto pelo template quanto preferencialmente por `emitNext()` (ou `emitNext()` usando exatamente o mesmo predicado). Substituir `@else if (i === 0)` por `@else if (isNextTarget(card))` (ou equivalente limpo). Continuar `@if (!card.isPersisted)` com botão "Confirmar data" para projeções (inclusive card 0 projeção).
   - No caso normal `[persistido0, persistido1, ...]`, RSVP continua apenas no 1º card (índice 0) — não quebrar FUT-30. No caso `[projeção, persistido]`, projeção tem "Confirmar data" e card 1 persistido tem os botões RSVP (e `.attend-button` disabled quando `currentListClosed(card)`).
2. **Quantidade variável de jogos no mensal (`proximos-jogos.ts`):**
   - Ramo mensal já faz `games.slice(0, 2)` de `ensureNext` — manter exibição dos primeiros 2 cards retornados (quando backend devolver 1 jogo por causa da janela de vencimento, exibir 1 card sem forçar 2 placeholders falsos; quando devolver 2+, exibir 2). `emitNext()` continua emitindo o primeiro persistido (ou `null` se lista vazia).
   - Garantir que quando `cards` tiver exatamente 1 jogo persistido, tudo renderiza normalmente.
3. **Texto de lista fechada coerente (`proximos-jogos.html` e `jogo.ts`):**
   - Em `proximos-jogos.html`, o `.closed-hint` hoje diz fixo `"A lista de presença fechou 48 horas antes do início do jogo. Você ainda pode marcar \"Não vou\"."`. Tornar dinâmico: quando `teamContext.activeTeam()?.paymentFrequency === 'mensal'`, usar `"A lista de presença fecha no horário de início do jogo e já está fechada. Você ainda pode marcar \"Não vou\"."` (ou `"A lista de presença fecha no início do jogo."` de forma clara quando fechada: `"A lista de presença está fechada desde o horário de início do jogo. Você ainda pode marcar \"Não vou\"."`); para diária manter texto atual de 48h.
   - Em `app/src/app/features/jogo/jogo.ts` (~linha 196), onde trata erro de convidada recusado por lista fechada com texto fixo de 48h (`'A lista fechou 48 horas antes do início do jogo...'`), tornar neutro/dinâmico conforme `paymentFrequency` disponível no componente (ex.: se frequência for mensal usar mensagem sem 48h; se não souber a frequência ou for diária, manter/mensagem neutra coerente sem quebrar testes existentes de `jogo` — rodar spec de `jogo`).

## Fora de escopo
- Qualquer backend, `sortear-times/**`, `rachas/**`, `caixa/**`, `scripts/**`, mudanças de contrato HTTP (usa `game.listClosed` e `game.closesAt` que já vêm da API).

## Arquivos permitidos (pode criar/editar SOMENTE estes)
- `app/src/app/features/jogo/proximos-jogos/**` (`proximos-jogos.ts`, `proximos-jogos.html`, `proximos-jogos.css` se necessário, `proximos-jogos.model.ts` se necessário, `jogos-schedule.ts` e `*.spec.ts` dessa pasta)
- `app/src/app/features/jogo/jogo.ts` (apenas a mensagem do erro de lista fechada) e `app/src/app/features/jogo/jogo.spec.ts` (ou arquivo de spec que cubra essa mensagem, somente se precisar ajustar expectativa)
- `app/src/app/features/jogo/jogo.html` (SOMENTE se houver texto fixo de "48 horas" exibido em card de lista fechada — verificar com grep antes; não tocar em outras partes)

## Critérios de Aceite
1. Spec determinístico para diária com cards `[projeção, persistido]`: renderiza 2 cards, card 0 tem `.confirm-date-button` e **0** `.attend-button`, card 1 tem `.attend-button` e `.decline-button`, e `nextGameChange` emitiu o `gameId` do card 1. Também testar `[persistido0, persistido1]` → RSVP só no card 0 e `nextGameChange` = id do card 0.
2. Caso com 1 único jogo persistido no mensal renderiza 1 card com botões RSVP (se `listClosed=false`) e `nextGameChange` com seu `gameId`; `listClosed=true` mantém `.attend-button` desabilitado e hint visível.
3. Texto de fechamento em `proximos-jogos` exibe referência a "início" (sem "48 horas") para time `mensal` e mantém "48 horas" para `diaria`.
4. `cd app && npm run test:run` e `cd app && npm run build` passam reais; regras de `app/AGENTS.md` respeitadas.

## Prompt para o agente
```text
Implemente SOMENTE a issue CORR2-FE descrita em docs/arch/issues/corr2-fe-proximos-jogos-rsvp-e-listclosed.md (leia este arquivo primeiro e leia app/AGENTS.md + README.md do app conforme manda app/AGENTS.md).
Leia apenas: issue, app/AGENTS.md, app/package.json, arquivos de app/src/app/features/jogo/proximos-jogos/ e app/src/app/features/jogo/jogo.ts (+ specs correspondentes de jogo/ para checar texto de 48h, usando grep). Não varra o repo.

Agente/papel: frontend-angular (Angular 22 zoneless, Signals, OnPush default, sem ngModel/any/$any).
Contexto: hoje emitNext() em proximos-jogos.ts usa cards().find(c => c.isPersisted && c.gameId !== null) enquanto proximos-jogos.html usa @else if (i === 0). Alinhar ambos ao MESMO predicado (primeiro card persistido com gameId não nulo, ex.: computed nextTargetGameId + método isNextTarget ou comparação por gameId). Manter bloco de projeção (!card.isPersisted) com "Confirmar data" como está. Manter slice(0,2) do mensal e slice/lista diária atual.
Textos: closed-hint dinâmico via teamContext.activeTeam()?.paymentFrequency — mensal sem menção a 48h (fala em horário de início do jogo); diária mantém texto de 48h. Em jogo.ts (~linha 196) ajustar mensagem de LIST_CLOSED para não afirmar 48h quando time for mensal (ou usar mensagem neutra "A lista de presença está fechada para este jogo." para ambos se spec de jogo for ajustado de forma mínima — preferível dinâmico se paymentFrequency já estiver disponível no componente jogo.ts).
Não alterar assinaturas de outputs (nextGameChange etc.) nem payloads HTTP.

Arquivos permitidos: exatamente a lista "Arquivos permitidos" da issue (proximos-jogos/**, mensagem pontual em jogo.ts e spec correspondente; jogo.html só se contiver texto fixo de 48h necessário à correção). Não tocar em sortear-times/ nem outras pastas.
Execução: node 22 já disponível; não rodar npm install. Durante dev: cd app && npx ng test --include='src/app/features/jogo/**/*.spec.ts' --watch=false (ou fallback npm run test:run). No fim UMA vez: cd app && npm run test:run && npm run build. Informe resultado real (exit codes, nº de specs).
PROIBIDO git commit/push/merge. Deixar alterações na worktree para orquestrador commitar. Responder com arquivos alterados, resumo e resultado real dos comandos.
```
