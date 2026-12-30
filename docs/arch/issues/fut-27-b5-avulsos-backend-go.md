# FUT-27 — Backend isolado de avulsos de jogo mensal (`game_avulsos`): criar com snapshot do valor C1, listar e baixa por presidente/tesoureira

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-27-avulsos-backend --agent go-developer`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes (`Agent`/`AgentSwarm` proibidos).
> Pode rodar em paralelo na mesma base com: FUT-24, FUT-25, FUT-26, FUT-28, FUT-29, FUT-30, FUT-31 (arquivos permitidos disjuntos — não invada pastas dos vizinhos). **Pré-condição obrigatória antes de abrir a worktree:** ter FUT-19 mergeadas na `main` local (e fazer pull/atualizar a branch base local antes de `kimi -w`).

Implemente SOMENTE a issue FUT-27 abaixo.

Leia apenas: `docs/arch/openapi-slice1.yaml` (seções `/avulsos` e schemas `GameAvulso*`, `CreateGameAvulsoRequest`, `SettleGameAvulsoResponse`), `gateway/internal/fees/` (estrutura handler/service/repo/testes e isolação SQL como referência — leitura, sem editar), `gateway/internal/booking/service.go` (como checa `listClosed` = `now >= closesAt` e membership — leitura), `gateway/cmd/api/main.go` (`domainRegistrars`), `gateway/cmd/api/main_test.go` (teste de 401), `gateway/internal/team/migrations/004_lote5_home_racha_jogos.sql` (`game_avulsos`), `docs/mvp/BACKLOG.md` (só FUT-27). Não leia `AGENTS.md` da raiz (não existe), não releia cronogramas inteiros nem varra o repo; não leia pastas de outros domínios além do estritamente indicado para leitura de padrão.

- Agente/papel desta sessão: `go-developer`
- ID: `FUT-27`
- Título: Backend isolado de avulsos de jogo mensal (`game_avulsos`): criar com snapshot do valor C1, listar e baixa por presidente/tesoureira
- História: Como integrante de um racha mensal, quero adicionar uma pessoa avulsa apenas ao próximo jogo com nome, flag de primeira vez e o valor fixo de avulso definido para o racha, para cobrar e baixar o avulso sem alterar a mensalidade dos mensalistas.
- Contexto:
  FUT-19 criou a tabela `game_avulsos` e documentou as 3 rotas de avulsos no OpenAPI. O pacote `ledger`/`charges` e `monthly_fees` NÃO devem ser tocados — o avulso tem controle financeiro próprio e isolado.
  `teams.valor_avulso_cents` (coluna de FUT-19) guarda o valor fixo padrão do avulso (em centavos, `>= 0`).

## Escopo (implemente exatamente isto)

- Criar pacote novo isolado `gateway/internal/avulsos/` (`model.go`, `repository.go`/`repo.go`, `service.go`, `handler.go` e testes `*_test.go`), seguindo o estilo de `fees`/`tasks`: interface `Repository` para fakes unitários + implementação `pgx` com `NewPgRepository(pool)`, `NewService(repo)` com relógio `now func() time.Time` injetável (default `time.Now`) e `NewHandler`/`RegisterRoutes(mux *http.ServeMux, h *Handler)`. Não importar `ledger`, `fees`, `team`, `booking` nem `tasks` — acessar via SQL `pgx` `teams`, `game_sessions`, `memberships` e `game_avulsos` diretamente; usar apenas `auth.UserIDFromContext`.
- Implementar exatamente as 3 rotas do OpenAPI (ler schema `GameAvulso`, `GameAvulsosResponse`, `CreateGameAvulsoRequest`, `SettleGameAvulsoResponse`):
- - `GET /api/teams/{teamId}/games/{gameId}/avulsos` (**qualquer membro do time**): checar membership em `memberships` para `team_id` (`403` sem membership, `401` sem userID no contexto) e que `gameId` pertence a `team_id` (`SELECT ... FROM game_sessions WHERE id=$1 AND team_id=$2` → `404` caso não pertença/inexistente). Retornar `200 { "avulsos": [...] }` ordenados por `created_at ASC, id ASC` (inicializar slice vazia para serializar `[]` quando não houver, nunca `null`). Funciona para qualquer jogo válido do time (inclusive diário — devolve os registros de `game_avulsos` que houverem, normalmente `[]`), permitindo ao sorteio consultar sem erro.
- - `POST /api/teams/{teamId}/games/{gameId}/avulsos` (**qualquer membro do time**, SOMENTE em racha `mensal`): validar membership no `team_id`; buscar `payment_frequency` e `valor_avulso_cents` de `teams` e existência do jogo `(game_id, team_id)` + `closes_at`/`starts_at` via SQL. Ordem de checagens e códigos EXATOS: jogo inexistente ou de outro `team_id` → `404` (`NOT_FOUND`); `payment_frequency != 'mensal'` → **`422` código `AVULSO_ONLY_MONTHLY`**; body inválido (`name` após trim com tamanho em runas fora de `2..80` → `400 VALIDATION_ERROR`); `listClosed` do jogo (`nowInjetado >= closes_at`) → **`409` código `LIST_CLOSED`**; duplicidade de nome no mesmo jogo (`lower(name)` único pelo índice `game_avulsos_game_lower_name_idx` — capturar SQLSTATE `23505` ou checar na transação) → **`409` código `AVULSO_EXISTS`**. Insert persiste `amount_cents` = snapshot atual de `teams.valor_avulso_cents` (mesmo que `0` — permitido `amount_cents >= 0`, exibir `R$ 0,00` quando racha tem default 0), `status='PENDING'`, `paid_at=NULL`, `paid_by=NULL`, `is_first_time` do body (default `false`), `created_by` = userID do contexto. Retorna `201` com objeto `GameAvulso`. Não impor limite de quantidade de avulsos.
- - `POST /api/teams/{teamId}/avulsos/{avulsoId}/settle` (**`presidente` OU `tesoureira`** — diferente da mensalidade que é só tesoureira; `membro` comum → `403` código `FORBIDDEN_ROLE`; sem membership no time → `403`; cross-team alvo → `404`/`403` sem vazar): aceitar body vazio/JSON vazio sem exigir campos. Transacional: localizar avulso pelo `(id, game_id pertencente a team_id)` (join `game_avulsos ga JOIN game_sessions gs ON gs.id=ga.game_id WHERE ga.id=$1 AND gs.team_id=$2`); não encontrado → `404`. Executar `UPDATE game_avulsos SET status='PAID', paid_at=COALESCE(paid_at, $now), paid_by=$userID WHERE id=$1 AND status <> 'PAID'` (ou `COALESCE` + atualização condicional simples garantindo que chamada repetida/concorrente não sobrescreve `paid_at` original nem troca valor) e responder `200` com `{ id, gameId, amountCents, status: 'PAID', paidAt }` do registro persistido (preservando o `paidAt` da primeira baixa e `amountCents` original).
- **Isolamento financeiro absoluto (testado):** nenhum método do pacote escreve em `monthly_fees`, `charges` ou `ledger_entries`, nem altera `teams.rent_amount_cents` ou `game_sessions.rent_amount_cents`. Criar avulso NÃO adiciona linha em `game_rsvps` (evita entrar no divisor automático de `GenerateCharges` do diário; o sorteio B4 lê `avulsos` separadamente).
- Montagem em `gateway/cmd/api/main.go`: editar **SOMENTE** a função `domainRegistrars(pool)` e os imports do topo para instanciar `avulsos.NewHandler(avulsos.NewPgRepository(pool))` (ou construtor correspondente do pacote) e incluir `avulsos.RegisterRoutes` na lista de registrars, sem mexer em `newMux`, `newPool` ou CORS (manter `main.go` ≤ 250 linhas). Em `gateway/cmd/api/main_test.go`, adicionar SOMENTE as 3 novas rotas ao teste existente de `401` sem Bearer (e/ou teste `httptest` mínimo de montagem delas na mux real, sem alterar asserções existentes).
- Testes: unitários com repo fake em memória (`go test` sem Postgres) cobrindo lista vazia `[]`, criação em racha mensal copiando snapshot (`valor_avulso_cents=2500` grava `2500` e depois mudança do valor do racha em fake não muda avulso já lançado), nome trim/2–80, duplicidade case-insensitive (`409 AVULSO_EXISTS`), lista fechada 48h (`409 LIST_CLOSED` usando relógio injetado 48h+1s antes vs exatamente 48h), racha diário (`422 AVULSO_ONLY_MONTHLY`), `isFirstTime` true/false persistido, `GET` permitido a membro em jogo do time e 404 com `gameId` de outro time, baixa por `presidente` e por `tesoureira` (`200`) mas negada a `membro` (`403`), baixa repetida/concorrente preserva `paidAt` original e `amountCents`, cross-team 403/404, e verificação por design do fake de que nenhuma chamada toca `monthly_fees`/`charges`/`ledger`. Testes SQL com `TEST_DATABASE_URL` (`t.Skip` ausente, com isolação de schema) provando índice único `(game_id, lower(name))`, persistência de snapshot e settle concorrente idempotente em Postgres real. `go test` offline e `go build ./...` passando.

### Regras invioláveis do papel (Lote 5)
- Backend exclusivamente Go stdlib `net/http` (`http.ServeMux` com padrões `"MÉTODO /caminho/{param}"`) + `pgx` SQL parametrizado (`$1, $2...`); zero framework HTTP novo, zero dependência nova (`go.mod`/`go.sum` intocados).
- Toda rota `/api/...` fica sob `auth.AuthMiddleware` e checa membership via SQL em `memberships` com `auth.UserIDFromContext(ctx)`. Nunca confiar em `teamId`/`gameId`/`userId` do cliente sem filtrar por `team_id` na SQL. Cross-team retorna `403`/`404` sem vazar existência. Erro JSON `{ "error": { "code": "...", "message": "<PT-BR curto>" } }`.
- Papéis reais de `memberships.role`: `'presidente'`, `'tesoureira'`, `'membro'` (a string é `'tesoureira'`, mesmo quando o texto do produto diz tesoureiro).
- Pacotes de domínio não importam `internal/team`, `internal/fees`, `internal/ledger`, `internal/booking` entre si nem `internal/auth` além de `auth.AuthMiddleware`/`auth.UserIDFromContext` — ler/escrever tabelas vizinhas via SQL `pgx` direto parametrizado. Não importar `ledger` em domínio isolado.
- Migration existente `002_mvp_slice.sql` e `003_payment_periodicity.sql` intocadas. Toda mudança de banco do Lote 5 está na migration nova `004_lote5_home_racha_jogos.sql` (idempotente, criada na FUT-19); histórias posteriores NÃO editam migrations — se schema estiver divergente do contrato, parar e reportar bloqueio.
- Testes unitários de service/handler/repository fake DEVEM passar sem Postgres (`go test ./...` verde sem `TEST_DATABASE_URL`). Testes SQL adicionais usam `TEST_DATABASE_URL` com `t.Skip` somente quando ausente (seguindo o padrão de isolação de schema de `fees`).

## Fora de escopo

- Não alterar `ledger/**`, `fees/**`, `booking/**`, `team/**` (excluindo `main.go`/`main_test.go` especificados), OpenAPI, migrations `002`/`003`/`004` nem `go.mod`/`go.sum`.
- Não editar `app/**` (frontend é FUT de frontend) nem implementar estorno/remoção de avulso.
- Não inserir avulso em `game_rsvps` nem gerar `charges`/`monthly_fees`.
- Não editar nenhum arquivo de outra história em paralelo neste lote; não tocar `docs/**` (exceto onde explicitamente permitido acima).

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `gateway/internal/avulsos/**` (pacote novo e seus testes)
- `gateway/cmd/api/main.go` (SOMENTE função `domainRegistrars` e imports necessários a ela)
- `gateway/cmd/api/main_test.go` (SOMENTE adicionar as novas rotas ao teste de `401` sem Bearer e/ou teste de registro delas, preservando todas as asserções existentes)

## Critérios de Aceite verificáveis

- As 3 rotas respondem `401` sem Bearer na mux real montada (`domainRegistrars`) e exigem membership do `teamId`; usuário de outro time recebe `403`/`404` em todas, inclusive passando `avulsoId`/`gameId` de outro racha.
- `POST` avulso aceita qualquer papel de membro (`presidente`, `tesoureira`, `membro`) em racha mensal, grava `name` trimado, `is_first_time`, `amount_cents` snapshot de `teams.valor_avulso_cents` e devolve `201`; devolve `422 AVULSO_ONLY_MONTHLY` em racha diário, `409 AVULSO_EXISTS` em nome duplicado case-insensitive no jogo, `409 LIST_CLOSED` a partir de 48h do início e `400` para nome fora de 2–80 chars. Não há limite de quantidade de avulsos e nenhuma linha é criada em `game_rsvps` ou `monthly_fees`/`charges`.
- `POST .../avulsos/{avulsoId}/settle` retorna `200` `status: 'PAID'` tanto para `presidente` quanto para `tesoureira` e `403` para `membro`; chamadas repetidas/concorrentes preservam o `paidAt` original e `amountCents`; não escreve em `ledger_entries`.
- `GET` avulsos de jogo válido do time devolve `200` com `avulsos: []` quando vazio (nunca `null`) e dados corretos após baixa (`status: 'PAID'`); tudo conforme `openapi-slice1.yaml` congelado.
- `cd gateway && gofmt -l internal/avulsos cmd/api` vazio e `go vet ./... && go test ./...` e `go build ./...` passam sem `TEST_DATABASE_URL` e também com Postgres quando `TEST_DATABASE_URL` está definido.

## Comando de teste e aceite

- Comando(s) de aceite: `cd gateway && gofmt -l internal/avulsos cmd/api (vazio) && go vet ./... && go test ./... && go build ./... (e com TEST_DATABASE_URL local quando disponível)` (no Linux/bash execute separadamente cada `cd ... && ...` necessário sem repetir `cd` redundante inválido).

## Regras de execução e handoff

1. Se precisar de alteração fora da sua lista de arquivos permitidos (contrato OpenAPI, migration já congelada, `main.go` fora da função permitida, arquivo de outro domínio), NÃO altere: pare, registre o bloqueio e sugira issue separada.
2. Backend reutiliza auth JWT (`auth.AuthMiddleware`, `auth.UserIDFromContext`) e `pgx` SQL parametrizado; frontend reutiliza `AuthService`/`TeamContext` existentes sem reescrevê-los. Não adicione dependências novas.
3. Durante o desenvolvimento, rode comandos focados (Go: `cd gateway && go test ./internal/<pacote>/...`; Angular: `cd app && npx ng test --include='...' --watch=false` ou `npx vitest run <arquivo>` conforme scripts de `app/package.json` — verifique `app/package.json` para o script correto). Não repita build completo/E2E inteiro a cada edição.
4. No final, rode UMA vez os comandos de aceite completos desta issue (`cd gateway && go vet ./... && go test ./... && go build ./...` para Go; `cd app && npm run test:run && cd app && npm run build` para Angular) e informe o resultado real. Nunca invente teste passando nem omita falha causada por fora do escopo — declare o que ficou bloqueado/não verificado com a saída real.
5. Proibido `git push`, merge em `main` ou commit em `main`. Não rode `git add -A` com `node_modules` symlinkado. Deixe as alterações na worktree para `qa-reviewer` e humano/Tech Lead revisarem.
6. Handoff final em até 15 linhas nos blocos: `Status` / `Entregue (testado e executado)` / `Escrito mas não verificado` / `Arquivos alterados/criados` / `Testes executados e resultado real` / `Decisão, assunção ou bloqueio`.

## Notas específicas de execução para esta issue

Você é a ÚNICA história Go do Lote 2 autorizada a editar `gateway/cmd/api/main.go` (apenas `domainRegistrars` e imports). FUT-24 mexe em `fees/`, FUT-25 em `team/`, FUT-26 em `booking/` — não toque nesses pacotes. Para inserir `created_by` em `game_avulsos`, use `auth.UserIDFromContext(ctx)` (a coluna é NOT NULL). Confira a ordem exata das checagens para não retornar `409` quando devia ser `404` (sempre checar pertencimento do jogo ao `team_id` antes de validar periodicidade/lista fechada).
