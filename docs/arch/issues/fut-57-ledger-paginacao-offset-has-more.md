# FUT-57 — `ledger` Go: paginação por `limit`/`offset` e `hasMore` em `GET /api/teams/{teamId}/ledger`

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-57-ledger-paginacao --agent go-developer`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes.
> **Pré-condição obrigatória:** **FUT-53** mergeada na `main` local (contrato `offset`/`hasMore` em `GET /ledger` congelado no OpenAPI). Pode rodar em paralelo com: **FUT-54, FUT-55, FUT-56** e todas as issues Angular da Wave 2 (inclusive FUT-68, que usa `HttpTestingController`).

Implemente SOMENTE a issue FUT-57 abaixo.

Leia apenas (PROIBIDO ler `BACKLOG.md` inteiro ou varrer o repo): `gateway/internal/ledger/handler.go` (especialmente `getLedger`, linhas 221–241, e `writeError`), `gateway/internal/ledger/service.go` (função `GetLedger`), `gateway/internal/ledger/repo.go` (interface do repositório e `GetLedger`), `gateway/internal/ledger/repo_tx.go` (linhas 105–160, SQL de `GetLedger`), `gateway/internal/ledger/models.go` (linhas 40–65, `LedgerEntry`/`LedgerResponse`) e `gateway/internal/ledger/fake_test.go` (implementação fake de `GetLedger` e chamadas em testes — Grep localizado `GetLedger(` em `gateway/internal/ledger`). Para confirmar que nenhum outro pacote chama `service.GetLedger`, pode usar Grep por `.GetLedger(` apenas em `gateway/internal/ledger` (não varrer repo). Em `docs/arch/openapi-slice1.yaml` usar Grep `/ledger` + Read localizado do bloco (não editar). Em `docs/arch/PLANO-LOTE7.md` ler apenas `3.7`.

- Agente/papel desta sessão: `go-developer`
- ID: `FUT-57`
- Título: Paginação `limit` (default 50, máx 100) e `offset` com `hasMore` e ordenação estável em `GET /ledger`
- História: Como membro de um racha mensal, quero carregar o extrato do Caixa em páginas de 10 lançamentos conforme rolo a tela, para acompanhar o histórico sem baixar tudo de uma vez.
- Área de arquivos exclusiva: `gateway/` (para `go-developer`)
- Contexto: `getLedger` hoje lê `limit` (default 50, aceita qualquer inteiro `>=1`) e chama `GetLedger(ctx, teamID, userID, limit)` que busca `limit` linhas ordenadas por data desc e calcula `balanceCents` como `SUM(signed_amount_cents)` total do time. Precisamos de `offset`, teto de `limit` 100, ordenação estável com desempate por `id` e `hasMore` sem quebrar chamadas antigas. Toda mudança fica dentro do pacote `ledger`.

## Escopo (implemente exatamente isto)

1. **Contrato HTTP em `getLedger` (`handler.go`):**
   - `limit`: se omitido/vazio → `50`. Se informado: inteiro `1..100` (`strconv.Atoi`, recusar `<1` ou `>100` ou não-inteiro com `400 VALIDATION_ERROR` e mensagem PT-BR curta, ex.: `"limit deve ser um inteiro entre 1 e 100."`). Obs.: testes antigos que passam `limit` específico válido (ex.: `limit=2` ou sem `limit`) continuam passando; se algum teste antigo do próprio pacote usar `limit` >100 esperando outra coisa, ajustar esse teste da pasta conforme nova regra de contrato (OpenAPI FUT-53 já especifica `1..100`).
   - `offset`: se omitido/vazio → `0`. Se informado: inteiro `>= 0` (`strconv.Atoi`, recusar negativo ou não-inteiro com `400 VALIDATION_ERROR` e mensagem `"offset deve ser um inteiro maior ou igual a zero."`).
   - Chamar novo método paginado (ver item 2) e devolver `200` `LedgerResponse` com `balanceCents` (total do time), `entries` (página atual, array não-nulo) e `hasMore` (boolean sempre presente).

2. **Service / Repository / Model (`service.go`, `repo.go`, `repo_tx.go`, `models.go`, `fake_test.go`):**
   - Em `LedgerResponse` (`models.go`) adicionar campo `HasMore bool` com tag `json:"hasMore"` (campo aditivo; preservar `BalanceCents` e `Entries` inalterados).
   - Evitar quebrar assinaturas exportadas existentes que possam ser referenciadas em testes fora da pasta: **manter** `GetLedger(ctx, teamID, userID string, limit int)` no `Service` como wrapper chamando o novo método com `offset = 0`, e adicionar `GetLedgerPage(ctx context.Context, teamID, userID string, limit, offset int) (*LedgerResponse, error)` (ou assinatura equivalente clara) para o handler.
     - No repositório (`PgRepository` e interface interna): adicionar `GetLedgerPage(ctx, teamID string, limit, offset int)` (ou `offset` na assinatura interna do repo ajustando `fake_test.go` — mantendo wrapper no `Service` se necessário). Escolher uma abordagem consistente e compilar todos os fakes em `fake_test.go` e demais `*_test.go` do pacote.
   - SQL em `repo_tx.go` (e fakes correspondentes em `fake_test.go`):
     - `balanceCents` continua vindo de `SELECT COALESCE(SUM(signed_amount_cents), 0) FROM ledger_entries WHERE team_id = $1` **sem filtro de página** (saldo total do time).
     - Buscar as entradas com `ORDER BY e.created_at DESC, e.id DESC LIMIT $n OFFSET $m`, passando `limit + 1` como `LIMIT` e `offset` como `OFFSET` (manter o mesmo `LEFT JOIN` atual de `charges`/`game_rsvps`/`users` para `displayName` — não remover joins nem trocar lógica de nome de exibição).
     - Calcular `hasMore = len(busca) > limit`; se `hasMore`, truncar slice para os primeiros `limit`; garantir `entries` inicializado como slice vazio `[]LedgerEntry{}` quando não houver linhas (nunca `null`).
     - `fake_test.go` ordena também por `CreatedAt` desc com desempate determinístico por `ID` e aplica fatia `[start:end]` respeitando `limit`/`offset` sem panic com `offset` maior que total (retorna lista vazia e `hasMore=false`).

3. **Testes em `ledger` (`handler_test.go`/`ledger_test.go` ou novo `pagination_test.go` na pasta):**
   - `GET /ledger?limit=10&offset=0` retorna até 10 itens e `hasMore=true` quando há 11+ lançamentos; `offset=10` retorna os 10 seguintes sem repetir os 10 primeiros (inclusive com vários lançamentos de mesmo `created_at` no fake — desempate por `id`); última página retorna `hasMore=false`.
   - Sem query params (`GET /ledger` puro): comportamento retrocompatível — até 50 itens, `balanceCents` total de todas as entradas (não só da página) e `hasMore` correto.
   - `limit=0`, `limit=abc`, `limit=101`, `offset=-1`, `offset=xyz` → `400` JSON `{ "error": { "code": "VALIDATION_ERROR", "message": ... } }`; `limit=100` aceito.
   - Teste de autorização/membership existente preservado: usuário autenticado sem membership (ou cross-team se aplicável ao modelo de `getLedger` — seguir teste `rbac_test.go`/`ledger_test.go` já existente) não lê ledger de outro time.

## Fora de escopo

- Editar `main.go`, OpenAPI, migrations, `fees/**`, `team/**`, `booking/**`, `app/**` ou `finance-logs` (`listFinanceLogs` continua exatamente como está).
- Adicionar filtro por tipo de lançamento, cursor complexo, ou mudar `balanceCents`.

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `gateway/internal/ledger/**` (código e testes deste pacote; proibido alterar comportamento de `finance-logs` nem arquivos fora de `gateway/internal/ledger/`)

## Critérios de Aceite verificáveis

- `GET /api/teams/{teamId}/ledger` aceita `limit` (`1..100`, default 50 quando omitido) e `offset` (default 0, inteiro `>=0`), retornando `{ balanceCents, entries, hasMore }` com `hasMore` booleano correto, `entries` nunca `null` e ordenação `created_at DESC, id DESC` estável nas páginas.
- `balanceCents` permanece a soma total do time (independente de `limit`/`offset`); parâmetros inválidos (`limit` fora de 1–100, `offset` negativo/não-inteiro) retornam `400 VALIDATION_ERROR`; checagem de membership/cross-team atual preservada e testada.
- Todos os testes antigos de `ledger` continuam passando (ajustes de fakes apenas para compilar com a nova assinatura interna, sem apagar cobertura de RBAC/saldo/estorno) e `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...` passam.
- **Racha diária mantém o comportamento atual**: a requisição antiga `GET /ledger` (sem `offset` e sem `limit`) continua devolvendo até 50 lançamentos mais recentes com o mesmo saldo e formato de `entries` (apenas a chave aditiva `hasMore` a mais), e nenhum endpoint de baixa/estorno/rateio da diária muda.

## Comando de teste e aceite

- Foco durante o desenvolvimento: `cd gateway && go test ./internal/ledger/...` (com `TEST_DATABASE_URL` quando disponível).
- Aceite final (rodar UMA vez): `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...`.

## Regras de execução e handoff

1. Se precisar de alteração fora de `gateway/internal/ledger/**`, NÃO altere: pare, registre o bloqueio com evidência (arquivo/linha) e sugira issue separada. Divergência com OpenAPI congelado → reportar ao Tech Lead.
2. SQL `pgx` parametrizado `$1...`, `AuthMiddleware`/`UserIDFromContext` existentes, formato de erro padrão `{ "error": { "code", "message" } }`, sem dependência nova em `go.mod`.
3. Sem `git push`, merge ou commit em `main`. Deixar alterações na worktree para `qa-reviewer` e humano.
4. No final, rode UMA vez o aceite completo e reporte resultado real (nunca invente teste passando).
5. Handoff final em até 15 linhas nos blocos: `Status` / `Entregue (testado e executado)` / `Escrito mas não verificado` / `Arquivos alterados/criados` / `Testes executados e resultado real` / `Decisão, assunção ou bloqueio`.
