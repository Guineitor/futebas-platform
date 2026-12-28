// Package tasks implementa as 5 tarefas rotativas por jogo (bola, coletes, pagar_aluguel,
// levar_caixa e sumula), sem criar papéis de RBAC nem alterar memberships.role.
//
// Montagem completa para FUT-09 (gateway/cmd/api/main.go):
//
//	repo := tasks.NewPgRepository(pool)   // func(*pgxpool.Pool) *tasks.PgRepository
//	tasksHandler := tasks.NewHandler(repo) // func(tasks.Repository) *tasks.Handler
//	// (opcional para uso direto de regras: svc := tasks.NewService(repo))
//	// Montar em apiMux ANTES de envolver com authHandler.AuthMiddleware(apiMux)
//	// (em main.go, no callback extraAPI de newMux):
//	tasks.RegisterRoutes(apiMux, tasksHandler)
//	// Equivalente: httpHandler := tasksHandler.Routes()
//
// O Handler espera requisições JÁ autenticadas por AuthMiddleware e identifica a usuária
// somente por auth.UserIDFromContext(ctx). Não importa team, booking ou ledger: usa SQL
// pgx parametrizado em task_occurrences, game_sessions, memberships e users (nome/e-mail).
//
// Regras determinísticas:
//   - POST .../games/{gameId}/tasks cria apenas ocorrências ausentes (ON CONFLICT DO NOTHING)
//     com status 'open', assignee_id NULL e due_date = (starts_at AT TIME ZONE 'UTC')::date.
//   - Ordem fixa da listagem: ORDER BY kind ASC (bola, coletes, levar_caixa, pagar_aluguel, sumula).
//   - GET .../games/{gameId}/tasks é leitura pura: devolve tasks: [] quando ainda não geradas.
//   - assigneeName é users.name não vazio, com fallback para users.email; null sem responsável.
//   - PATCH com apenas assigneeId não-nulo mantém o status atual; assigneeId: null sozinho
//     ("liberar tarefa") zera o responsável e força status = 'open'. Combinar null com
//     status diferente de 'open' retorna 422 INVALID_TRANSITION.
//   - Reabertura (done -> open ou confirmed -> open) sem liberar MANTÉM o responsável.
package tasks
