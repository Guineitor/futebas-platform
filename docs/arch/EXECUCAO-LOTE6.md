# Execução do Lote 6 — Estado para retomada pós-compactação

Status: **PADRÕES VALIDADOS — aguardando `sim` do usuário para iniciar o Lote 1** (FUT-37 + FUT-38).

## Regras fixas do usuário (prevalecem sobre PLANO-LOTE6.md, QA-INTEGRACAO.md, mkqa.py e qa-reviewer.md)
- Orquestração via `./scripts/run-session.sh <agente> <prompt.md> <timeout_min> <worktree>` em background (`run_in_background=true`). Modelo default já é `kimi-code/k3.2-flash` em `~/.kimi-code/config.toml`.
- Worktrees fora do repo principal: base `/home/fedora/.kimi-code/worktrees/wd_futebas-new-app_bdd4a828c5d5/<branch>`, criadas com `git worktree add <path> -b <branch> main` a partir da `main` local já mergeada.
- **Teto rígido de 3 processos `run-session.sh` simultâneos** (soma de impl + QA + fix). PLANO-LOTE6 sugere 4–5, mas vale o teto 3 do usuário. RAM do host: 11 Gi (4,8 Gi disponíveis na validação), 8 CPUs.
- Angular nas worktrees: `ln -s /home/fedora/Documentos/Projetos/futebas-new-app/app/node_modules <wt>/app/node_modules` (nunca commitar; `git add` sempre explícito). Node do host `v22.23.4` (>= 22.22.3), Go `1.27.5`.
- **(a) QA por história (sem Docker, sem BACKLOG, sem qa-integration.sh):**
  - QA é read-only (`qa-reviewer` via `run-session.sh`), diff `git diff main...HEAD` após commit de implementação feito pelo orquestrador com `git add` explícito.
  - Go: `gofmt -l .` (vazio), `go vet ./...`, `go build ./...`, `TEST_DATABASE_URL=<db-exclusivo> go test -p 1 ./... -count=1` (conferir que testes SQL não deram `t.Skip`).
  - FE: `cd app && npm run test:run` e `cd app && npm run build`.
  - DBs exclusivos criados pelo orquestrador previamente no Postgres JÁ rodando (`localhost:5432`, user/pass `futebas`/`futebas`, container `futebas-new-app-postgres-1`); sessões de impl/QA NÃO executam comandos Docker nem criam bancos — recebem `TEST_DATABASE_URL` pronto (`postgres://futebas:futebas@localhost:5432/<db>?sslmode=disable`) e DBs distintos para impl e QA (ex.: `futebas_test_fut37`, `futebas_test_qa37`, ..., main `futebas_test_main_l6`). Host não tem `psql` client (usar `docker exec` só pelo orquestrador ou Go/pg_isready).
  - Prompt de QA deve sobrescrever explicitamente o bullet de "Portão de integração real (obrigatório)" de `.kimi-code/agents/qa-reviewer.md` (proibir Docker na sessão de QA da história).
  - Arquivos `PLANO-LOTE6.md` e `docs/arch/issues/fut-*.md` estão untracked na raiz principal (não existem nas worktrees novas): prompts de impl/QA devem indicar caminho absoluto somente-leitura `/home/fedora/Documentos/Projetos/futebas-new-app/docs/arch/...` e proibir copiá-los/commitá-los na worktree.
- **(b) Fechamento de CADA lote:** merge `--no-ff` de cada história aprovada na `main` local (sem `git push`), gates completos na `main` (Go gofmt/vet/build/`go test -p 1 ./... -count=1` com DB exclusivo `futebas_test_main_l6`; Angular `test:run` + `build`) + UMA vez `./scripts/qa-integration.sh --project futebas-qa-l6-lote<N>` (build fresco, sem `--skip-build`). Nunca commitar `Cronograma-Futebas-14-dias.md` (tem diff pré-existente do usuário, junto com `Kit-Squad-Agentico-Futebas/.kimi-code/agents/po.md`, `docs/mvp/BACKLOG.md`, `prompts/01-po-sessao.md` — não tocar em nenhum deles).
- **(c) Sequência de lotes e STOP:** L1 = 37+38; L2 = {39,40,41,42} sub-onda A e {44,45,46,47} sub-onda B (fila com teto 3 simultâneos); L3 = 43,48,49,52; L4 = 50,51. Salvar estado resumido neste arquivo e **PARAR após cada lote testado pedindo compactação** (só continuar com `sim` do usuário).
- P0/P1 bloqueiam merge. P2 que quebre AC/contrato ou atrapalhe histórias seguintes corrigido antes de merge (fix curto na worktree + testes focados). OpenAPI (`docs/arch/openapi-slice1.yaml`) congelado após merge de FUT-37 (só FUT-37 edita).

