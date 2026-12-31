# Issue CORR2-GO-EXT — Excluir externo preserva PENDING passado e recriar mesmo apelido re-vincula RSVP futuro confirmado

- **ID:** `CORR2-GO-EXT` (executa `P2-02` + `P2-03` juntos, pois ambos vivem em `externals_repo.go`)
- **Status:** Concluída (mergeada na `main` em 2026-12-31)
- **Severidade:** P2
- **Agente responsável:** `go-developer`
- **Origem:** `docs/arch/issues/p2-02-delete-externo-apaga-pending-meses-passados.md` e `docs/arch/issues/p2-03-recriar-externo-mesmo-nickname-rsvp-declined.md` (ambos reproduzidos via HTTP/SQL real).

## História
Como gestor do racha, quero remover um externo sem apagar histórico de mensalidades pendentes de meses já passados e, se cadastrá-lo novamente com o mesmo apelido, que ele volte a contar como presente nos próximos jogos em vez de ficar como "não vai" fantasma.

## Escopo (exatamente em `gateway/internal/team/externals_repo.go`)
1. **P2-02 — `DeleteExternal` não apaga `PENDING` de meses passados:**
   - Hoje (~linha 152): `DELETE FROM monthly_fees WHERE team_id = $1 AND external_id = $2 AND status = 'PENDING'` (sem filtro de mês, embora intenção/comentário fosse meses correntes/futuros).
   - Adicionar filtro de mês corrente e futuros em `America/Bahia`: `AND reference_month >= (date_trunc('month', ($2::timestamptz AT TIME ZONE 'America/Bahia'))::date)` — nota: `$2` hoje é `now time.Time` UTC passado como parâmetro; `($2::timestamptz AT TIME ZONE 'America/Bahia')` converte o timestamptz para timestamp local e `date_trunc('month', ...)` dá o 1º dia do mês corrente local. Verificar tipo real de `$2` na query (`$2` já usado em `g.starts_at > $2` como `now`), usar `date_trunc('month', $2::timestamptz AT TIME ZONE 'America/Bahia')::date`.
   - Manter soft delete (`active=false`, `removed_at`), `UPDATE game_rsvps SET status='declined'` para jogos futuros e idempotência de externo já removido retornando `false` quando não acha ativo (handler mapeia conforme atual). Linhas `PAID` nunca são apagadas (já filtrado).
