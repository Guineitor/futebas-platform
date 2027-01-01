# Execução do Lote 6 — Estado para retomada pós-compactação

Status: **LOTE 3 CONCLUÍDO E TESTADO (120/120 na integração r1, E2E 31/31). PARADO aguardando compactação e `sim` do usuário para iniciar o Lote 4 (FUT-50 e FUT-51).**

## Regras fixas do usuário (prevalecem sobre PLANO-LOTE6.md, QA-INTEGRACAO.md, mkqa.py e qa-reviewer.md)
- Lançamento real: `./scripts/run-session.sh <agente> <prompt.md> <timeout_min> <worktree>` via Bash `run_in_background=true` (impl 45–50 min, QA 25 min, fix 20–25 min). Modelo default em `~/.kimi-code/config.toml` já é `kimi-code/k3.2-flash`. Node do host `v22.23.4`, Go `1.27.5`.
- Worktrees fora do repo principal: `/home/fedora/.kimi-code/worktrees/wd_futebas-new-app_bdd4a828c5d5/<branch>` criadas de `main` local já mergeada (`git worktree add <path> -b <branch> main`). Para FE, `ln -sfn /home/fedora/Documentos/Projetos/futebas-new-app/app/node_modules <wt>/app/node_modules` (nunca commitar; `git add` sempre explícito).
- **Teto rígido de 3 processos `run-session.sh` simultâneos** (soma impl+QA+fix). O Lote 2 roda em 2 sub-ondas (`39,40,41,42` depois `44,45,46,47`), preenchendo vagas liberadas da sub-onda atual sem passar de 3.
- **(a) QA por história:** `qa-reviewer` via `run-session.sh`, read-only, sem ler `BACKLOG.md`/cronogramas e **sem Docker/qa-integration.sh** (sobrescreve bullet de Docker de `.kimi-code/agents/qa-reviewer.md`).
  - Go: `gofmt -l .` vazio, `go vet ./...`, `go build ./...`, `TEST_DATABASE_URL='postgres://futebas:futebas@localhost:5432/<db_qa>?sslmode=disable' go test -p 1 ./... -count=1` sem skips SQL.
  - FE: `cd app && npm run test:run` e `cd app && npm run build`.
  - DBs exclusivos já são criados pelo orquestrador antes via `docker exec futebas-new-app-postgres-1 psql -U futebas -d postgres -q -c "DROP DATABASE IF EXISTS <db> WITH (FORCE);" -c "CREATE DATABASE <db> OWNER futebas;"` (impl e QA com DBs separados; QA só recebe URL pronta e não roda Docker).
  - Orquestrador commita impl com `git add` explícito ANTES de abrir QA (`git diff main...HEAD` revisto).
  - `PLANO-LOTE6.md` e `docs/arch/issues/fut-*.md` estão untracked no repo principal (não existem nas worktrees): gerador `gen.py` já inclui instrução de caminho absoluto `/home/fedora/Documentos/Projetos/futebas-new-app/docs/arch/...` somente leitura e proibição de copiar/commitar.
- **Gerador de prompts reutilizável:** `/tmp/futebas-l6-prompts/gen.py` (subcomandos `impl` e `qa`; ver `python3 /tmp/futebas-l6-prompts/gen.py -h`). Gera em `/tmp/futebas-l6-prompts/fut-XX-impl.md` e `fut-XX-qa.md` já com overrides de Docker/BACKLOG, whitelist e comandos.
  - Parecer de QA fica no log mais recente `<wt>/.squad-logs/` (`tail -n 60`); veredito na última linha `PARECER: APROVADO` ou `PARECER: BLOQUEADO (P0/P1)`. P0/P1 bloqueiam merge; P2 que quebra AC/contrato ou história futura corrige antes (fix direto ou sessão curta + revalidação); P3 anotar aqui.
