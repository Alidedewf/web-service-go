package services

// Интеграционные тесты с настоящим PostgreSQL. Запускаются, только если задана
// переменная TEST_DATABASE_URL, например:
//
//	TEST_DATABASE_URL=postgres://library:library@localhost:5432/library?sslmode=disable
//
// Каждый тест работает в собственной временной схеме, которая удаляется
// после теста, поэтому данные основной базы не затрагиваются.

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"library-management-api/internal/apperror"
	"library-management-api/internal/auth"
	"library-management-api/internal/database"
	"library-management-api/internal/models"
	"library-management-api/internal/repository"
)

type testLibrary struct {
	db      *sql.DB
	url     string
	store   *repository.Store
	books   *BookService
	readers *ReaderService
	loans   *LoanService
	stats   *StatisticsService
	auth    *AuthService
}

func newTestLibrary(t *testing.T) *testLibrary {
	t.Helper()
	baseURL := os.Getenv("TEST_DATABASE_URL")
	if baseURL == "" {
		t.Skip("TEST_DATABASE_URL не задан — интеграционный тест пропущен")
	}
	ctx := context.Background()

	admin, err := database.Open(baseURL)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { admin.Close() })

	buf := make([]byte, 6)
	_, _ = rand.Read(buf)
	schema := "test_" + hex.EncodeToString(buf)
	if _, err := admin.ExecContext(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() { admin.ExecContext(context.Background(), `DROP SCHEMA `+schema+` CASCADE`) })

	u, err := url.Parse(baseURL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()

	db, err := database.Open(u.String())
	if err != nil {
		t.Fatalf("open schema: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	store := repository.NewStore(db)
	return &testLibrary{
		db:      db,
		url:     u.String(),
		store:   store,
		books:   NewBookService(store),
		readers: NewReaderService(store),
		loans:   NewLoanService(store),
		stats:   NewStatisticsService(store),
		auth:    NewAuthService(store, auth.NewTokenManager("integration-secret-integration-secret", time.Hour)),
	}
}

func (l *testLibrary) addBook(t *testing.T, title string, copies int) *models.Book {
	t.Helper()
	b := &models.Book{Title: title, Author: "Author", Year: 2000, Genre: "IT", TotalCopies: copies}
	if err := l.books.Create(context.Background(), b); err != nil {
		t.Fatalf("create book: %v", err)
	}
	return b
}

func (l *testLibrary) addReader(t *testing.T, email string, active bool) *models.Reader {
	t.Helper()
	r, err := l.readers.Create(context.Background(),
		&ReaderInput{FirstName: "Test", LastName: "Reader", Email: email, Age: 20, IsActive: &active})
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

func TestIntegrationBookCRUDPersists(t *testing.T) {
	lib := newTestLibrary(t)
	ctx := context.Background()
	book := lib.addBook(t, "Go in Action", 2)

	// Новый пул соединений — как после перезапуска приложения.
	db2, err := database.Open(lib.url)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer db2.Close()
	got, err := NewBookService(repository.NewStore(db2)).GetByID(ctx, book.ID)
	if err != nil || got.Title != "Go in Action" || got.AvailableCopies != 2 {
		t.Fatalf("after reopen: %+v, %v", got, err)
	}

	updated, err := lib.books.Update(ctx, book.ID, &models.Book{Title: "Go in Action 2", Author: "Author", Year: 2001, TotalCopies: 5})
	if err != nil || updated.TotalCopies != 5 || updated.AvailableCopies != 5 {
		t.Fatalf("update: %+v, %v", updated, err)
	}
	if err := lib.books.Delete(ctx, book.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	_, err = lib.books.GetByID(ctx, book.ID)
	wantCode(t, err, "BOOK_NOT_FOUND")
}

func TestIntegrationReaderEmailUnique(t *testing.T) {
	lib := newTestLibrary(t)
	lib.addReader(t, "ivan@example.com", true)

	_, err := lib.readers.Create(context.Background(),
		&ReaderInput{FirstName: "Other", LastName: "Person", Email: " IVAN@Example.com ", Age: 30})
	wantCode(t, err, "EMAIL_ALREADY_EXISTS")
}

// Ошибка внутри транзакции выдачи: ни количество экземпляров, ни таблица
// loans не должны измениться (ROLLBACK).
func TestIntegrationLoanRollbackOnError(t *testing.T) {
	lib := newTestLibrary(t)
	ctx := context.Background()
	book := lib.addBook(t, "Rollback", 3)
	inactive := lib.addReader(t, "inactive@example.com", false)

	_, err := lib.loans.Create(ctx, &LoanInput{BookID: book.ID, ReaderID: inactive.ID})
	wantCode(t, err, "READER_INACTIVE")

	_, err = lib.loans.Create(ctx, &LoanInput{BookID: book.ID, ReaderID: 999999})
	wantCode(t, err, "READER_NOT_FOUND")

	got, _ := lib.books.GetByID(ctx, book.ID)
	if got.AvailableCopies != 3 {
		t.Errorf("AvailableCopies = %d, want 3 (rollback)", got.AvailableCopies)
	}
	loans, _ := lib.loans.GetAll(ctx)
	if len(loans) != 0 {
		t.Errorf("loans = %d, want 0 (rollback)", len(loans))
	}
}

// Десять одновременных выдач последнего экземпляра: успешной должна быть
// ровно одна, остальные — BOOK_NOT_AVAILABLE.
func TestIntegrationConcurrentLastCopy(t *testing.T) {
	lib := newTestLibrary(t)
	ctx := context.Background()
	book := lib.addBook(t, "Last copy", 1)

	const n = 10
	readers := make([]*models.Reader, n)
	for i := range readers {
		readers[i] = lib.addReader(t, "r"+string(rune('a'+i))+"@example.com", true)
	}

	var wg sync.WaitGroup
	results := make(chan error, n)
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(readerID int) {
			defer wg.Done()
			<-start
			_, err := lib.loans.Create(ctx, &LoanInput{BookID: book.ID, ReaderID: readerID})
			results <- err
		}(readers[i].ID)
	}
	close(start)
	wg.Wait()
	close(results)

	success := 0
	for err := range results {
		switch {
		case err == nil:
			success++
		default:
			wantCode(t, err, "BOOK_NOT_AVAILABLE")
		}
	}
	if success != 1 {
		t.Fatalf("successful loans = %d, want exactly 1", success)
	}
	got, _ := lib.books.GetByID(ctx, book.ID)
	if got.AvailableCopies != 0 {
		t.Errorf("AvailableCopies = %d, want 0", got.AvailableCopies)
	}
}

func TestIntegrationLoanRules(t *testing.T) {
	lib := newTestLibrary(t)
	ctx := context.Background()
	book := lib.addBook(t, "Popular", 10)
	reader := lib.addReader(t, "reader@example.com", true)

	var first *models.Loan
	for i := 0; i < MaxActiveLoansPerReader; i++ {
		loan, err := lib.loans.Create(ctx, &LoanInput{BookID: book.ID, ReaderID: reader.ID})
		if err != nil {
			t.Fatalf("loan %d: %v", i+1, err)
		}
		if first == nil {
			first = loan
		}
	}
	_, err := lib.loans.Create(ctx, &LoanInput{BookID: book.ID, ReaderID: reader.ID})
	wantCode(t, err, "LOAN_LIMIT_EXCEEDED")

	wantCode(t, lib.books.Delete(ctx, book.ID), "BOOK_HAS_ACTIVE_LOANS")
	wantCode(t, lib.readers.Delete(ctx, reader.ID), "READER_HAS_ACTIVE_LOANS")

	returned, err := lib.loans.Return(ctx, first.ID)
	if err != nil || !returned.IsReturned || returned.ReturnedAt == nil {
		t.Fatalf("return: %+v, %v", returned, err)
	}
	_, err = lib.loans.Return(ctx, first.ID)
	wantCode(t, err, "LOAN_ALREADY_RETURNED")

	got, _ := lib.books.GetByID(ctx, book.ID)
	if got.AvailableCopies != 10-MaxActiveLoansPerReader+1 {
		t.Errorf("AvailableCopies = %d, want %d", got.AvailableCopies, 10-MaxActiveLoansPerReader+1)
	}
}

func TestIntegrationSearchIsSafeFromSQLInjection(t *testing.T) {
	lib := newTestLibrary(t)
	ctx := context.Background()
	lib.addBook(t, "Clean Code", 1)
	lib.addBook(t, "100% Go", 1)

	for _, attack := range []string{
		"' OR '1'='1",
		"'; DROP TABLE books; --",
		"%",
	} {
		books, err := lib.books.Search(ctx, models.BookFilter{Title: attack})
		if err != nil {
			t.Fatalf("search %q: %v", attack, err)
		}
		if attack == "%" {
			if len(books) != 1 || books[0].Title != "100% Go" {
				t.Errorf("search %%: got %+v, want only the title containing %%", books)
			}
			continue
		}
		if len(books) != 0 {
			t.Errorf("search %q returned %d books, want 0", attack, len(books))
		}
	}
	all, err := lib.books.GetAll(ctx)
	if err != nil || len(all) != 2 {
		t.Fatalf("table damaged: %d books, %v", len(all), err)
	}
}

func TestIntegrationStatistics(t *testing.T) {
	lib := newTestLibrary(t)
	ctx := context.Background()
	march := time.Date(2026, time.March, 10, 12, 0, 0, 0, time.UTC)
	lib.loans.now = func() time.Time { return march }

	popular := lib.addBook(t, "Popular", 3)
	other := lib.addBook(t, "Other", 1)
	reader := lib.addReader(t, "stats@example.com", true)

	l1, _ := lib.loans.Create(ctx, &LoanInput{BookID: popular.ID, ReaderID: reader.ID})
	_, _ = lib.loans.Create(ctx, &LoanInput{BookID: popular.ID, ReaderID: reader.ID})
	_, _ = lib.loans.Create(ctx, &LoanInput{BookID: other.ID, ReaderID: reader.ID})
	_, _ = lib.loans.Return(ctx, l1.ID)

	lib.stats.now = func() time.Time { return time.Date(2026, time.May, 1, 0, 0, 0, 0, time.UTC) }
	s, err := lib.stats.Get(ctx)
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if s.TotalBooks != 2 || s.TotalCopies != 4 || s.AvailableCopies != 2 || s.AvailabilityPercent != 50 {
		t.Errorf("books: %+v", s)
	}
	if s.TotalReaders != 1 || s.ActiveLoans != 2 || s.OverdueLoans != 2 {
		t.Errorf("readers/loans: %+v", s)
	}
	if s.LoansByMonth[time.March-1] != 3 {
		t.Errorf("LoansByMonth = %v, want 3 in March", s.LoansByMonth)
	}
	if len(s.TopBooks) != 2 || s.TopBooks[0].BookID != popular.ID || s.TopBooks[0].LoanCount != 2 {
		t.Errorf("TopBooks = %+v", s.TopBooks)
	}
}

func TestIntegrationRegisterAndLogin(t *testing.T) {
	lib := newTestLibrary(t)
	ctx := context.Background()

	user, err := lib.auth.Register(ctx, &RegisterInput{Username: "alice", Email: "Alice@Example.com", Password: "s3cret-pass"})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if user.Role != models.RoleUser {
		t.Errorf("role = %s, want USER", user.Role)
	}

	var hash string
	if err := lib.db.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id = $1`, user.ID).Scan(&hash); err != nil {
		t.Fatalf("read hash: %v", err)
	}
	if hash == "s3cret-pass" || len(hash) < 50 || hash[:4] != "$2a$" {
		t.Errorf("password is not stored as a bcrypt hash: %q", hash)
	}

	_, err = lib.auth.Register(ctx, &RegisterInput{Username: "alice2", Email: "alice@example.com", Password: "another-pass"})
	wantCode(t, err, "EMAIL_ALREADY_EXISTS")

	res, err := lib.auth.Login(ctx, &LoginInput{Email: "alice@example.com", Password: "s3cret-pass"})
	if err != nil || res.Token == "" {
		t.Fatalf("login: %+v, %v", res, err)
	}
	_, err = lib.auth.Login(ctx, &LoginInput{Email: "alice@example.com", Password: "wrong-pass"})
	wantCode(t, err, "INVALID_CREDENTIALS")
}
