package services

import (
	"context"
	"errors"
	"testing"

	"library-management-api/internal/apperror"
	"library-management-api/internal/models"
)

func TestValidateBook(t *testing.T) {
	cases := []struct {
		name  string
		book  models.Book
		valid bool
	}{
		{"valid", models.Book{Title: "T", Author: "A", Year: 2000, TotalCopies: 1}, true},
		{"empty title", models.Book{Author: "A", Year: 2000, TotalCopies: 1}, false},
		{"empty author", models.Book{Title: "T", Year: 2000, TotalCopies: 1}, false},
		{"future year", models.Book{Title: "T", Author: "A", Year: 3000, TotalCopies: 1}, false},
		{"zero copies", models.Book{Title: "T", Author: "A", Year: 2000}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateBook(&tc.book); (err == nil) != tc.valid {
				t.Errorf("validateBook() = %v, valid = %v", err, tc.valid)
			}
		})
	}
}

// Валидация регистрации выполняется до обращения к базе, поэтому
// хранилище здесь не нужно.
func TestRegisterValidation(t *testing.T) {
	svc := &AuthService{}
	cases := []RegisterInput{
		{Username: "ab", Email: "a@b.kz", Password: "password1"},
		{Username: "alice", Email: "not-an-email", Password: "password1"},
		{Username: "alice", Email: "a@b.kz", Password: "short"},
	}
	for _, in := range cases {
		_, err := svc.Register(context.Background(), &in)
		var appErr *apperror.AppError
		if !errors.As(err, &appErr) || appErr.Kind != apperror.KindValidation {
			t.Errorf("Register(%+v) = %v, want validation error", in, err)
		}
	}
}

func TestPercent(t *testing.T) {
	if got := percent(2, 3); got != 66.67 {
		t.Errorf("percent(2, 3) = %v, want 66.67", got)
	}
	if got := percent(0, 0); got != 0 {
		t.Errorf("percent(0, 0) = %v, want 0", got)
	}
}
