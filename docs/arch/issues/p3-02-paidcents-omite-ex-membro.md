# Issue P3-02 — `paidCents` de `monthly-fees` omite mensalidade paga de quem saiu do time

> **Formato:** issue individual de bug/melhoria de severidade P3 criada a partir de achados reais de pareceres `qa-reviewer` de sessões anteriores, validada contra `main` (`87c14c6`) em 2026-12-29. Sem `.github/ISSUE_TEMPLATE` no projeto e sem GitHub CLI instalado — arquivo individual no padrão de `docs/arch/issues/`.
> **Status de execução:** Correção incluída integralmente no escopo de FUT-24 (que reescreve o cálculo/consulta de `fees` para A1/A3). Não executar em paralelo com FUT-24 (ambas tocam `gateway/internal/fees/**`).

- **ID:** `P3-02`
- **Severidade:** P3 (não bloqueia merge — edge case contábil sem endpoint de remoção de membro hoje, mas diverge da descrição do OpenAPI)
- **Agente responsável:** `go-developer`
- **Absorvida por:** FUT-24 (esta correção JÁ está nos critérios/escopo daquela história no BACKLOG — ver `docs/mvp/BACKLOG.md`)
- **Origem (evidência em log):** Parecer de `qa-reviewer` standalone na re-revisão da FUT-14 (worktree `fut-14-test-schema-isolation`, commit `0669d6e`), sessão `session_33855eb1-3a51-41a6-a8bb-4dd6d414d405` em `2026-12-29 04:44:28`, preservado em `.squad-logs/squad-qa-reviewer-1798530209.log`. Nunca chegou ao orquestrador porque a orquestração leu apenas `tail -n 6` do log e fez merge `667b41f` 5s depois. Texto original: `P3 (não bloqueia): gateway/internal/fees/repository.go:113-130 — paidCents soma apenas membros atuais do LEFT JOIN; se um membro que já pagou sair do time no mês, o valor pago dele deixa de entrar em paidCents — correção sugerida: calcular paidCents via subquery SUM(amount_cents) em monthly_fees filtrada por team_id/reference_month/status='PAID'.`

## Descrição

`GET /api/teams/{teamId}/monthly-fees` calcula `paidCents` somando apenas as linhas retornadas pelo `LEFT JOIN` a partir de `memberships` atuais. Se um membro que já teve sua mensalidade marcada como `PAID` tiver seu vínculo removido de `memberships`, a linha paga em `monthly_fees` deixa de aparecer no JOIN e `paidCents` diminui, fazendo `remainingCents` subir indevidamente — divergindo de `docs/arch/openapi-slice1.yaml` que define `paidCents` como "Soma de amountCents das mensalidades com status PAID no mês". (Hoje não há endpoint de sair/remover membro, exigindo remoção direta no banco ou futura feature — por isso P3.)

## Passos de reprodução

1. Com Postgres de teste (`TEST_DATABASE_URL`), criar time mensal e membros A (tesoureira) e B; gerar as mensalidades do mês.
2. Dar baixa manual (`POST .../monthly-fees/{B}/settle`) na mensalidade de B → `paidCents` passa a incluir `amount_cents` de B.
3. Remover a linha de B em `memberships` direto via SQL (`DELETE FROM memberships WHERE team_id=$1 AND user_id=$2`).
4. Chamar de novo `GET .../monthly-fees` e observar `paidCents` e `remainingCents`.

## Comportamento atual (verificado no código)

`gateway/internal/fees/repository.go:110-116` parte de `memberships m` com `LEFT JOIN monthly_fees` e `:127-130` acumula `res.PaidCents` iterando apenas os itens desse JOIN; `:137` calcula `RemainingCents` sobre esse valor incompleto.

## Comportamento esperado

`paidCents` reflete `COALESCE(SUM(amount_cents), 0)` de todas as linhas `monthly_fees` com `status = 'PAID'` para aquele `(team_id, reference_month)`, independentemente de a pessoa continuar ou não em `memberships` (e idem para `fees`/histórico não sumir silenciosamente — no mínimo o total `paidCents`/`remainingCents` deve ser calculado direto da tabela `monthly_fees`).

## Critérios de aceite da correção

- Teste SQL de integração com `TEST_DATABASE_URL` reproduz o cenário (membro paga → `paidCents = X` → membership removida no SQL → `paidCents` continua `X` e `remainingCents` não aumenta).
- `paidCents` é calculado por agregação SQL sobre `monthly_fees` `PAID` de `(team_id, reference_month)` (subquery ou query dedicada), não somando apenas as linhas do JOIN de membros atuais.
- `cd gateway && gofmt -l internal/fees` vazio, `go vet ./...` e `go test ./...` passam sem `TEST_DATABASE_URL` (com testes unitários de regra/fake cobrindo agregação) e passam com `TEST_DATABASE_URL` quando definido.

