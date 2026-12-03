package services

import (
	"time"

	"library-management-api/internal/apperror"
	"library-management-api/internal/models"
	"library-management-api/internal/storage"
)

// LoanInput — данные для выдачи книги.
type LoanInput struct {
	BookID   int `json:"bookId"`
	ReaderID int `json:"readerId"`
}

// LoanService реализует выдачу и возврат книг.
type LoanService struct {
	store *storage.Memory

	// now подменяется в тестах, чтобы управлять текущим временем.
	now func() time.Time
}

// NewLoanService создаёт сервис выдач.
func NewLoanService(store *storage.Memory) *LoanService {
	return &LoanService{store: store, now: time.Now}
}

// GetAll возвращает все выдачи.
func (s *LoanService) GetAll() []models.Loan {
	s.store.RLock()
	defer s.store.RUnlock()

	return s.store.AllLoans()
}

// GetActive возвращает невозвращённые выдачи.
func (s *LoanService) GetActive() []models.Loan {
	s.store.RLock()
	defer s.store.RUnlock()

	result := []models.Loan{}
	for _, loan := range s.store.AllLoans() {
		if !loan.IsReturned {
			result = append(result, loan)
		}
	}
	return result
}

// GetByID возвращает выдачу по ID.
func (s *LoanService) GetByID(id int) (*models.Loan, error) {
	s.store.RLock()
	defer s.store.RUnlock()

	loan, err := s.store.GetLoan(id)
	if err != nil {
		return nil, loanNotFound()
	}
	return loan, nil
}

// Create выдаёт книгу читателю. Все бизнес-правила проверяются
// под одной блокировкой.
func (s *LoanService) Create(input *LoanInput) (*models.Loan, error) {
	if input.BookID < 1 || input.ReaderID < 1 {
		return nil, apperror.Validation("VALIDATION_ERROR",
			"Поля bookId и readerId обязательны и должны быть положительными")
	}

	s.store.Lock()
	defer s.store.Unlock()

	book, err := s.store.GetBook(input.BookID)
	if err != nil {
		return nil, bookNotFound()
	}

	reader, err := s.store.GetReader(input.ReaderID)
	if err != nil {
		return nil, readerNotFound()
	}
	if !reader.IsActive {
		return nil, apperror.Conflict("READER_INACTIVE", "Читатель неактивен")
	}

	if countActiveLoans(s.store, reader.ID) >= MaxActiveLoansPerReader {
		return nil, apperror.Conflict("LOAN_LIMIT_EXCEEDED",
			"У читателя уже максимальное количество книг на руках")
	}

	if err := takeCopy(book); err != nil {
		return nil, err
	}

	now := s.now().Truncate(time.Second)
	loan := &models.Loan{
		BookID:     book.ID,
		ReaderID:   reader.ID,
		BorrowedAt: now,
		DueDate:    now.AddDate(0, 0, LoanPeriodDays),
	}

	if err := s.store.SaveBook(book); err != nil {
		return nil, err
	}
	s.store.AddLoan(loan)
	return loan, nil
}

// Return оформляет возврат книги; повторный возврат запрещён.
func (s *LoanService) Return(id int) (*models.Loan, error) {
	s.store.Lock()
	defer s.store.Unlock()

	loan, err := s.store.GetLoan(id)
	if err != nil {
		return nil, loanNotFound()
	}

	if loan.IsReturned {
		return nil, apperror.Conflict("LOAN_ALREADY_RETURNED", "Книга по этой выдаче уже возвращена")
	}

	book, err := s.store.GetBook(loan.BookID)
	if err != nil {
		return nil, err
	}

	returnCopy(book)

	returnedAt := s.now().Truncate(time.Second)
	loan.ReturnedAt = &returnedAt
	loan.IsReturned = true

	if err := s.store.SaveBook(book); err != nil {
		return nil, err
	}
	if err := s.store.SaveLoan(loan); err != nil {
		return nil, err
	}
	return loan, nil
}

// takeCopy уменьшает число доступных экземпляров через указатель на книгу.
func takeCopy(book *models.Book) error {
	if book.AvailableCopies == 0 {
		return apperror.Conflict("BOOK_NOT_AVAILABLE", "Нет доступных экземпляров книги")
	}
	book.AvailableCopies--
	return nil
}

func returnCopy(book *models.Book) {
	book.AvailableCopies++
}

// isOverdue сообщает, что выдача активна, а срок возврата прошёл.
func isOverdue(loan models.Loan, now time.Time) bool {
	return !loan.IsReturned && now.After(loan.DueDate)
}

func loanNotFound() error {
	return apperror.NotFound("LOAN_NOT_FOUND", "Выдача не найдена")
}
