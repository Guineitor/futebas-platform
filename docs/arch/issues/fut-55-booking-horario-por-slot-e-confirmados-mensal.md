# FUT-55 — `booking` Go: reservas com horário por slot (`scheduleSlots`) e `confirmed` implícito no mensal

> Use em sessão NOVA, na raiz do repo: `kimi -w fut-55-booking-slots-presenca --agent go-developer`. Abre worktree isolada a partir do `HEAD` commitado da `main` local.
> Escolha `/model` = K3.2 Flash e `/effort` = `high`. Não mude modelo nem effort no meio da sessão. Não chame subagentes.
> **Pré-condição obrigatória:** **FUT-53** mergeada na `main` local (migration 008 aplicada no boot, `team.Lote7UxMigrationSQL` e coluna `teams.schedule_slots` existentes). Pode rodar em paralelo com: **FUT-54, FUT-56, FUT-57** e todas as issues Angular da Wave 2 (inclusive FUT-66).

Implemente SOMENTE a issue FUT-55 abaixo.

Leia apenas (PROIBIDO ler `BACKLOG.md` inteiro ou varrer o repo): `gateway/internal/booking/model.go`, `gateway/internal/booking/schedule_repo.go`, `gateway/internal/booking/schedule_service.go`, `gateway/internal/booking/calendar.go`, `gateway/internal/booking/calendar_multi.go`, `gateway/internal/booking/service.go` (trechos de `decorateGame`/`GameView`/list/get — Grep localizado por `Confirmed`, `decorateGame`, `ListGames`, `GetGame`) e `gateway/internal/booking/repo.go` (trechos de RSVP/listagem). Testes da pasta para referência de compatibilidade: `calendar_multi_test.go`, `schedule_test.go`, `corr2_test.go` (só setup e casos relevantes). Não ler `internal/team` além de `migrations.go` (Grep `Lote7UxMigrationSQL`). Em `docs/arch/PLANO-LOTE7.md` ler apenas `3.3` e `3.6`.

- Agente/papel desta sessão: `go-developer`
- ID: `FUT-55`
- Título: `EnsureNext` mensal com horário próprio por slot e projeção de confirmados por padrão (mensalista/externo sem `declined`) no sorteio
- História: Como participante de um racha mensal multi-dias, quero que as reservas respeitem o horário de cada dia e que quem não disse "não vou" já conste como confirmada, para fechar a lista e sortear os times sem esforço manual.
- Área de arquivos exclusiva: `gateway/` (para `go-developer`)
- Contexto: `booking` já engatilha multi-dias (`monthlyWindowTargetsMulti`), mas com `startTime` único. `GameView` tem `Confirmed []ConfirmedPerson` (`ConfirmedPerson` tem `RsvpID`, `Name`, `IsFirstTime`, `UserID` — ver struct exata em `model.go`) e `ConfirmedCount`. `game_rsvps` possui `user_id`, `guest_name`, `external_participant_id` (migration 004) e `status` (`confirmed`/`declined`). `SortearTimes` do front usa `game.confirmed` + avulsos. Tudo que for novo é exclusivo de rachas `mensal`.

## Escopo (implemente exatamente isto)

