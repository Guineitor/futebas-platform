# Issue CORR2-GO — `ensure-next` mensal alinhado à janela de vencimento e lista do mensal aberta até o início do jogo

- **ID:** `CORR2-GO` (executa `P2-04` + decisão PO de janela de vencimento e corte mensal em `starts_at`)
- **Status:** Concluída (mergeada na `main` em 2026-12-31)
- **Severidade:** P1/P2 (P2-04 é P2; janela/corte impactam reserva principal do mensal)
- **Agente responsável:** `go-developer`
- **Origem:** `docs/arch/issues/p2-04-ensure-next-gera-jogo-com-corte-48h-vencido.md` e decisões PO de 2026-12-30 (lote Corr-1 já entrou na `main` com migration `005`; esta issue usa migration `006`).

## História
Como membro de um racha mensal, quero que os jogos reservados para o coletivo correspondam ao ciclo entre um vencimento e o próximo (ex.: domingos entre dia 10 e dia 10) e que eu consiga confirmar presença no jogo de hoje mesmo faltando menos de 48h, já que o aluguel do mês já foi pago.

## Regras de produto fechadas (PO — seguir exatamente)
1. **Janela de ciclo mensal (fuso `America/Bahia`):**
   - Dia de vencimento `dueDay`: `teams.payment_due_day` quando não nulo; se nulo, **1**.
   - Ciclo corrente para `now`: seja `dueThisMonth` a data (hora 00:00 em `America/Bahia`) de `dueDay` no mês/ano corrente de `now` (ajustado para meses que não têm o dia — `dueDay` é validado 1..28, então sempre existe).
     - Se `now` (em `America/Bahia`, comparando data/hora local) estiver **antes** de `dueThisMonth` (ou seja `now` < dia dueDay 00:00 local), início do ciclo `cicloInicio = dueDay` do mês anterior e fim `proximoVencimento = dueThisMonth`.
     - Caso contrário (`now >= dueThisMonth`), `cicloInicio = dueThisMonth` e `proximoVencimento = dueDay` do mês seguinte 00:00 local.
   - Ocorrências alvo do `EnsureNext` no **mensal**: todas as ocorrências do `teams.weekday` + `teams.start_time` (fuso `America/Bahia`, mesmo helper de conversão usado hoje em `calendar.go`) que satisfazem `starts_at > now` **E** `starts_at < proximoVencimento` (não exigir `>= cicloInicio` além do `starts_at > now` pois `now >= cicloInicio` sempre — manter filtro `starts_at > now` e `< proximoVencimento`, ordenadas ASC).
     - **Fallback mínimo:** se essa lista vier vazia (restou 0 ocorrência futura antes do próximo vencimento), usar a **1ª ocorrência futura** (`starts_at > now`) do weekday (que cairá no próximo ciclo), garantindo `EnsureNext` retorna pelo menos 1 jogo no mensal.
     - **Quantidade variável** (pode ser 1, 2, 3 ou mais — ex.: dueDay=10 e hoje 30/12 com jogo quarta 20:00 → quarta 30/12 20:00 e quarta 06/01 20:00; quarta 07/01 não — próximo vencimento é 10/01, então 07/01 ESTÁ dentro: 30/12, 06/01... calcular corretamente via helper).
     - **Idempotência:** manter advisory lock existente (`schedule_repo.go`) e reuso por `(team_id, starts_at)` (`ON CONFLICT`/`SELECT` existente) — chamar `EnsureNext` duas vezes devolve os **mesmos IDs** e não duplica `game_sessions`. Não apagar jogos antigos da janela nem jogos passados já persistidos. Retorno em ordem `starts_at` ASC. Se `EnsureNext` usa `NextOccurrences(weekday, startTime, count, now)`, criar helper específico para a janela (ex.: `WindowOccurrences(weekday, startTime string, windowEnd time.Time, now time.Time) []time.Time` ou estender função com janela) sem quebrar assinaturas públicas usadas por testes de `calendar_test.go` (`NextOccurrences` pode continuar existindo para contagem N usada em fallback/diária, ou atualizar testes unitários coerentes).
