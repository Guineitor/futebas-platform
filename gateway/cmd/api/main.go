package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"futebas/gateway/internal/auth"
	"futebas/gateway/internal/token"
)

func main() {
	tokens, err := token.NewManagerFromEnv()
	if err != nil {
		log.Fatalf("configuração JWT inválida: %v", err)
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://futebas:futebas@localhost:5432/futebas?sslmode=disable"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Fatalf("erro ao criar pool do banco: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("falha ao conectar no banco: %v", err)
	}
	if _, err := pool.Exec(ctx, auth.MigrationSQL); err != nil {
		log.Fatalf("falha ao aplicar migrations: %v", err)
	}

	svc, err := auth.NewService(auth.NewPgRepository(pool), tokens, auth.OAuthConfig{
		GoogleClientID: os.Getenv("GOOGLE_CLIENT_ID"),
		AppleClientID:  os.Getenv("APPLE_CLIENT_ID"),
	})
	if err != nil {
		log.Fatalf("erro ao inicializar serviço de autenticação: %v", err)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	h := auth.NewHandler(svc, tokens, os.Getenv("CORS_ALLOWED_ORIGIN"))
	log.Printf("API escutando em :%s", port)
	if err := http.ListenAndServe(":"+port, h.Routes()); err != nil {
		log.Fatal(err)
	}
}