- **(b) Fechamento de CADA lote:** merge `--no-ff` na `main` local (sem `git push`), gates completos na `main` (Go gofmt/vet/build/`go test -p 1 ./... -count=1` com DB recriado `futebas_test_main_l6`; Angular `test:run` + `build`) + UMA vez `./scripts/qa-integration.sh --project futebas-qa-l6-lote<N> --out-dir /tmp/futebas-it-l6-lote<N>` com build fresco (sem `--skip-build`; ler `results.json` exigindo `passed == total`, `bug_reproduced=0`, `failed=0`, `failed_infra=0`, `infraFailed=false`). Se achar bug real, corrigir na `main`, revalidar e repetir a integração com outro `--out-dir` (`-r2` etc.) preservando evidência anterior.
- Nunca commitar `Cronograma-Futebas-14-dias.md` nem tocar nos outros 3 diffs pré-existentes do usuário (`Kit-Squad-Agentico-Futebas/.kimi-code/agents/po.md`, `docs/mvp/BACKLOG.md`, `prompts/01-po-sessao.md`). `app/dist` é gitignored.
- **(c) Sequência:** L1 (CONCLUÍDO) → STOP; L2 = {39,40,41,42} sub-onda A e {44,45,46,47} sub-onda B → STOP; L3 = 43,48,49,52 → STOP; L4 = 50,51 → STOP. Sempre salvar este arquivo e pedir compactação ao usuário após cada lote testado. OpenAPI (`docs/arch/openapi-slice1.yaml`) **CONGELADO desde FUT-37** — nenhuma outra issue pode editá-lo (whitelist do QA cobra isso).

## Lote 1 — CONCLUÍDO (evidências e hashes)
- **FUT-37** (`go-developer`, branch `fut-37-mensal-base`, impl `c146978`): QA `APROVADO` (0 P0/P1/P2; P3 informativo: POST `/api/teams` rejeita `originTeamId`/`lockedAt` mesmo `null` explícito — TS já omite). Merge `--no-ff` na `main`: `9940d45`.
- **FUT-38** (`frontend-angular`, branch `fut-38-team-api-mensal`, impl `f2d8fc7`): QA `APROVADO` (0 P0–P3). Merge `--no-ff` na `main`: `1fa3bce`.
- Commit `1bf2be3` na `main` (harness QA): `scripts/qa/smoke_http.py` passou a enviar `memberMonthlyFeeCents:16000, expectedMembers:5` no POST mensal; `scripts/qa/e2e_browser.mjs` ganhou shim `page.route` transitório que injeta esses 2 campos no POST `/api/teams` SOMENTE se `#team-member-monthly-fee` ainda não existir no DOM (se desativa sozinho após FUT-44).
- **Hotfix `bdfd1e5` na `main` (achado pelo portão Docker L1):** a migration 007 removeu `ledger_entries_monthly_fee_payment_idx`, expondo que `Settle`/`SettleExternal` (`fees`) inseriam novo `ledger_entries` em baixa repetida (a FUT-40 só corrigiria no L2). Corrigido com `SELECT ... FOR UPDATE` + retorno idempotente `PAID` com `paidAt` `.UTC()` sem novo INSERT; setup SQL de `fees` (`pg_integration_test.go`) agora aplica 006+007 (atenção: FUT-40 já herda isso); novo teste `TestPgBaixaRepetidaNaoDuplicaLedgerAposMigration007`.
- Gates finais na `main` pós-hotfix: Go gofmt/vet/build OK e 10/10 pacotes `ok` com `futebas_test_main_l6`; Angular `test:run` **40 arquivos / 292 testes passaram** e `build` OK (`573,14 kB`, warnings pré-existentes de budget abaixo de `maximumError`).
- Integração final: `./scripts/qa-integration.sh --project futebas-qa-l6-lote1 --out-dir /tmp/futebas-it-l6-lote1-r2` → **`total:120, passed:120, bug_reproduced:0, failed:0, failed_infra:0, skipped:0`, `infraFailed:false`** (E2E browser incluso). Stack `futebas-qa-l6-lote1` derrubada com `down -v` automaticamente; nenhum container `futebas-qa-*` residual. Sem `git push`.

