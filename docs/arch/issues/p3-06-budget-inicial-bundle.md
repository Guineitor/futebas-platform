# Issue P3-06 — Warning de budget inicial do bundle Angular acima de 500 kB

- **ID:** `P3-06`
- **Status:** **RESOLVIDA/VERIFICADA na `main` ao fechar Lote 1** — `npm run build` final gerou `Initial total 499.21 kB` sem warning de budget (a remoção do `LucideHeart` em FUT-20 compensou os ícones adicionados). Mantida apenas para rastreio.
- **Severidade:** P3 (não bloqueante — `maximumError` é `1MB`; build termina com exit code 0)
- **Agente responsável:** `frontend-angular` (avaliar importação/estilos ou orçamento)
- **Origem:** Parecer de `qa-reviewer` na branch `fut-21-icones-charge-button` (Lote 5, FUT-21), confirmado também por build em `main` após inclusão de ícones Lucide (`LucideHandCoins`/`LucideCopy`).

## Descrição

`npm run build` emite `WARNING] bundle initial exceeded maximum budget. Budget 500.00 kB was not met by 2.42 kB with a total of 502.42 kB.` em `app/angular.json` (`budgets` do target `build`: `initial` com `maximumWarning: '500kB'` e `maximumError: '1MB'`). O Lote 5 adiciona vários novos ícones Lucide (shufle, calendar-check, user-plus, etc.), o que pode ampliar o excesso do warning nos próximos lotes.

## Passos de reprodução

1. Na raiz do projeto (`main` com Lote 5), rodar `cd app && npm run build`.
2. Observar warning de budget `initial` acima de `500.00 kB` no sumário do build.

## Comportamento atual

Build passa (exit 0), mas emite warning de budget inicial excedido (~502,42 kB na FUT-21).

## Comportamento esperado

Build sem warning de budget inicial (ou budget revisado conscientemente pelo Tech Lead após medir tree-shaking/imports estáticos Lucide), mantendo `npm run build` exit 0.

## Critério de aceite sugerido

- `cd app && npm run build` executa sem `WARNING` de `bundle initial` e com `maximumError` inalterado ou justificado.
