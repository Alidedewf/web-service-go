// Command server запускает Library Management API.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"library-management-api/internal/auth"
	"library-management-api/internal/config"
	"library-management-api/internal/database"
	"library-management-api/internal/handlers"
	"library-management-api/internal/repository"
	"library-management-api/internal/router"
	"library-management-api/internal/services"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	if err := database.WaitForConnection(ctx, db, 30*time.Second); err != nil {
		return err
	}
	if err := database.Migrate(ctx, db); err != nil {
		return err
	}
	log.Println("PostgreSQL подключён, схема базы актуальна")

	store := repository.NewStore(db)
	tokens := auth.NewTokenManager(cfg.JWTSecret, cfg.JWTTTL)

	bookService := services.NewBookService(store)
	readerService := services.NewReaderService(store)
	loanService := services.NewLoanService(store)

	if cfg.SeedDemo {
		if err := seedDemoData(ctx, bookService, readerService, loanService); err != nil {
			return err
		}
	}

	srv := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: router.New(router.Handlers{
			Health:     handlers.NewHealthHandler(store),
			Auth:       handlers.NewAuthHandler(services.NewAuthService(store, tokens)),
			Books:      handlers.NewBookHandler(bookService),
			Readers:    handlers.NewReaderHandler(readerService),
			Loans:      handlers.NewLoanHandler(loanService),
			Statistics: handlers.NewStatisticsHandler(services.NewStatisticsService(store)),
			Tokens:     tokens,
		}),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("Library Management API запущен на http://localhost%s", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	log.Println("Остановка сервера…")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
