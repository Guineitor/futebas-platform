# Execução do Lote 5 — Estado para retomada pós-compactação

CONCLUÍDO — todos os Lotes 1 a 5 mergeados na `main` local, com QA aprovado e gates finais verdes. Atualizado pelo orquestrador a cada parada de lote (STOP). Prompts em `docs/arch/issues/`, plano em `docs/arch/PLANO-LOTE5.md`, backlog em `docs/mvp/BACKLOG.md`.

## Infraestrutura e regras operacionais
- Base de worktrees: `/home/fedora/.kimi-code/worktrees/wd_futebas-new-app_bdd4a828c5d5` (branches iguais ao nome da worktree, criadas de `main` atual).
- Angular nas worktrees: `ln -s /home/fedora/Documentos/Projetos/futebas-new-app/app/node_modules <wt>/app/node_modules`. Symlink `app/node_modules` é `??` e NUNCA vai no `git add` (usar `git add` explícito).
- Lançamento real: `./scripts/run-session.sh <agente> <prompt.md> <timeout_min> <worktree>` via Bash `run_in_background=true` (impl 45 min, QA 20 min, fix 20 min). Prompts temporários de impl são cópias de `docs/arch/issues/<arquivo>` + nota final curta (`TEST_DATABASE_URL` já exportado exclusivo para Go + `go test -p 1 ./... -count=1`; "não faça commit"). Orquestrador commita arquivos explícitos após impl verde e ANTES de abrir QA (`git diff main...HEAD` limpo).
- Teto de 3 sessões `run-session.sh` simultâneas (impl + QA + fix somados). Vagas liberadas são preenchidas imediatamente pela fila de impl/QA pendentes.
- DBs Postgres exclusivos por sessão no container `futebas-new-app-postgres-1` (senha na URL de `/tmp/futebas-lote5-prompts/db-env.sh`):
  - Existentes: `db-env.sh` (lote5), `db-fut24.sh`/`db-qa24.sh` ... `db-fut27.sh`/`db-qa27.sh`, `db-fut32.sh` (`futebas_test_fut32`) e `db-qa32.sh` (`futebas_test_qa32`) JÁ CRIADOS para o Lote 3.
  - Para QA Go usar `QA_DB_SUF=qaXX python3 /tmp/futebas-lote5-prompts/mkqa.py FUT-XX <prompt-em-issues> go [p3.md]` (mkqa.py já usa `db-<QA_DB_SUF>.sh` e `go test -p 1 ./... -count=1`). Depois corrigir nome da worktree no cabeçalho do arquivo `<fut-lower>-qa.md` gerado.
- Relatório de QA completo: `python3 /tmp/futebas-lote5-prompts/qa_report.py <worktree>` (lê P0–P3; conferir também `tail -n 40` do log se ambíguo).
- P0/P1 bloqueiam merge. P2 que quebre AC/contrato ou atrapalhe histórias futuras é corrigido ANTES de merge (fix curto 20 min na worktree, depois testar direto na worktree para revalidar sem gastar nova sessão de QA quando for pontual). P3 pequenos de UX real podem ser ajustados pelo orquestrador na worktree com teste focado (`npx ng test --include=... --watch=false` leva ~20s quente / ~150s frio).
- `Cronograma-Futebas-14-dias.md` tem diff pré-existente do usuário: nunca commitar nem incluir em stage/merge. Sem `git push`. Merge `--no-ff` local na `main`.

## Lotes e status
- **Lote 1 (CONCLUÍDO):** FUT-19, 20, 21, 22, 23 mergeadas. STOP 1 feito.
- **Lote 2 (CONCLUÍDO):**
  - FUT-24, 25, 26, 27, 28, 29, 30 e 31 TODAS mergeadas na `main` com QA `APROVADO` (FUT-26 recebeu fix de 2 P2 em RSVP de externos; FUT-28 ajuste de select inicial da bola; FUT-29 reset de form e XOR de periodo; FUT-30 fix de 2 P2 de reatividade/`nextGameChange`).
  - Gates finais na `main` pós-Lote 2: Go gofmt vazio, vet OK, build OK, `go test -p 1 ./... -count=1` com Postgres real OK nos 9 pacotes (incluindo `avulsos`); Angular `npm run test:run` 33 arquivos / **206 testes passaram**; `npm run build` OK (`499,21 kB` sem warning).
  - P3 absorvido: **P3-02 confirmado corrigido** na FUT-24.
