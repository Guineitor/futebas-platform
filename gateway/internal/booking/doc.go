// Package booking implementa jogos da semana, RSVP de membros e convidadas e o corte de lista 48h.
//
// Integração em FUT-09 (gateway/cmd/api/main.go):
//
//	repo := booking.NewPgRepository(pool)               // *pgxpool.Pool
//	bookingHandler := booking.NewHandler(repo)          // relógio padrão time.Now
//	// opcional em testes: booking.NewHandler(repo, booking.WithClock(fakeNow))
//	// montar em apiMux ANTES de envolver com authHandler.AuthMiddleware(apiMux):
//	booking.RegisterRoutes(apiMux, bookingHandler)
//
//	// Equivalente usando mux próprio do pacote (registra os mesmos padrões /api/teams/...):
//	// bookingHandler.Routes() http.Handler
//
// O Handler espera receber requisições JÁ autenticadas por authHandler.AuthMiddleware
// (em main.go: "/api/" -> authHandler.AuthMiddleware(apiMux)). Ele identifica a usuária
// exclusivamente via auth.UserIDFromContext(ctx) e exige membership em {teamId} no banco.
// Não é necessário importar team, ledger ou tasks: o pacote lê/escreve direto nas tabelas
// teams, memberships, game_sessions, game_rsvps e users (leitura de nome) da migration 002.
package booking