## Lote 2 — Execução (8 issues: 39,40,41,42 sub-onda A; 44,45,46,47 sub-onda B)
Todas com QA por história `APROVADO` sem Docker (Postgres exclusivo nos QAs Go; `test:run` + `build` nos QAs FE) e merge `--no-ff` na `main` local, sem `git push`. OpenAPI e migrations `.sql` intactos.

| Issue | Branch (worktree em `/home/fedora/.kimi-code/worktrees/wd_futebas-new-app_bdd4a828c5d5/`) | Impl | Merge `--no-ff` na main | QA |
|---|---|---|---|---|
| FUT-39 | `fut-39-team-patch` | `1b87660` | `361d022` | APROVADO (P3 TOCTOU `locked_at` em `UpdateRole`/`SetBallHolder`/`CreateExternal`/`DeleteExternal` via `GetForMember` fora da tx — FUT-43 é candidata a cobrir/revalidar quando gravar `locked_at`) |
| FUT-40 | `fut-40-fees-fixo-estorno` | `1b597f4` | `33ed4b6` | APROVADO (P3: Settle lê `locked_at` sem FOR UPDATE em `teams`; P3: legado `amount_cents=0` sem ledger reverse devolve `ALREADY_REVERSED` em vez de código específico) |
| FUT-41 | `fut-41-conta-quadra` | `6d11042` | `099d3db` | APROVADO (0 P0–P3) |
| FUT-42 | `fut-42-booking-multidia` | `619b2bc` | `96a100b` | APROVADO (0 P0–P3) |
| FUT-44 | `fut-44-create-mensal` | `b45460a` | `2ca7ccd` | APROVADO na 2ª revisão com whitelist ampliada (P3: mensal permite submit com `weekday` vazio `''` e `weekdays: []`, criando racha sem dia). Ver nota de specs externas abaixo. |
| FUT-45 | `fut-45-team-config` | `07cfd87` | `5635ee5` | APROVADO na reexecução limpa (P3: todo 409 vira msg de racha encerrado; P3: derivação diária→mensal pré-preenche `rentAmount` da diária) |
| FUT-46 | `fut-46-venue-summary` | `26d3dd9` | `e03d1a3` | APROVADO (0 P0–P3) |
| FUT-47 | `fut-47-finance-logs` | `cc6cc5f` | `b1fe7cf` | APROVADO (P3 cosmético: linha em branco extra) |

- **Ajuste de specs externas na FUT-44 (`b45460a`):** +1 linha `await ...('#team-member-monthly-fee', '160,00')` em `app/src/app/app.spec.ts`, `app/src/app/features/rachas/rachas.spec.ts` e `app/src/app/features/settings/settings.spec.ts` (autorizado formalmente pelo orquestrador via `--extra-whitelist` no prompt de QA). Necessário porque FUT-44 mudou default para mensal com `memberMonthlyFee` `'0,00'` inválido e os 3 testes legados não preenchiam o campo. `app.spec.ts` e `rachas.spec.ts` já chegam corrigidos na `main` para o branch de FUT-50 (L4).
- **Commit de harness L2 (`3d3c8d7`)** — só `scripts/qa/smoke_http.py` e `scripts/qa/e2e_browser.mjs`:
  - Smoke: `A1_TARGET_FULL_AND_DIVISOR` espera `baseAmountCents=16000` e `target=5×16000=80000`; `remainingCents` usa `max(0, target - paid)`; `A1_MID_MONTH_SUM_DIVERGENCE_DOCUMENTED` (ID mantido, categoria `regressao`) valida regra de cota fixa (`16000` no externo novo, antigas preservadas, `target` acompanha `n×16000` na entrada/saída).
  - E2E: criação mensal preenche `#team-member-monthly-fee` `'160,00'` e `#team-expected-members` `'5'` quando os inputs existem (shim de rota antigo virou só fallback); teste de adicionar externo exige `after.baseAmountCents === before.baseAmountCents` e `extItem.amountCents === after.baseAmountCents`.