- **Lote 3 (CONCLUÍDO):**
  - FUT-32, FUT-33 e FUT-34 TODAS mergeadas na `main` (`--no-ff`) com QA `APROVADO` (0 P2). Commit extra na `main`: `44e6ff2` inclui `DELETE` em `Access-Control-Allow-Methods` de `withAPICORS` + teste unitário (corrige preflight cross-origin de `DELETE` de payment-tasks e externos).
  - **P3-04 confirmado corrigido** na FUT-33 (verificado por QA). P3-02 já estava na FUT-24.
  - Nota operacional: scripts `db-fut32.sh`/`db-qa32.sh` foram corrigidos (tinham sofrido expansão `&` do `sed`); conteúdo correto é `export TEST_DATABASE_URL='postgres://futebas:futebas@localhost:5432/<db>?sslmode=disable'`. Nunca usar `sed` com `&` em URL sem escapar.
  - Gates finais na `main` pós-Lote 3 (executados de fato): Go `gofmt -l` vazio, `go vet ./...` OK, `go build ./...` OK, `TEST_DATABASE_URL` (`futebas_test_main_l5`) `go test -p 1 ./... -count=1` OK nos 10 pacotes; Angular `npm run test:run` 34 arquivos / **230 testes passaram**; `npm run build` OK (`520,71 kB`). Warnings não bloqueantes de budget: initial `520,71 kB > 500 kB` e `rachas.css 4,25 kB > 4 kB` (`maximumError` são `1MB` e `8kB`, sem risco imediato).
- **Lote 4 (CONCLUÍDO):**
  - FUT-35 e FUT-36 mergeadas na `main` (`--no-ff`, merges `121b11e` e `5daadae`). FUT-36 QA `APROVADO` (orquestrador corrigiu P2 de flush em `app.spec.ts` isolado no `afterEach` + P3s reload/modal e trim de convidada). FUT-35 QA bloqueou só por arquivo `racha-summary-actions.spec.ts` fora da whitelist (edição autorizada pelo orquestrador, necessária ao `httpMock.verify()`); P2s reais corrigidos pelo orquestrador (`activeTaskTarget` zerado em `loadSummary`, sequência `paymentTasksReqSeq` anti-corrida, lista preservada em erro de GET). Todos os testes focados passaram antes dos merges.
  - Gates finais na `main` pós-Lote 4 (executados de fato): Go `gofmt -l` vazio, `go vet ./...` OK, `go build ./...` OK, `TEST_DATABASE_URL` (`futebas_test_main_l5`) `go test -p 1 ./... -count=1` OK nos 10 pacotes; Angular `npm run test:run` **37 arquivos / 257 testes passaram**; `npm run build` OK (warnings não bloqueantes de budget: initial `565,30 kB > 500 kB` e `rachas.css` `4,72 kB > 4 kB`; `maximumError` em `angular.json` são `1MB` e `8kB`).
  - Cronograma segue com diff pré-existente do usuário fora de todos os commits/merges.
