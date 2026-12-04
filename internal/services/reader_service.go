package services

import (
	"context"
	"net/mail"
	"strings"

	"library-management-api/internal/apperror"
	"library-management-api/internal/models"
	"library-management-api/internal/repository"
)

// readersEmailKey — имя UNIQUE-ограничения на readers.email в PostgreSQL.
const readersEmailKey = "readers_email_key"

// ReaderInput — данные читателя от клиента. IsActive — указатель, чтобы
// отличить «поле не передано» (nil) от явного false.
type ReaderInput struct {
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Email     string `json:"email"`
	Age       int    `json:"age"`
	IsActive  *bool  `json:"isActive"`
}

// ReaderService реализует бизнес-логику читателей.
type ReaderService struct {
	store *repository.Store
}

// NewReaderService создаёт сервис читателей.
func NewReaderService(store *repository.Store) *ReaderService {
	return &ReaderService{store: store}
}

// GetAll возвращает всех читателей или только тех, чьё имя содержит name.
func (s *ReaderService) GetAll(ctx context.Context, name string) ([]models.Reader, error) {
	return s.store.Readers.List(ctx, strings.TrimSpace(name))
}

// GetByID возвращает читателя по ID.
func (s *ReaderService) GetByID(ctx context.Context, id int) (*models.Reader, error) {
	reader, err := s.store.Readers.Get(ctx, id)
	if err != nil {
		return nil, notFoundAs(err, readerNotFound)
	}
	return reader, nil
}

// Create регистрирует читателя; по умолчанию он активен.
func (s *ReaderService) Create(ctx context.Context, input *ReaderInput) (*models.Reader, error) {
	normalizeReaderInput(input)
	if err := validateReaderInput(input); err != nil {
		return nil, err
	}

	reader := &models.Reader{
		FirstName: input.FirstName,
		LastName:  input.LastName,
		Email:     input.Email,
		Age:       input.Age,
		IsActive:  true,
	}
	if input.IsActive != nil {
		reader.IsActive = *input.IsActive
	}

	if err := s.store.Readers.Create(ctx, reader); err != nil {
		if isDuplicate(err, readersEmailKey) {
			return nil, emailConflict()
		}
		return nil, err
	}
	return reader, nil
}

// Update меняет данные читателя.
func (s *ReaderService) Update(ctx context.Context, id int, input *ReaderInput) (*models.Reader, error) {
	normalizeReaderInput(input)
	if err := validateReaderInput(input); err != nil {
		return nil, err
	}

	var reader *models.Reader
	err := s.store.WithTx(ctx, nil, func(tx *repository.Store) error {
		var err error
		reader, err = tx.Readers.GetForUpdate(ctx, id)
		if err != nil {
			return notFoundAs(err, readerNotFound)
		}
		reader.FirstName = input.FirstName
		reader.LastName = input.LastName
		reader.Email = input.Email
		reader.Age = input.Age
		if input.IsActive != nil {
			reader.IsActive = *input.IsActive
		}
		return tx.Readers.Update(ctx, reader)
	})
	if isDuplicate(err, readersEmailKey) {
		return nil, emailConflict()
	}
	if err != nil {
		return nil, err
	}
	return reader, nil
}

// Delete удаляет читателя, если у него нет книг на руках.
func (s *ReaderService) Delete(ctx context.Context, id int) error {
	return s.store.WithTx(ctx, nil, func(tx *repository.Store) error {
		if _, err := tx.Readers.GetForUpdate(ctx, id); err != nil {
			return notFoundAs(err, readerNotFound)
		}
		active, err := tx.Loans.CountActiveByReader(ctx, id)
		if err != nil {
			return err
		}
		if active > 0 {
			return apperror.Conflict("READER_HAS_ACTIVE_LOANS",
				"Нельзя удалить читателя: у него есть невозвращённые книги")
		}
		return tx.Readers.Delete(ctx, id)
	})
}

// Loans возвращает историю выдач читателя.
func (s *ReaderService) Loans(ctx context.Context, id int) ([]models.Loan, error) {
	if _, err := s.store.Readers.Get(ctx, id); err != nil {
		return nil, notFoundAs(err, readerNotFound)
	}
	return s.store.Loans.ListByReader(ctx, id)
}

// normalizeReaderInput убирает пробелы и приводит email к нижнему регистру.
func normalizeReaderInput(in *ReaderInput) {
	in.FirstName = strings.TrimSpace(in.FirstName)
	in.LastName = strings.TrimSpace(in.LastName)
	in.Email = normalizeEmail(in.Email)
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// validateReaderInput проверяет обязательные поля и диапазоны.
func validateReaderInput(in *ReaderInput) error {
	switch {
	case in.FirstName == "":
		return apperror.Validation("VALIDATION_ERROR", "Поле firstName обязательно")
	case in.LastName == "":
		return apperror.Validation("VALIDATION_ERROR", "Поле lastName обязательно")
	case !isValidEmail(in.Email):
		return apperror.Validation("VALIDATION_ERROR", "Некорректный email")
	case in.Age < MinReaderAge || in.Age > MaxReaderAge:
		return apperror.Validation("VALIDATION_ERROR", "Некорректный возраст")
	}
	return nil
}

// isValidEmail проверяет формат адреса стандартной библиотекой.
func isValidEmail(email string) bool {
	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Address == email
}

func emailConflict() error {
	return apperror.Conflict("EMAIL_ALREADY_EXISTS", "Читатель с таким email уже зарегистрирован")
}
