# Issue P2-04 — `ensure-next` engatilha jogo a menos de 48h que já nasce com lista fechada (`Vou comparecer` desabilitado)

- **ID:** `P2-04`
- **Status:** Aberta (reproduzida via HTTP real na data de hoje)
- **Severidade:** P2
- **Agente responsável:** `go-developer`
- **Origem:** Sonda HTTP real em 2026-12-30 08:40 (Bahia) com racha mensal `quarta-feira` às `20:00` — `/tmp/caixa-monthly-probe.json`.

## Descrição

B2/B3 exige exibir os próximos jogos esperados com opção de confirmar presença no próximo racha. `NextOccurrences` (`gateway/internal/booking/calendar.go:66-84`) filtra apenas `starts_at` estritamente futuro, ignorando a janela de corte de 48h (`closes_at = starts_at - 48h`, gravado em `ensureGameDateTx`, `schedule_repo.go:94`). Quando o racha cai no próprio dia ou a menos de 48h com horário ainda futuro, a primeira reserva criada já nasce com `closes_at` no passado e `listClosed: true`. A UI mensal exibe exatamente os resultados de `ensure-next` como os 2 próximos cards (`proximos-jogos.ts`) e só libera presença no próximo card — que já está fechado.

## Passos de reprodução

1. Na quarta-feira 30/12 às 08:40 (America/Bahia), criar racha mensal `weekday: 'quarta-feira'`, `startTime: '20:00'`.
2. Chamar `POST /api/teams/{teamId}/games/ensure-next` e tentar RSVP `{"status":"confirmed"}` no primeiro jogo retornado.

## Comportamento atual

`ensure-next` retorna 1º jogo com `startsAt: '2026-12-30T23:00:00Z'` (hoje 20:00) e `closesAt: '2026-12-28T23:00:00Z'`, `listClosed: true`, `confirmedCount: 0`. Tentativas de RSVP por presidente, tesoureira e membro retornam `409 {"error":{"code":"LIST_CLOSED","message":"Lista fechada 48 horas antes do jogo."}}`. Consequentemente, Caixa no mesmo jogo falha com `422 NO_CONFIRMED_RSVP`.

## Comportamento esperado

As 3 reservas engatilhadas (`ensure-next`) e os próximos jogos exibidos para confirmação de presença devem priorizar ocorrências cuja lista ainda não fechou (ou seja, `closes_at` futuro, respeitando a regra de corte de 48h da pelada), sem alterar o comportamento idempotente para jogos já persistidos. Se a regra de produto preferir listar a ocorrência fechada de hoje apenas como informação, o card alvo de RSVP/engatilhamento deve ser explicitamente definido — recomendação: `NextOccurrences`/`EnsureNext` selecionar ocorrências com `starts_at - 48h > now` (ou corte parametrizado coerente com o produto).

## Critério de aceite sugerido

- `NextOccurrences` (ou `EnsureNext`) não devolve como próximo alvo de presença uma ocorrência com `closes_at <= now`, respeitando fuso `America/Bahia`.
- Preservar idempotência de jogos já existentes (reuso por `(team_id, starts_at)` sob advisory lock).
- Teste unitário de `calendar_test.go` com `now` na manhã do próprio dia do racha garantindo que 1º alvo de RSVP tem lista aberta; teste HTTP real confirmando RSVP 200 no 1º card mensal (salvo regra explícita de produto em contrário).
- Alinhar descrição do endpoint `ensure-next` em `docs/arch/openapi-slice1.yaml` se o critério de seleção mudar.

## Prompt para o agente

Corrigir a geração das próximas reservas para o engatilhamento de presença em `gateway/internal/booking/calendar.go` (`NextOccurrences`) e/ou `schedule_service.go`/`schedule_repo.go` para não selecionar como próximas 3 reservas alvo de confirmação ocorrências cujo `closes_at` (`starts_at - 48h`) já passou, mantendo idempotência e fuso `America/Bahia`. Validar impacto nos testes existentes de `booking` e `gateway/internal/booking/calendar_test.go` (atualizar apenas se o comportamento antigo estiver errado conforme esta issue, sem enfraquecer RBAC/idempotência). Atualizar OpenAPI se aplicável e rodar `go test -p 1 ./... -count=1` com Postgres real e `./scripts/qa-integration.sh --project futebas-qa-p2-04`.

---

## Execução aprovada (PO 2026-12-30)

Esta issue é o registro de evidência/origem. **Não executar o prompt antigo acima**: a correção e as decisões de produto finais estão especificadas nos arquivos executáveis (com Escopo, Arquivos permitidos, Critérios de Aceite e Prompt do agente):

- `docs/arch/issues/corr2-go-ensure-next-janela-e-corte-mensal.md`
