package services

import (
	"errors"
	"testing"

	"library-management-api/internal/apperror"
	"library-management-api/internal/storage"
)

func TestReaderEmailMustBeUnique(t *testing.T) {
	svc := NewReaderService(storage.NewMemory())

	first := &ReaderInput{FirstName: "Иван", LastName: "Петров", Email: "ivan@example.com", Age: 20}
	if _, err := svc.Create(first); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	dup := &ReaderInput{FirstName: "Пётр", LastName: "Иванов", Email: "  IVAN@example.com ", Age: 30}
	_, err := svc.Create(dup)

	var appErr *apperror.AppError
	if !errors.As(err, &appErr) || appErr.Code != "EMAIL_ALREADY_EXISTS" {
		t.Fatalf("want EMAIL_ALREADY_EXISTS, got %v", err)
	}
}

func TestReaderIsActiveByDefault(t *testing.T) {
	svc := NewReaderService(storage.NewMemory())

	reader, err := svc.Create(&ReaderInput{FirstName: "A", LastName: "B", Email: "a@b.kz", Age: 18})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !reader.IsActive {
		t.Error("IsActive = false, want true when field is omitted")
	}

	inactive := false
	reader, err = svc.Create(&ReaderInput{FirstName: "C", LastName: "D", Email: "c@d.kz", Age: 18, IsActive: &inactive})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if reader.IsActive {
		t.Error("IsActive = true, want false when explicitly set")
	}
}
