package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"futebas/gateway/internal/auth"
	"futebas/gateway/internal/avulsos"
	"futebas/gateway/internal/booking"
	"futebas/gateway/internal/fees"
	"futebas/gateway/internal/ledger"
	"futebas/gateway/internal/paymenttasks"
	"futebas/gateway/internal/tasks"
	"futebas/gateway/internal/team"
	"futebas/gateway/internal/token"
)

func domainRegistrars(pool *pgxpool.Pool) []func(*http.ServeMux) {
	bookingH := booking.NewHandler(booking.NewPgRepository(pool))
	ledgerH := ledger.NewHandler(ledger.NewService(ledger.NewPgRepository(pool)))
	tasksH := tasks.NewHandler(tasks.NewPgRepository(pool))
	feesH := fees.NewHandler(fees.NewPgRepository(pool))
	avulsosH := avulsos.NewHandler(avulsos.NewPgRepository(pool))
	paymentTasksH := paymenttasks.NewHandler(paymenttasks.NewPgRepository(pool))
	return []func(*http.ServeMux){
		func(m *http.ServeMux) { booking.RegisterRoutes(m, bookingH) },
		func(m *http.ServeMux) { ledger.RegisterRoutes(m, ledgerH) },
		func(m *http.ServeMux) { tasks.RegisterRoutes(m, tasksH) },
		func(m *http.ServeMux) { fees.RegisterRoutes(m, feesH) },
		func(m *http.ServeMux) { avulsos.RegisterRoutes(m, avulsosH) },
		func(m *http.ServeMux) { paymenttasks.RegisterRoutes(m, paymentTasksH) },
	}
}

// newMux monta a árvore HTTP da API com autenticação JWT em todas as rotas /api.
func newMux(authHandler *auth.Handler, teamHandler *team.Handler, extraAPI ...func(*http.ServeMux)) http.Handler {
	apiMux := http.NewServeMux()
	team.RegisterRoutes(apiMux, teamHandler)
	for _, register := range extraAPI {
		if register != nil {
			register(apiMux)
		}
	}
	protectedAPI := authHandler.AuthMiddleware(apiMux)

	root := http.NewServeMux()
	root.Handle("/auth/", authHandler.Routes())
	root.Handle("/api", protectedAPI)
	root.Handle("/api/", protectedAPI)

	origin := os.Getenv("CORS_ALLOWED_ORIGIN")
	if origin == "" {
		origin = "http://localhost:4200"
	}
	return withAPICORS(root, origin)
}

func withAPICORS(next http.Handler, origin string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api" && !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func newPool(dbURL string) (*pgxpool.Pool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return nil, fmt.Errorf("criar pool do banco: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("conectar no banco: %w", err)
	}
	if _, err := pool.Exec(ctx, auth.MigrationSQL); err != nil {
		pool.Close()
		return nil, fmt.Errorf("aplicar migration auth: %w", err)
	}
	if _, err := pool.Exec(ctx, team.MigrationSQL); err != nil {
		pool.Close()
		return nil, fmt.Errorf("aplicar migration team: %w", err)
	}
	if _, err := pool.Exec(ctx, team.PaymentMigrationSQL); err != nil {
		pool.Close()
		return nil, fmt.Errorf("aplicar migration payment periodicity: %w", err)
	}
	if _, err := pool.Exec(ctx, team.Lote5MigrationSQL); err != nil {
		pool.Close()
		return nil, fmt.Errorf("aplicar migration lote 5: %w", err)
	}
	if _, err := pool.Exec(ctx, team.LedgerBaixasMigrationSQL); err != nil {
		pool.Close()
		return nil, fmt.Errorf("aplicar migration saldo baixas ledger: %w", err)
	}
	if _, err := pool.Exec(ctx, team.MensalCutoffMigrationSQL); err != nil {
		pool.Close()
		return nil, fmt.Errorf("aplicar migration corte mensal lista: %w", err)
	}
	if _, err := pool.Exec(ctx, team.MensalConfigAuditMigrationSQL); err != nil {
		pool.Close()
		return nil, fmt.Errorf("aplicar migration lote 6 mensal: %w", err)
	}
	if _, err := pool.Exec(ctx, team.Lote7UxMigrationSQL); err != nil {
		pool.Close()
		return nil, fmt.Errorf("aplicar migration ux mensal lote 7: %w", err)
	}
	return pool, nil
}

func newServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

func run() error {
	tokens, err := token.NewManagerFromEnv()
	if err != nil {
		return fmt.Errorf("configuração JWT inválida: %w", err)
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://futebas:futebas@localhost:5432/futebas?sslmode=disable"
	}
	pool, err := newPool(dbURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	svc, err := auth.NewService(auth.NewPgRepository(pool), tokens, auth.OAuthConfig{
		GoogleClientID: os.Getenv("GOOGLE_CLIENT_ID"),
		AppleClientID:  os.Getenv("APPLE_CLIENT_ID"),
	})
	if err != nil {
		return fmt.Errorf("inicializar serviço de autenticação: %w", err)
	}
	allowedOrigin := os.Getenv("CORS_ALLOWED_ORIGIN")
	authHandler := auth.NewHandler(svc, tokens, allowedOrigin)
	teamHandler := team.NewHandler(team.NewService(team.NewPgRepository(pool)))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	srv := newServer(":"+port, newMux(authHandler, teamHandler, domainRegistrars(pool)...))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverErr := make(chan error, 1)
	go func() { serverErr <- srv.ListenAndServe() }()
	log.Printf("API escutando em %s", srv.Addr)

	select {
	case err := <-serverErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("encerrar servidor: %w", err)
		}
		err := <-serverErr
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func main() {
	if err := run(); err != nil {
		log.Fatalf("falha na API: %v", err)
	}
}
