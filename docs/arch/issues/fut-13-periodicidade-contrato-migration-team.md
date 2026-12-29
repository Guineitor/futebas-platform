# FUT-13 — Contrato OpenAPI do Lote 4, migration 003 e periodicidade de pagamento no domínio `team` Go

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-13-periodicidade-base --agent go-developer`. Abre worktree isolada a partir do `HEAD` commitado da `main`.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes.
> Pode rodar em paralelo com FUT-17 (`docs/arch/issues/fut-17-cobranca-whatsapp-componente.md`): os arquivos permitidos são disjuntos.

Implemente SOMENTE a issue FUT-13 abaixo.

Leia apenas: `docs/mvp/BACKLOG.md` (seção FUT-13 e regras globais do Lote 4), `docs/arch/PLANO-LOTE4.md` (§0–§3), `docs/arch/openapi-slice1.yaml` (schemas `Team`, `CreateTeamRequest` e rotas `/api/teams`) e os arquivos de `gateway/internal/team/` e `gateway/cmd/api/main.go`. Pode LER (proibido editar) `gateway/internal/tasks/handler.go` e `gateway/internal/tasks/service.go` apenas como referência de estilo de pacote Go com `net/http` + `pgx` + `auth.UserIDFromContext`. Não releia o backlog inteiro fora do Lote 4 nem varra `app/`.

- Agente/papel desta sessão: `go-developer`
- História: Como organizadora ou tesoureira de um racha, quero definir na criação do racha a periodicidade do pagamento da quadra (por pelada/diária ou mensal) e, para mensal, o dia de vencimento, para que o cálculo do rateio e da pendência use a regra certa.
- Contexto do código atual (já na `main`):
  - Auth JWT (`auth.AuthMiddleware`, `auth.UserIDFromContext`) e tabela `users` já existem e não devem ser tocados.
  - `teams` (tabela) tem `id`, `name`, `kind`, `weekday` (valores do select: `segunda-feira`…`domingo` ou `""`), `start_time`, `venue_name`, `rent_amount_cents` (`BIGINT DEFAULT 0`), `welcome_text`, `invite_code`, `created_by`, `created_at`.
  - `gateway/internal/team/migrations.go` embute `002_mvp_slice.sql` em `team.MigrationSQL`. `gateway/cmd/api/main.go` tem `newPool` que executa `pool.Exec(ctx, auth.MigrationSQL)` e `pool.Exec(ctx, team.MigrationSQL)`, e `newMux` que registra `team.RegisterRoutes(apiMux, teamHandler)` sob `AuthMiddleware` via `domainRegistrars`/`extraAPI`.
  - Em `gateway/internal/team`: `models.go` define `Team`, `Member`, `CreateTeamInput`, `Repository`; `handler.go` define `createTeamRequest` (com `RentAmountCents *int64`), `decodeBody`, `writeJSON`, `writeError` (`{ "error": { "code": "...", "message": "..." } }`); `service.go` tem `validationError(msg)` que retorna `400` `VALIDATION_ERROR`; `repo.go` tem `teamColumns` e `scanTeam` usados nas queries de `teams`.
  - Papel de membro na tabela `memberships` é `'presidente' | 'tesoureira' | 'membro'`. Não existe campo telefone no sistema.

- Escopo:
  - **1. OpenAPI único do incremento (`docs/arch/openapi-slice1.yaml`):** editar APENAS adicionando/atualizando o que o Lote 4 precisa, sem quebrar nem renomear campos/rotas existentes de FUT-01..FUT-09 (contratos consumidos por `jogo`, `caixa`, `tarefas` e testes E2E continuam válidos):
    - Novos enums/schemas: `PaymentFrequency` (`type: string`, `enum: [diaria, mensal]`) e schemas `MonthlyFeeItem`, `MonthlyFeesResponse`, `MonthlyFeeSettleRequest` (descritos abaixo).
    - Em `Team`: adicionar `paymentFrequency` (`$ref: '#/components/schemas/PaymentFrequency'`, obrigatório na resposta do backend) e `paymentDueDay` (`type: integer, minimum: 1, maximum: 28, nullable: true`). Em `CreateTeamRequest`: adicionar `paymentFrequency` (opcional no request — default `'diaria'` quando omitido — para retrocompatibilidade) e `paymentDueDay` (integer nullable, opcional). Documentar na descrição de `Team` que `paymentDueDay` é sempre `null` quando `paymentFrequency == 'diaria'`.
    - Adicionar as 2 rotas novas sob o mesmo formato de segurança (`security` Bearer, header `Authorization` como as demais rotas `/api/teams/{teamId}`) e erros JSON `{ "error": { "code", "message" } }` (400/401/403/404/422 conforme aplicável):
      - `GET /api/teams/{teamId}/monthly-fees` — summary "Resumo e rateio mensal do racha". Query param opcional `month` (`type: string`, pattern `^\d{4}-(0[1-9]|1[0-2])$`, default mês corrente). Resposta `200` `MonthlyFeesResponse`:
        ```yaml
        MonthlyFeesResponse:
          type: object
          required: [month, paymentFrequency, monthlyTargetCents, baseAmountCents, paidCents, remainingCents, fees]
          properties:
            month: { type: string, example: "2027-01" }
            paymentFrequency: { $ref: '#/components/schemas/PaymentFrequency' }
            dueDay: { type: integer, nullable: true, minimum: 1, maximum: 28 }
            dueDate: { type: string, nullable: true, example: "2027-01-10", description: "Data ISO YYYY-MM-DD de vencimento no mês; null quando diaria ou dueDay nulo" }
            monthlyTargetCents: { type: integer, format: int64, minimum: 0 }
            baseAmountCents: { type: integer, format: int64, minimum: 0, description: "Parcela base mensal por membro em centavos (monthlyTargetCents / n)" }
            paidCents: { type: integer, format: int64, minimum: 0, description: "Soma de amountCents das mensalidades com status PAID no mês" }
            remainingCents: { type: integer, format: int64, minimum: 0, description: "max(0, monthlyTargetCents - paidCents)" }
            fees:
              type: array
              items: { $ref: '#/components/schemas/MonthlyFeeItem' }
        MonthlyFeeItem:
          type: object
          required: [userId, name, role, amountCents, status, paidAt]
          properties:
            userId: { type: string, format: uuid }
            name: { type: string }
            role: { type: string, enum: [presidente, tesoureira, membro] }
            amountCents: { type: integer, format: int64, minimum: 0 }
            status: { type: string, enum: [PENDING, PAID] }
            paidAt: { type: string, format: date-time, nullable: true }
        ```
        Descrição do endpoint: qualquer membro do racha (`AuthMiddleware` + membership); quando o racha é mensal e `rent_amount_cents > 0`, gera automaticamente e de forma idempotente as mensalidades do mês para membros ativos que ainda não têm linha (regra de divisão igualitária em centavos com resto distribuído deterministicamente por `user_id ASC`). Não contém telefone nem e-mail dos membros. Cross-team → `403` ou `404`.
      - `POST /api/teams/{teamId}/monthly-fees/{userId}/settle` — summary "Dar baixa manual da mensalidade de um membro". Path params `teamId` (uuid) e `userId` (uuid). Request body opcional `MonthlyFeeSettleRequest` `{ month?: "YYYY-MM" }` (`additionalProperties: false` não é obrigatório, mas documentar `month` opcional com default mês corrente). Resposta `200` com objeto da mensalidade (`userId`, `month`, `amountCents`, `status: "PAID"`, `paidAt`). Somente `tesoureira`: `presidente` e `membro` recebem `403` `FORBIDDEN_ROLE`; não ser membro do time recebe `403` `FORBIDDEN`; `userId` que não é membro do time recebe `404` (ou `422` com código estável documentado — fixe um deles: **`404` `NOT_FOUND`**). Baixa repetida da mesma mensalidade é idempotente (`200` com `status: "PAID"` sem alterar o `paidAt` original). Erros documentados com schemas.
  - **2. Migration `003` idempotente (`gateway/internal/team/migrations/003_payment_periodicity.sql`):**
    - NUNCA alterar `002_mvp_slice.sql`.
    - `ALTER TABLE teams ADD COLUMN IF NOT EXISTS payment_frequency text NOT NULL DEFAULT 'diaria';` e `ALTER TABLE teams ADD COLUMN IF NOT EXISTS payment_due_day integer;`
    - Constraints idempotentes via blocos `DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = '<nome>') THEN ALTER TABLE ... ADD CONSTRAINT <nome> ...; END IF; END $$;` (Postgres não aceita `ADD CONSTRAINT IF NOT EXISTS` direto; qualificar por `conrelid` se necessário):
      - `teams_payment_frequency_check`: `payment_frequency IN ('diaria', 'mensal')`
      - `teams_payment_due_day_check`: `payment_due_day IS NULL OR (payment_due_day BETWEEN 1 AND 28)`
      - `teams_monthly_due_day_required`: `payment_frequency <> 'mensal' OR payment_due_day IS NOT NULL`
    - Tabela `monthly_fees` com `CREATE TABLE IF NOT EXISTS` e `CREATE INDEX IF NOT EXISTS`:
      - `id uuid PRIMARY KEY DEFAULT gen_random_uuid()`
      - `team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE`
      - `reference_month date NOT NULL` (sempre o dia 1 do mês)
      - `user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE`
      - `amount_cents integer NOT NULL CHECK (amount_cents >= 0)`
      - `status text NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'PAID'))`
      - `paid_at timestamptz NULL`
      - `paid_by uuid NULL REFERENCES users(id)`
      - `created_at timestamptz NOT NULL DEFAULT now()`
      - `CONSTRAINT monthly_fees_team_month_user_key UNIQUE (team_id, reference_month, user_id)` (use `CREATE UNIQUE INDEX IF NOT EXISTS monthly_fees_team_month_user_idx ON monthly_fees (team_id, reference_month, user_id)` para garantir idempotência simples sem `ADD CONSTRAINT`).
    - Totais: 7 tabelas originais da `002` continuam intactas; a `003` adiciona apenas 1 tabela nova (`monthly_fees`, total 8 tabelas no schema ≤9) e 2 colunas em `teams`.
    - Exportar em `gateway/internal/team/migrations.go`: `//go:embed migrations/003_payment_periodicity.sql` em `var PaymentMigrationSQL string` (manter `MigrationSQL` inalterado).
    - Em `gateway/cmd/api/main.go`, na função `newPool`, executar também `pool.Exec(ctx, team.PaymentMigrationSQL)` imediatamente após `team.MigrationSQL`, retornando erro com `fmt.Errorf("aplicar migration payment periodicity: %w", err)` em caso de falha. Não alterar mais nada em `main.go` (não adicionar pacotes nem `domainRegistrars` nesta issue).
  - **3. `team` Go com periodicidade (`gateway/internal/team/`):**
    - Constantes em `models.go`: `PaymentFrequencyDiaria = "diaria"` e `PaymentFrequencyMensal = "mensal"`. Em `Team`: `PaymentFrequency string \`json:"paymentFrequency"\`` e `PaymentDueDay *int \`json:"paymentDueDay"\``. Em `CreateTeamInput`: `PaymentFrequency string` e `PaymentDueDay *int`.
    - `createTeamRequest` em `handler.go`: adicionar `PaymentFrequency string \`json:"paymentFrequency"\`` e `PaymentDueDay *int \`json:"paymentDueDay"\``. `POST /api/teams` passa os campos para o service. Regras no service (`CreateTeam`):
      - `paymentFrequency == ""` → default `'diaria'` (retrocompatível com clientes/testes FUT-01..10).
      - `paymentFrequency` diferente de `"diaria"`/`"mensal"` → `validationError(...)` (`400 VALIDATION_ERROR`).
      - Se `paymentFrequency == "mensal"`: `paymentDueDay` deve ser não-nulo e estar entre `1` e `28` (inclusive); caso contrário `400 VALIDATION_ERROR`.
      - Se `paymentFrequency == "diaria"`: se `paymentDueDay != nil` e estiver fora de `1..28` → `400 VALIDATION_ERROR`; caso contrário normalizar `paymentDueDay = nil` (não persiste dia de vencimento em modo diário).
    - Persistência (`repo.go`): incluir `t.payment_frequency, t.payment_due_day` em `teamColumns` (e ajustar `scanTeam` e o destino `extra` com consistência para nunca dessincronizar ordem de colunas entre `CreateTeam`, `ListByUser`, `GetForMember` e `FindByInviteCode`/`Join`), gravar na coluna `payment_frequency`/`payment_due_day` no `INSERT` de `CreateTeam` com SQL parametrizado (`$1, $2, ...`). Toda rota que retorna `Team` (`POST /api/teams`, `GET /api/teams`, `POST /api/teams/join`, `GET /api/teams/{teamId}`) já passa por esses métodos de repositório e passa a devolver `paymentFrequency`/`paymentDueDay` automaticamente — verifique também o `RETURNING`/`SELECT` do `CreateTeam` e de `Join` (`joinTeam` pode chamar `GetForMember` ou ter query própria: confira no `repo.go` e alinhe todas).
    - Migration `003` também pode ser aplicada por teste SQL via `team.PaymentMigrationSQL` após `auth.MigrationSQL` e `team.MigrationSQL` (não é necessário auto-aplicar DDL dentro do repositório se `newPool` e os testes já aplicam via `pool.Exec`; mantenha o padrão atual do repositório).