2. **Corte da lista no mensal = início do jogo (`closes_at = starts_at`); diária mantém 48h:**
   - Hoje `ensureGameDateTx` (`schedule_repo.go:95-96`) grava `closes_at = $3::timestamptz - interval '48 hours'` e `repo.go:33` (`CreateGame` legado) também grava `- interval '48 hours'`.
   - Passar a gravar `closes_at` conforme `teams.payment_frequency`: para `mensal`, `closes_at = starts_at`; para `diaria`, `closes_at = starts_at - 48h`. Aplicar tanto em `ensureGameDateTx` (usado por `EnsureNext` e `ConfirmDate`) quanto em `CreateGame` (`repo.go`/`service.go` — consultar `payment_frequency` do time no insert ou `SELECT ... JOIN teams`).
   - Como `listClosed` usa `ClosesAt` (`model.go:121`), jogos mensais persistidos terão `listClosed=false` enquanto `now < starts_at` e `listClosed=true` a partir de `starts_at` (sem corte 48h no mensal).
   - Migration **`gateway/internal/team/migrations/006_mensal_cutoff_lista.sql`** (idempotente, estilo `004`/`005`): `UPDATE game_sessions g SET closes_at = g.starts_at FROM teams t WHERE t.id = g.team_id AND t.payment_frequency = 'mensal' AND g.starts_at > now() AND g.closes_at <> g.starts_at;` (corrige jogos futuros de rachas mensais que já nasceram com 48h). Não altera jogos passados nem rachas diários.
   - Registrar `006` via `//go:embed` em `gateway/internal/team/migrations.go` (ex.: `MensalCutoffMigrationSQL`) e executar em `gateway/cmd/api/main.go` logo após `LedgerBaixasMigrationSQL` (`005`). Adicionar `team.LedgerBaixasMigrationSQL` e a nova `006` nas strings/listas de DDL dos testes SQL de `booking` que hoje concatenam migrations até `Lote5MigrationSQL` (ver `gateway/internal/booking/schedule_postgres_test.go` linhas ~55 e ~310 e `repo_postgres_test.go` se aplicável — ambos dentro de `booking/**` permitido).
3. **Mensagem de `LIST_CLOSED` neutra:** em `booking/model.go` (~linha 136) e/ou fluxo RSVP/guest, trocar texto fixo `"Lista fechada 48 horas antes do jogo."` por mensagem neutra válida para ambas frequências, ex.: `"A lista de presença está fechada para este jogo."` (manter HTTP `409` e code `LIST_CLOSED`). Atualizar testes que comparam a string exata antiga.
4. **Diária inalterada:** `POST .../games/ensure-next` em `diaria` continua `200` `{"games":[]}` (ou envelope real atual — manter formato JSON exato já testado) sem persistir jogos; regra de 48h em diária inalterada; `ConfirmDate` RBAC inalterado (pres/tes, passado 400, membro 403).

## Fora de escopo
- `gateway/internal/team/externals_repo.go` (outra lane em paralelo), `gateway/internal/ledger/**`, `fees/**`, `avulsos/**`, `auth/**`, `app/**` e `scripts/**`.
- Mudar RBAC de `POST /games` legado ou proibir `confirm-date` em mensal (decidido como fora de escopo pelo PO).

## Arquivos permitidos (pode criar/editar SOMENTE estes)
- `gateway/internal/booking/**` (código e todos os testes desse pacote)
- `gateway/internal/team/migrations/006_mensal_cutoff_lista.sql` (novo)
- `gateway/internal/team/migrations.go`
- `gateway/cmd/api/main.go` (apenas bloco de execução das migrations)
- `docs/arch/openapi-slice1.yaml` (apenas blocos de booking: `/games/ensure-next`, `/games/confirm-date`, `/games` e descrição de `closesAt`/`listClosed`/`LIST_CLOSED`)

## Critérios de Aceite
1. Com `now` fixo via relógio injetável (ex.: `WithClock`) em racha mensal quarta 20:00 `paymentDueDay=10`: quando `now` é quarta 08:40 em `America/Bahia`, `EnsureNext` inclui hoje 20:00 com `closesAt == startsAt` e `listClosed == false`, e RSVP `confirmed` no 1º jogo retorna **200** (não 409). Segunda chamada a `EnsureNext` devolve exatamente os mesmos IDs.
2. Ocorrências geradas pelo `EnsureNext` mensal são exatamente as ocorrências futuras do weekday dentro do ciclo até `< proximoVencimento` (testado com unit test de calendário em pelo menos 3 cenários: ciclo com 2 jogos restantes, ciclo com 4+ jogos restantes e ciclo com 0 restantes acionando fallback da 1ª do próximo ciclo; mais caso `paymentDueDay == nil` usando dia 1).
3. Rachas `diaria` mantêm `closes_at = starts_at - 48h` em `CreateGame`/`ConfirmDate` e `409 LIST_CLOSED` quando `now >= closes_at`; mensal fecha só quando `now >= starts_at` (teste no limite exato `now == starts_at` → `listClosed == true`).
4. Migration `006` roda idempotente 2x e corrige apenas jogos futuros de times mensais com `closes_at != starts_at` (teste SQL real).
5. OpenAPI atualizado (`ensure-next` descrição da janela variável mensal e `closesAt` mensal = início; mensagem `LIST_CLOSED`). `gofmt`, `go vet`, `go build` e `go test -p 1 ./... -count=1` com Postgres real passam sem SKIP em testes SQL.

