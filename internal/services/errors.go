package services

import (
	"errors"

	"library-management-api/internal/apperror"
	"library-management-api/internal/repository"
)

func bookNotFound() error {
	return apperror.NotFound("BOOK_NOT_FOUND", "Книга не найдена")
}

func readerNotFound() error {
	return apperror.NotFound("READER_NOT_FOUND", "Читатель не найден")
}

func loanNotFound() error {
	return apperror.NotFound("LOAN_NOT_FOUND", "Выдача не найдена")
}

// notFoundAs заменяет repository.ErrNotFound ошибкой replacement.
func notFoundAs(err error, replacement func() error) error {
	if errors.Is(err, repository.ErrNotFound) {
		return replacement()
	}
	return err
}

// isDuplicate сообщает, нарушено ли UNIQUE-ограничение с именем constraint.
func isDuplicate(err error, constraint string) bool {
	var dup *repository.DuplicateError
	return errors.As(err, &dup) && dup.Constraint == constraint
}