### Lição operacional importante para L3/L4 (FE)
- Falhas em lote de 15–18 testes em specs alheias (`racha-summary-actions`, `rachas-task-payment`) foram **timeouts de 5000ms do Vitest sob colisão de CPU** quando agentes rodavam `test:run ... | tail` em background junto com `build` ou `vitest` cru. Confirmado duas vezes: reexecução isolada passou 100% (`307/307`, `298/298`).
- `gen.py` em `/tmp/futebas-l6-prompts/gen.py` foi atualizado:
  - FE QA: `npm run test:run > /tmp/futebas-test-<id>-qa.log 2>&1` ESTRITAMENTE ANTES de `npm run build`; proíbe `| tail`, proíbe `npx vitest` cru, proíbe `&`+polling pesado simultâneo; orienta 1 reexecução isolada de `test:run` antes de acusar timeout isolado.
  - `qa --extra-whitelist "<texto>"` adiciona exceção formal autorizada pelo orquestrador na seção de whitelist do prompt.
- **Política do orquestrador para L3/L4:** QAs FE rodam de preferência **1 por vez** (ou sem nenhum outro `npm run build`/`test:run` concorrente — cada QA FE isolado leva **~3–5 min** no total). Teto continua 3 processos `run-session.sh` somando impl+QA.

### Estado de portões L2 (antes da integração)
- Go na `main` (com 39+40+41+42): `gofmt -l .` vazio, `go vet`, `go build` OK e `go test -p 1 ./... -count=1` OK nos 10 pacotes com `futebas_test_main_l6` recriado.
- Angular na `main` (com 44+45+46+47): `npm run test:run` **43 arquivos / 333 testes passaram**; `npm run build` OK (`578,93 kB` inicial, só warnings conhecidos de budget abaixo de `maximumError`).
- Integração r1: `./scripts/qa-integration.sh --project futebas-qa-l6-lote2 --out-dir /tmp/futebas-it-l6-lote2` → 119/120 (smoke HTTP 89/89 passou; E2E 30/31). Único `bug_reproduced`: P3-04 do E2E usava `paymentDueDay='29'` como inválido para checar erro após blur, mas FUT-44 ampliou oficialmente a faixa para 1..31 — app estava certo (`29` válido, `0` inválido no submit com 0 POSTs). Relatório/evidência preservados em `/tmp/futebas-it-l6-lote2` (consertado com commit `2be2552` trocando `29`→`32` só em `e2e_browser.mjs`).
- **Integração final L2 (r2, build fresco sem `--skip-build`):** `./scripts/qa-integration.sh --project futebas-qa-l6-lote2 --out-dir /tmp/futebas-it-l6-lote2-r2` → **`total:120, passed:120, bug_reproduced:0, failed:0, failed_infra:0, skipped:0`, `infraFailed:false`**, E2E browser **31/31** (`consoleErr=0, pageErr=0, httpErr=0`). Stack `futebas-qa-l6-lote2` derrubada com `down -v` automaticamente; zero containers `futebas-qa-*` ativos. HEAD da `main` ao fechar L2: commit deste doc (último antes era `2be2552`).

