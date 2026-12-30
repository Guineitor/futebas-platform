# Issue P3-03 — OpenAPI documenta resposta `422` em settle de mensalidade que o backend nunca emite

> **Formato:** issue individual de bug/melhoria de severidade P3 criada a partir de achados reais de pareceres `qa-reviewer` de sessões anteriores, validada contra `main` (`87c14c6`) em 2026-12-29. Sem `.github/ISSUE_TEMPLATE` no projeto e sem GitHub CLI instalado — arquivo individual no padrão de `docs/arch/issues/`.
> **Status de execução:** Correção incluída no delta de OpenAPI de FUT-19 (que é a única dona de `openapi-slice1.yaml` na onda inicial). Não abrir worktree paralela editando OpenAPI.

- **ID:** `P3-03`
- **Severidade:** P3 (documentação/contrato — divergência sem impacto funcional de runtime)
- **Agente responsável:** `go-developer`
- **Absorvida por:** FUT-19 (esta correção JÁ está nos critérios/escopo daquela história no BACKLOG — ver `docs/mvp/BACKLOG.md`)
- **Origem (evidência em log):** Parecer de `qa-reviewer` standalone na branch `fut-13-periodicidade-base`, sessão `session_d87cf783-acab-4d73-852c-5976ca74ee53` em `2026-12-28 22:29:43` (também em `bash-abnd4q35/output.log` e `.squad-logs/squad-qa-reviewer-1798507725.log`). Texto original: `P3 (recomendação, não bloqueia): docs/arch/openapi-slice1.yaml:332 — POST .../settle documenta resposta 422 sem cenário de uso definido na spec (poderia restringir a 400); remover ou justificar em FUT-14.` Não foi removido nem justificado em FUT-14.

## Descrição

A rota `POST /api/teams/{teamId}/monthly-fees/{userId}/settle` declara no contrato a resposta `422 Unprocessable` sem descrever qual cenário a produz. No código real de `fees`, erros de validação (ex.: `month` inválido) são mapeados para `400 Bad Request` (`VALIDATION_ERROR`), não `422`.

## Passos de reprodução

1. Ler em `docs/arch/openapi-slice1.yaml` (bloco atual por volta da linha 360) a lista `responses` de `/api/teams/{teamId}/monthly-fees/{userId}/settle`: contém `"422": { $ref: "#/components/responses/Unprocessable" }`.
2. Buscar em `gateway/internal/fees/` o código de status `422` / `http.StatusUnprocessableEntity`: `service.go` e `handler.go` retornam `400` para parâmetro inválido e `403` para papel — nenhum fluxo de negócio retorna `422`.
3. Confirmar via chamada real/teste com `month: "mês-errado"` ao endpoint: resposta HTTP é `400`, não `422`.

## Comportamento atual (verificado no código)

`docs/arch/openapi-slice1.yaml:360` (posição atual em `main` `87c14c6`; era `:332` na época da FUT-13) contém `"422": { $ref: "#/components/responses/Unprocessable" }` dentro de `POST /api/teams/{teamId}/monthly-fees/{userId}/settle`. Em `gateway/internal/fees/service.go` e `handler.go` os erros de entrada retornam apenas `400`.

## Comportamento esperado

OpenAPI para esse `settle` documenta exatamente os códigos HTTP emitidos pelo backend (`200`, `400`, `401`, `403`, `404`), sem `422` órfão (ou com cenário real — como não há cenário, remover `422`).

## Critérios de aceite da correção

- `POST /api/teams/{teamId}/monthly-fees/{userId}/settle` em `docs/arch/openapi-slice1.yaml` não possui a chave `"422"` em `responses`, mantendo `"200"`, `"400"`, `"401"`, `"403"` e `"404"` (e refs `$ref` válidas).
- YAML parseia sem erro e nenhuma outra rota existente teve seus status alterados por engano (rotas como `POST /games` e `POST /rsvp` que REALMENTE emitem `422`/`409` continuam com seus status).
- `gateway/internal/fees` não foi alterado para inventar status 422.

