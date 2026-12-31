# Issue CORR1-GO — RBAC financeiro presidente+tesoureira, bloqueio de rateio por jogo no mensal e saldo do ledger nas baixas

- **ID:** `CORR1-GO` (absorve escopo BE de `P1-02`, parte BE/RBAC de `P1-01` e decisão de PO de saldo do Caixa)
- **Status:** Concluída (mergeada na `main` em 2026-12-31)
- **Severidade:** P1
- **Agente responsável:** `go-developer`
- **Origem:** `docs/arch/RELATORIO-INTEGRACAO-LOTE5.md` §4/§6 e decisões de PO de 2026-12-30. Runbook obrigatório: `docs/arch/QA-INTEGRACAO.md`.

## História
Como presidente ou tesoureira de um racha, quero gerenciar as baixas financeiras e ver o saldo do Caixa refletir o dinheiro recebido de mensalidades e avulsos, sem cobrança duplicada de aluguel mensal por jogo.

## Escopo
1. **RBAC financeiro (`fees` e `ledger`):**
   - `fees` `Settle` e `SettleExternal` (`gateway/internal/fees/service.go`) e `ledger` (`gateway/internal/ledger/service.go`: `GenerateCharges`, `Settle`, `Reverse` e demais ações hoje restritas a tesoureira) passam a aceitar **`presidente` OU `tesoureira`** (`membro` continua `403 FORBIDDEN_ROLE`). Leitura (`ListCharges`/`GetLedger`/`MonthlySummary`) continua acessível a qualquer membro do racha conforme regra atual. `avulsos` já aceita pres/tes (manter).
2. **Bloqueio de `GenerateCharges` no mensal (`P1-02` BE):**
   - Para time com `payment_frequency = 'mensal'`, `GenerateCharges` retorna erro de domínio **`422`** código **`MONTHLY_USE_MONTHLY_FEES`** (mensagem clara orientando cobrar pela mensalidade mensal), sem criar cobranças e mesmo que já existam charges antigas naquele jogo. `GET` de charges (`ListCharges`) continua `200` legível.
   - Para `payment_frequency = 'diaria'`, `GenerateCharges` continua exatamente igual (idempotente, divide `rent_amount_cents` do jogo entre RSVP confirmados, inclui externos confirmados).
3. **Guarda do último presidente (`team.UpdateRole`):**
   - Em `gateway/internal/team/service.go` + `repo.go` (`UpdateMemberRole` ou fluxo transacional do service), impedir que mudança de papel rebaixe/remova o **último `presidente`** do racha (ou seja, alvo atual é `presidente`, novo papel `!= 'presidente'` e só existe 1 presidente ativo na tabela `memberships`/`memberships.role` do time — usar nome real da tabela verificada em migration `002`): retornar **409** código **`LAST_PRESIDENT_REQUIRED`**. Checagem + UPDATE devem ser atômicas (transação com lock no alvo/contagem). Demais regras (`actor` precisa ser `presidente`, papéis válidos `presidente|tesoureira|membro`) mantidas.