## Próximo passo ao retomar (quando usuário disser `sim` para Lote 3, após compactação)
Pré-condições L3 **já cumpridas** na `main` (37, 38, 39, 40, 42 e 45 todas mergeadas). OpenAPI segue CONGELADO.
1. Bancos `futebas_test_fut43` e `futebas_test_qa43` **JÁ CRIADOS** vazios (recriar `qa43` limpo antes do QA; recriar `futebas_test_main_l6` no gate da `main`). **Prompts de impl do L3 JÁ GERADOS** em `/tmp/futebas-l6-prompts/fut-{43,48,49,52}-impl.md`.
2. Criar worktrees de `main` (HEAD atual da `main` já tem L2 completo):
   - Go: `fut-43-switch-frequency` (agente `go-developer`, whitelist `gateway/internal/team/**` — proibido `.sql` em `migrations/` e `migrations.go`).
   - FE (com `ln -sfn /home/fedora/Documentos/Projetos/futebas-new-app/app/node_modules <wt>/app/node_modules`):
     - `fut-48-detail-config` (`frontend-angular`, whitelist `app/src/app/features/rachas/racha-detail/**`; não edita `team-config/**` nem `rachas.ts/html`).
     - `fut-49-summary-reverse` (`frontend-angular`, whitelist EXATA de 3 arquivos: `app/src/app/features/rachas/summary/racha-summary-api.service.ts`, `summary.model.ts` e `racha-summary-reverse.spec.ts` novo — `gen.py` extrai certinho).
     - `fut-52-jogo-multidia` (`frontend-angular`, whitelist dos 5 arquivos raiz `app/src/app/features/jogo/{jogo.ts,jogo.html,jogo.css,jogo.spec.ts,jogo-create.spec.ts}` — proibido editar `jogo.model.ts`/`jogo-api.service.ts`).
3. Worktrees devem ser criadas com os nomes EXATOS das branches esperadas pelos prompts já gerados (`fut-43-switch-frequency`, `fut-48-detail-config`, `fut-49-summary-reverse`, `fut-52-jogo-multidia`), de `main` atual, e symlink `app/node_modules` nas 3 FE. Se preferir regenerar prompts, `gen.py` cobre:
   - `python3 /tmp/futebas-l6-prompts/gen.py impl FUT-43 go fut-43-switch-frequency --db futebas_test_fut43`
   - `gen.py impl FUT-48 fe fut-48-detail-config`, idem 49 (`fut-49-summary-reverse`) e 52 (`fut-52-jogo-multidia`).
   - QAs Go com `gen.py qa FUT-43 go <wt_abs> --db futebas_test_qa43` (recriar DB qa43 limpo antes; commit explícito antes do QA).
4. Fila com teto 3 `run-session.sh` (sugestão: impl 43 + impl 48 + impl 49 iniciais; 52 entra no 1º slot livre; QA 43 Go pode ir junto com QAs FE desde que só 1 QA FE rode testes por vez — ideal rodar QAs FE estritamente um após o outro, que leva só 3–5 min cada).
5. Fechar L3: merges `--no-ff` na `main`, gates completos na `main` (Go + Angular), checar se `smoke_http.py`/`e2e_browser.mjs` precisam de ajuste (FUT-43 `switch-frequency` é rota nova e não quebra fluxos antigos; FUT-48 adiciona `app-team-config-panel` dentro de `RachaDetail` — atenção se E2E clicar botões de `RachaDetail` que mudaram texto, e FUT-52 muda textos/estrutura de `features/jogo/jogo.*` — E2E usa `app-jogo`, `#create-game-title`, `.confirm-date-button`, `.new-date-btn`, `.actions-row button.btn-outline` em linhas ~908–945; conferir o HTML mergeado de FUT-52 se E2E falhar lá). Commit explícito só de `scripts/qa/*` se precisar ajustar harness. Rodar `./scripts/qa-integration.sh --project futebas-qa-l6-lote3 --out-dir /tmp/futebas-it-l6-lote3` com build fresco → atualizar este arquivo → STOP pedindo compactação.

## Lote 3 — Execução (43 Go + 48, 49, 52 FE)
Todas com QA por história `APROVADO` sem Docker (FUT-43 com banco Postgres exclusivo `futebas_test_qa43`, 0 skips SQL; QAs FE serializados `test:run`+`build`). Merges `--no-ff` na `main` local, sem `git push`. OpenAPI (`openapi-slice1.yaml`) e migrations `.sql` intactos (0 diff desde `19856d5`).

