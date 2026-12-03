// Package router регистрирует маршруты API.
package router

import (
	"net/http"

	"library-management-api/internal/handlers"
	"library-management-api/internal/middleware"
	"library-management-api/internal/response"
)

// Handlers объединяет обработчики всех ресурсов.
type Handlers struct {
	Books      *handlers.BookHandler
	Readers    *handlers.ReaderHandler
	Loans      *handlers.LoanHandler
	Statistics *handlers.StatisticsHandler
}

// New регистрирует маршруты и оборачивает их в middleware.
//
// ServeMux выбирает самый конкретный шаблон: "GET /api/books/{id}" важнее
// "/api/books/{id}" без метода, поэтому шаблоны без метода отвечают 405,
// а "/" срабатывает только для неизвестных путей и отвечает 404.
func New(h Handlers) http.Handler {
	mux := http.NewServeMux()
	books, readers, loans := h.Books, h.Readers, h.Loans

	mux.HandleFunc("GET /api/books", books.GetAll)
	mux.HandleFunc("POST /api/books", books.Create)
	mux.HandleFunc("GET /api/books/search", books.Search)
	mux.HandleFunc("GET /api/books/{id}", books.GetByID)
	mux.HandleFunc("PUT /api/books/{id}", books.Update)
	mux.HandleFunc("DELETE /api/books/{id}", books.Delete)
	mux.HandleFunc("/api/books", methodNotAllowed("GET, POST"))
	mux.HandleFunc("/api/books/{id}", methodNotAllowed("GET, PUT, DELETE"))

	mux.HandleFunc("GET /api/readers", readers.GetAll)
	mux.HandleFunc("POST /api/readers", readers.Create)
	mux.HandleFunc("GET /api/readers/{id}", readers.GetByID)
	mux.HandleFunc("PUT /api/readers/{id}", readers.Update)
	mux.HandleFunc("DELETE /api/readers/{id}", readers.Delete)
	mux.HandleFunc("GET /api/readers/{id}/loans", readers.Loans)
	mux.HandleFunc("/api/readers", methodNotAllowed("GET, POST"))
	mux.HandleFunc("/api/readers/{id}", methodNotAllowed("GET, PUT, DELETE"))
	mux.HandleFunc("/api/readers/{id}/loans", methodNotAllowed("GET"))

	mux.HandleFunc("GET /api/loans", loans.GetAll)
	mux.HandleFunc("POST /api/loans", loans.Create)
	mux.HandleFunc("GET /api/loans/active", loans.GetActive)
	mux.HandleFunc("GET /api/loans/{id}", loans.GetByID)
	mux.HandleFunc("PUT /api/loans/{id}/return", loans.Return)
	mux.HandleFunc("/api/loans", methodNotAllowed("GET, POST"))
	mux.HandleFunc("/api/loans/{id}", methodNotAllowed("GET"))
	mux.HandleFunc("/api/loans/{id}/return", methodNotAllowed("PUT"))

	mux.HandleFunc("GET /api/statistics", h.Statistics.Get)
	mux.HandleFunc("/api/statistics", methodNotAllowed("GET"))

	mux.HandleFunc("/", notFound)

	// Logging снаружи, чтобы в лог попадал и код 500 от Recover.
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
