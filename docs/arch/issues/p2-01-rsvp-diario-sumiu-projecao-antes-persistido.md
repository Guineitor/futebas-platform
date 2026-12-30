# Issue P2-01 — Modo diário perde botões de presença quando card 0 é projeção e card 1 é jogo persistido

- **ID:** `P2-01`
- **Status:** Aberta (reproduzida em navegador headless real)
- **Severidade:** P2
- **Agente responsável:** `frontend-angular`
- **Origem:** E2E browser do harness (`e2e_browser.mjs`) em 2026-12-30 — check `Daily card i=0 projeção e cards[1] jogo persistido`.

## Descrição

Contradição de escopo + implementação: o spec falava em "RSVP apenas no próximo jogo persistido (1º card)", e o FUT-30 (`docs/arch/issues/fut-30-b2-b3-proximos-jogos-componente.md`) misturou as duas leituras. No código, `app/src/app/features/jogo/proximos-jogos/proximos-jogos.html` renderiza botões de presença em `!card.isPersisted` (projeção com "Confirmar data") e `@else if (i === 0)` para RSVP. Já `emitNext()` em `proximos-jogos.ts` emite o **primeiro card persistido em qualquer posição** (`cards().find(c => c.isPersisted && c.gameId !== null)`), que alimenta sorteio, avulsos e convidadas no `jogo.html`. No diário (`buildDailyCards`), basta existir uma data manual persistida entre duas projeções (ou posterior à projeção 1 e anterior à projeção 2) para o card `i=0` ser projeção e o jogo persistido cair em `i=1` — aí **nenhum card tem RSVP**, enquanto sorteio e convidadas apontam para o jogo sem RSVP.

## Passos de reprodução

1. Criar racha `diaria` com agenda semanal (ex.: domingo 20:00).
2. Persistir via API/SQL um jogo manual para `proj1 + 24h` (data entre a 1ª projeção `proj1` e a 2ª `proj2`).
3. Abrir guia Jogos no navegador.

## Comportamento atual

Evidência real do E2E: 2 cards renderizados — card 0 `"03/01/2027, 20:00 ... Previsão A confirmar pela gestão Confirmar data"` e card 1 `"04/01/2027, 20:00 ... 0 confirmadas"` — com `attendButtonsPerCard: [0, 0]`. Jogo persistido existe (`gameId` emitido para `nextGameChange`) mas não tem botão "Vou comparecer".

## Comportamento esperado

O mesmo jogo persistido que recebe sorteio/avulsos/convidadas (`nextGameChange`) é exatamente o jogo que exibe os botões de presença ("Vou comparecer"/"Não vou"), tanto no mensal quanto no diário. Projeções ainda não persistidas mostram apenas "Confirmar data" (para gestor), nunca suprimem o RSVP do próximo jogo persistido.

## Critério de aceite sugerido

- Extrair referência do `nextPersistedIndex` (índice do primeiro `card.isPersisted && card.gameId`) e usar a mesma referência tanto no `@if` de RSVP do template quanto em `emitNext()` — eliminar `i === 0` como critério de jogo alvo.
- Spec Angular reproduzindo a ordem `[projeção (i=0), persistido (i=1)]` e assertando botão RSVP presente no card 1 e ausente no card 0.
- `cd app && npm run test:run && npm run build` verde e E2E browser do harness passando sem `[0, 0]`.

## Prompt para o agente

Corrigir a divergência entre card de RSVP e `nextGameChange` em `app/src/app/features/jogo/proximos-jogos/proximos-jogos.ts` e `proximos-jogos.html`. Definir computed `nextPersistedCardId`/`nextPersistedIndex` único (mesmo objeto emitido por `nextGameChange`) e condicionar o bloco de presença àquele `card` (não a `i === 0`), alinhando também `listClosed` do badge com `currentListClosed(card)`. Adicionar spec cobrindo o cenário em que card 0 não é persistido e card 1 é persistido. Seguir `app/AGENTS.md`, rodar `npm run test:run` e `npm run build`.

---

## Execução aprovada (PO 2026-12-30)

Esta issue é o registro de evidência/origem. **Não executar o prompt antigo acima**: a correção e as decisões de produto finais estão especificadas nos arquivos executáveis (com Escopo, Arquivos permitidos, Critérios de Aceite e Prompt do agente):

- `docs/arch/issues/corr2-fe-proximos-jogos-rsvp-e-listclosed.md`
