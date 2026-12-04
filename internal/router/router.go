// Package router регистрирует маршруты API.
package router

import (
	"net/http"

	"library-management-api/internal/auth"
	"library-management-api/internal/handlers"
	"library-management-api/internal/middleware"
	"library-management-api/internal/models"
	"library-management-api/internal/response"
)

// Handlers объединяет обработчики всех ресурсов и менеджер токенов.
type Handlers struct {
	Health     *handlers.HealthHandler
	Auth       *handlers.AuthHandler
	Books      *handlers.BookHandler
	Readers    *handlers.ReaderHandler
	Loans      *handlers.LoanHandler
	Statistics *handlers.StatisticsHandler
	Tokens     *auth.TokenManager
}

// New регистрирует маршруты и оборачивает их в middleware. Шаблоны без
// метода отвечают 405, шаблон "/" — 404.
func New(h Handlers) http.Handler {
	mux := http.NewServeMux()

	authenticated := middleware.Authenticate(h.Tokens)
	access := func(handler http.HandlerFunc, roles ...string) http.Handler {
		return authenticated(middleware.RequireRole(roles...)(handler))
	}
	anyRole := func(handler http.HandlerFunc) http.Handler {
		return access(handler, models.RoleUser, models.RoleAdmin)
	}
	adminOnly := func(handler http.HandlerFunc) http.Handler {
		return access(handler, models.RoleAdmin)
	}

	// Публичные маршруты.
	mux.HandleFunc("GET /api/health", h.Health.Health)
	mux.HandleFunc("GET /api/health/db", h.Health.Database)
	mux.HandleFunc("POST /api/auth/register", h.Auth.Register)
	mux.HandleFunc("POST /api/auth/login", h.Auth.Login)

	mux.Handle("GET /api/auth/me", anyRole(h.Auth.Me))

	// Books.
	mux.Handle("GET /api/books", anyRole(h.Books.GetAll))
	mux.Handle("GET /api/books/search", anyRole(h.Books.Search))
	mux.Handle("GET /api/books/{id}", anyRole(h.Books.GetByID))
	mux.Handle("POST /api/books", adminOnly(h.Books.Create))
	mux.Handle("PUT /api/books/{id}", adminOnly(h.Books.Update))
	mux.Handle("DELETE /api/books/{id}", adminOnly(h.Books.Delete))

	// Readers.
	mux.Handle("GET /api/readers", adminOnly(h.Readers.GetAll))
	mux.Handle("POST /api/readers", adminOnly(h.Readers.Create))
	mux.Handle("GET /api/readers/{id}", adminOnly(h.Readers.GetByID))
	mux.Handle("PUT /api/readers/{id}", adminOnly(h.Readers.Update))
	mux.Handle("DELETE /api/readers/{id}", adminOnly(h.Readers.Delete))
	mux.Handle("GET /api/readers/{id}/loans", adminOnly(h.Readers.Loans))

	// Loans и статистика.
	mux.Handle("GET /api/loans", adminOnly(h.Loans.GetAll))
	mux.Handle("POST /api/loans", adminOnly(h.Loans.Create))
	mux.Handle("GET /api/loans/active", adminOnly(h.Loans.GetActive))
	mux.Handle("GET /api/loans/{id}", adminOnly(h.Loans.GetByID))
	mux.Handle("PUT /api/loans/{id}/return", adminOnly(h.Loans.Return))
	mux.Handle("GET /api/statistics", adminOnly(h.Statistics.Get))

	// 405 для известных путей.
	for path, allowed := range map[string]string{
		"/api/health":             "GET",
		"/api/health/db":          "GET",
		"/api/auth/register":      "POST",
		"/api/auth/login":         "POST",
		"/api/auth/me":            "GET",
		"/api/books":              "GET, POST",
		"/api/books/{id}":         "GET, PUT, DELETE",
		"/api/readers":            "GET, POST",
		"/api/readers/{id}":       "GET, PUT, DELETE",
		"/api/readers/{id}/loans": "GET",
		"/api/loans":              "GET, POST",
		"/api/loans/{id}":         "GET",
		"/api/loans/{id}/return":  "PUT",
		"/api/statistics":         "GET",
	} {
		mux.HandleFunc(path, methodNotAllowed(allowed))
	}

	mux.HandleFunc("/", notFound)

	return middleware.Logging(middleware.Recover(mux))
}

// methodNotAllowed возвращает обработчик, который отвечает 405 с заголовком Allow.
func methodNotAllowed(allowed string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", allowed)
		response.Error(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED",
			"Метод "+r.Method+" не поддерживается. Разрешено: "+allowed)
	}
}

// notFound отвечает 404 на неизвестный маршрут.
func notFound(w http.ResponseWriter, r *http.Request) {
	response.Error(w, http.StatusNotFound, "ROUTE_NOT_FOUND",
		"Маршрут "+r.URL.Path+" не найден")
}
