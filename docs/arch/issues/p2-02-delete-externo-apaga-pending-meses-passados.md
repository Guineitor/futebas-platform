# Issue P2-02 — Remover externo apaga mensalidades PENDING de meses passados (perda de histórico de cobrança)

- **ID:** `P2-02`
- **Status:** Aberta (reproduzida em SQL e HTTP real)
- **Severidade:** P2
- **Agente responsável:** `go-developer`
- **Origem:** Smoke HTTP real do harness (`EXTERNAL_DELETE_ERASES_PAST_PENDING_FEE`) em 2026-12-30.

## Descrição

`DeleteExternal` (`gateway/internal/team/externals_repo.go:152`) executa `DELETE FROM monthly_fees WHERE team_id = $1 AND external_id = $2 AND status = 'PENDING'` sem restringir `reference_month`. Apaga débitos mensais pendentes de meses já encerrados. Além disso, `monthlyTargetCents` e `remainingCents` (`gateway/internal/fees/repository.go:106-112`) continuam calculados como `rent - paidCents`, de modo que a soma das linhas pendentes exibidas deixa de bater com o `remainingCents` informado. O próprio comentário do método fala em ajustar presença e mensalidades futuras.

## Passos de reprodução

1. Criar time mensal (meta mensal ex.: R$ 800,00), adicionar externo ativo e garantir geração de `monthly_fees`.
2. Inserir/gerar linha `PENDING` do externo para mês passado (ex.: `reference_month = 2026-11-01`, `amount_cents = 12345`).
3. Chamar `DELETE /api/teams/{teamId}/externals/{externalId}` → 204.

## Comportamento atual

Antes do DELETE: SQL `SELECT count(*), sum(amount_cents) FROM monthly_fees WHERE reference_month='2026-11-01' AND external_id=...` retornou `1|12345`. Após o DELETE: retornou `0|0`. `GET /monthly-fees?month=2026-11` não lista mais o externo (linha não é recriada pois `active=false`), enquanto `remainingCents` não desconta essa diferença.

## Comportamento esperado

Remoção/soft-delete de externo deve remover (ou anular) apenas mensalidades `PENDING` do mês corrente/futuros (ou manter o histórico passado intacto como registro de competência), preservando linhas `PAID` e preservando o histórico financeiro de meses passados coerente com `remainingCents`. Regra exata de competência do mês corrente a documentar em `fees`/`team` (timezone `America/Bahia`).

## Critério de aceite sugerido

- `DELETE FROM monthly_fees ...` restringe por `reference_month >= <primeiro dia do mês corrente>` (ou não apaga mês passado), com parâmetro data calculado no Go em `America/Bahia`.
- Teste SQL com linha `PENDING` em mês passado, mês corrente e mês futuro: após remover externo, passado permanece (e soma de PENDING bate com regra de `remainingCents`), futuros/corrente tratados conforme regra definida; linhas `PAID` intocadas.
- `cd gateway && TEST_DATABASE_URL=... go test -p 1 ./... -count=1` verde e smoke do harness confirmando.

## Prompt para o agente

Corrigir `DeleteExternal` em `gateway/internal/team/externals_repo.go:152` (e checar se a transação recebe `now` — usar `time.Now().In(locBahia)` e truncar ao dia 1 do mês) para não deletar `PENDING` de meses anteriores ao mês corrente. Verificar impacto em `GET /monthly-fees` (`gateway/internal/fees/repository.go` e `generation.go`) garantindo consistência entre linhas pendentes e `remainingCents`. Adicionar teste de integração SQL específico em `gateway/internal/team/` (ou pacote correspondente) com mês passado, corrente e futuro e rodar `go test -p 1 ./... -count=1` com Postgres real.

---

## Execução aprovada (PO 2026-12-30)

Esta issue é o registro de evidência/origem. **Não executar o prompt antigo acima**: a correção e as decisões de produto finais estão especificadas nos arquivos executáveis (com Escopo, Arquivos permitidos, Critérios de Aceite e Prompt do agente):

- `docs/arch/issues/corr2-go-externos-delete-e-recreate-rsvp.md`
