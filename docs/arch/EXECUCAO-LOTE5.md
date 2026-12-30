# Execução do Lote 5 — Estado para retomada pós-compactação

Atualizado pelo orquestrador a cada parada de lote (STOP). Prompts em `docs/arch/issues/`, plano em `docs/arch/PLANO-LOTE5.md`, backlog em `docs/mvp/BACKLOG.md`.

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
- **Lote 2 (CONCLUÍDO — parado no STOP 2 aguardando compactação do usuário):**
  - FUT-24, 25, 26, 27, 28, 29, 30 e 31 TODAS mergeadas na `main` com QA `APROVADO` (FUT-26 recebeu fix de 2 P2 em RSVP de externos; FUT-28 ajuste de select inicial da bola; FUT-29 reset de form e XOR de periodo; FUT-30 fix de 2 P2 de reatividade/`nextGameChange`).
  - Gates finais na `main` pós-Lote 2: Go gofmt vazio, vet OK, build OK, `go test -p 1 ./... -count=1` com Postgres real OK nos 9 pacotes (incluindo `avulsos`); Angular `npm run test:run` 33 arquivos / **206 testes passaram**; `npm run build` OK (`499,21 kB` sem warning).
  - P3 absorvido: **P3-02 confirmado corrigido** na FUT-24.
- **Lote 3 (CONCLUÍDO — parado no STOP 3 aguardando compactação do usuário):**
  - FUT-32, FUT-33 e FUT-34 TODAS mergeadas na `main` (`--no-ff`) com QA `APROVADO` (0 P2). Commit extra na `main`: `44e6ff2` inclui `DELETE` em `Access-Control-Allow-Methods` de `withAPICORS` + teste unitário (corrige preflight cross-origin de `DELETE` de payment-tasks e externos).
  - **P3-04 confirmado corrigido** na FUT-33 (verificado por QA). P3-02 já estava na FUT-24.
  - Nota operacional: scripts `db-fut32.sh`/`db-qa32.sh` foram corrigidos (tinham sofrido expansão `&` do `sed`); conteúdo correto é `export TEST_DATABASE_URL='postgres://futebas:futebas@localhost:5432/<db>?sslmode=disable'`. Nunca usar `sed` com `&` em URL sem escapar.
  - Gates finais na `main` pós-Lote 3 (executados de fato): Go `gofmt -l` vazio, `go vet ./...` OK, `go build ./...` OK, `TEST_DATABASE_URL` (`futebas_test_main_l5`) `go test -p 1 ./... -count=1` OK nos 10 pacotes; Angular `npm run test:run` 34 arquivos / **230 testes passaram**; `npm run build` OK (`520,71 kB`). Warnings não bloqueantes de budget: initial `520,71 kB > 500 kB` e `rachas.css 4,25 kB > 4 kB` (`maximumError` são `1MB` e `8kB`, sem risco imediato).
- **Lote 4 (CONCLUÍDO — parado no STOP 4 aguardando compactação do usuário):**
  - FUT-35 e FUT-36 mergeadas na `main` (`--no-ff`, merges `121b11e` e `5daadae`). FUT-36 QA `APROVADO` (orquestrador corrigiu P2 de flush em `app.spec.ts` isolado no `afterEach` + P3s reload/modal e trim de convidada). FUT-35 QA bloqueou só por arquivo `racha-summary-actions.spec.ts` fora da whitelist (edição autorizada pelo orquestrador, necessária ao `httpMock.verify()`); P2s reais corrigidos pelo orquestrador (`activeTaskTarget` zerado em `loadSummary`, sequência `paymentTasksReqSeq` anti-corrida, lista preservada em erro de GET). Todos os testes focados passaram antes dos merges.
  - Gates finais na `main` pós-Lote 4 (executados de fato): Go `gofmt -l` vazio, `go vet ./...` OK, `go build ./...` OK, `TEST_DATABASE_URL` (`futebas_test_main_l5`) `go test -p 1 ./... -count=1` OK nos 10 pacotes; Angular `npm run test:run` **37 arquivos / 257 testes passaram**; `npm run build` OK (warnings não bloqueantes de budget: initial `565,30 kB > 500 kB` e `rachas.css` `4,72 kB > 4 kB`; `maximumError` em `angular.json` são `1MB` e `8kB`).
  - Cronograma segue com diff pré-existente do usuário fora de todos os commits/merges.
- **Lote 5 (PRÓXIMO — iniciar SOMENTE após o usuário compactar e pedir para continuar Lote 5):**
  - P3-05: extrair bloco ```` ```text ```` de `docs/arch/issues/p3-05-trava-settling-reload.md` para `/tmp/futebas-lote5-prompts/p3-05-prompt.md`, branch/worktree `p3-05-trava-settling-reload`, agente `frontend-angular` (proibido `app.spec.ts`), QA, merge, gates.
  - Smoke local SEM matar/reiniciar processos do usuário: binário Go temporário em porta alternativa livre (ex.: `18080`) com env apontando para DB de teste dedicado (checar nomes de env em `gateway/cmd/api/main.go` antes). Via `curl`: login (`expiresIn: 3600`), criar racha mensal com `valorAvulsoCents`, `PATCH /ball-holder`, CRUD `/externals` + presença, `/monthly-fees` (meta = `rent_amount_cents` cheio, divisor com externos), settle de externo por tesoureira, `/payment-tasks` (sem alterar saldo devedor/`remainingCents`) e `/games/ensure-next` (3 reservas idempotentes). Encerrar processo temporário ao final.
  - Marcar este arquivo `CONCLUÍDO` e entregar **STOP 5 final** com resumo de tudo entregue, P3s fechados/pendentes e testes.

## P3 absorvidos e status
- P3-01 → FUT-23 (corrigido); P3-03 → FUT-19 (corrigido); P3-02 → FUT-24 (corrigido); **P3-04 → FUT-33 (corrigido)**.
- P3-05 → sessão própria no Lote 5; P3-06 → verificado não reproduzir (warning de budget, não erro).

## P3 novos abertos registrados (issues em `docs/arch/issues/`)
- `P3-07` (`p3-07-creategame-sem-advisory-lock.md`): `CreateGame` legado sem advisory lock compartilhado com `ensure-next`.
- `P3-08` (`p3-08-foco-inicial-modais-tarefa-sorteio.md`): foco inicial/focus trap em `TaskPaymentModal` e `SortearTimes`.
- Notas P3 menores sem issue própria (registradas aqui para rastreio): membership checada fora do tx de escrita em `externals.go` (FUT-25, TOCTOU teórico); settle de avulso já pago reexecuta `UPDATE` com `COALESCE` (FUT-27, inócuo); `membersResource.error()`/`externalsResource.error()` sem texto visual em `racha-detail` (FUT-28); falta spec dedicado de `note > 200` chars em `task-payment` (FUT-29).