4. **Crédito no saldo do Caixa (`ledger_entries` / `balanceCents`) na baixa de mensalidade e avulso:**
   - Nova migration **`gateway/internal/team/migrations/005_saldo_baixas_ledger.sql`** (DDL idempotente estilo migrations 003/004, usando blocos `DO $$ ... $$` / `ADD COLUMN IF NOT EXISTS` / `CREATE UNIQUE INDEX IF NOT EXISTS`, pois migrations rodam a cada boot sem tabela de controle):
     - Ampliar a constraint CHECK de `ledger_entries.kind` para aceitar também `'monthly_fee_payment'` e `'avulso_payment'` (dropar/recreate do constraint por nome após localizar `pg_constraint.conname` do CHECK de `kind` em `ledger_entries`, preservando `'charge_payment'` e `'reversal'`). NUNCA dropar colunas/tabelas nem apagar dados.
     - `ADD COLUMN IF NOT EXISTS monthly_fee_id uuid NULL REFERENCES monthly_fees(id)` e `ADD COLUMN IF NOT EXISTS game_avulso_id uuid NULL REFERENCES game_avulsos(id)`.
     - Índices únicos parciais: `ON ledger_entries (monthly_fee_id) WHERE kind = 'monthly_fee_payment'` e `ON ledger_entries (game_avulso_id) WHERE kind = 'avulso_payment'`.
   - Expor `LedgerBaixasMigrationSQL` (ou nome coerente) em `gateway/internal/team/migrations.go` via `//go:embed` e aplicar em `gateway/cmd/api/main.go` logo após `Lote5MigrationSQL` (mensagem de erro `"aplicar migration saldo baixas ledger: %w"`).
   - Em `fees` (`Settle` e `SettleExternal` em `gateway/internal/fees/repository.go`) e `avulsos` (`Settle` em `gateway/internal/avulsos/repository.go`), **dentro da mesma transação SQL da baixa**, inserir em `ledger_entries` com `team_id` do time, `kind` correspondente (`'monthly_fee_payment'` / `'avulso_payment'`), `signed_amount_cents = amount_cents` (positivo), `monthly_fee_id` (id da linha de `monthly_fees` — funciona tanto para membro quanto externo) ou `game_avulso_id` (id do avulso), `note` descritiva e `created_by` = usuário que executou a baixa, com `ON CONFLICT DO NOTHING` e **somente se `amount_cents > 0`** (`CHECK signed_amount_cents <> 0`). Como `UPDATE ... RETURNING` devolve o id e `amount_cents`, usar `INSERT INTO ledger_entries ... SELECT ... FROM <row> WHERE amount_cents > 0 ON CONFLICT DO NOTHING` (ou CTE) garante idempotência em baixas repetidas/concorrentes (`COALESCE(paid_at...)` preserva a 1ª baixa e o índice único impede crédito duplo). Não alterar assinaturas públicas de service nem criar endpoint de desfazer.
   - Atualizar testes SQL existentes (em `fees`, `avulsos`, `ledger`, `team`) que usam listas explícitas de migrations (`auth.MigrationSQL`, `team.MigrationSQL`, etc.) para incluir `team.LedgerBaixasMigrationSQL` onde `ledger_entries` for escrita ou consultada, e ajustar testes unitários/fakes de RBAC e saldo que esperavam regra antiga. Se `ledger/pg_schema_test.go` usa DDL inline sem `payment_frequency` em `teams`, ajustar o DDL inline para refletir schema atual (`payment_frequency` com default `'diaria'`, colunas novas e CHECK de `kind` ampliado) sem remover testes úteis.
   - Payment-tasks (A4) continuam **isolados** do ledger (não alterar `paymenttasks`).

## Fora de escopo
- `gateway/internal/booking/**`, `gateway/internal/team/externals_repo.go` e demais arquivos de `team/` não listados abaixo (externos são Corr-2).
- Avulso no diário (continua 422 `AVULSO_ONLY_MONTHLY`), recálculo A1 de cotas no meio do mês, múltiplas tarefas A4, Stripe/webhooks, qualquer arquivo em `app/` e `scripts/`.

## Arquivos permitidos (pode criar/editar SOMENTE estes)
- `gateway/internal/fees/**`
- `gateway/internal/ledger/**`
- `gateway/internal/avulsos/**`
- `gateway/internal/team/migrations/005_saldo_baixas_ledger.sql` (novo)
- `gateway/internal/team/migrations.go`
- `gateway/internal/team/service.go` (apenas fluxo `UpdateRole`)
- `gateway/internal/team/repo.go` (apenas `UpdateMemberRole` / helper transacional de papel)
- `gateway/internal/team/models.go` (apenas const/code de erro se necessário)
- `gateway/internal/team/*_test.go` (apenas testes necessários à guarda de papel, migration ou DDL)
- `gateway/cmd/api/main.go` (apenas bloco de execução das migrations)
- `docs/arch/openapi-slice1.yaml` (apenas blocos/paths/schemas de monthly-fees, ledger, charges, avulsos e PATCH member role)

## Critérios de Aceite
1. `presidente` e `tesoureira` conseguem dar baixa em mensalidade (membro e externo), gerar rateio em time diário, baixar e estornar charge de time diário (HTTP 200); `membro` recebe 403 nesses endpoints. Testes Go (service + SQL/httptest) comprovam.
2. `GenerateCharges` em time `mensal` retorna `422` `MONTHLY_USE_MONTHLY_FEES` e não grava charges (teste SQL real). Em time `diaria` continua gerando rateio idempotente e testes legados ajustados passam.
3. Baixa de mensalidade de membro (ex.: 40000 centavos), de externo e baixa de avulso (ex.: 2500) creditam `ledger_entries` e aumentam `balanceCents` (`SUM(signed_amount_cents)`) exatamente por esses valores; baixa repetida ou concorrente NÃO credita de novo (provar com SQL real, inclusive goroutines concorrentes). Payment-task não altera saldo.
4. Rebaixar o único `presidente` retorna `409` `LAST_PRESIDENT_REQUIRED` (e não altera papel); com outro presidente já definido ou promovendo a outro usuário, operação permitida conforme regra existente.
5. Migration 005 idempotente (rodar 2x seguidas sem erro), preserva ledger existente e sobe limpa em banco novo; `docs/arch/openapi-slice1.yaml` documenta `MONTHLY_USE_MONTHLY_FEES` (422), RBAC pres/tes, `LAST_PRESIDENT_REQUIRED` (409) e novos kinds/crédito no ledger.