| Issue | Branch | Impl | Merge `--no-ff` na main | QA |
|---|---|---|---|---|
| FUT-43 | `fut-43-switch-frequency` | `a1fced4` | `65704ec` | APROVADO (0 P0–P3; tx única `FOR UPDATE` em A, concorrência 1×201+1×409, saldo A=0 e transfer único; também cobre TOCTOU de `locked_at` nesse caminho) |
| FUT-48 | `fut-48-detail-config` | `1a2764a` | `fea2bbf` | APROVADO (338/338 no branch; P3 cosmético: `formatBRL`/`modalityLabel` com `export` redundante em `racha-detail.ts:25-37`) |
| FUT-49 | `fut-49-summary-reverse` | `194cebe` | `164c1fb` | APROVADO (0 P0–P3, 338/338 no branch; schema OpenAPI `ReverseMonthlyFeeResponse` confere `paidAt: string \| null`) |
| FUT-52 | `fut-52-jogo-multidia` | `f0f3f98` | `a3966a3` | APROVADO (338/338 no branch; P3: `jogo.ts:89-99` strings em branco em `weekdays` podem ativar nota de múltiplos dias com 1 dia visível ou não cair em fallback `weekday` — resolver com lista única filtrada por `trim()` não-vazio). Observação fora de escopo (não bloqueante): `proximos-jogos.ts` limita `ensure-next` a `slice(0,2)` e `scheduleKey` não inclui `weekdays` (design pré-existente fora da whitelist FUT-52; avaliar issue futura se quiserem >2 jogos exibidos) |

### Portões na `main` pós-merges L3
- Go: `gofmt -l .` vazio, `go vet`, `go build` OK e `go test -p 1 ./... -count=1` **10/10 pacotes `ok`** (0 skips) com `futebas_test_main_l6` recriado (rodado após merges 43+48+49; FUT-52 é 100% FE, zero diff em `gateway/`).
- Angular (após 4 merges): `npm run test:run` **45 arquivos / 348 testes passaram** e `npm run build` OK (`602,60 kB` inicial, só warnings conhecidos de budget abaixo de `maximumError`).
- **Integração final L3 (r1, build fresco sem `--skip-build`):** `./scripts/qa-integration.sh --project futebas-qa-l6-lote3 --out-dir /tmp/futebas-it-l6-lote3` → **`total:120, passed:120, bug_reproduced:0, failed:0, failed_infra:0, skipped:0`, `infraFailed:false`**, E2E browser **31/31** (`consoleErr=0, pageErr=0, httpErr=0`, só 401 esperados de teste). Stack `futebas-qa-l6-lote3` derrubada com `down -v` automaticamente; zero containers `futebas-qa-*` residuais. Sem `git push`.

## Próximo passo ao retomar — LOTE 4 (quando usuário disser `sim` pós-compactação)
Issues: **FUT-50** (`frontend-angular`) e **FUT-51** (`frontend-angular`). Pré-condições (37–49 e 52 mergeadas) **já cumpridas** na `main`. OpenAPI CONGELADO. `gen.py` em `/tmp/futebas-l6-prompts/gen.py` gera impl/QA a partir de `/home/fedora/Documentos/Projetos/futebas-new-app/docs/arch/issues/fut-50-*.md` e `fut-51-*.md` (não existem nas worktrees — `gen.py` já escreve caminho absoluto só-leitura).
1. Ler `docs/arch/PLANO-LOTE6.md` (trecho L4, se precisar) e os cabeçalhos/whitelist das issues 50 e 51 (NUNCA `BACKLOG.md` nem cronogramas).
2. Criar worktrees de `main` atual (commit do fechamento L3, último antes era `a3966a3`) em `/home/fedora/.kimi-code/worktrees/wd_futebas-new-app_bdd4a828c5d5/`:
   - Sugestão de branches (passar MESMO nome ao `gen.py impl`): `fut-50-home-mensal` e `fut-51-caixa-log` (conferir se `gen.py impl` fixa nome de branch — se fixar, usar o nome que o prompt imprimir).
   - `git worktree add <path> -b <branch> main` + `ln -sfn /home/fedora/Documentos/Projetos/futebas-new-app/app/node_modules <path>/app/node_modules`.
   - Gerar: `python3 /tmp/futebas-l6-prompts/gen.py impl FUT-50 fe <branch50>` e `gen.py impl FUT-51 fe <branch51>` (ambas FE, sem `--db`).
