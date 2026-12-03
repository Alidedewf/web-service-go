// Package services содержит бизнес-логику приложения.
package services

import (
	"strings"
	"time"

	"library-management-api/internal/apperror"
	"library-management-api/internal/models"
	"library-management-api/internal/storage"
)

// BookFilter — параметры поиска книг; пустое поле или 0 означает «не фильтровать».
type BookFilter struct {
	Title  string
	Author string
	Genre  string
	Year   int
}

// BookService реализует бизнес-логику книг.
type BookService struct {
	store *storage.Memory
}

// NewBookService создаёт сервис книг.
func NewBookService(store *storage.Memory) *BookService {
	return &BookService{store: store}
}

// GetAll возвращает все книги.
func (s *BookService) GetAll() []models.Book {
	s.store.RLock()
	defer s.store.RUnlock()

	return s.store.AllBooks()
}

// GetByID возвращает книгу по ID.
func (s *BookService) GetByID(id int) (*models.Book, error) {
	s.store.RLock()
	defer s.store.RUnlock()

	book, err := s.store.GetBook(id)
	if err != nil {
		return nil, bookNotFound()
	}
	return book, nil
}

// Create проверяет данные и добавляет книгу; все экземпляры новой книги доступны.
func (s *BookService) Create(book *models.Book) error {
	normalizeBook(book)
	if err := validateBook(book); err != nil {
		return err
	}
	book.AvailableCopies = book.TotalCopies

	s.store.Lock()
	defer s.store.Unlock()

	s.store.AddBook(book)
	return nil
}

// Update меняет данные книги, сохраняя число выданных экземпляров.
// TotalCopies нельзя сделать меньше числа выданных.
func (s *BookService) Update(id int, input *models.Book) (*models.Book, error) {
	normalizeBook(input)
	if err := validateBook(input); err != nil {
		return nil, err
	}

	s.store.Lock()
	defer s.store.Unlock()

	book, err := s.store.GetBook(id)
	if err != nil {
		return nil, bookNotFound()
	}

	borrowed := book.TotalCopies - book.AvailableCopies
	if input.TotalCopies < borrowed {
		return nil, apperror.Conflict("INVALID_COPIES",
			"Общее количество экземпляров не может быть меньше числа выданных")
	}

	book.Title = input.Title
	book.Author = input.Author
	book.Year = input.Year
	book.Genre = input.Genre
	book.TotalCopies = input.TotalCopies
	book.AvailableCopies = input.TotalCopies - borrowed

	if err := s.store.SaveBook(book); err != nil {
		return nil, err
	}
	return book, nil
}

// Delete удаляет книгу, если по ней нет активных выдач.
func (s *BookService) Delete(id int) error {
	s.store.Lock()
	defer s.store.Unlock()

	if _, err := s.store.GetBook(id); err != nil {
		return bookNotFound()
	}
	if bookHasActiveLoans(s.store, id) {
		return apperror.Conflict("BOOK_HAS_ACTIVE_LOANS",
			"Нельзя удалить книгу: есть невозвращённые экземпляры")
	}
	return s.store.DeleteBook(id)
}

// Search возвращает книги, подходящие под все условия фильтра.
func (s *BookService) Search(filter BookFilter) []models.Book {
	s.store.RLock()
	defer s.store.RUnlock()

	result := []models.Book{}
	for _, book := range s.store.AllBooks() {
		if matchesFilter(book, filter) {
			result = append(result, book)
		}
	}
	return result
}

func normalizeBook(book *models.Book) {
	book.Title = strings.TrimSpace(book.Title)
	book.Author = strings.TrimSpace(book.Author)
	book.Genre = strings.TrimSpace(book.Genre)
}

func validateBook(book *models.Book) error {
	if book.Title == "" {
		return apperror.Validation("VALIDATION_ERROR", "Поле title обязательно")
	}
	if book.Author == "" {
		return apperror.Validation("VALIDATION_ERROR", "Поле author обязательно")
	}
	if book.Year < MinBookYear || book.Year > time.Now().Year() {
		return apperror.Validation("VALIDATION_ERROR", "Некорректный год издания")
	}
	if book.TotalCopies < 1 {
		return apperror.Validation("VALIDATION_ERROR", "totalCopies должно быть не меньше 1")
	}
	return nil
}

func matchesFilter(book models.Book, f BookFilter) bool {
	if f.Title != "" && !containsFold(book.Title, f.Title) {
		return false
	}
	if f.Author != "" && !containsFold(book.Author, f.Author) {
		return false
	}
	if f.Genre != "" && !strings.EqualFold(book.Genre, f.Genre) {
		return false
	}
	if f.Year != 0 && book.Year != f.Year {
		return false
	}
	return true
}

func containsFold(s, substr string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(substr))
}

// bookHasActiveLoans вызывается только под блокировкой хранилища.
func bookHasActiveLoans(store *storage.Memory, bookID int) bool {
	for _, loan := range store.AllLoans() {
		if loan.BookID == bookID && !loan.IsReturned {
			return true
		}
	}
	return false
}

func bookNotFound() error {
	return apperror.NotFound("BOOK_NOT_FOUND", "Книга не найдена")
}
