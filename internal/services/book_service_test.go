package services

import (
	"errors"
	"testing"

	"library-management-api/internal/apperror"
	"library-management-api/internal/models"
	"library-management-api/internal/storage"
)

func TestBookCreateSetsIDAndAvailableCopies(t *testing.T) {
	svc := NewBookService(storage.NewMemory())

	book := &models.Book{Title: "Go", Author: "Pike", Year: 2015, TotalCopies: 3}
	if err := svc.Create(book); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if book.ID != 1 {
		t.Errorf("ID = %d, want 1", book.ID)
	}
	if book.AvailableCopies != 3 {
		t.Errorf("AvailableCopies = %d, want 3", book.AvailableCopies)
	}
}

func TestBookCreateValidation(t *testing.T) {
	svc := NewBookService(storage.NewMemory())

	cases := []struct {
		name string
		book models.Book
	}{
		{"empty title", models.Book{Author: "A", Year: 2000, TotalCopies: 1}},
		{"empty author", models.Book{Title: "T", Year: 2000, TotalCopies: 1}},
		{"future year", models.Book{Title: "T", Author: "A", Year: 3000, TotalCopies: 1}},
		{"zero copies", models.Book{Title: "T", Author: "A", Year: 2000}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := svc.Create(&tc.book)
			var appErr *apperror.AppError
			if !errors.As(err, &appErr) || appErr.Kind != apperror.KindValidation {
				t.Errorf("want validation error, got %v", err)
			}
		})
	}
}

func TestBookSearchByAuthor(t *testing.T) {
	svc := NewBookService(storage.NewMemory())
	_ = svc.Create(&models.Book{Title: "Clean Code", Author: "Robert Martin", Year: 2008, Genre: "IT", TotalCopies: 1})
	_ = svc.Create(&models.Book{Title: "War and Peace", Author: "Tolstoy", Year: 1869, Genre: "Novel", TotalCopies: 1})

	got := svc.Search(BookFilter{Author: "martin", Genre: "it"})
	if len(got) != 1 || got[0].Title != "Clean Code" {
		t.Errorf("Search = %+v, want only Clean Code", got)
	}
}