- Testes obrigatórios (em `gateway/internal/team/*_test.go` e/ou `gateway/cmd/api/main_test.go` quando aplicável):
  - Unitários/httptest de `POST /api/teams` e `GET /api/teams` com repositório fake (`fake_test.go` adaptado em memória):
    - Body sem `paymentFrequency` cria com `paymentFrequency == "diaria"` e `paymentDueDay == null` (prova retrocompatibilidade).
    - `{ paymentFrequency: "mensal", paymentDueDay: 10 }` cria com sucesso e devolve `paymentFrequency: "mensal"`, `paymentDueDay: 10`; `paymentDueDay` 0, 29, -1 ou nulo com `mensal` retorna `400 VALIDATION_ERROR`; `paymentFrequency: "semanal"` retorna `400`.
    - `{ paymentFrequency: "diaria", paymentDueDay: 10 }` persiste/devolve `paymentDueDay: null` (normalizado).
  - Teste SQL de integração com `TEST_DATABASE_URL` (usar `t.Skip` apenas quando `TEST_DATABASE_URL` estiver vazio, padrão do projeto): aplicar `auth.MigrationSQL`, `team.MigrationSQL` e `team.PaymentMigrationSQL` **duas vezes seguidas** sem erro; confirmar que racha pré-existente inserido antes da `003` recebe `payment_frequency = 'diaria'` e `payment_due_day IS NULL`; conferir que `monthly_fees` existe e aceita `INSERT`/`ON CONFLICT` idempotente e que violações de `CHECK` de `amount_cents` negativo/status inválido falham.