## Prompt para o agente
```text
Implemente SOMENTE a issue CORR2-GO descrita em docs/arch/issues/corr2-go-ensure-next-janela-e-corte-mensal.md (leia este arquivo primeiro). Regras detalhadas de ciclo, fallback, closes_at e migration estão nas seções Escopo/Regras de produto do arquivo — siga-as literalmente.
Leia apenas: o arquivo da issue, docs/arch/openapi-slice1.yaml (blocos booking), gateway/go.mod e arquivos de gateway/internal/booking/ + gateway/internal/team/migrations*.go + gateway/internal/team/migrations/006* (novo) + gateway/cmd/api/main.go. Não leia nem edite gateway/internal/team/externals_repo.go (outro agente trabalha lá em paralelo). Não varra o repo.

Agente/papel: go-developer (Go 1.27, net/http, pgx, migrations idempotentes executadas a cada boot — nunca DDL destrutivo nem sem IF NOT EXISTS/DO $$).
Pontos de atenção:
- Fuso America/Bahia em todas as comparações de ciclo (`time.LoadLocation("America/Bahia")`), reutilizando lógica de calendar.go. nextDueDate com dueDay 1..28 (nil→1). Janela: starts_at > now e starts_at < proximoVencimento (00:00 local do dia dueDay seguinte). Se vazia, 1ª ocorrência futura do weekday (usar NextOccurrences com count=1 e filtrar starts_at > now).
- ensureGameDateTx recebe ou consulta payment_frequency do time para gravar closes_at = starts_at no mensal e starts_at - 48h no diaria (inclusive ConfirmDate). CreateGame legado também grava conforme payment_frequency (consultar teams.payment_frequency no SQL INSERT via subquery `(SELECT payment_frequency FROM teams WHERE id=$2)` ou JOIN).
- ListClosed já deriva de ClosesAt (model.go). Mensagem 409 LIST_CLOSED neutra ("A lista de presença está fechada para este jogo."). Manter código HTTP/status/code e envelopes JSON existentes de ensure-next.
- Migration 006_mensal_cutoff_lista.sql idempotente com UPDATE de backfill só para g.starts_at > now() e time mensal. Exportar em migrations.go (//go:embed) e aplicar em cmd/api/main.go após 005. Incluir team.LedgerBaixasMigrationSQL e a nova 006 nos testes Postgres de booking (schedule_postgres_test.go etc.) para banco de teste ter schema completo. Atualizar também docs/arch/openapi-slice1.yaml apenas nas seções booking.

Arquivos permitidos: exatamente a lista "Arquivos permitidos" da issue. Fora dela NÃO edite (nem mesmo go.mod). Se bloqueado por arquivo externo, reporte no final.

Execução e testes (Docker permitido SOMENTE para Postgres de teste descartável com nome prefixo futebas-qa-*):
1. docker run -d --name futebas-qa-pg-corr2go -e POSTGRES_USER=futebas -e POSTGRES_PASSWORD=futebas -e POSTGRES_DB=futebas_qa -p 127.0.0.1::5432 postgres:16-alpine (aguarde pg_isready; descubra porta via docker port futebas-qa-pg-corr2go 5432). Exporte TEST_DATABASE_URL="postgres://futebas:futebas@127.0.0.1:<porta>/futebas_qa?sslmode=disable".
2. Testes focados durante dev: cd gateway && TEST_DATABASE_URL="$TEST_DATABASE_URL" go test -p 1 ./internal/booking/... -count=1. Sem t.Skip por falta de banco.
3. Validação HTTP real local (opcional mas exigida por .kimi-code/agents/go-developer.md para rota com comportamento alterado): subir binário compilado contra Postgres descartável em porta livre (ex.: 18092), chamar POST ensure-next 2x e POST RSVP no 1º card de racha mensal criado na hora, comprovar ids iguais e RSVP 200/listClosed false. Matar processo local ao final.
4. Aceite final UMA vez: cd gateway && gofmt -l internal cmd (vazio) && go vet ./... && go build ./... && TEST_DATABASE_URL="$TEST_DATABASE_URL" go test -p 1 ./... -count=1. Remover container: docker rm -f futebas-qa-pg-corr2go. Nunca tocar em containers futebas-new-app-* ou portas 4200/8080/5432. Validar YAML OpenAPI.
5. PROIBIDO git commit/push/merge, editar Cronograma-Futebas-14-dias.md ou scripts/. Deixar alterações na worktree para orquestrador commitar. Responder com arquivos alterados, comportamento implementado, resultado real (PASS/FAIL/SKIP) e pendências.
```
