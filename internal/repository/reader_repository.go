package repository

import (
	"context"

	"library-management-api/internal/models"
)

// ReaderRepository — SQL-запросы к таблице readers.
type ReaderRepository struct {
	q DBTX
}

const readerColumns = `id, first_name, last_name, email, age, is_active`

func scanReader(row rowScanner) (*models.Reader, error) {
	var r models.Reader
	if err := row.Scan(&r.ID, &r.FirstName, &r.LastName, &r.Email, &r.Age, &r.IsActive); err != nil {
		return nil, translate(err)
	}
	return &r, nil
}

// List возвращает читателей; если name не пустой — только тех, у кого
// «имя фамилия» или «фамилия имя» содержит name (без учёта регистра).
func (r *ReaderRepository) List(ctx context.Context, name string) ([]models.Reader, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	query := `SELECT ` + readerColumns + ` FROM readers`
	var args []any
	if name != "" {
		query += ` WHERE (first_name || ' ' || last_name) ILIKE '%' || $1 || '%' ESCAPE '\'
		           OR (last_name || ' ' || first_name) ILIKE '%' || $1 || '%' ESCAPE '\'`
		args = append(args, escapeLike(name))
	}
	query += ` ORDER BY id`

	rows, err := r.q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()

	readers := []models.Reader{}
	for rows.Next() {
		reader, err := scanReader(rows)
		if err != nil {
			return nil, err
		}
		readers = append(readers, *reader)
	}
	return readers, translate(rows.Err())
}

// Get возвращает читателя по ID.
func (r *ReaderRepository) Get(ctx context.Context, id int) (*models.Reader, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	return scanReader(r.q.QueryRowContext(ctx, `SELECT `+readerColumns+` FROM readers WHERE id = $1`, id))
}

// GetForUpdate читает читателя с блокировкой строки до конца транзакции.
func (r *ReaderRepository) GetForUpdate(ctx context.Context, id int) (*models.Reader, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	return scanReader(r.q.QueryRowContext(ctx, `SELECT `+readerColumns+` FROM readers WHERE id = $1 FOR UPDATE`, id))
}

// Create добавляет читателя. Занятый email — *DuplicateError.
func (r *ReaderRepository) Create(ctx context.Context, reader *models.Reader) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	err := r.q.QueryRowContext(ctx,
		`INSERT INTO readers (first_name, last_name, email, age, is_active)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		reader.FirstName, reader.LastName, reader.Email, reader.Age, reader.IsActive,
	).Scan(&reader.ID)
	return translate(err)
}

// Update перезаписывает данные читателя.
func (r *ReaderRepository) Update(ctx context.Context, reader *models.Reader) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	res, err := r.q.ExecContext(ctx,
		`UPDATE readers SET first_name = $1, last_name = $2, email = $3, age = $4, is_active = $5
		 WHERE id = $6`,
		reader.FirstName, reader.LastName, reader.Email, reader.Age, reader.IsActive, reader.ID,
	)
	return checkAffected(res, err)
}

// Delete удаляет читателя.
func (r *ReaderRepository) Delete(ctx context.Context, id int) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	res, err := r.q.ExecContext(ctx, `DELETE FROM readers WHERE id = $1`, id)
	return checkAffected(res, err)
}
