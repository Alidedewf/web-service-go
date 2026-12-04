package auth

import (
	"errors"
	"strings"
	"testing"
	"time"
)

const testSecret = "test-secret-test-secret-test-secret-123"

func TestIssueAndParseToken(t *testing.T) {
	m := NewTokenManager(testSecret, time.Hour)

	token, expiresAt, err := m.Issue(42, "ADMIN")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if time.Until(expiresAt) <= 0 {
		t.Errorf("expiresAt %v is not in the future", expiresAt)
	}

	id, err := m.Parse(token)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if id.UserID != 42 || id.Role != "ADMIN" {
		t.Errorf("identity = %+v, want user 42 with role ADMIN", id)
	}
}

func TestExpiredTokenIsRejected(t *testing.T) {
	m := NewTokenManager(testSecret, time.Minute)
	m.now = func() time.Time { return time.Now().Add(-2 * time.Hour) }
	token, _, err := m.Issue(1, "USER")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}

	m.now = time.Now
	if _, err := m.Parse(token); !errors.Is(err, ErrTokenExpired) {
		t.Errorf("err = %v, want ErrTokenExpired", err)
	}
}

func TestTamperedOrForeignTokenIsRejected(t *testing.T) {
	m := NewTokenManager(testSecret, time.Hour)
	token, _, _ := m.Issue(1, "USER")

	other := NewTokenManager("another-secret-another-secret-another", time.Hour)
	foreign, _, _ := other.Issue(1, "ADMIN")

	parts := strings.Split(token, ".")
	tampered := parts[0] + "." + parts[1] + "x." + parts[2]

	// Токен с alg "none" и без подписи.
	noneToken := "eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0.eyJyb2xlIjoiQURNSU4iLCJzdWIiOiIxIiwiZXhwIjo0MTAyNDQ0ODAwfQ."

	for name, tok := range map[string]string{
		"foreign secret": foreign,
		"tampered":       tampered,
		"alg none":       noneToken,
		"garbage":        "not-a-jwt",
	} {
		if _, err := m.Parse(tok); !errors.Is(err, ErrTokenInvalid) {
			t.Errorf("%s: err = %v, want ErrTokenInvalid", name, err)
		}
	}
}
