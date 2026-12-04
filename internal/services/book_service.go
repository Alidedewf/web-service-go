// Package services содержит бизнес-логику приложения.
package services

import (
	"context"
	"strings"
	"time"

	"library-management-api/internal/apperror"
	"library-management-api/internal/models"
	"library-management-api/internal/repository"
)

// BookService реализует бизнес-логику книг.
type BookService struct {
	store *repository.Store
}

// NewBookService создаёт сервис книг.
func NewBookService(store *repository.Store) *BookService {
	return &BookService{store: store}
}

// GetAll возвращает все книги.
func (s *BookService) GetAll(ctx context.Context) ([]models.Book, error) {
	return s.store.Books.List(ctx)
}

// GetByID возвращает книгу по ID.
func (s *BookService) GetByID(ctx context.Context, id int) (*models.Book, error) {
	book, err := s.store.Books.Get(ctx, id)
	if err != nil {
		return nil, notFoundAs(err, bookNotFound)
	}
	return book, nil
}

// Create проверяет данные и добавляет книгу; все экземпляры новой книги доступны.
func (s *BookService) Create(ctx context.Context, book *models.Book) error {
	normalizeBook(book)
	if err := validateBook(book); err != nil {
		return err
	}
	book.AvailableCopies = book.TotalCopies
	return s.store.Books.Create(ctx, book)
}

// Update меняет данные книги, сохраняя число выданных экземпляров.
// TotalCopies нельзя сделать меньше числа выданных.
func (s *BookService) Update(ctx context.Context, id int, input *models.Book) (*models.Book, error) {
	normalizeBook(input)
	if err := validateBook(input); err != nil {
		return nil, err
	}

	var book *models.Book
	err := s.store.WithTx(ctx, nil, func(tx *repository.Store) error {
		var err error
		book, err = tx.Books.GetForUpdate(ctx, id)
		if err != nil {
			return notFoundAs(err, bookNotFound)
		}

		borrowed := book.TotalCopies - book.AvailableCopies
		if input.TotalCopies < borrowed {
			return apperror.Conflict("INVALID_COPIES",
				"Общее количество экземпляров не может быть меньше числа выданных")
		}

		book.Title = input.Title
		book.Author = input.Author
		book.Year = input.Year
		book.Genre = input.Genre
		book.TotalCopies = input.TotalCopies
		book.AvailableCopies = input.TotalCopies - borrowed
		return tx.Books.Update(ctx, book)
	})
	if err != nil {
		return nil, err
	}
	return book, nil
}

// Delete удаляет книгу, если по ней нет активных выдач.
func (s *BookService) Delete(ctx context.Context, id int) error {
	return s.store.WithTx(ctx, nil, func(tx *repository.Store) error {
		if _, err := tx.Books.GetForUpdate(ctx, id); err != nil {
			return notFoundAs(err, bookNotFound)
		}
		active, err := tx.Loans.CountActiveByBook(ctx, id)
		if err != nil {
			return err
		}
		if active > 0 {
			return apperror.Conflict("BOOK_HAS_ACTIVE_LOANS",
				"Нельзя удалить книгу: есть невозвращённые экземпляры")
		}
		return tx.Books.Delete(ctx, id)
	})
}

// Search возвращает книги, подходящие под все условия фильтра.
func (s *BookService) Search(ctx context.Context, filter models.BookFilter) ([]models.Book, error) {
	filter.Title = strings.TrimSpace(filter.Title)
	filter.Author = strings.TrimSpace(filter.Author)
	filter.Genre = strings.TrimSpace(filter.Genre)
	return s.store.Books.Search(ctx, filter)
}

// normalizeBook убирает пробелы по краям строк.
func normalizeBook(book *models.Book) {
	book.Title = strings.TrimSpace(book.Title)
	book.Author = strings.TrimSpace(book.Author)
	book.Genre = strings.TrimSpace(book.Genre)
}

// validateBook проверяет обязательные поля и диапазоны.
func validateBook(book *models.Book) error {
	switch {
	case book.Title == "":
		return apperror.Validation("VALIDATION_ERROR", "Поле title обязательно")
	case book.Author == "":
		return apperror.Validation("VALIDATION_ERROR", "Поле author обязательно")
	case book.Year < MinBookYear || book.Year > time.Now().Year():
		return apperror.Validation("VALIDATION_ERROR", "Некорректный год издания")
	case book.TotalCopies < 1:
		return apperror.Validation("VALIDATION_ERROR", "totalCopies должно быть не меньше 1")
	}
	return nil
}
