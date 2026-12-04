package repository

import (
	"context"
	"strconv"
	"strings"

	"library-management-api/internal/models"
)

// BookRepository — SQL-запросы к таблице books.
type BookRepository struct {
	q DBTX
}

const bookColumns = `id, title, author, year, genre, total_copies, available_copies`

func scanBook(row rowScanner) (*models.Book, error) {
	var b models.Book
	err := row.Scan(&b.ID, &b.Title, &b.Author, &b.Year, &b.Genre, &b.TotalCopies, &b.AvailableCopies)
	if err != nil {
		return nil, translate(err)
	}
	return &b, nil
}

// List возвращает все книги по возрастанию ID.
func (r *BookRepository) List(ctx context.Context) ([]models.Book, error) {
	return r.query(ctx, `SELECT `+bookColumns+` FROM books ORDER BY id`)
}

// Search фильтрует книги. Значения передаются только как параметры запроса.
func (r *BookRepository) Search(ctx context.Context, f models.BookFilter) ([]models.Book, error) {
	var conds []string
	var args []any
	add := func(cond string, arg any) {
		args = append(args, arg)
		conds = append(conds, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}

	if f.Title != "" {
		add(`title ILIKE '%' || ? || '%' ESCAPE '\'`, escapeLike(f.Title))
	}
	if f.Author != "" {
		add(`author ILIKE '%' || ? || '%' ESCAPE '\'`, escapeLike(f.Author))
	}
	if f.Genre != "" {
		add(`lower(genre) = lower(?)`, f.Genre)
	}
	if f.Year != 0 {
		add(`year = ?`, f.Year)
	}

	query := `SELECT ` + bookColumns + ` FROM books`
	if len(conds) > 0 {
		query += ` WHERE ` + strings.Join(conds, ` AND `)
	}
	query += ` ORDER BY id`
	return r.query(ctx, query, args...)
}

// Get возвращает книгу по ID.
func (r *BookRepository) Get(ctx context.Context, id int) (*models.Book, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	return scanBook(r.q.QueryRowContext(ctx, `SELECT `+bookColumns+` FROM books WHERE id = $1`, id))
}

// GetForUpdate читает книгу с блокировкой строки (SELECT … FOR UPDATE).
// Используется внутри транзакции.
func (r *BookRepository) GetForUpdate(ctx context.Context, id int) (*models.Book, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	return scanBook(r.q.QueryRowContext(ctx, `SELECT `+bookColumns+` FROM books WHERE id = $1 FOR UPDATE`, id))
}

// Create добавляет книгу и записывает присвоенный ID в b.
func (r *BookRepository) Create(ctx context.Context, b *models.Book) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	err := r.q.QueryRowContext(ctx,
		`INSERT INTO books (title, author, year, genre, total_copies, available_copies)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		b.Title, b.Author, b.Year, b.Genre, b.TotalCopies, b.AvailableCopies,
	).Scan(&b.ID)
	return translate(err)
}

// Update перезаписывает все поля книги.
func (r *BookRepository) Update(ctx context.Context, b *models.Book) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	res, err := r.q.ExecContext(ctx,
		`UPDATE books SET title = $1, author = $2, year = $3, genre = $4,
		 total_copies = $5, available_copies = $6 WHERE id = $7`,
		b.Title, b.Author, b.Year, b.Genre, b.TotalCopies, b.AvailableCopies, b.ID,
	)
	return checkAffected(res, err)
}

// Delete удаляет книгу.
func (r *BookRepository) Delete(ctx context.Context, id int) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	res, err := r.q.ExecContext(ctx, `DELETE FROM books WHERE id = $1`, id)
	return checkAffected(res, err)
}

func (r *BookRepository) query(ctx context.Context, query string, args ...any) ([]models.Book, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	rows, err := r.q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()

	books := []models.Book{}
	for rows.Next() {
		b, err := scanBook(rows)
		if err != nil {
			return nil, err
		}
		books = append(books, *b)
	}
	return books, translate(rows.Err())
}

// escapeLike экранирует спецсимволы LIKE, чтобы «%» и «_» искались буквально.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
