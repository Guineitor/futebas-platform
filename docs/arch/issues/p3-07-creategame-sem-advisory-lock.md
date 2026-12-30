# Issue P3-07 — `CreateGame` legado sem advisory lock compartilhado com `ensure-next`/`confirm-date`

- **ID:** `P3-07`
- **Status:** Aberta (não bloqueante)
- **Severidade:** P3
- **Agente responsável:** `go-developer`
- **Origem:** Parecer `qa-reviewer` na FUT-26 (Lote 5, branch `fut-26-booking-ensure-next`).

## Descrição

`POST /games` legado (`gateway/internal/booking/repo.go:31-38`) não usa a chave transacional `pg_advisory_xact_lock(hashtext($1))` aplicada em `ensure-next`/`confirm-date` (`gateway/internal/booking/schedule_repo.go`) e não existe índice único em `(team_id, starts_at)`. Uma chamada manual concorrente com `ensure-next`/`confirm-date` no mesmo horário pode gerar duas linhas de `game_sessions` com o mesmo `starts_at`.

## Passos de reprodução

1. Disparar em paralelo `POST /api/teams/{teamId}/games` (horário exato de uma próxima ocorrência mensal) e `POST /api/teams/{teamId}/games/ensure-next`.
2. Consultar `game_sessions` do racha e verificar possível duplicidade de `starts_at`.

## Comportamento atual

`CreateGame` grava sem serialização pela mesma trava advisory de `ensure-next`.

## Comportamento esperado

`CreateGame` usa a mesma chave de lock transacional por `team_id` (e/ou consulta `starts_at` antes de inserir, reutilizando a linha existente) sem quebrar testes legados de `booking`.

## Critério de aceite sugerido

- Teste SQL com duas goroutines (`POST /games` + `ensure-next`) garantindo ausência de duplicatas de `starts_at`, com `go test -p 1 ./internal/booking/...` verde.