3. Rodar impl 50 e impl 51 em paralelo (2/3 slots). Whitelists:
   - FUT-50: `rachas.ts/html/css` + `rachas*.spec.ts` raiz + **única dona** de `app/src/app/app.spec.ts`.
   - FUT-51: `caixa.{ts,html,css}`, `caixa.model.ts` e `*.spec.ts` **diretamente** em `app/src/app/features/caixa/` — **proibido** `app.spec.ts` e **proibido** tocar `caixa/finance-logs/**` (FUT-47 criou `caixa/finance-logs/finance-logs.spec.ts` dentro de subpasta: FUT-51 não pode editar/apagar, só manter passando). Conferir whitelist exata que `gen.py` extraiu do prompt da issue antes de commitar.
   - `app.spec.ts` e `rachas.spec.ts` já estão ajustados na `main` desde FUT-44 (`#team-member-monthly-fee` `'160,00'`).
4. Commitar com `git add` explícito (nunca `app/node_modules`) e rodar QAs FE **estritamente serializados** (1 por vez, timeout 30 min: `gen.py qa FUT-50 fe <wt_abs>` e idem 51; nenhum `test:run`/`build` Angular concorrente na `main` ou em outra worktree durante o `test:run` do QA). Se houver overlap de arquivos entre 50 e 51 (ambas podem querer spec em `rachas*` vs `caixa*`), `gen.py` já gerou whitelist da issue; verificar conflito de merge antes do 2º merge.
5. Merges `--no-ff` na `main` local (sem push). Gates completos na `main`: Go (`gofmt`, `go vet`, `go build`, `futebas_test_main_l6` recriado + `go test -p 1 ./... -count=1`) e Angular sequencial (`test:run` + `build` sem outros processos Angular rodando).
   - **Atenção E2E na FUT-50 (Home Racha):** FUT-50 muda card Home mensal (remove/ajusta "Valor por membro" ou card de vencimento — fora de escopo da FUT-48). E2E usa linhas de `Dar baixa` (`Pago`, `R$`), seletores de mensalidade e abas (`rachas.html` / `caixa.html`). Se FUT-50 ou FUT-51 mudarem seletores usados por `scripts/qa/e2e_browser.mjs` ou `smoke_http.py`, corrigir o harness na `main` em commit separado explícito só de `scripts/qa/*` (preservando evidência r1).
6. Integração com build fresco: `./scripts/qa-integration.sh --project futebas-qa-l6-lote4 --out-dir /tmp/futebas-it-l6-lote4` (exigir `passed==total`, `bug_reproduced=0`, `failed=0`, `failed_infra=0`, `infraFailed=false`). Se precisar re-rodar, usar `--out-dir ...-r2`. Atualizar e commitar **só** `docs/arch/EXECUCAO-LOTE6.md` (ou junto com `scripts/qa/*` em commits separados explícitos) → STOP pedindo compactação (Lote 6 inteiro concluído).

## Lotes
- **Lote 1:** CONCLUÍDO (FUT-37, FUT-38 mergeadas, 120/120 integração).
- **Lote 2:** CONCLUÍDO (39–42 e 44–47 mergeadas, gates Go/Angular verdes, 120/120 na integração r2).
- **Lote 3:** CONCLUÍDO (43, 48, 49, 52 mergeadas, gates Go/Angular verdes, 120/120 na integração r1 com E2E 31/31).
- **Lote 4:** pendente (50, 51; FUT-50 única dona de `app/src/app/app.spec.ts` e de `rachas.*`; FUT-51 edita `caixa.*` raiz e specs diretos de `caixa/` — lembrar que FUT-47 criou `caixa/finance-logs/` com spec dentro da subpasta que FUT-51 NÃO pode editar).
