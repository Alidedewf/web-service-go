package services

import (
	"errors"
	"testing"
	"time"

	"library-management-api/internal/apperror"
	"library-management-api/internal/models"
	"library-management-api/internal/storage"
)

type library struct {
	books   *BookService
	readers *ReaderService
	loans   *LoanService
	stats   *StatisticsService
}

func newLibrary() library {
	store := storage.NewMemory()
	return library{
		books:   NewBookService(store),
		readers: NewReaderService(store),
		loans:   NewLoanService(store),
		stats:   NewStatisticsService(store),
	}
}

func (l library) addBook(t *testing.T, copies int) *models.Book {
	t.Helper()
	b := &models.Book{Title: "Book", Author: "Author", Year: 2000, TotalCopies: copies}
	if err := l.books.Create(b); err != nil {
		t.Fatalf("create book: %v", err)
	}
	return b
}

func (l library) addReader(t *testing.T, email string) *models.Reader {
	t.Helper()
	r, err := l.readers.Create(&ReaderInput{FirstName: "A", LastName: "B", Email: email, Age: 20})
	if err != nil {
		t.Fatalf("create reader: %v", err)
	}
	return r
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var appErr *apperror.AppError
	if !errors.As(err, &appErr) || appErr.Code != code {
		t.Fatalf("want %s, got %v", code, err)
	}
}

func TestLoanDecreasesCopiesAndFailsWhenNoneLeft(t *testing.T) {
	lib := newLibrary()
	book := lib.addBook(t, 1)
	r1 := lib.addReader(t, "r1@test.kz")
	r2 := lib.addReader(t, "r2@test.kz")

	if _, err := lib.loans.Create(&LoanInput{BookID: book.ID, ReaderID: r1.ID}); err != nil {
		t.Fatalf("first loan: %v", err)
	}
	got, _ := lib.books.GetByID(book.ID)
	if got.AvailableCopies != 0 {
		t.Fatalf("AvailableCopies = %d, want 0", got.AvailableCopies)
	}

	_, err := lib.loans.Create(&LoanInput{BookID: book.ID, ReaderID: r2.ID})
	wantCode(t, err, "BOOK_NOT_AVAILABLE")
}

func TestLoanRejectsUnknownAndInactiveReader(t *testing.T) {
	lib := newLibrary()
	book := lib.addBook(t, 5)

	_, err := lib.loans.Create(&LoanInput{BookID: book.ID, ReaderID: 42})
	wantCode(t, err, "READER_NOT_FOUND")

	inactive := false
	r, _ := lib.readers.Create(&ReaderInput{FirstName: "A", LastName: "B", Email: "x@test.kz", Age: 20, IsActive: &inactive})
	_, err = lib.loans.Create(&LoanInput{BookID: book.ID, ReaderID: r.ID})
	wantCode(t, err, "READER_INACTIVE")
}

func TestLoanLimitPerReader(t *testing.T) {
	lib := newLibrary()
	book := lib.addBook(t, 10)
	reader := lib.addReader(t, "r@test.kz")

	for i := 0; i < MaxActiveLoansPerReader; i++ {
		if _, err := lib.loans.Create(&LoanInput{BookID: book.ID, ReaderID: reader.ID}); err != nil {
			t.Fatalf("loan %d: %v", i+1, err)
		}
	}
	_, err := lib.loans.Create(&LoanInput{BookID: book.ID, ReaderID: reader.ID})
	wantCode(t, err, "LOAN_LIMIT_EXCEEDED")
}

func TestReturnRestoresCopyAndCannotRepeat(t *testing.T) {
	lib := newLibrary()
	book := lib.addBook(t, 1)
	reader := lib.addReader(t, "r@test.kz")
	loan, _ := lib.loans.Create(&LoanInput{BookID: book.ID, ReaderID: reader.ID})

	returned, err := lib.loans.Return(loan.ID)
	if err != nil {
		t.Fatalf("return: %v", err)
	}
	if !returned.IsReturned || returned.ReturnedAt == nil {
		t.Errorf("loan not marked as returned: %+v", returned)
	}
	got, _ := lib.books.GetByID(book.ID)
	if got.AvailableCopies != 1 {
		t.Errorf("AvailableCopies = %d, want 1", got.AvailableCopies)
	}

	_, err = lib.loans.Return(loan.ID)
	wantCode(t, err, "LOAN_ALREADY_RETURNED")
}

func TestCannotDeleteBookOrReaderWithActiveLoan(t *testing.T) {
	lib := newLibrary()
	book := lib.addBook(t, 1)
	reader := lib.addReader(t, "r@test.kz")
	_, _ = lib.loans.Create(&LoanInput{BookID: book.ID, ReaderID: reader.ID})

	wantCode(t, lib.books.Delete(book.ID), "BOOK_HAS_ACTIVE_LOANS")
	wantCode(t, lib.readers.Delete(reader.ID), "READER_HAS_ACTIVE_LOANS")
}

func TestStatistics(t *testing.T) {
	lib := newLibrary()

	march := time.Date(2026, time.March, 10, 12, 0, 0, 0, time.UTC)
	lib.loans.now = func() time.Time { return march }

	popular := lib.addBook(t, 3)
	other := lib.addBook(t, 1)
	reader := lib.addReader(t, "r@test.kz")

	l1, _ := lib.loans.Create(&LoanInput{BookID: popular.ID, ReaderID: reader.ID})
	_, _ = lib.loans.Create(&LoanInput{BookID: popular.ID, ReaderID: reader.ID})
	_, _ = lib.loans.Create(&LoanInput{BookID: other.ID, ReaderID: reader.ID})
	_, _ = lib.loans.Return(l1.ID)

	lib.stats.now = func() time.Time { return time.Date(2026, time.May, 1, 0, 0, 0, 0, time.UTC) }
	s := lib.stats.Get()

	if s.TotalBooks != 2 || s.TotalCopies != 4 || s.AvailableCopies != 2 {
		t.Errorf("books: %+v", s)
	}
	if s.AvailabilityPercent != 50 {
		t.Errorf("AvailabilityPercent = %v, want 50", s.AvailabilityPercent)
	}
	if s.ActiveLoans != 2 || s.OverdueLoans != 2 {
		t.Errorf("ActiveLoans = %d, OverdueLoans = %d, want 2 and 2", s.ActiveLoans, s.OverdueLoans)
	}
	if s.LoansByMonth[time.March-1] != 3 {
		t.Errorf("LoansByMonth = %v, want 3 in March", s.LoansByMonth)
	}
	if len(s.TopBooks) != 2 || s.TopBooks[0].BookID != popular.ID || s.TopBooks[0].LoanCount != 2 {
		t.Errorf("TopBooks = %+v", s.TopBooks)
	}
}