- **Lote 5 (CONCLUÍDO):**
  - **P3-05 mergeada** na `main` (`79c0361`, branch `p3-05-trava-settling-reload` commit `435a9c7`): trava `settlingUserId` mantida até `await firstValueFrom(summaryApi.getMonthlyFees(...))` + `summaryResource.set(...)` concluir (ou falhar, com `role="alert"`), liberada no `finally`. QA `APROVADO` com 0 P0/P1/P2/P3 e spec novo `rachas-settle-lock.spec.ts`.
  - **Smoke local de ponta a ponta (backend Go) EXECUTADO E APROVADO** em 2026-12-30: binário compilado em `/tmp` subido na porta `18080` com DB dedicado `futebas_smoke_l5` (migrations aplicadas no boot), sem tocar nos processos do usuário (4200/8080); script `/tmp/futebas-lote5-prompts/smoke_l5.py` validou via `urllib` real: registro/login `expiresIn=3600` e JWT `exp-iat=3600`, token expirado 401 e `/auth/refresh` com `3600`, criação de racha mensal com `valorAvulsoCents=2500` persistido, promoção de tesoureira, CRUD de externo e `PATCH /ball-holder` (RBAC 403 para membro comum; `kind` `member`/`external`), rateio mensal com meta cheia `90000` e divisor com 3 membros + 1 externo (`baseAmountCents=22500`, soma `90000`), settle de membro e de externo pela tesoureira (`paidCents=45000`, `remainingCents=45000`), `payment-tasks` (400 em `outros` sem nota ≥3, criação/GET/DELETE de tarefas de membro e externo **sem** alterar `remainingCents` nem rateio), `ensure-next` gerando 3 reservas de quarta 20:00 America/Bahia idempotentes (mesmos IDs na 2ª chamada, por membro comum) e `avulsos` herdando `amountCents=2500` do racha, com `isFirstTime` e settle restrito a presidente/tesoureira. Processo temporário encerrado e DB/binário do smoke removidos.
  - **Gates finais na `main` pós-Lote 5 (executados de fato):** Go `gofmt -l .` vazio, `go vet ./...` OK, `go build ./...` OK, `TEST_DATABASE_URL` (`futebas_test_main_l5`) `go test -p 1 ./... -count=1` OK nos 10 pacotes; Angular `npm run test:run` **38 arquivos / 260 testes passaram** e `npm run build` OK (`565,43 kB`; warnings não bloqueantes pré-existentes de budget: initial `565,43 kB > 500 kB` e `rachas.css 4,72 kB > 4 kB`, `maximumError` `1MB`/`8kB`).
  - Cronograma segue com diff pré-existente do usuário fora de todos os commits/merges. Nenhum `git push` realizado.

## P3 absorvidos e status
- P3-01 → FUT-23 (corrigido); P3-03 → FUT-19 (corrigido); P3-02 → FUT-24 (corrigido); **P3-04 → FUT-33 (corrigido)**.
- **P3-05 → corrigida na sessão própria do Lote 5 (merge `79c0361`, confirmada por QA);** P3-06 → verificado não reproduzir (warning de budget, não erro).

## P3 novos abertos registrados (issues em `docs/arch/issues/`)
- `P3-07` (`p3-07-creategame-sem-advisory-lock.md`): `CreateGame` legado sem advisory lock compartilhado com `ensure-next`.
- `P3-08` (`p3-08-foco-inicial-modais-tarefa-sorteio.md`): foco inicial/focus trap em `TaskPaymentModal` e `SortearTimes`.
- Notas P3 menores sem issue própria (registradas aqui para rastreio): membership checada fora do tx de escrita em `externals.go` (FUT-25, TOCTOU teórico); settle de avulso já pago reexecuta `UPDATE` com `COALESCE` (FUT-27, inócuo); `membersResource.error()`/`externalsResource.error()` sem texto visual em `racha-detail` (FUT-28); falta spec dedicado de `note > 200` chars em `task-payment` (FUT-29).

## Adendo de integração real em Docker (2026-12-30 — leia antes de considerar validação completa)

Os gates finais registrados acima rodaram testes unitários/SQL e smoke HTTP parcial contra binário em `/tmp`, **sem** rebuildar a imagem Docker `gateway` e **sem** executar o smoke em navegador exigido em `PLANO-LOTE5.md` §4 item 4. Quando o usuário subiu a stack com `down -v` seguido de `up -d` (sem `--build`), o Compose reutilizou a imagem antiga de `2026-12-29T04:45:25` (sem migration 004 e sem rotas FUT-25/26/27/32 etc.), causando falhas em massa no app.

Integração real posterior com imagem reconstruída e Chromium headless (harness `scripts/qa-integration.sh`) rodou **116 checks: 104 passaram, 12 reproduções `bug_reproduced` (6 bugs únicos), 0 falhas de infra, 0 skips**. Somadas 2 sondas HTTP reais adicionais de Caixa/`ensure-next`, identificamos **7 novas issues** (`P1-01`, `P1-02`, `P2-01`..`P2-04`, `P3-09`), confirmamos em browser a `P3-08` e registramos `P3-10` (evidência estática). Relatório completo: `docs/arch/RELATORIO-INTEGRACAO-LOTE5.md`. Regras novas de portão em `docs/arch/QA-INTEGRACAO.md`.
