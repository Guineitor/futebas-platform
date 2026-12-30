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
- **Lote 1 (EM ANDAMENTO):** FUT-19 (`fut-19-contrato-lote5`, Go), FUT-20 (`fut-20-jogos-limpeza-b1`, FE), FUT-22 (`fut-22-token-ttl-1h`, Go) na onda 1.1; FUT-21 (`fut-21-icones-charge-button`, FE) e FUT-23 (`fut-23-interceptor-api-expiracao`, FE) na onda 1.2. Ordem de merge: 19, 20, 21, 22, 23. Gates Go+Angular na `main` → **STOP 1 para compactar**.
- **Lote 2 (PENDENTE, após STOP 1 + compactação):** FUT-24..31 (ondas: {24,25,28}, {26,27,29}, {30,31}). Merge 24..31. **STOP 2**.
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