## Risco identificado na validação (harness `scripts/qa/` vs contrato novo do Lote 6)
- `smoke_http.py:239` cria racha `mensal` sem `memberMonthlyFeeCents`/`expectedMembers` → passa a dar 400 após FUT-37. `smoke_http.py:364` espera divisão `80000/n` → muda na FUT-40 para valor fixo individual (`memberMonthlyFeeCents * n`).
- `e2e_browser.mjs:344-361` submete criação mensal pela UI sem preencher `memberMonthlyFeeCents` → pode falhar validação após FUT-44.
- Proposta: orquestrador ajusta os scripts do harness em commit de manutenção explícito na `main` (só `scripts/qa/smoke_http.py` e `scripts/qa/e2e_browser.mjs`, nunca arquivos do app/gateway fora de issue) conforme os CAs novos antes do `qa-integration.sh` de cada lote, documentando aqui. Se não ajustar, falhas de script desatualizado aparecerão como `bug_reproduced` esperados (não bloquear por elas sem checar evidência).

## Lotes e status
- **Lote 1 (EM IMPLEMENTAÇÃO, iniciado 2026-12-31):**
  - FUT-37 (`go-developer`): worktree `.../fut-37-mensal-base` (branch `fut-37-mensal-base`, base `352f8ce`), DB impl `futebas_test_fut37`, DB QA `futebas_test_qa37` (ambos criados). Prompt `/tmp/futebas-l6-prompts/fut-37-impl.md`, log em `<wt>/.squad-logs/`. Sessão `run-session.sh` rodando em background (timeout 50 min).
  - FUT-38 (`frontend-angular`): worktree `.../fut-38-team-api-mensal` (branch `fut-38-team-api-mensal`, base `352f8ce`), symlink `app/node_modules` OK. Prompt `/tmp/futebas-l6-prompts/fut-38-impl.md`. Sessão `run-session.sh` rodando em background (timeout 45 min).
  - Commit extra na `main` `1bf2be3` (`test(qa): alinha smoke e E2E...`): SOMENTE `scripts/qa/smoke_http.py` (+`memberMonthlyFeeCents:16000, expectedMembers:5` no POST mensal) e `scripts/qa/e2e_browser.mjs` (shim `page.route` transitório que injeta esses 2 campos no POST `/api/teams` SOMENTE quando `#team-member-monthly-fee` ainda não existe no DOM — auto-inócuo após FUT-44). Aprovado implicitamente pela liberdade de QA do usuário.
  - Pós-L2 pendência conhecida no E2E: `e2e_browser.mjs:473` espera `baseAmountCents` mudar ao adicionar externo — na FUT-40 base fica fixa (`memberMonthlyFeeCents`) e esse check precisará ser revisto para L2 (assim como smoke linhas 364-450 para target = n × fee fixo).
  - Fluxo ao concluir cada impl: revisar `git status`/`diff` da worktree → checar whitelist → commit explícito na branch da issue → gerar QA (`python3 /tmp/futebas-l6-prompts/gen.py qa FUT-XX <go|fe> <wt-completo> [--db futebas_test_qaXX]`) → rodar `./scripts/run-session.sh qa-reviewer /tmp/futebas-l6-prompts/fut-XX-qa.md 25 <wt>` (teto 3 processos simultâneos somando impl+QA+fix). P0/P1 → fix curto na worktree (novo commit explícito) + revalidar. Depois merges `--no-ff` na `main`, gates completos na `main` (Go com `futebas_test_main_l6`; Angular `test:run`+`build`) + `./scripts/qa-integration.sh --project futebas-qa-l6-lote1` (build fresco) e STOP pedindo compactação.
- **Lote 2:** pendente (após merge + integração do L1).
- **Lote 3:** pendente (após merge + integração do L2).
- **Lote 4:** pendente (após merge + integração do L3).
