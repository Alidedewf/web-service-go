package services

import (
	"net/mail"
	"strings"

	"library-management-api/internal/apperror"
	"library-management-api/internal/models"
	"library-management-api/internal/storage"
)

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
	store *storage.Memory
}

// NewReaderService создаёт сервис читателей.
func NewReaderService(store *storage.Memory) *ReaderService {
	return &ReaderService{store: store}
}

// GetAll возвращает всех читателей или только тех, чьё имя содержит name.
func (s *ReaderService) GetAll(name string) []models.Reader {
	s.store.RLock()
	defer s.store.RUnlock()

	name = strings.TrimSpace(name)
	result := []models.Reader{}
	for _, r := range s.store.AllReaders() {
		if name == "" || matchesName(r, name) {
			result = append(result, r)
		}
	}
	return result
}

// GetByID возвращает читателя по ID.
func (s *ReaderService) GetByID(id int) (*models.Reader, error) {
	s.store.RLock()
	defer s.store.RUnlock()

	reader, err := s.store.GetReader(id)
	if err != nil {
		return nil, readerNotFound()
	}
	return reader, nil
}

// Create регистрирует читателя; по умолчанию он активен.
func (s *ReaderService) Create(input *ReaderInput) (*models.Reader, error) {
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

	s.store.Lock()
	defer s.store.Unlock()

	// Проверка и добавление под одной блокировкой, иначе два запроса
	// с одинаковым email могли бы пройти проверку одновременно.
	if emailTaken(s.store, reader.Email, 0) {
		return nil, emailConflict()
	}
	s.store.AddReader(reader)
	return reader, nil
}

// Update меняет данные читателя.
func (s *ReaderService) Update(id int, input *ReaderInput) (*models.Reader, error) {
	normalizeReaderInput(input)
	if err := validateReaderInput(input); err != nil {
		return nil, err
	}

	s.store.Lock()
	defer s.store.Unlock()

	reader, err := s.store.GetReader(id)
	if err != nil {
		return nil, readerNotFound()
	}

	if emailTaken(s.store, input.Email, id) {
		return nil, emailConflict()
	}

	reader.FirstName = input.FirstName
	reader.LastName = input.LastName
	reader.Email = input.Email
	reader.Age = input.Age
	if input.IsActive != nil {
		reader.IsActive = *input.IsActive
	}

	if err := s.store.SaveReader(reader); err != nil {
		return nil, err
	}
	return reader, nil
}

// Delete удаляет читателя, если у него нет книг на руках.
func (s *ReaderService) Delete(id int) error {
	s.store.Lock()
	defer s.store.Unlock()

	if _, err := s.store.GetReader(id); err != nil {
		return readerNotFound()
	}
	if countActiveLoans(s.store, id) > 0 {
		return apperror.Conflict("READER_HAS_ACTIVE_LOANS",
			"Нельзя удалить читателя: у него есть невозвращённые книги")
	}
	return s.store.DeleteReader(id)
}

// Loans возвращает историю выдач читателя.
func (s *ReaderService) Loans(id int) ([]models.Loan, error) {
	s.store.RLock()
	defer s.store.RUnlock()

	if _, err := s.store.GetReader(id); err != nil {
		return nil, readerNotFound()
	}
	result := []models.Loan{}
	for _, loan := range s.store.AllLoans() {
		if loan.ReaderID == id {
			result = append(result, loan)
		}
	}
	return result, nil
}

// normalizeReaderInput убирает пробелы и приводит email к нижнему регистру.
func normalizeReaderInput(in *ReaderInput) {
	in.FirstName = strings.TrimSpace(in.FirstName)
	in.LastName = strings.TrimSpace(in.LastName)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
}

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

func isValidEmail(email string) bool {
	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Address == email
}

func emailTaken(store *storage.Memory, email string, exceptID int) bool {
	for _, r := range store.AllReaders() {
		if r.ID != exceptID && r.Email == email {
			return true
		}
	}
	return false
}

func matchesName(r models.Reader, name string) bool {
	fullName := r.FirstName + " " + r.LastName
	return containsFold(fullName, name) || containsFold(r.LastName+" "+r.FirstName, name)
}

// countActiveLoans вызывается только под блокировкой хранилища.
func countActiveLoans(store *storage.Memory, readerID int) int {
	count := 0
	for _, loan := range store.AllLoans() {
		if loan.ReaderID == readerID && !loan.IsReturned {
			count++
		}
	}
	return count
}

func readerNotFound() error {
	return apperror.NotFound("READER_NOT_FOUND", "Читатель не найден")
}

func emailConflict() error {
	return apperror.Conflict("EMAIL_ALREADY_EXISTS", "Читатель с таким email уже зарегистрирован")
}
