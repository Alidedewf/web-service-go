package main

import (
	"context"
	"fmt"
	"log"

	"library-management-api/internal/models"
	"library-management-api/internal/services"
)

// seedDemoData заполняет пустую базу демо-данными.
func seedDemoData(ctx context.Context, books *services.BookService, readers *services.ReaderService, loans *services.LoanService) error {
	existing, err := books.GetAll(ctx)
	if err != nil {
		return fmt.Errorf("seed: %w", err)
	}
	if len(existing) > 0 {
		return nil
	}

	demoBooks := []models.Book{
		{Title: "Чистый код", Author: "Robert Martin", Year: 2008, Genre: "IT", TotalCopies: 3},
		{Title: "The Go Programming Language", Author: "Alan Donovan", Year: 2015, Genre: "IT", TotalCopies: 2},
		{Title: "Война и мир", Author: "Лев Толстой", Year: 1869, Genre: "Роман", TotalCopies: 1},
	}
	for i := range demoBooks {
		if err := books.Create(ctx, &demoBooks[i]); err != nil {
			return fmt.Errorf("seed book %q: %w", demoBooks[i].Title, err)
		}
	}

	demoReaders := []services.ReaderInput{
		{FirstName: "Иван", LastName: "Петров", Email: "ivan@example.com", Age: 20},
		{FirstName: "Айгерим", LastName: "Сапарова", Email: "aigerim@example.com", Age: 22},
	}
	readerIDs := make([]int, 0, len(demoReaders))
	for i := range demoReaders {
		r, err := readers.Create(ctx, &demoReaders[i])
		if err != nil {
			return fmt.Errorf("seed reader %q: %w", demoReaders[i].Email, err)
		}
		readerIDs = append(readerIDs, r.ID)
	}

	demoLoans := []services.LoanInput{
		{BookID: demoBooks[0].ID, ReaderID: readerIDs[0]},
		{BookID: demoBooks[0].ID, ReaderID: readerIDs[1]},
		{BookID: demoBooks[2].ID, ReaderID: readerIDs[1]},
	}
	loanIDs := make([]int, 0, len(demoLoans))
	for i := range demoLoans {
		l, err := loans.Create(ctx, &demoLoans[i])
		if err != nil {
			return fmt.Errorf("seed loan %d: %w", i+1, err)
		}
		loanIDs = append(loanIDs, l.ID)
	}
	if _, err := loans.Return(ctx, loanIDs[1]); err != nil {
		return fmt.Errorf("seed return: %w", err)
	}

	log.Println("База заполнена демо-данными")
	return nil
}