- Arquivos permitidos: `gateway/internal/fees/**` (repositório/service e testes do pacote; proibido OpenAPI/`main.go`/migrations)
- Comando de teste: `cd gateway && gofmt -l internal/fees (vazio) && go vet ./... && go test ./... (e TEST_DATABASE_URL local quando disponível)`

## Prompt para o agente de IA

> **AVISO DE NÃO DUPLICIDADE:** esta P3 já é executada dentro de **FUT-24**. Para aplicar a correção oficial, use o prompt da própria FUT-24 (`fut-24-fees-a1-externos`). O prompt abaixo serve SOMENTE se você quiser executar esta P3 **isoladamente ANTES de abrir FUT-24** (worktree própria da `main` anterior a FUT-24, nunca em paralelo com ela); se FUT-24 já estiver mergeada, não gere diff artificial — apenas valide com os testes e reporte já corrigida.

```text
Use em sessão NOVA: kimi -w p3-02-paidcents-ex-membro --agent go-developer
Modelo: K3.2 Flash, /effort high. Não chame subagentes. Proibido git push, merge ou commit em main.
Implemente SOMENTE a correção P3-02 abaixo.
Leia apenas: `gateway/internal/fees/**` (repositório/service e testes do pacote; proibido OpenAPI/`main.go`/migrations) (e testes do mesmo diretório), docs/mvp/BACKLOG.md (regras do Lote 5) e, para Angular, app/AGENTS.md. Não varra o repositório nem edite OpenAPI/gateway se for frontend (ou app/ se for backend).
Agente/papel: go-developer
Título: `paidCents` de `monthly-fees` omite mensalidade paga de quem saiu do time
Severidade: P3
Escopo desta correção: Em `gateway/internal/fees/repository.go`, trocar o cálculo de `res.PaidCents` para consulta/subquery SQL independente do JOIN de `memberships`: `SELECT COALESCE(SUM(amount_cents), 0)::bigint FROM monthly_fees WHERE team_id = $1 AND reference_month = $2 AND status = 'PAID'` (pode ser subquery no SELECT principal do resumo ou segunda query na mesma chamada transacional). Manter o resto da resposta e testes de `fees` passando — se a versão do código já tiver sido atualizada por FUT-24, apenas adicionar o teste de regressão SQL que falta caso FUT-24 já tenha corrigido (ver `absorption_note`).
Comportamento esperado: `paidCents` reflete `COALESCE(SUM(amount_cents), 0)` de todas as linhas `monthly_fees` com `status = 'PAID'` para aquele `(team_id, reference_month)`, independentemente de a pessoa continuar ou não em `memberships` (e idem para `fees`/histórico não sumir silenciosamente — no mínimo o total `paidCents`/`remainingCents` deve ser calculado direto da tabela `monthly_fees`).
Critérios de aceite: Teste SQL de integração com `TEST_DATABASE_URL` reproduz o cenário (membro paga → `paidCents = X` → membership removida no SQL → `paidCents` continua `X` e `remainingCents` não aumenta). | `paidCents` é calculado por agregação SQL sobre `monthly_fees` `PAID` de `(team_id, reference_month)` (subquery ou query dedicada), não somando apenas as linhas do JOIN de membros atuais. | `cd gateway && gofmt -l internal/fees` vazio, `go vet ./...` e `go test ./...` passam sem `TEST_DATABASE_URL` (com testes unitários de regra/fake cobrindo agregação) e passam com `TEST_DATABASE_URL` quando definido.
Regras invioláveis: Go net/http + pgx SQL parametrizado, zero dependência nova, RBAC/membership SQL, testes unitários offline + SQL TEST_DATABASE_URL com t.Skip só sem banco, não tocar 002/003 nem migrations existentes (migration 004 já existe).
Comando de aceite: cd gateway && gofmt -l internal/fees (vazio) && go vet ./... && go test ./... (e TEST_DATABASE_URL local quando disponível)
Proibido editar arquivos fora da lista "Arquivos permitidos" — se precisar, pare e reporte bloqueio. Rode testes focados durante desenvolvimento e UMA vez o comando completo de aceite no fim, reportando resultado real em handoff ≤15 linhas (Status / Entregue testado / Não verificado / Arquivos / Testes e resultado / Bloqueio).
```
