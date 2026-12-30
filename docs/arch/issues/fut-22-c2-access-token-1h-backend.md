# FUT-22 — Validade do access token JWT de 1 hora (`AccessTTL = time.Hour`, `ExpiresIn = 3600`) mantendo refresh de 7 dias

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-22-token-ttl-1h --agent go-developer`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes (`Agent`/`AgentSwarm` proibidos).
> Pode rodar em paralelo na mesma base com: FUT-19, FUT-20, FUT-21, FUT-23 (arquivos permitidos disjuntos — não invada pastas dos vizinhos). **Pré-condição:** docs deste Lote 5 (`BACKLOG.md`, `PLANO-LOTE5.md` e `docs/arch/issues/*`) commitados na `main` local com `git add` explícito, árvore de código limpa.

Implemente SOMENTE a issue FUT-22 abaixo.

Leia apenas: `gateway/internal/token/token.go`, arquivos de teste em `gateway/internal/token/`, `gateway/internal/auth/handler_test.go` (e demais testes de auth só se grep de 900 apontar), trecho de `docs/AI_CONTEXT.md` com `AccessTTL`/`ExpiresIn`, `docs/mvp/BACKLOG.md` (só FUT-22). Não leia `AGENTS.md` da raiz (não existe), não releia cronogramas inteiros nem varra o repo; não leia pastas de outros domínios além do estritamente indicado para leitura de padrão.

- Agente/papel desta sessão: `go-developer`
- ID: `FUT-22`
- Título: Validade do access token JWT de 1 hora (`AccessTTL = time.Hour`, `ExpiresIn = 3600`) mantendo refresh de 7 dias
- História: Como pessoa logada no aplicativo, quero que minha sessão de acesso dure 1 hora em vez de 15 minutos sem reduzir a duração do token de renovação, para ser interrompido menos vezes durante o uso do racha.
- Contexto:
  `gateway/internal/token/token.go` define `AccessTTL = 15 * time.Minute`, `RefreshTTL = 7 * 24 * time.Hour` e preenche `Pair.ExpiresIn` como `int64(AccessTTL / time.Second)` (logo muda automaticamente para 3600 ao mudar `AccessTTL`).
  `docs/arch/openapi-slice1.yaml` está congelado nesta história e já terá a descrição de `expiresIn` atualizada por FUT-19 (não tocar nele).

## Escopo (implemente exatamente isto)

- Em `gateway/internal/token/token.go` (e onde `AccessTTL` for referenciado): alterar `AccessTTL` para `1 * time.Hour` (ou `time.Hour`), mantendo `RefreshTTL = 7 * 24 * time.Hour`, algoritmo HS256, `iss`/`aud`, tipos `access`/`refresh`, JTI aleatório e rotação de refresh inalterados. Conferir que `Pair.ExpiresIn` resultante seja exatamente `3600` (`int64(AccessTTL / time.Second)` = 3600) e `ExpiresAt` do access = `now + 1h`, enquanto `RefreshExp` = `now + 7 dias`.
- Buscar com `grep -rn "900\|15 \* time.Minute\|15m" gateway/` referências a 15 min/900 nos pacotes de token/auth (sem editar lógica de auth): ajustar SOMENTE literais esperados de teste em `gateway/internal/auth/*_test.go` que falharem por esperar `expiresIn: 900` (esperar `3600`), sem alterar handlers/services de `auth` nem testes de rotação/revogação.
- Atualizar em `docs/AI_CONTEXT.md` APENAS as linhas que especificam `AccessTTL = 15 * time.Minute` e `ExpiresIn ... // 900` para `AccessTTL = 1 * time.Hour` e `3600` (não reescrever nenhum outro trecho de `AI_CONTEXT.md`).
- Testes em `gateway/internal/token/`: provar que `IssuePair` emite access com `exp - iat == 3600s` (`AccessTTL == time.Hour`), `ExpiresIn == 3600`, refresh com `7 dias`, e que `ValidateAccess` aceita token com 59min59s de idade e rejeita (`ErrInvalidToken`) token de access expirado (ex.: com relógio/manager injetado ou assinando claims de teste com `ExpiresAt` passado usando o mesmo secret/algoritmo HS256 e validando que `ValidateAccess` rejeita expirado; não usar `time.Sleep` de minutos).

### Regras invioláveis do papel (Lote 5)
- Backend exclusivamente Go stdlib `net/http` (`http.ServeMux` com padrões `"MÉTODO /caminho/{param}"`) + `pgx` SQL parametrizado (`$1, $2...`); zero framework HTTP novo, zero dependência nova (`go.mod`/`go.sum` intocados).
- Toda rota `/api/...` fica sob `auth.AuthMiddleware` e checa membership via SQL em `memberships` com `auth.UserIDFromContext(ctx)`. Nunca confiar em `teamId`/`gameId`/`userId` do cliente sem filtrar por `team_id` na SQL. Cross-team retorna `403`/`404` sem vazar existência. Erro JSON `{ "error": { "code": "...", "message": "<PT-BR curto>" } }`.
- Papéis reais de `memberships.role`: `'presidente'`, `'tesoureira'`, `'membro'` (a string é `'tesoureira'`, mesmo quando o texto do produto diz tesoureiro).
- Pacotes de domínio não importam `internal/team`, `internal/fees`, `internal/ledger`, `internal/booking` entre si nem `internal/auth` além de `auth.AuthMiddleware`/`auth.UserIDFromContext` — ler/escrever tabelas vizinhas via SQL `pgx` direto parametrizado. Não importar `ledger` em domínio isolado.
- Migration existente `002_mvp_slice.sql` e `003_payment_periodicity.sql` intocadas. Toda mudança de banco do Lote 5 está na migration nova `004_lote5_home_racha_jogos.sql` (idempotente, criada na FUT-19); histórias posteriores NÃO editam migrations — se schema estiver divergente do contrato, parar e reportar bloqueio.
- Testes unitários de service/handler/repository fake DEVEM passar sem Postgres (`go test ./...` verde sem `TEST_DATABASE_URL`). Testes SQL adicionais usam `TEST_DATABASE_URL` com `t.Skip` somente quando ausente (seguindo o padrão de isolação de schema de `fees`).

## Fora de escopo

- Não alterar `RefreshTTL`, rotação/revogação de refresh, tabela `refresh_tokens` ou migrations.
- Não editar `docs/arch/openapi-slice1.yaml` (contrato congelado), `gateway/cmd/api/main.go`, `gateway/internal/team/**` nem qualquer arquivo de `app/`.
- Não editar arquivos não-teste de `gateway/internal/auth/` nem adicionar variáveis de ambiente novas.
- Não editar nenhum arquivo de outra história em paralelo neste lote; não tocar `docs/**` (exceto onde explicitamente permitido acima).

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `gateway/internal/token/**`
- `gateway/internal/auth/*_test.go` (SOMENTE ajuste de literais esperados `expiresIn`/expiração de 900→3600 quando houver, sem editar lógica de teste de auth)
- `docs/AI_CONTEXT.md` (SOMENTE as linhas de `AccessTTL` e do comentário `ExpiresIn` 900)

## Critérios de Aceite verificáveis

- `token.AccessTTL` vale `time.Hour`; pares emitidos têm `ExpiresIn == 3600`, access `exp - iat == 3600s` e refresh `exp - iat == 7*24*3600s`.
- `ValidateAccess` aceita access dentro de 1 hora e rejeita access com `exp` passado (teste sem `time.Sleep` real longo); refresh inválido/expirado continua rejeitado por `ValidateRefresh` e comportamento de rotação não muda.
- `openapi-slice1.yaml` e código de produção de `internal/auth` permanecem sem alteração (apenas literais de teste em `internal/auth/*_test.go` se necessário); nenhum teste fixo com 900 continua esperando 900 indevidamente.
- `cd gateway && gofmt -l internal/token` vazio, `go vet ./...` e `go test ./...` (e `go build ./...`) passam 100%.

## Comando de teste e aceite

- Comando(s) de aceite: `cd gateway && gofmt -l internal/token internal/auth (vazio) && go vet ./... && go test ./... && go build ./...` (no Linux/bash execute separadamente cada `cd ... && ...` necessário sem repetir `cd` redundante inválido).

## Regras de execução e handoff

1. Se precisar de alteração fora da sua lista de arquivos permitidos (contrato OpenAPI, migration já congelada, `main.go` fora da função permitida, arquivo de outro domínio), NÃO altere: pare, registre o bloqueio e sugira issue separada.
2. Backend reutiliza auth JWT (`auth.AuthMiddleware`, `auth.UserIDFromContext`) e `pgx` SQL parametrizado; frontend reutiliza `AuthService`/`TeamContext` existentes sem reescrevê-los. Não adicione dependências novas.
3. Durante o desenvolvimento, rode comandos focados (Go: `cd gateway && go test ./internal/<pacote>/...`; Angular: `cd app && npx ng test --include='...' --watch=false` ou `npx vitest run <arquivo>` conforme scripts de `app/package.json` — verifique `app/package.json` para o script correto). Não repita build completo/E2E inteiro a cada edição.
4. No final, rode UMA vez os comandos de aceite completos desta issue (`cd gateway && go vet ./... && go test ./... && go build ./...` para Go; `cd app && npm run test:run && cd app && npm run build` para Angular) e informe o resultado real. Nunca invente teste passando nem omita falha causada por fora do escopo — declare o que ficou bloqueado/não verificado com a saída real.
5. Proibido `git push`, merge em `main` ou commit em `main`. Não rode `git add -A` com `node_modules` symlinkado. Deixe as alterações na worktree para `qa-reviewer` e humano/Tech Lead revisarem.
6. Handoff final em até 15 linhas nos blocos: `Status` / `Entregue (testado e executado)` / `Escrito mas não verificado` / `Arquivos alterados/criados` / `Testes executados e resultado real` / `Decisão, assunção ou bloqueio`.

## Notas específicas de execução para esta issue

Não editar `gateway/internal/auth/*.go` de produção (colisaria com regras de isolamento) — somente `*_test.go` se algum assert literal esperar `ExpiresIn: 900`. No `paths` interno do runner, se precisar tocar um arquivo de teste específico existente em `internal/auth`, apenas altere o literal 900→3600 de expiração de access (nunca `refresh`).
