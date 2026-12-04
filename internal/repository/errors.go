package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"net"

	"github.com/jackc/pgx/v5/pgconn"

	"library-management-api/internal/apperror"
)

// ErrNotFound — строка не найдена.
var ErrNotFound = errors.New("not found")

// DuplicateError — нарушено ограничение UNIQUE с именем Constraint.
type DuplicateError struct {
	Constraint string
}

func (e *DuplicateError) Error() string {
	return fmt.Sprintf("duplicate value violates %s", e.Constraint)
}

// Коды ошибок PostgreSQL (SQLSTATE).
const (
	pgUniqueViolation = "23505"
	pgCheckViolation  = "23514"
)

// translate преобразует ошибки драйвера в ошибки приложения.
func translate(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case pgUniqueViolation:
			return &DuplicateError{Constraint: pgErr.ConstraintName}
		case pgCheckViolation:
			return apperror.Conflict("CONSTRAINT_VIOLATION", "Данные нарушают ограничение базы данных")
		}
		return err
	}

	if isUnavailable(err) {
		return apperror.Unavailable("DB_UNAVAILABLE", "База данных временно недоступна")
	}
	return err
}

// isUnavailable сообщает, вызвана ли ошибка недоступностью базы.
func isUnavailable(err error) bool {
	var connErr *pgconn.ConnectError
	var netErr net.Error
	return errors.As(err, &connErr) ||
		errors.As(err, &netErr) ||
		errors.Is(err, driver.ErrBadConn) ||
		errors.Is(err, context.DeadlineExceeded)
}
