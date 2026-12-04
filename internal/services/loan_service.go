package services

import (
	"context"
	"time"

	"library-management-api/internal/apperror"
	"library-management-api/internal/models"
	"library-management-api/internal/repository"
)

// LoanInput — данные для выдачи книги.
type LoanInput struct {
	BookID   int `json:"bookId"`
	ReaderID int `json:"readerId"`
}

// LoanService реализует выдачу и возврат книг.
type LoanService struct {
	store *repository.Store
	now   func() time.Time
}

// NewLoanService создаёт сервис выдач.
func NewLoanService(store *repository.Store) *LoanService {
	return &LoanService{store: store, now: time.Now}
}

// GetAll возвращает все выдачи.
func (s *LoanService) GetAll(ctx context.Context) ([]models.Loan, error) {
	return s.store.Loans.List(ctx)
}

// GetActive возвращает невозвращённые выдачи.
func (s *LoanService) GetActive(ctx context.Context) ([]models.Loan, error) {
	return s.store.Loans.ListActive(ctx)
}

// GetByID возвращает выдачу по ID.
func (s *LoanService) GetByID(ctx context.Context, id int) (*models.Loan, error) {
	loan, err := s.store.Loans.Get(ctx, id)
	if err != nil {
		return nil, notFoundAs(err, loanNotFound)
	}
	return loan, nil
}

// Create выдаёт книгу читателю. Проверки и изменения выполняются в одной
// транзакции с блокировкой строк книги и читателя.
func (s *LoanService) Create(ctx context.Context, input *LoanInput) (*models.Loan, error) {
	if input.BookID < 1 || input.ReaderID < 1 {
		return nil, apperror.Validation("VALIDATION_ERROR",
			"Поля bookId и readerId обязательны и должны быть положительными")
	}

	var loan *models.Loan
	err := s.store.WithTx(ctx, nil, func(tx *repository.Store) error {
		book, err := tx.Books.GetForUpdate(ctx, input.BookID)
		if err != nil {
			return notFoundAs(err, bookNotFound)
		}

		reader, err := tx.Readers.GetForUpdate(ctx, input.ReaderID)
		if err != nil {
			return notFoundAs(err, readerNotFound)
		}
		if !reader.IsActive {
			return apperror.Conflict("READER_INACTIVE", "Читатель неактивен")
		}

		active, err := tx.Loans.CountActiveByReader(ctx, reader.ID)
		if err != nil {
			return err
		}
		if active >= MaxActiveLoansPerReader {
			return apperror.Conflict("LOAN_LIMIT_EXCEEDED",
				"У читателя уже максимальное количество книг на руках")
		}

		if err := takeCopy(book); err != nil {
			return err
		}
		if err := tx.Books.Update(ctx, book); err != nil {
			return err
		}

		now := s.now().Truncate(time.Second)
		loan = &models.Loan{
			BookID:     book.ID,
			ReaderID:   reader.ID,
			BorrowedAt: now,
			DueDate:    now.AddDate(0, 0, LoanPeriodDays),
		}
		return tx.Loans.Create(ctx, loan)
	})
	if err != nil {
		return nil, err
	}
	return loan, nil
}

// Return оформляет возврат книги в одной транзакции; повторный возврат запрещён.
func (s *LoanService) Return(ctx context.Context, id int) (*models.Loan, error) {
	var loan *models.Loan
	err := s.store.WithTx(ctx, nil, func(tx *repository.Store) error {
		var err error
		loan, err = tx.Loans.GetForUpdate(ctx, id)
		if err != nil {
			return notFoundAs(err, loanNotFound)
		}
		if loan.IsReturned {
			return apperror.Conflict("LOAN_ALREADY_RETURNED", "Книга по этой выдаче уже возвращена")
		}

		book, err := tx.Books.GetForUpdate(ctx, loan.BookID)
		if err != nil {
			return err
		}
		returnCopy(book)
		if err := tx.Books.Update(ctx, book); err != nil {
			return err
		}

		returnedAt := s.now().Truncate(time.Second)
		if err := tx.Loans.MarkReturned(ctx, loan.ID, returnedAt); err != nil {
			return err
		}
		loan.ReturnedAt = &returnedAt
		loan.IsReturned = true
		return nil
	})
	if err != nil {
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

// returnCopy возвращает экземпляр в фонд.
func returnCopy(book *models.Book) {
	book.AvailableCopies++
}
