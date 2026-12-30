# Issue P3-08 — Foco inicial/focus trap nos modais novos (`TaskPaymentModal` e `SortearTimes`)

- **ID:** `P3-08`
- **Status:** Aberta (não bloqueante)
- **Severidade:** P3 (acessibilidade de teclado)
- **Agente responsável:** `frontend-angular`
- **Origem:** Pareceres `qa-reviewer` em FUT-29 e FUT-31 (Lote 5).

## Descrição

Os modais `TaskPaymentModal` (`app/src/app/features/rachas/task-payment/task-payment-modal.ts`) e `SortearTimes` (`app/src/app/features/jogo/sortear-times/sortear-times.ts`) abrem sem mover o foco para dentro do diálogo e sem prender/restaurar foco ao fechar. Em `SortearTimes` também há `game.confirmed.map` sem fallback (`game.confirmed ?? []` é mais defensivo).

## Passos de reprodução

1. Abrir o modal de pagamento por tarefa ou o modal de sortear times via teclado.
2. Pressionar `Tab` repetidamente e observar que o foco pode escapar para controles atrás do modal.

## Comportamento atual

Foco permanece no botão que abriu o modal; não há foco inicial nem restauração ao fechar.

## Comportamento esperado

Ao abrir, foco vai para o título ou botão Fechar do modal; `Tab`/`Shift+Tab` ficam contidos no diálogo; ao fechar (botão ou `Esc`), foco retorna ao botão acionador (sem dependência de `zone.js`, compatível com Angular zoneless).

## Critério de aceite sugerido

- Specs Vitest verificando foco inicial ao abrir e retorno de foco ao fechar nos dois componentes, com `npm run test:run` e `npm run build` verdes.

## Evidência adicional de integração real (2026-12-30 — não duplicar issue)

O E2E em Chromium headless real (harness `scripts/qa-integration.sh`) confirmou a falha de Esc/foco em `TaskPaymentModal`: logo após abrir o modal, o `activeElement` continuou no botão acionador `"Pagar com tarefa"` fora de `.modal-panel` (`focusInsideDialogOnOpen: false`) e pressionar `Escape` não fechou o modal (`modalClosedByImmediateEscape: false`), pois `(keydown.escape)="close()"` está no `div.modal-panel` (`task-payment-modal.html:8`) e não em `document:keydown.escape`. A correção desta P3-08 deve mover o handler de Escape para o `document` e garantir foco inicial dentro do modal e focus trap.

---

## Execução aprovada (PO 2026-12-30)

Esta issue é o registro de evidência/origem. **Não executar o prompt antigo acima**: a correção e as decisões de produto finais estão especificadas nos arquivos executáveis (com Escopo, Arquivos permitidos, Critérios de Aceite e Prompt do agente):

- `docs/arch/issues/corr3-fe-modais-foco-escape.md`
