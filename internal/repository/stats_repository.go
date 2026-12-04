package repository

import (
	"context"
	"time"
)

// StatsRepository — агрегирующие запросы для статистики.
type StatsRepository struct {
	q DBTX
}

// BookTotals — сводка по фонду.
type BookTotals struct {
	Titles          int
	TotalCopies     int
	AvailableCopies int
}

// LoanTotals — сводка по выдачам.
type LoanTotals struct {
	Active  int
	Overdue int
}

// TopBookRow — строка рейтинга книг.
type TopBookRow struct {
	BookID    int
	Title     string
	Author    string
	LoanCount int
}

// BookTotals считает книги и экземпляры.
func (r *StatsRepository) BookTotals(ctx context.Context) (BookTotals, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	var t BookTotals
	err := r.q.QueryRowContext(ctx,
		`SELECT COUNT(*), COALESCE(SUM(total_copies), 0), COALESCE(SUM(available_copies), 0) FROM books`,
	).Scan(&t.Titles, &t.TotalCopies, &t.AvailableCopies)
	return t, translate(err)
}

// ReaderCount считает читателей.
func (r *StatsRepository) ReaderCount(ctx context.Context) (int, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	var n int
	err := r.q.QueryRowContext(ctx, `SELECT COUNT(*) FROM readers`).Scan(&n)
	return n, translate(err)
}

// LoanTotals считает активные и просроченные (на момент now) выдачи.
func (r *StatsRepository) LoanTotals(ctx context.Context, now time.Time) (LoanTotals, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	var t LoanTotals
	err := r.q.QueryRowContext(ctx,
		`SELECT COUNT(*) FILTER (WHERE NOT is_returned),
		        COUNT(*) FILTER (WHERE NOT is_returned AND due_date < $1)
		 FROM loans`, now,
	).Scan(&t.Active, &t.Overdue)
	return t, translate(err)
}

// TopBooks возвращает limit книг с наибольшим числом выдач.
func (r *StatsRepository) TopBooks(ctx context.Context, limit int) ([]TopBookRow, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	rows, err := r.q.QueryContext(ctx,
		`SELECT b.id, b.title, b.author, COUNT(*) AS loan_count
		 FROM loans l JOIN books b ON b.id = l.book_id
		 GROUP BY b.id, b.title, b.author
		 ORDER BY loan_count DESC, b.id
		 LIMIT $1`, limit)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()

	result := []TopBookRow{}
	for rows.Next() {
		var row TopBookRow
		if err := rows.Scan(&row.BookID, &row.Title, &row.Author, &row.LoanCount); err != nil {
			return nil, translate(err)
		}
		result = append(result, row)
	}
	return result, translate(rows.Err())
}

// LoansByMonth возвращает число выдач за год year по месяцам:
// индекс 0 — январь, 11 — декабрь.
func (r *StatsRepository) LoansByMonth(ctx context.Context, year int, loc *time.Location) ([12]int, error) {
	var months [12]int
	from := time.Date(year, time.January, 1, 0, 0, 0, 0, loc)
	to := from.AddDate(1, 0, 0)

	ctx, cancel := withTimeout(ctx)
	defer cancel()

	// Месяц считается в часовом поясе приложения, а не в UTC.
	rows, err := r.q.QueryContext(ctx,
		`SELECT borrowed_at FROM loans WHERE borrowed_at >= $1 AND borrowed_at < $2`, from, to)
	if err != nil {
		return months, translate(err)
	}
	defer rows.Close()

	for rows.Next() {
		var borrowedAt time.Time
		if err := rows.Scan(&borrowedAt); err != nil {
			return months, translate(err)
		}
		months[borrowedAt.In(loc).Month()-1]++
	}
	return months, translate(rows.Err())
}