- Fora de escopo:
  - Não implementar handlers de `monthly-fees` nem pacote `gateway/internal/fees/**` (fica para FUT-14 — OpenAPI já documenta tudo).
  - Não alterar `002_mvp_slice.sql`, `gateway/internal/auth/**`, `gateway/internal/token/**`, `booking`, `ledger`, `tasks`, `go.mod`, `go.sum` nem nenhum arquivo de `app/**`.
  - Não adicionar campo telefone nem expor telefone em lugar nenhum. Não alterar `RegisterRoutes` de `team` nem criar rotas novas em `team`.
- Arquivos permitidos (editar/criar SOMENTE estes):
  - `docs/arch/openapi-slice1.yaml`
  - `gateway/internal/team/migrations/003_payment_periodicity.sql` (novo)
  - `gateway/internal/team/**` (apenas `.go` existentes e testes novos em `team`)
  - `gateway/cmd/api/main.go` (apenas `newPool` para chamar `team.PaymentMigrationSQL`)
  - `gateway/cmd/api/main_test.go` (apenas se necessário ajustar helper/contagem de migrations sem alterar asserções de negócio do E2E)
- Critérios de Aceite:
  - `docs/arch/openapi-slice1.yaml` é YAML válido, documenta os schemas e as 2 rotas `/monthly-fees` exatamente como especificado acima (envelopes, tipos nullable, enum `diaria`/`mensal`, status codes), e continua contendo todas as rotas e schemas anteriores de FUT-01..09 sem renomeações.
  - Aplicar `002` e depois `003` duas vezes seguidas em Postgres real (com `TEST_DATABASE_URL`) não gera erro; total de tabelas do domínio passa de 7 para exatamente 8 (`monthly_fees` única adição); `teams` antigos ficam com `payment_frequency = 'diaria'` e `payment_due_day NULL`.
  - Criar racha sem informar periodicidade retorna `201` com `paymentFrequency == "diaria"` e `paymentDueDay == null`; criar mensal com `paymentDueDay: 10` retorna e persiste `"mensal"`/`10` (também visível em `GET /api/teams` e `GET /api/teams/{teamId}`); `mensal` sem `paymentDueDay` ou com dia fora de 1–28 retorna `400 VALIDATION_ERROR`; `diaria` nunca devolve `paymentDueDay` diferente de `null`.
  - Todos os testes pré-existentes de `team` e `cmd/api` continuam passando sem enfraquecer asserções (inclusive `TestJornadaCompletaE2E` quando `TEST_DATABASE_URL` definido).
  - `cd gateway && gofmt -l internal/team cmd/api` vazio e `cd gateway && go vet ./... && go test ./...` passam (sem banco e, quando `TEST_DATABASE_URL` fornecido pelo orquestrador, também `TEST_DATABASE_URL=<url> go test ./... -count=1`).

Regras de execução:
1. Se precisar de alteração fora da sua lista de arquivos permitidos, NÃO altere: pare, registre o bloqueio e sugira issue separada.
2. Backend reutiliza a auth JWT existente (`AuthMiddleware` em `gateway/internal/auth`) e SQL parametrizado com `pgx`. Não crie framework, migration tool nova nem dependência nova em `go.mod`.
3. Funções ≤ 80 linhas; arquivos de produção ≤ 250 linhas quando viável sem quebrar estrutura existente. Erros JSON no formato `{ "error": { "code", "message" } }`.
4. No fim, rode UMA vez o comando de aceite (`cd gateway && go vet ./... && go test ./...`, `cd gateway && go build ./...` e `gofmt -l internal/team cmd/api`). Se faltar `TEST_DATABASE_URL` e Docker não estiver autorizado, declare explicitamente que os testes Postgres ficaram com `t.Skip` — nunca invente passagem.
5. Proibido `git push`, merge em main ou commit em main. Deixe as alterações commitadas na branch da worktree com mensagem `feat(team): periodicidade de pagamento, migration 003 e contrato monthly-fees (FUT-13)` e informe `git status` limpo e `git diff --stat` para o `qa-reviewer` e o humano.