2. **P2-03 — Recriar externo com mesmo nickname re-vincula RSVP de externo inativo:**
   - Contexto real do código: `team_externals` tem índice único parcial `WHERE active` em `(team_id, lower(nickname))`, então criar de novo após soft delete cria NOVA linha em `team_externals` (`CreateExternal` retorna `e` com novo `e.ID`, HTTP 201) e chama `EnsureExternalRSVP` para jogos futuros.
   - Linha antiga em `game_rsvps` ficou com `status='declined'`, `external_participant_id = <id_antigo>` (externo `active=false`) e `guest_name` = nickname antigo. Os `UPDATE`s em `EnsureExternalRSVP` e `linkExternalRSVPConflictSQL` filtram `AND (external_participant_id IS NULL OR external_participant_id = $1)` — não casam porque o ID atual na linha é o do externo inativo antigo. O `INSERT ... ON CONFLICT DO NOTHING` esbarra no índice único de `lower(guest_name)` (ou no índice de `external_participant_id`).
   - `booking/schedule_repo.go:147-151` JÁ tem a lógica correta para jogos criados depois (`OR EXISTS (SELECT 1 FROM team_externals te WHERE te.id = r.external_participant_id AND te.active = false)`). Espelhar esse comportamento em `externals_repo.go` (`ensureExternalRSVPUpdateSQL` e `linkExternalRSVPConflictSQL`), garantindo:
     - Pode re-vincular quando `external_participant_id IS NULL` OU `external_participant_id = $1` OU o externo referenciado tem `active = false` (`AND te.team_id` coerente com o time do jogo — proteger com subquery verificando mesmo time do jogo para nunca vincular linha de outro racha).
     - Resultado da linha alvo: `external_participant_id = $1` (novo externo ativo) e `status = 'confirmed'` (e preservar `is_first_time` ou `COALESCE` conforme semântica atual do link).
     - Sempre com `user_id IS NULL` (NUNCA sobrescrever RSVP de membro do racha nem convidada avulsa que não pertence a externo inativo — se `external_participant_id` aponta para externo inativo de MESMO apelido é seguro re-vincular; exigir também `lower(guest_name) = lower($nickname)` que já existe no WHERE).
     - **Colisão de índice único:** se já existir DUAS linhas na mesma partida para o mesmo nickname (uma antiga órfã/inativa com `external_participant_id` antigo e outra livre com `external_participant_id IS NULL`), atualizar a antiga pode colidir com `game_rsvps_game_external_idx` (que é por `external_participant_id`, então não colide entre IDs diferentes, mas o índice por `(game_id, lower(guest_name))` pode já existir com a própria linha). Fazer a re-vinculação de forma transacional/ordenada que não viole unique constraints: usar CTE ou `DELETE` das linhas duplicadas órfãs de externo inativo do mesmo nickname antes do UPDATE somente quando houver outra linha alvo — ou simplesmente um único `UPDATE game_rsvps gr SET ... FROM game_sessions g WHERE gr.game_id = g.id AND g.team_id = $4 ...` (verificar nomes exatos dos índices únicos de `game_rsvps` em `gateway/internal/booking` ou `team/migrations/002_mvp_slice.sql` — leitura permitida — para garantir SQL sem erro `23505` em teste real de delete+recreate e create-ensure-next-recreate). Prioridade: SQL simples e correto que passe em teste real Postgres sem `23505`.
     - Não alterar comportamento de `EnsureExternalRSVP` quando o nickname corresponde a convidada avulsa (`external_participant_id IS NULL` sem vínculo inativo — regra atual já vincula convidada livre ao externo, manter conforme testes A3 existentes). Não mexer em `booking/schedule_repo.go` nem `service.go`.

## Fora de escopo
- Qualquer arquivo fora da lista permitida: não editar `booking/**`, `service.go` de team, migrations, OpenAPI (comportamento HTTP externo não muda de status code — mantém 204 delete e 201 create com mesmos payloads), `fees/**`, `app/**`, `scripts/**`.

## Arquivos permitidos (pode criar/editar SOMENTE estes)
- `gateway/internal/team/externals_repo.go`
- `gateway/internal/team/externals_*_test.go` (pode adicionar `externals_recreate_test.go` nesta pasta)
- Leitura permitida: `gateway/internal/team/migrations/002_mvp_slice.sql`, `004_lote5_home_racha_jogos.sql`, `gateway/internal/booking/schedule_repo.go` (só para ver índices e SQL de referência), `gateway/internal/team/migrations.go` (só nomes das vars de DDL).

## Critérios de Aceite
1. Teste SQL real Postgres: externo com `monthly_fees` `PENDING` em mês passado (ex.: `2026-11` quando mês corrente é posterior), `PENDING` no mês corrente, `PENDING` no próximo mês e uma `PAID` passada. Após `DeleteExternal` retornar `true`, linha `PENDING` passada e `PAID` passada continuam na tabela (`1` linha passada preservada); `PENDING` do mês corrente/futuros são removidos; externo fica `active=false`.
2. Teste SQL real Postgres: criar externo `"Zé"` → nasce RSVP `confirmed` nos jogos futuros → `DeleteExternal` (RSVP futuro vira `declined` com ID antigo) → recriar `"zé"`/`"Zé"` (`201`/novo `ID` ativo) → `game_rsvps` dos jogos futuros tem exatamente uma linha para o nickname com `external_participant_id` = **novo ID** e `status = 'confirmed'`, sem erro `23505`, e listagem de confirmados do jogo inclui o externo. Testar também caso de jogo criado via `ensure-next` e em time **diário** (jogos criados via repo/SQL) onde `EnsureExternalRSVP` é chamado direto.
3. Convidada avulsa (`guest_name` igual, mas RSVP original sem vínculo com externo inativo de mesmo dono? — teste de não-regressão existente de convidada/externo ativo diferente continua verde: nunca re-vincula linha pertencente a externo `active=true` diferente nem RSVP com `user_id IS NOT NULL`).
4. Testes `team` existentes verdes (sem enfraquecer testes antigos — se algum teste antigo esperava apagar PENDING passado porque codificava o bug, corrigir a asserção para o comportamento correto e citar no relatório).

