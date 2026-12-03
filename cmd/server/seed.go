package main

import (
	"log"

	"library-management-api/internal/models"
	"library-management-api/internal/services"
)

// seedDemoData заполняет хранилище демо-данными. Книга 3 выдана целиком,
// а выдача 2 уже возвращена — это удобно для проверки ответов 409.
func seedDemoData(books *services.BookService, readers *services.ReaderService, loans *services.LoanService) {
	demo := []models.Book{
		{Title: "Чистый код", Author: "Robert Martin", Year: 2008, Genre: "IT", TotalCopies: 3},
		{Title: "The Go Programming Language", Author: "Alan Donovan", Year: 2015, Genre: "IT", TotalCopies: 2},
		{Title: "Война и мир", Author: "Лев Толстой", Year: 1869, Genre: "Роман", TotalCopies: 1},
	}

	// Берём &demo[i], а не переменную из range: иначе ID записался бы в копию.
	for i := range demo {
		if err := books.Create(&demo[i]); err != nil {
			log.Fatalf("seed book %q: %v", demo[i].Title, err)
		}
	}

	demoReaders := []services.ReaderInput{
		{FirstName: "Иван", LastName: "Петров", Email: "ivan@example.com", Age: 20},
		{FirstName: "Айгерим", LastName: "Сапарова", Email: "aigerim@example.com", Age: 22},
	}
	for i := range demoReaders {
		if _, err := readers.Create(&demoReaders[i]); err != nil {
			log.Fatalf("seed reader %q: %v", demoReaders[i].Email, err)
		}
	}

	demoLoans := []services.LoanInput{
		{BookID: 1, ReaderID: 1},
		{BookID: 1, ReaderID: 2},
		{BookID: 3, ReaderID: 2},
	}
	for i := range demoLoans {
		if _, err := loans.Create(&demoLoans[i]); err != nil {
			log.Fatalf("seed loan %d: %v", i+1, err)
		}
	}
	if _, err := loans.Return(2); err != nil {
		log.Fatalf("seed return: %v", err)
	}
}
