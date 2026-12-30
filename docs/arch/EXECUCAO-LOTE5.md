# Execução do Lote 5 — Estado para retomada pós-compactação

Atualizado pelo orquestrador a cada parada de lote (STOP). Prompts em `docs/arch/issues/`, plano em `docs/arch/PLANO-LOTE5.md`, backlog em `docs/mvp/BACKLOG.md`.

## Infraestrutura e regras operacionais
- Base de worktrees: `/home/fedora/.kimi-code/worktrees/wd_futebas-new-app_bdd4a828c5d5` (branches iguais ao nome da worktree).
- Lançamento: `./scripts/run-session.sh <agente> <prompt.md> <timeout_min> <worktree>` via Bash `run_in_background=true`.
- Banco de teste dedicado: `futebas_test_lote5` no container `futebas-new-app-postgres-1`. Env em `source /tmp/futebas-lote5-prompts/db-env.sh && export TEST_DATABASE_URL` (nunca usar o banco de dev).
- Angular nas worktrees: symlink `app/node_modules` para o repo principal. Node `v22.23.4`.
- Teto de 3 sessões `run-session.sh` simultâneas (impl + QA somadas).
- QA lê TODOS os achados P0–P3 do log (não só tail). P0/P1 bloqueiam merge; P2/P3 registrados abaixo.
- `Cronograma-Futebas-14-dias.md` tem diff pré-existente do usuário: nunca commitar nem incluir em stage.
- Sem `git push`. Merge `--no-ff` na `main` local só pelo orquestrador com `PARECER: APROVADO`.

## Lotes e status
- **Lote 1 (CONCLUÍDO — parado no STOP 1 para compactação do usuário):** FUT-19, FUT-20, FUT-21, FUT-22, FUT-23 todas mergeadas e revisadas. Gates finais na `main` verdes: Go gofmt/vet/build/`go test -p 1 ./...` com Postgres real em todos os pacotes; Angular `npm run test:run` 25 arquivos/135 testes ok e `npm run build` ok (499,21 kB sem warning).
- **Lote 2 (PRÓXIMO — iniciar somente após o usuário compactar e pedir para continuar):**
  - Branch/worktree = nome abaixo; todos partem da `main` atual (já contém FUT-19 OpenAPI + migration 004).
  - Prompts em `docs/arch/issues/`:
    - FUT-24 `go-developer` branch `fut-24-fees-a1-externos` prompt `fut-24-a1-fees-rateio-mensal-externos.md` (absorve/checa P3-02 `p3-02-paidcents-omite-ex-membro.md` no QA; DB exclusivo ex. `futebas_test_fut24`, `go test -p 1`).
    - FUT-25 `go-developer` branch `fut-25-externals-crud-presenca` prompt `fut-25-a3-externals-crud-e-presenca-go.md` (`team/**` sem `main.go`; DB exclusivo).
    - FUT-26 `go-developer` branch `fut-26-booking-ensure-next` prompt `fut-26-b2-b3-booking-reservas-go.md` (`booking/**`, sem `main.go`; DB exclusivo).
    - FUT-27 `go-developer` branch `fut-27-avulsos-backend` prompt `fut-27-b5-avulsos-backend-go.md` (única do Lote 2 que edita `main.go` `domainRegistrars`/`main_test.go`; DB exclusivo).
    - FUT-28 `frontend-angular` branch `fut-28-racha-detail-ui` prompt `fut-28-a2-racha-detail-bola-e-externos-ui.md` (exporta `buildExternalInviteMessage`/`buildInviteWhatsappUrl`).
    - FUT-29 `frontend-angular` branch `fut-29-task-payment-modal` prompt `fut-29-a4-modal-pagamento-por-tarefa.md` (exporta `PaymentTasksApiService`, `TaskPaymentModal`, `PAYMENT_TASK_OPTIONS`).
    - FUT-30 `frontend-angular` branch `fut-30-proximos-jogos-ui` prompt `fut-30-b2-b3-proximos-jogos-componente.md`.
    - FUT-31 `frontend-angular` branch `fut-31-sortear-times-ui` prompt `fut-31-b4-sortear-times-componente.md`.
  - Ondas (teto 3 sessões ativas somando impl+QA): {24,25,28} → {26,27,29} → {30,31}. Merge sugerido 24,25,26,27,28,29,30,31 após `PARECER: APROVADO` de cada. Gates Go+Angular na `main` → **STOP 2**.
- **Lote 3 (PENDENTE):** FUT-32, FUT-33, FUT-34 (1 onda). Merge 32, 33, 34. **STOP 3**.
- **Lote 4 (PENDENTE):** FUT-35, FUT-36 (1 onda; FUT-36 dona de `app.spec.ts`). Merge 35, 36. **STOP 4**.
- **Lote 5 (PENDENTE):** P3-05 (extrair bloco `text` de `docs/arch/issues/p3-05-trava-settling-reload.md`) + smoke em porta alternativa/DB de teste + issues de novos P3. **STOP 5 final**.

## P3 absorvidos (checar no QA da história, sem sessão separada)
- P3-01 → FUT-23; P3-02 → FUT-24; P3-03 → FUT-19; P3-04 → FUT-33. P3-05 roda no Lote 5.

## Mergeadas
- FUT-22 (`7f136b5`, merge `c68f564`): QA APROVADO, P3 nenhum.
- FUT-19 (`863ef11`, merge `fac8bf8`): QA APROVADO, P3-03 confirmado corrigido; 2 P3 de estilo já ajustados na `main` (`d4a575a`). **FUT-19 na `main` destrava Lote 2.**

## Achados P2/P3 abertos de QA e notas de integração
- Regra aprendida: banco Postgres exclusivo por sessão Go paralela (ex. `futebas_test_futXX`) + `go test -p 1 ./...` evita colisão de migrations (`pg_type_typname_nsp_index`). Agentes nem sempre commitam na branch — orquestrador commita arquivos explícitos antes do QA.
- FUT-20: reconciliar na `main` pós-merge `rachas-app.spec.ts:113` (`'Jogo'` → `'Jogos'`).
- FUT-21: vigiar specs legados fora de `charge-button/` que buscam texto `'Cobrar pagamento'`.