## Prompt para o agente
```text
Implemente SOMENTE a issue CORR1-GO descrita em docs/arch/issues/corr1-go-caixa-rbac-e-saldo-ledger.md (leia este arquivo primeiro).
Leia apenas: o arquivo da issue, docs/arch/openapi-slice1.yaml (blocos financeiros/role), gateway/go.mod e os arquivos em "Arquivos permitidos" (e testes desses pacotes). Não varra o repo.

Agente/papel: go-developer (Go 1.27, net/http, pgx, migrations SQL //go:embed; auth JWT existente via AuthMiddleware).
Decisões de produto já fechadas (não perguntar, não mudar):
- fees Settle/SettleExternal e ledger (GenerateCharges/Settle/Reverse) aceitam presidente OU tesoureira; membro 403.
- GenerateCharges bloqueia mensal com 422 MONTHLY_USE_MONTHLY_FEES; diaria inalterado; ListCharges continua 200.
- Baixa de mensalidade (membro/externo) e avulso creditam ledger_entries na mesma tx via migration 005_saldo_baixas_ledger.sql idempotente (kinds 'monthly_fee_payment'/'avulso_payment', colunas monthly_fee_id/game_avulso_id, índices únicos parciais, ON CONFLICT DO NOTHING, só amount_cents > 0, signed_amount_cents positivo). Sem endpoint de desfazer. Payment-tasks fora do ledger.
- UpdateRole não deixa rebaixar o último presidente (409 LAST_PRESIDENT_REQUIRED, transação atômica).
- Registre migration em gateway/internal/team/migrations.go e aplique em gateway/cmd/api/main.go após Lote5MigrationSQL. Atualize OpenAPI nos blocos permitidos e testes (unitários + Postgres real, incluindo concorrência/idempotência de saldo).

Arquivos permitidos: exatamente a lista "Arquivos permitidos" do arquivo da issue. Regra estrita: se precisar editar fora dela, NÃO edite; pare e reporte o motivo no fim.

Execução e testes:
1. Suba Postgres de teste descartável autorizado: docker run -d --name futebas-qa-pg-corr1go -e POSTGRES_USER=futebas -e POSTGRES_PASSWORD=futebas -e POSTGRES_DB=futebas_qa -p 127.0.0.1::5432 postgres:16-alpine (aguarde healthy/pg_isready; porta com docker port futebas-qa-pg-corr1go 5432). Monte TEST_DATABASE_URL="postgres://futebas:futebas@127.0.0.1:<porta>/futebas_qa?sslmode=disable".
2. Durante o desenvolvimento, testes focados: cd gateway && TEST_DATABASE_URL="$TEST_DATABASE_URL" go test -p 1 ./internal/fees/... ./internal/ledger/... ./internal/avulsos/... ./internal/team/... -count=1. NUNCA pule testes SQL (sem t.Skip por falta de banco).
3. Validação HTTP real local com binário Go compilado contra esse Postgres descartável (porta livre != 8080, ex.: 18091) testando: presidente baixa mensalidade 200, GenerateCharges mensal 422, GenerateCharges diário 200 por presidente, saldo subindo após baixa de mensalidade e avulso. Derrube o processo local e remova o container com docker rm -f futebas-qa-pg-corr1go ao final (não deixe containers futebas-qa-pg-corr1go vivos). Nunca toque nos containers futebas-new-app-* nem nas portas 4200/8080/5432.
4. Aceite final UMA vez: cd gateway && gofmt -l internal cmd (vazio) && go vet ./... && go build ./... e TEST_DATABASE_URL="$TEST_DATABASE_URL" go test -p 1 ./... -count=1 (informe contagem de --- PASS / --- FAIL / --- SKIP reais; SKIP em teste SQL não é aceitável — pode deixar o container até rodar o aceite final e só então removê-lo). Se openapi-slice1.yaml foi editado, valide YAML com python3 -c "import yaml,sys; yaml.safe_load(open('docs/arch/openapi-slice1.yaml'))" (ou ruby/json se pyyaml indisponível — declare método).
5. PROIBIDO git commit, git push, merge, docker compose up no projeto padrão ou editar Cronograma-Futebas-14-dias.md / scripts/. Deixe as alterações na worktree para o orquestrador commitar. Responda no final com: resumo de arquivos alterados, regras implementadas, resultado real dos comandos e qualquer pendência.
```
