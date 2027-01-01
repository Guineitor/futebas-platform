// Package ledger implementa rateio de aluguel, baixa manual Pix, estorno e extrato do racha.
//
// Montagem em FUT-09 (gateway/cmd/api/main.go): apiMux já recebe authHandler.AuthMiddleware(...)
// (veja ADR-001 §1). Não há import de team, booking ou tasks: apenas SQL pgx direto nas tabelas da
// migration 002 e chamadas de auth.UserIDFromContext(ctx).
//
// Montagem recomendada (mesmo padrão de construtor em camadas do gateway):
//
//	repo := ledger.NewPgRepository(pool)
//	svc := ledger.NewService(repo)
//	ledgerHandler := ledger.NewHandler(svc)
//	ledger.RegisterRoutes(apiMux, ledgerHandler)
//
// h.Routes() também existe e devolve um http.Handler com apenas as rotas de ledger.
//
// Rotas registradas por RegisterRoutes(mux *http.ServeMux, h *Handler):
//   - POST /api/teams/{teamId}/games/{gameId}/charges (somente tesoureira; idempotente, 200; 422 NO_CONFIRMED_RSVP / INVALID_AMOUNT)
//   - GET  /api/teams/{teamId}/games/{gameId}/charges (qualquer membra; 200 ChargesResponse)
//   - POST /api/teams/{teamId}/charges/{chargeId}/settle (somente tesoureira; 200 idempotente se PAID; 409 CHARGE_VOID)
//   - POST /api/teams/{teamId}/charges/{chargeId}/reverse (somente tesoureira; body opcional {"note": "..."}; 200 VOID; 409 ALREADY_REVERSED / CHARGE_NOT_PAID)
//   - GET  /api/teams/{teamId}/ledger (qualquer membra; query limit 1..100 default 50, offset >= 0 default 0; 200 LedgerResponse com hasMore)
//
// Centavos são sempre int64. ledger_entries é append-only: nunca sofre UPDATE nem DELETE.
package ledger
