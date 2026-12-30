# FUT-25 — Backend de externos fixos do racha (`/externals`): CRUD com soft-delete, apelido único e sincronização automática de presença futura

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-25-externals-crud-presenca --agent go-developer`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes (`Agent`/`AgentSwarm` proibidos).
> Pode rodar em paralelo na mesma base com: FUT-24, FUT-26, FUT-27, FUT-28, FUT-29, FUT-30, FUT-31 (arquivos permitidos disjuntos — não invada pastas dos vizinhos). **Pré-condição obrigatória antes de abrir a worktree:** ter FUT-19 mergeadas na `main` local (e fazer pull/atualizar a branch base local antes de `kimi -w`).

Implemente SOMENTE a issue FUT-25 abaixo.

Leia apenas: `docs/arch/openapi-slice1.yaml` (seções `/externals` e schemas `ExternalParticipant*`), `gateway/internal/team/migrations/004_lote5_home_racha_jogos.sql` e `002_mvp_slice.sql` (trecho `game_rsvps` — leitura), `gateway/internal/team/` (handler.go, service.go, models.go, middleware/helpers de membership, register de rotas e padrão de testes SQL), `docs/mvp/BACKLOG.md` (só FUT-25). Não leia `AGENTS.md` da raiz (não existe), não releia cronogramas inteiros nem varra o repo; não leia pastas de outros domínios além do estritamente indicado para leitura de padrão.

- Agente/papel desta sessão: `go-developer`
- ID: `FUT-25`
- Título: Backend de externos fixos do racha (`/externals`): CRUD com soft-delete, apelido único e sincronização automática de presença futura
- História: Como membro de um racha, quero cadastrar uma pessoa recorrente que não tem conta no aplicativo na lista fixa de externos do racha para que ela apareça nas próximas listas de presença e entre na divisão do racha sem precisar ser relançada toda semana.
- Contexto:
  FUT-19 criou `team_externals` (`active`, único `lower(nickname)` por `team_id` ativo) e a coluna `game_rsvps.external_participant_id`, e documentou as rotas `/api/teams/{teamId}/externals` no OpenAPI congelado.
  `game_rsvps` já tem índice único por `lower(guest_name)` por jogo e CHECK `(user_id IS NULL) <> (guest_name IS NULL)` — externos usam `user_id=NULL`, `guest_name=nickname` e `external_participant_id` preenchido.

## Escopo (implemente exatamente isto)

- Editar exclusivamente `gateway/internal/team/**` (novos arquivos `externals*.go` na mesma pasta `team` para aproveitar `team.RegisterRoutes` já montado em `main.go` — **não editar `main.go` nem `openapi-slice1.yaml` nem migrations**). SQL `pgx` parametrizado direto também em `game_rsvps` e `monthly_fees` (sem importar `booking`/`fees`).
- Implementar em `team` service + handler + registro das 3 rotas em `team.RegisterRoutes` conforme OpenAPI:
- - `GET /api/teams/{teamId}/externals` (qualquer papel com membership no `team_id`): devolve `200 { "externals": [...] }` contendo **somente `active = true`** ordenados por `nickname ASC, id ASC` (array `[]` nunca `null` quando vazio — usar slice inicializada `make([]..., 0)` para serializar `[]` e não `null`).
- - `POST /api/teams/{teamId}/externals` (qualquer papel com membership — `presidente`, `tesoureira` e `membro` passam; sem membership/cross-team `403` ou `404`): body `{ "nickname": string }`, `.TrimSpace()`, validar comprimento de runas entre 2 e 80 (`400 VALIDATION_ERROR` fora disso). Inserir com `active=true`, `created_by` = usuário logado. Respeitar unicidade case-insensitive entre ativos: capturar violação do índice único (`pgconn.PgError` código `23505`) e responder **`409` com código `EXTERNAL_EXISTS`** (mensagem PT-BR curta, ex.: `'Já existe uma pessoa com esse apelido neste racha.'`). Retornar `201` com `ExternalParticipant` (`id, teamId, nickname, active: true, createdAt`).
- - `DELETE /api/teams/{teamId}/externals/{externalId}` (qualquer papel com membership): soft-delete idempotente porém com `404` para alvo inválido — em transação: localizar linha em `team_externals` com `id = $externalId AND team_id = $teamId AND active = true`; se não existir (inexistente, já inativo ou de outro team), responder `404` sem alterar nada. Existindo: marcar `active = false, removed_at = now` e executar efeitos futuros abaixo dentro da MESMA transação. Responder `204`.
- **Sincronização de presença nos jogos (regra A3: externo ativo entra confirmado automaticamente nos próximos jogos persistidos):**
- - Ao **adicionar** externo (`POST`), dentro da mesma transação após inserir: buscar jogos futuros já persistidos do racha (`game_sessions` com `team_id` e `starts_at > $now` — usar relógio `now` injetável no service/repository com default `time.Now` para testes determinísticos) e para cada um garantir RSVP confirmado do externo: primeiro tentar `UPDATE game_rsvps SET external_participant_id = $extID, status = 'confirmed' WHERE game_id = $gameID AND lower(guest_name) = lower($nickname) AND user_id IS NULL` (vincula linha de convidada homônima já existente — cuidado: se já existir `external_participant_id` diferente não sobrescrever; adicionar `AND (external_participant_id IS NULL OR external_participant_id = $extID)`); se `UPDATE` não afetou linha, `INSERT INTO game_rsvps (game_id, user_id, guest_name, external_participant_id, status, is_first_time) VALUES ($gameID, NULL, $nickname, $extID, 'confirmed', false) ON CONFLICT DO NOTHING`.
- - Criar função/helper exportado ou consulta SQL simples reutilizável em testes e deixar claro que `booking` fará o equivalente para jogos criados depois via SQL própria. Se apelido colidir com outro `guest_name` por causa de índice único de `lower(guest_name)` ao inserir, tratar `23505` relendo a linha existente do jogo e vinculando apenas se `user_id IS NULL` e `(external_participant_id IS NULL)` — nunca falhar toda criação de externo por conflito de convidada avulsa: nesse caso, garantir o vínculo via `UPDATE` com `external_participant_id = COALESCE(external_participant_id, $extID)` desde que não pertença a outro externo.
- - Ao **remover** externo (`DELETE` soft-delete): na mesma transação, (i) atualizar RSVPs desse externo em jogos **futuros** (`g.starts_at > $now` e `gr.external_participant_id = $extID` com `team_id` do racha via join `game_sessions`) para `status = 'declined'` (preserva histórico e decrementa `confirmedCount` sem apagar linha; jogos passados não são tocados); (ii) `DELETE FROM monthly_fees WHERE team_id = $teamID AND external_id = $extID AND status = 'PENDING'` (remove apenas mensalidades **não pagas** — `PAID` são preservadas integralmente para `paidCents`/histórico; também apagar `PENDING` de meses futuros se houver).
- Criar modelo Go `ExternalParticipant` com campos JSON exatos do OpenAPI (`id`, `teamId`, `nickname`, `active`, `createdAt` — sem campo `teamId` faltando). Validar todos os acessos por `team_id` + `memberships` via SQL, nunca confiar no body/path isoladamente.
- Testes: unitários com repositório fake em memória (`go test` verde sem Postgres) cobrindo permissões (`presidente`, `tesoureira` e `membro` podem GET/POST/DELETE; não-membro 403; cross-team 403/404), trim/tamanho 2..80 (`1` char e `81` chars → 400), unicidade case-insensitive (`'Zé'` e `'zé'` → segundo retorna 409 `EXTERNAL_EXISTS`), apelido removido pode ser recadastrado (`active=false` libera índice parcial), lista devolve `[]` vazio e não `null` nem inativos. Testes SQL de integração com `TEST_DATABASE_URL` (`t.Skip` quando ausente, seguindo isolação de schema de testes do pacote `team`) provando: `POST` cria linha ativa e gera RSVP `confirmed` para os 2 jogos futuros existentes (e não para jogo passado); provar via SQL direto em `game_rsvps` (sem importar o pacote `booking`) que `guest_name`/`status`/`external_participant_id` estão corretos; `DELETE` deixa `active=false`, marca RSVPs futuros como `declined`, apaga `monthly_fees` PENDING do externo e **preserva `monthly_fees` PAID**, e remover 2x retorna `404` na segunda.

### Regras invioláveis do papel (Lote 5)
- Backend exclusivamente Go stdlib `net/http` (`http.ServeMux` com padrões `"MÉTODO /caminho/{param}"`) + `pgx` SQL parametrizado (`$1, $2...`); zero framework HTTP novo, zero dependência nova (`go.mod`/`go.sum` intocados).
- Toda rota `/api/...` fica sob `auth.AuthMiddleware` e checa membership via SQL em `memberships` com `auth.UserIDFromContext(ctx)`. Nunca confiar em `teamId`/`gameId`/`userId` do cliente sem filtrar por `team_id` na SQL. Cross-team retorna `403`/`404` sem vazar existência. Erro JSON `{ "error": { "code": "...", "message": "<PT-BR curto>" } }`.
- Papéis reais de `memberships.role`: `'presidente'`, `'tesoureira'`, `'membro'` (a string é `'tesoureira'`, mesmo quando o texto do produto diz tesoureiro).
- Pacotes de domínio não importam `internal/team`, `internal/fees`, `internal/ledger`, `internal/booking` entre si nem `internal/auth` além de `auth.AuthMiddleware`/`auth.UserIDFromContext` — ler/escrever tabelas vizinhas via SQL `pgx` direto parametrizado. Não importar `ledger` em domínio isolado.
- Migration existente `002_mvp_slice.sql` e `003_payment_periodicity.sql` intocadas. Toda mudança de banco do Lote 5 está na migration nova `004_lote5_home_racha_jogos.sql` (idempotente, criada na FUT-19); histórias posteriores NÃO editam migrations — se schema estiver divergente do contrato, parar e reportar bloqueio.
- Testes unitários de service/handler/repository fake DEVEM passar sem Postgres (`go test ./...` verde sem `TEST_DATABASE_URL`). Testes SQL adicionais usam `TEST_DATABASE_URL` com `t.Skip` somente quando ausente (seguindo o padrão de isolação de schema de `fees`).

## Fora de escopo

- Não editar `main.go` (`team.RegisterRoutes` já é chamado), `openapi-slice1.yaml`, migrations `002`/`003`/`004`, `gateway/internal/fees/**`, `booking/**`, `ledger/**`, `token/**` nem `app/**`.
- Não criar campo telefone/e-mail em `team_externals` nem juntar automaticamente externo a `users` por nome.
- Não alterar papéis em `memberships` (somente leitura para RBAC).
- Não editar nenhum arquivo de outra história em paralelo neste lote; não tocar `docs/**` (exceto onde explicitamente permitido acima).

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `gateway/internal/team/**` (novos arquivos de externos e edição de `RegisterRoutes`/modelos do próprio `team`; proibido `main.go`)

## Critérios de Aceite verificáveis

- `GET`, `POST` e `DELETE` `/api/teams/{teamId}/externals...` funcionam na mux real via `team.RegisterRoutes` exigindo JWT + membership; `presidente`, `tesoureira` e `membro` conseguem listar/adicionar/remover; cross-team retorna `403`/`404` sem ler/alterar externos de outro racha.
- `nickname` é normalizado com trim, validado entre 2 e 80 caracteres, único case-insensitive entre ativos do racha (`409 EXTERNAL_EXISTS` em duplicata ativa, permitindo recadastrar após remoção soft); `GET` devolve apenas ativos e `[]` (não `null`) quando vazio; não existe telefone no payload nem no banco.
- Criar externo persiste linha ativa e garante RSVP `confirmed` com `user_id NULL`, `guest_name = nickname` e `external_participant_id` correto nos jogos futuros já persistidos do racha (sem duplicar em repetição nem sobrescrever `user_id` de membro).
- Remover externo faz soft-delete (`active=false`), marca seus RSVPs de jogos futuros como `declined` (preservando passados), apaga suas linhas `monthly_fees` `PENDING` do racha e preserva todas as `PAID`; responde `404` para externo inexistente/já inativo ou de outro time.
- `cd gateway && gofmt -l internal/team` vazio, `go vet ./... && go test ./...` verdes sem banco e com `TEST_DATABASE_URL` (testes SQL rodando quando banco presente).

## Comando de teste e aceite

- Comando(s) de aceite: `cd gateway && gofmt -l internal/team (vazio) && go vet ./... && go test ./... (e TEST_DATABASE_URL=<postgres local> go test ./internal/team/... -count=1 quando banco disponível)` (no Linux/bash execute separadamente cada `cd ... && ...` necessário sem repetir `cd` redundante inválido).

## Regras de execução e handoff

1. Se precisar de alteração fora da sua lista de arquivos permitidos (contrato OpenAPI, migration já congelada, `main.go` fora da função permitida, arquivo de outro domínio), NÃO altere: pare, registre o bloqueio e sugira issue separada.
2. Backend reutiliza auth JWT (`auth.AuthMiddleware`, `auth.UserIDFromContext`) e `pgx` SQL parametrizado; frontend reutiliza `AuthService`/`TeamContext` existentes sem reescrevê-los. Não adicione dependências novas.
3. Durante o desenvolvimento, rode comandos focados (Go: `cd gateway && go test ./internal/<pacote>/...`; Angular: `cd app && npx ng test --include='...' --watch=false` ou `npx vitest run <arquivo>` conforme scripts de `app/package.json` — verifique `app/package.json` para o script correto). Não repita build completo/E2E inteiro a cada edição.
4. No final, rode UMA vez os comandos de aceite completos desta issue (`cd gateway && go vet ./... && go test ./... && go build ./...` para Go; `cd app && npm run test:run && cd app && npm run build` para Angular) e informe o resultado real. Nunca invente teste passando nem omita falha causada por fora do escopo — declare o que ficou bloqueado/não verificado com a saída real.
5. Proibido `git push`, merge em `main` ou commit em `main`. Não rode `git add -A` com `node_modules` symlinkado. Deixe as alterações na worktree para `qa-reviewer` e humano/Tech Lead revisarem.
6. Handoff final em até 15 linhas nos blocos: `Status` / `Entregue (testado e executado)` / `Escrito mas não verificado` / `Arquivos alterados/criados` / `Testes executados e resultado real` / `Decisão, assunção ou bloqueio`.

## Notas específicas de execução para esta issue

Atenção ao helper de membership de `team`: reutilize a função interna existente do pacote que retorna a role do usuário naquele `team_id` (não confunda `role` do JWT com `role` da membership). Se o service atual não injeta relógio, introduza `now func() time.Time` com default `time.Now` no construtor usado pelos testes de externos sem quebrar construtores já usados por `main.go` (`main.go` não pode ser editado!). Para inserções em `game_rsvps`, confira as colunas exatas em `002_mvp_slice.sql` (`is_first_time` tem default `false`, `created_at` default). Para testes de handler sem Postgres, se o pacote `team` usa `pgxpool` concreto em `Service`, estruture a lógica de externos com interface de repositório pequena própria (estilo `fees`) ou fake via interface local para que `go test` rode offline sem Postgres.
