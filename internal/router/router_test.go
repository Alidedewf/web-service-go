package router

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"library-management-api/internal/handlers"
	"library-management-api/internal/response"
	"library-management-api/internal/services"
	"library-management-api/internal/storage"
)

func newTestServer() http.Handler {
	store := storage.NewMemory()
	return New(Handlers{
		Books:      handlers.NewBookHandler(services.NewBookService(store)),
		Readers:    handlers.NewReaderHandler(services.NewReaderService(store)),
		Loans:      handlers.NewLoanHandler(services.NewLoanService(store)),
		Statistics: handlers.NewStatisticsHandler(services.NewStatisticsService(store)),
	})
}

func do(t *testing.T, h http.Handler, method, path, body string) (*httptest.ResponseRecorder, response.APIResponse) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	var resp response.APIResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("response is not JSON: %v\n%s", err, rec.Body.String())
	}
	return rec, resp
}

func TestCreateAndGetBook(t *testing.T) {
	h := newTestServer()

	rec, resp := do(t, h, http.MethodPost, "/api/books",
		`{"title":"Go","author":"Pike","year":2015,"genre":"IT","totalCopies":2}`)
	if rec.Code != http.StatusCreated || !resp.IsSuccess {
		t.Fatalf("POST: status %d, body %s", rec.Code, rec.Body.String())
	}

	rec, _ = do(t, h, http.MethodGet, "/api/books/1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET: status %d, want 200", rec.Code)
	}
}

func TestCreateBookInvalidJSON(t *testing.T) {
	h := newTestServer()

	rec, resp := do(t, h, http.MethodPost, "/api/books", `{"title": "Go",`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
	if resp.IsSuccess || resp.ErrorCode == nil || *resp.ErrorCode != "INVALID_JSON" {
		t.Errorf("unexpected body: %s", rec.Body.String())
	}
}

func TestDuplicateReaderEmailReturns409(t *testing.T) {
	h := newTestServer()
	body := `{"firstName":"Иван","lastName":"Петров","email":"ivan@example.com","age":20}`

	if rec, _ := do(t, h, http.MethodPost, "/api/readers", body); rec.Code != http.StatusCreated {
		t.Fatalf("first POST: status %d, want 201", rec.Code)
	}
	rec, resp := do(t, h, http.MethodPost, "/api/readers", body)
	if rec.Code != http.StatusConflict || resp.ErrorCode == nil || *resp.ErrorCode != "EMAIL_ALREADY_EXISTS" {
		t.Errorf("second POST: status %d, body %s", rec.Code, rec.Body.String())
	}
}

func TestLoanAndReturnFlow(t *testing.T) {
	h := newTestServer()
	do(t, h, http.MethodPost, "/api/books", `{"title":"Go","author":"Pike","year":2015,"totalCopies":1}`)
	do(t, h, http.MethodPost, "/api/readers", `{"firstName":"A","lastName":"B","email":"a@b.kz","age":20}`)

	steps := []struct {
		method, path, body string
		want               int
	}{
		{http.MethodPost, "/api/loans", `{"bookId":1,"readerId":1}`, http.StatusCreated},
		{http.MethodPost, "/api/loans", `{"bookId":1,"readerId":1}`, http.StatusConflict},
		{http.MethodPost, "/api/loans", `{"bookId":1,"readerId":99}`, http.StatusNotFound},
		{http.MethodPut, "/api/loans/1/return", "", http.StatusOK},
		{http.MethodPut, "/api/loans/1/return", "", http.StatusConflict},
		{http.MethodGet, "/api/readers/1/loans", "", http.StatusOK},
		{http.MethodGet, "/api/statistics", "", http.StatusOK},
	}
	for _, s := range steps {
		if rec, _ := do(t, h, s.method, s.path, s.body); rec.Code != s.want {
			t.Errorf("%s %s: status %d, want %d, body %s", s.method, s.path, rec.Code, s.want, rec.Body.String())
		}
	}
}

func TestUnknownRouteAndMethod(t *testing.T) {
	h := newTestServer()

	if rec, _ := do(t, h, http.MethodGet, "/api/unknown", ""); rec.Code != http.StatusNotFound {
		t.Errorf("unknown route: status %d, want 404", rec.Code)
	}
	if rec, _ := do(t, h, http.MethodPatch, "/api/books/1", ""); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("PATCH: status %d, want 405", rec.Code)
	}
}