- Arquivos permitidos: `docs/arch/openapi-slice1.yaml` (SOMENTE remover a linha `"422"` de `/api/teams/{teamId}/monthly-fees/{userId}/settle`)
- Comando de teste: `Validar YAML com parser local (ex.: python3 + yaml, ou Go test que carregue o arquivo se houver) e `cd gateway && go test ./...` (garantia de não regressão, sem alterar Go).`

## Prompt para o agente de IA

> **AVISO DE NÃO DUPLICIDADE:** esta P3 já é executada dentro de **FUT-19**. Para aplicar a correção oficial, use o prompt da própria FUT-19 (`fut-19-contrato-lote5`). O prompt abaixo serve SOMENTE se você quiser executar esta P3 **isoladamente ANTES de abrir FUT-19** (worktree própria da `main` anterior a FUT-19, nunca em paralelo com ela); se FUT-19 já estiver mergeada, não gere diff artificial — apenas valide com os testes e reporte já corrigida.

```text
Use em sessão NOVA: kimi -w p3-03-openapi-422-settle --agent go-developer
Modelo: K3.2 Flash, /effort high. Não chame subagentes. Proibido git push, merge ou commit em main.
Implemente SOMENTE a correção P3-03 abaixo.
Leia apenas: `docs/arch/openapi-slice1.yaml` (SOMENTE remover a linha `"422"` de `/api/teams/{teamId}/monthly-fees/{userId}/settle`) (e testes do mesmo diretório), docs/mvp/BACKLOG.md (regras do Lote 5) e, para Angular, app/AGENTS.md. Não varra o repositório nem edite OpenAPI/gateway se for frontend (ou app/ se for backend).
Agente/papel: go-developer
Título: OpenAPI documenta resposta `422` em settle de mensalidade que o backend nunca emite
Severidade: P3
Escopo desta correção: Remover exclusivamente a entrada `"422"` da lista de responses de `/api/teams/{teamId}/monthly-fees/{userId}/settle` em `docs/arch/openapi-slice1.yaml` e validar que o arquivo continua YAML 3.0 válido. Se estiver rodando após FUT-19 e a linha já tiver sido removida por ela, não fazer diff artificial — rodar verificação YAML e reportar 'já resolvido por FUT-19'.
Comportamento esperado: OpenAPI para esse `settle` documenta exatamente os códigos HTTP emitidos pelo backend (`200`, `400`, `401`, `403`, `404`), sem `422` órfão (ou com cenário real — como não há cenário, remover `422`).
Critérios de aceite: `POST /api/teams/{teamId}/monthly-fees/{userId}/settle` em `docs/arch/openapi-slice1.yaml` não possui a chave `"422"` em `responses`, mantendo `"200"`, `"400"`, `"401"`, `"403"` e `"404"` (e refs `$ref` válidas). | YAML parseia sem erro e nenhuma outra rota existente teve seus status alterados por engano (rotas como `POST /games` e `POST /rsvp` que REALMENTE emitem `422`/`409` continuam com seus status). | `gateway/internal/fees` não foi alterado para inventar status 422.
Regras invioláveis: Go net/http + pgx SQL parametrizado, zero dependência nova, RBAC/membership SQL, testes unitários offline + SQL TEST_DATABASE_URL com t.Skip só sem banco, não tocar 002/003 nem migrations existentes (migration 004 já existe).
Comando de aceite: Validar YAML com parser local (ex.: python3 + yaml, ou Go test que carregue o arquivo se houver) e `cd gateway && go test ./...` (garantia de não regressão, sem alterar Go).
Proibido editar arquivos fora da lista "Arquivos permitidos" — se precisar, pare e reporte bloqueio. Rode testes focados durante desenvolvimento e UMA vez o comando completo de aceite no fim, reportando resultado real em handoff ≤15 linhas (Status / Entregue testado / Não verificado / Arquivos / Testes e resultado / Bloqueio).
```
