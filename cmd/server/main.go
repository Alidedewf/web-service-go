// Command server запускает Library Management API на порту 8080.
package main

import (
	"log"
	"net/http"
	"time"

	"library-management-api/internal/handlers"
	"library-management-api/internal/router"
	"library-management-api/internal/services"
	"library-management-api/internal/storage"
)

const addr = ":8080"

func main() {
	store := storage.NewMemory()

	bookService := services.NewBookService(store)
	readerService := services.NewReaderService(store)
	loanService := services.NewLoanService(store)
	statisticsService := services.NewStatisticsService(store)

	seedDemoData(bookService, readerService, loanService)

	srv := &http.Server{
		Addr: addr,
		Handler: router.New(router.Handlers{
			Books:      handlers.NewBookHandler(bookService),
			Readers:    handlers.NewReaderHandler(readerService),
			Loans:      handlers.NewLoanHandler(loanService),
			Statistics: handlers.NewStatisticsHandler(statisticsService),
		}),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("Library Management API запущен на http://localhost%s", addr)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