## Prompt para o agente
```text
Implemente SOMENTE a issue CORR2-GO-EXT descrita em docs/arch/issues/corr2-go-externos-delete-e-recreate-rsvp.md (leia este arquivo primeiro).
Leia apenas: o arquivo da issue e os arquivos de "Arquivos permitidos" (mais leitura de migrations 002/004, booking/schedule_repo.go e migrations.go citada como leitura permitida para conferir índices e vars de DDL). Não edite booking/, migrations.go, service.go de team nem OpenAPI.

Agente/papel: go-developer. Escopo estrito em gateway/internal/team/externals_repo.go + testes externals_*_test.go.
Regras:
1. DeleteExternal: DELETE de monthly_fees PENDING somente quando reference_month >= date_trunc('month', $2::timestamptz AT TIME ZONE 'America/Bahia')::date (confira que $2 é o parâmetro now existente na query; se a query usa ordem diferente de parâmetros, use a posição correta do now). PAID e meses passados PENDING preservados.
2. EnsureExternalRSVP / linkExternalRSVPConflictSQL: re-vincular RSVP futuro de externo INATIVO do mesmo nickname para o novo externalID com status='confirmed', espelhando a condição EXISTS (SELECT 1 FROM team_externals te WHERE te.id = ... AND te.active = false) que já existe em booking/schedule_repo.go:150-151, garantindo pertencimento ao mesmo team_id do jogo, user_id IS NULL e tratamento seguro de índices únicos para nunca estourar SQLSTATE 23505 em delete+recreate. Não alterar vínculo de externo ativo diferente nem RSVP de membro (user_id NOT NULL).
3. Use variáveis SQL bem nomeadas; se precisar saber as tabelas exatas de memberships/game_rsvps, consulte migrations 002/004 e repos existentes apenas para leitura.

Postgres de teste real (obrigatório):
- docker run -d --name futebas-qa-pg-corr2ext -e POSTGRES_USER=futebas -e POSTGRES_PASSWORD=futebas -e POSTGRES_DB=futebas_qa -p 127.0.0.1::5432 postgres:16-alpine (aguarde pg_isready; porta via docker port). TEST_DATABASE_URL="postgres://futebas:futebas@127.0.0.1:<porta>/futebas_qa?sslmode=disable".
- Rode focado: cd gateway && TEST_DATABASE_URL="$TEST_DATABASE_URL" go test -p 1 ./internal/team/... -count=1 -v (garanta que seus novos testes SQL rodaram e NÃO tiveram --- SKIP).
- No fim rode UMA vez: cd gateway && gofmt -l internal (vazio) && go vet ./... && go build ./... && TEST_DATABASE_URL="$TEST_DATABASE_URL" go test -p 1 ./internal/team/... -count=1 (e ./internal/... se quiser confirmar que não quebrou contrato de pacote vizinho). Remova container com docker rm -f futebas-qa-pg-corr2ext. Nunca toque em futebas-new-app-* ou portas 4200/8080/5432.
- PROIBIDO git commit/push/merge ou editar arquivos fora da lista. Deixar alterações na worktree. Responda com diff resumido, explicação curta do SQL de re-vínculo e resultados reais (incluindo nomes dos novos testes PASS).
```
