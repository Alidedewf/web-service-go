package router

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"library-management-api/internal/auth"
	"library-management-api/internal/database"
	"library-management-api/internal/handlers"
	"library-management-api/internal/models"
	"library-management-api/internal/repository"
	"library-management-api/internal/response"
	"library-management-api/internal/services"
)

const testSecret = "router-test-secret-router-test-secret"

// newTestServer собирает приложение целиком, но с базой по адресу, где
// никто не слушает: тесты проверяют маршрутизацию, JWT и роли, которым
// база не нужна, а обращение к базе даёт 503.
func newTestServer(t *testing.T) (http.Handler, *auth.TokenManager) {
	t.Helper()
	db, err := database.Open("postgres://user:pass@127.0.0.1:1/none?sslmode=disable&connect_timeout=1")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return buildServer(db), auth.NewTokenManager(testSecret, time.Hour)
}

func buildServer(db *sql.DB) http.Handler {
	store := repository.NewStore(db)
	tokens := auth.NewTokenManager(testSecret, time.Hour)
	return New(Handlers{
		Health:     handlers.NewHealthHandler(store),
		Auth:       handlers.NewAuthHandler(services.NewAuthService(store, tokens)),
		Books:      handlers.NewBookHandler(services.NewBookService(store)),
		Readers:    handlers.NewReaderHandler(services.NewReaderService(store)),
		Loans:      handlers.NewLoanHandler(services.NewLoanService(store)),
		Statistics: handlers.NewStatisticsHandler(services.NewStatisticsService(store)),
		Tokens:     tokens,
	})
}

func tokenFor(t *testing.T, m *auth.TokenManager, role string) string {
	t.Helper()
	token, _, err := m.Issue(1, role)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	return token
}

// do отправляет запрос прямо в обработчик и разбирает ответ.
func do(t *testing.T, h http.Handler, method, path, token, body string) (int, response.APIResponse) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	var resp response.APIResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("response is not JSON: %v\n%s", err, rec.Body.String())
	}
	return rec.Code, resp
}

func errorCode(resp response.APIResponse) string {
	if resp.ErrorCode == nil {
		return ""
	}
	return *resp.ErrorCode
}

func TestHealthIsPublic(t *testing.T) {
	h, _ := newTestServer(t)
	if code, resp := do(t, h, http.MethodGet, "/api/health", "", ""); code != http.StatusOK || !resp.IsSuccess {
		t.Errorf("status %d, want 200", code)
	}
}

func TestHealthDBReportsUnavailable(t *testing.T) {
	h, _ := newTestServer(t)
	code, resp := do(t, h, http.MethodGet, "/api/health/db", "", "")
	if code != http.StatusServiceUnavailable || errorCode(resp) != "DB_UNAVAILABLE" {
		t.Errorf("status %d, code %q, want 503 DB_UNAVAILABLE", code, errorCode(resp))
	}
	if resp.ErrorMessage != nil && strings.Contains(*resp.ErrorMessage, "127.0.0.1") {
		t.Errorf("response leaks connection details: %s", *resp.ErrorMessage)
	}
}

func TestProtectedRouteRequiresValidToken(t *testing.T) {
	h, _ := newTestServer(t)

	expiredManager := auth.NewTokenManager(testSecret, -time.Minute)
	expired, _, _ := expiredManager.Issue(1, models.RoleAdmin)

	cases := []struct {
		name, token, wantCode string
	}{
		{"no token", "", "AUTH_REQUIRED"},
		{"garbage token", "abc.def.ghi", "INVALID_TOKEN"},
		{"foreign signature", tokenFor(t, auth.NewTokenManager("other-secret-other-secret-other-secret", time.Hour), models.RoleAdmin), "INVALID_TOKEN"},
		{"expired token", expired, "TOKEN_EXPIRED"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, resp := do(t, h, http.MethodGet, "/api/books", tc.token, "")
			if code != http.StatusUnauthorized || errorCode(resp) != tc.wantCode {
				t.Errorf("status %d, code %q, want 401 %s", code, errorCode(resp), tc.wantCode)
			}
		})
	}
}

func TestUserRoleCannotModify(t *testing.T) {
	h, tokens := newTestServer(t)
	user := tokenFor(t, tokens, models.RoleUser)

	for _, r := range []struct{ method, path string }{
		{http.MethodPost, "/api/books"},
		{http.MethodPut, "/api/books/1"},
		{http.MethodDelete, "/api/books/1"},
		{http.MethodGet, "/api/readers"},
		{http.MethodPost, "/api/loans"},
		{http.MethodGet, "/api/statistics"},
	} {
		code, resp := do(t, h, r.method, r.path, user, `{}`)
		if code != http.StatusForbidden || errorCode(resp) != "FORBIDDEN" {
			t.Errorf("%s %s: status %d, want 403", r.method, r.path, code)
		}
	}
}

func TestAdminInvalidJSONIsRejectedBeforeDatabase(t *testing.T) {
	h, tokens := newTestServer(t)
	admin := tokenFor(t, tokens, models.RoleAdmin)

	code, resp := do(t, h, http.MethodPost, "/api/books", admin, `{"title": "Go",`)
	if code != http.StatusBadRequest || errorCode(resp) != "INVALID_JSON" {
		t.Errorf("status %d, code %q, want 400 INVALID_JSON", code, errorCode(resp))
	}
	code, resp = do(t, h, http.MethodPost, "/api/books", admin, `{"author":"A","year":2000,"totalCopies":1}`)
	if code != http.StatusBadRequest || errorCode(resp) != "VALIDATION_ERROR" {
		t.Errorf("status %d, code %q, want 400 VALIDATION_ERROR", code, errorCode(resp))
	}
}

func TestDatabaseDownReturns503(t *testing.T) {
	h, tokens := newTestServer(t)
	code, resp := do(t, h, http.MethodGet, "/api/books", tokenFor(t, tokens, models.RoleUser), "")
	if code != http.StatusServiceUnavailable || errorCode(resp) != "DB_UNAVAILABLE" {
		t.Errorf("status %d, code %q, want 503 DB_UNAVAILABLE", code, errorCode(resp))
	}
}

func TestUnknownRouteAndMethod(t *testing.T) {
	h, _ := newTestServer(t)
	if code, _ := do(t, h, http.MethodGet, "/api/unknown", "", ""); code != http.StatusNotFound {
		t.Errorf("unknown route: status %d, want 404", code)
	}
	if code, _ := do(t, h, http.MethodPatch, "/api/books/1", "", ""); code != http.StatusMethodNotAllowed {
		t.Errorf("PATCH: status %d, want 405", code)
	}
}
