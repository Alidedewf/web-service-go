package repository

import (
	"context"
	"database/sql"
	"time"

	"library-management-api/internal/models"
)

// LoanRepository — SQL-запросы к таблице loans.
type LoanRepository struct {
	q DBTX
}

const loanColumns = `id, book_id, reader_id, borrowed_at, due_date, returned_at, is_returned`

// scanLoan читает выдачу; NULL в returned_at становится nil.
func scanLoan(row rowScanner) (*models.Loan, error) {
	var l models.Loan
	var returnedAt sql.NullTime
	err := row.Scan(&l.ID, &l.BookID, &l.ReaderID, &l.BorrowedAt, &l.DueDate, &returnedAt, &l.IsReturned)
	if err != nil {
		return nil, translate(err)
	}
	if returnedAt.Valid {
		l.ReturnedAt = &returnedAt.Time
	}
	return &l, nil
}

// List возвращает все выдачи.
func (r *LoanRepository) List(ctx context.Context) ([]models.Loan, error) {
	return r.query(ctx, `SELECT `+loanColumns+` FROM loans ORDER BY id`)
}

// ListActive возвращает невозвращённые выдачи.
func (r *LoanRepository) ListActive(ctx context.Context) ([]models.Loan, error) {
	return r.query(ctx, `SELECT `+loanColumns+` FROM loans WHERE NOT is_returned ORDER BY id`)
}

// ListByReader возвращает историю выдач читателя.
func (r *LoanRepository) ListByReader(ctx context.Context, readerID int) ([]models.Loan, error) {
	return r.query(ctx, `SELECT `+loanColumns+` FROM loans WHERE reader_id = $1 ORDER BY id`, readerID)
}

// Get возвращает выдачу по ID.
func (r *LoanRepository) Get(ctx context.Context, id int) (*models.Loan, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	return scanLoan(r.q.QueryRowContext(ctx, `SELECT `+loanColumns+` FROM loans WHERE id = $1`, id))
}

// GetForUpdate читает выдачу с блокировкой строки.
func (r *LoanRepository) GetForUpdate(ctx context.Context, id int) (*models.Loan, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	return scanLoan(r.q.QueryRowContext(ctx, `SELECT `+loanColumns+` FROM loans WHERE id = $1 FOR UPDATE`, id))
}

// Create добавляет выдачу и записывает присвоенный ID в l.
func (r *LoanRepository) Create(ctx context.Context, l *models.Loan) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	err := r.q.QueryRowContext(ctx,
		`INSERT INTO loans (book_id, reader_id, borrowed_at, due_date, returned_at, is_returned)
		 VALUES ($1, $2, $3, $4, NULL, FALSE) RETURNING id`,
		l.BookID, l.ReaderID, l.BorrowedAt, l.DueDate,
	).Scan(&l.ID)
	return translate(err)
}

// MarkReturned отмечает выдачу возвращённой.
func (r *LoanRepository) MarkReturned(ctx context.Context, id int, at time.Time) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	res, err := r.q.ExecContext(ctx,
		`UPDATE loans SET is_returned = TRUE, returned_at = $1 WHERE id = $2`, at, id)
	return checkAffected(res, err)
}

// CountActiveByReader считает книги на руках у читателя.
func (r *LoanRepository) CountActiveByReader(ctx context.Context, readerID int) (int, error) {
	return r.count(ctx, `SELECT COUNT(*) FROM loans WHERE reader_id = $1 AND NOT is_returned`, readerID)
}

// CountActiveByBook считает невозвращённые экземпляры книги.
func (r *LoanRepository) CountActiveByBook(ctx context.Context, bookID int) (int, error) {
	return r.count(ctx, `SELECT COUNT(*) FROM loans WHERE book_id = $1 AND NOT is_returned`, bookID)
}

func (r *LoanRepository) count(ctx context.Context, query string, args ...any) (int, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	var n int
	err := r.q.QueryRowContext(ctx, query, args...).Scan(&n)
	return n, translate(err)
}

func (r *LoanRepository) query(ctx context.Context, query string, args ...any) ([]models.Loan, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	rows, err := r.q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()

	loans := []models.Loan{}
	for rows.Next() {
		l, err := scanLoan(rows)
		if err != nil {
			return nil, err
		}
		loans = append(loans, *l)
	}
	return loans, translate(rows.Err())
}