1. **`TeamSchedule` com slots e geração de datas com horário por slot (mensal):**
   - Adicionar `ScheduleSlots []ScheduleSlot` (tipo local em `booking/model.go` com `Weekday string` e `StartTime string`, tags json se serializado — não importar `internal/team` por tipos; ler diretamente a coluna `schedule_slots` via SQL em `schedule_repo.go`). Preencher em `TeamSchedule` a partir de `teams.schedule_slots` (scan `jsonb` tolerante a `[]`/`null`).
   - Função pura nova (ex.: `monthlyWindowTargetsSlots(slots []ScheduleSlot, legacyWeekdays []string, legacyWeekday, startTime string, dueDay *int, now time.Time) []time.Time` em `calendar_multi.go` ou arquivo `calendar_slots.go`):
     - Montar lista efetiva de slots: se `slots` não-vazio, usar os slots válidos (normalizar `weekday` com `ParseRachaWeekday` e `startTime` com `ParseStartTimeHM`, ignorando inválidos e deduplicando por `weekday`); se vazio, cair para `effectiveWeekdays(legacyWeekdays, legacyWeekday)` mapeado com `startTime` (garantindo retrocompatibilidade).
     - Se a lista efetiva tiver **1 único slot** (mesmo dia e mesmo horário — caso legacy single-day): retornar exatamente `monthlyWindowTargets(w[0], time, dueDay, now)` atual (preserva janela single-day dos testes `corr2_test.go`).
     - Se tiver **2+ slots** com horários (potencialmente distintos): para cada slot gerar `WindowOccurrences(slot.Weekday, slot.StartTime, windowEnd, now)` com `windowEnd := nextDueDate(dueDay, now)`; juntar, ordenar crescente e deduplicar por timestamp exato (reutilizar `sortDedupTimes`). Se total `< 3`, completar com próximas ocorrências futuras de cada slot (`NextOccurrences(slot.Weekday, slot.StartTime, 8, now)`), escolhendo as menores datas futuras ainda não presentes até atingir **3** timestamps distintos; ordenar resultado final crescente. Se `dueDay == nil` ou inválido, tratar com o fallback existente de `nextDueDate` (sem panic).
   - Em `EnsureNext` (`schedule_service.go`): quando `sched.PaymentFrequency == "mensal"` (usar o campo/frequência real que `EnsureNext` já consulta — hoje ele já é mensal-only), chamar a nova função com `sched.ScheduleSlots` + fallbacks e passar as datas para o `EnsureGames` existente. Preservar guarda `lockedAt` `409 TEAM_LOCKED`, ordenação, retorno e `decorateGame`. Garantir que testes existentes de multi-dias com `weekdays` únicos e `startTime` único continuam passando (quando 2 dias têm o mesmo horário legado, resultado é idêntico ao `monthlyWindowTargetsMulti` atual).

2. **Projeção de `confirmed` mensal com "não respondeu = vou comparecer" (somente leitura/projeção):**
   - Aplicar nas respostas de jogos persistidos que já incluem `confirmed`/`confirmedCount` — `GET /games` (lista/upcoming), `GET /games/{gameId}` e retorno de jogos de `ensure-next` (centralizar no ponto comum onde `decorateGame`/carregamento de `confirmed` é feito para não divergir). Usar `payment_frequency` do time (já disponível ou consultado no repo) e **só desviar quando `== "mensal"`**; para `diaria` executar exatamente o código atual sem nenhuma mudança de SQL/resultado.
   - Para jogo **mensal**, construir lista deduplicada `confirmed` composta de:
     - **Base implícita:** membros atuais de `memberships` (`user_id`, nome `COALESCE(NULLIF(u.name, ''), u.email)`) e externos ativos de `team_externals` (`id` external, `nickname`, ativo conforme coluna real) que **não** possuem linha em `game_rsvps` com `game_id = <jogo>` e `status = 'declined'` (`user_id = member.user_id` para membros; `external_participant_id = external.id` para externos). Uma query SQL com `LEFT JOIN game_rsvps` condicionado por `game_id` e `status='declined'` (ou `NOT EXISTS` com dois ramos `UNION`) resolve sem N+1 — preferir **1 ou 2 queries parametrizadas** no repositório para todos os jogos da página (evitar N+1 em loop de 20 jogos: buscar declines por `game_id = ANY($1)` ou query por time com `game_id` agrupado, ou 1 query por jogo apenas se `games` for limitado — preferir batch simples por `team_id` e `game_id = ANY($1::uuid[])` ou map de declines consultado uma vez por chamada).
     - **Confirmados explícitos existentes:** todas as linhas `game_rsvps` com `game_id = <jogo>` e `status = 'confirmed'` que não tenham sido já incluídas pela base implícita (dedup por `user_id` para membros e por `guest_name` lower para convidados com nome — preservar convidados explícitos com `guest_name` que não são memberships). Para linhas que vieram da base implícita e também têm RSVP `confirmed` real, usar a entrada real (com `rsvpId` real e `isFirstTime` real).
     - Entradas apenas implícitas (sem RSVP persistido) usam `rsvpId = ""`, `isFirstTime = false`, `userId` preenchido para membro (`nil` para externo) e `name` correspondente (para externo `nickname`). **Nenhum INSERT em `game_rsvps`** — é projeção pura.
     - `confirmedCount` no mensal = `len(confirmed)` resultante (coerente com lista devolvida e com contagem de confirmadas no card). `firstTimeCount` e demais campos mantêm regra atual (ou soma de `isFirstTime` da lista final — manter o cálculo já usado para não quebrar contrato de `firstTimeCount` em RSVP explícito).
   - Avulsos lançados: continuam confirmados pelo fluxo existente de avulsos (e `SortearTimes` já os soma). Não adicionar lógica de desconfirmação de avulso. RSVP `POST .../rsvp` continua gravando `'confirmed'`/`'declined'` nas mesmas regras de corte atuais (no mensal `declined` permitido após corte; `'confirmed'` antes do corte).

3. **Testes em `booking` (arquivos `*_test.go` da própria pasta):**
   - Se algum helper SQL de teste da pasta precise da coluna `teams.schedule_slots` para os testes novos passarem em Postgres real, concatenar `team.Lote7UxMigrationSQL` nos setups SQL **apenas nos arquivos `*_test.go` de `booking`** (sem editar `internal/team`).
   - Cobrir função pura de slots com 2 dias e **horários diferentes** (ex.: terça 10:00 e quinta 22:00 → timestamps gerados têm 10:00 nas terças e 22:00 nas quintas em `America/Bahia`), mínimo 3 datas futuras, dedup/ordem e compatibilidade 1 dia/fallback `weekdays`.
   - Cobrir projeção mensal (fake repo ou SQL com `TEST_DATABASE_URL` + `t.Skip`): membro sem RSVP aparece em `confirmed` e conta no `confirmedCount`; membro com `declined` não aparece; membro que depois marca `confirmed` aparece uma única vez com `rsvpId` real; externo ativo sem resposta aparece e externo com `declined` (por `external_participant_id`) não aparece; convidado/avulso confirmado preservado. Teste cross-team/sem membership em `GET /games` e `GET /games/{id}` continua `403`/`401` conforme contrato atual.

## Fora de escopo

- Editar `gateway/internal/team/**` (produção), `main.go`, `fees/**`, `ledger/**`, `paymenttasks/**`, `app/**`, OpenAPI ou qualquer migration.
- Mudar cálculo de mensalidade, gerar cobrança por jogo no mensal ou inserir RSVPs padrão no banco.

## Arquivos permitidos (pode criar/editar SOMENTE estes — regra rígida)

- `gateway/internal/booking/**` (código, funções puras e testes desta pasta; pode criar `calendar_slots.go`/`schedule_slots_test.go`/`presence_monthly.go`)

## Critérios de Aceite verificáveis

- `ensure-next` em racha mensal com `scheduleSlots` terça 10:00 e quinta 22:00 engatilha datas futuras mínimo 3, cronologicamente ordenadas, com terças às 10:00 e quintas às 22:00 (`America/Bahia`), idempotente e sem duplicar `starts_at`; fallback de `weekdays` legados sem `schedule_slots` continua funcionando e testes antigos de `booking` passam.
- No mensal, `GET /games` e `GET /games/{id}` retornam em `confirmed`/`confirmedCount` todos os membros ativos e externos ativos sem RSVP `declined` (mais confirmados explícitos deduplicados), sem gravar linhas novas em `game_rsvps`; quem marcou `declined` some da lista/contagem e volta ao marcar `confirmed` antes do corte. Teste cross-team de leitura preservado.
- `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...` passam.
- **Racha diária mantém o comportamento atual**: `EnsureNext` diária continua retornando `[]` como hoje, jogos diários mantêm `weekday`/`start_time`, `closes_at = starts_at - 48h` e `confirmed`/`confirmedCount` exclusivamente de RSVPs explícitos atuais.

## Comando de teste e aceite

- Foco durante o desenvolvimento: `cd gateway && go test ./internal/booking/...` (com `TEST_DATABASE_URL` quando disponível).
- Aceite final (rodar UMA vez): `cd gateway && go vet ./... && go test ./...` e `cd gateway && go build ./...`.

## Regras de execução e handoff

1. Se precisar de alteração fora de `gateway/internal/booking/**` (ex.: `team/**`, OpenAPI), NÃO altere: pare, registre bloqueio e sugira issue separada. Divergência com OpenAPI congelado = bloqueio para Tech Lead.
2. SQL `pgx` parametrizado, relógio injetável existente para datas sem `time.Sleep`, fuso `America/Bahia` como em `calendar.go`. Sem dependências novas.
3. Sem `git push`, merge ou commit em `main`. Deixar alterações na worktree para `qa-reviewer` e humano.
4. No final, rode UMA vez o aceite completo e reporte resultado real (nunca invente teste passando ou Postgres).
5. Handoff final em até 15 linhas nos blocos: `Status` / `Entregue (testado e executado)` / `Escrito mas não verificado` / `Arquivos alterados/criados` / `Testes executados e resultado real` / `Decisão, assunção ou bloqueio`.
