package handlers

import (
	"net/http"
	"strconv"

	"library-management-api/internal/apperror"
	"library-management-api/internal/models"
	"library-management-api/internal/response"
	"library-management-api/internal/services"
)

// BookHandler обрабатывает запросы к /api/books.
type BookHandler struct {
	svc *services.BookService
}

// NewBookHandler создаёт обработчик книг.
func NewBookHandler(svc *services.BookService) *BookHandler {
	return &BookHandler{svc: svc}
}

// GetAll обрабатывает GET /api/books.
func (h *BookHandler) GetAll(w http.ResponseWriter, r *http.Request) {
	books, err := h.svc.GetAll(r.Context())
	reply(w, http.StatusOK, books, err)
}

// GetByID обрабатывает GET /api/books/{id}.
func (h *BookHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		response.FromError(w, err)
		return
	}
	book, err := h.svc.GetByID(r.Context(), id)
	reply(w, http.StatusOK, book, err)
}

// Create обрабатывает POST /api/books.
func (h *BookHandler) Create(w http.ResponseWriter, r *http.Request) {
	var book models.Book
	if err := decodeJSON(w, r, &book); err != nil {
		response.FromError(w, err)
		return
	}
	err := h.svc.Create(r.Context(), &book)
	reply(w, http.StatusCreated, book, err)
}

// Update обрабатывает PUT /api/books/{id}.
func (h *BookHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		response.FromError(w, err)
		return
	}
	var input models.Book
	if err := decodeJSON(w, r, &input); err != nil {
		response.FromError(w, err)
		return
	}
	book, err := h.svc.Update(r.Context(), id, &input)
	reply(w, http.StatusOK, book, err)
}

// Delete обрабатывает DELETE /api/books/{id}.
func (h *BookHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		response.FromError(w, err)
		return
	}
	err = h.svc.Delete(r.Context(), id)
	reply(w, http.StatusOK, map[string]int{"deletedId": id}, err)
}

// Search обрабатывает GET /api/books/search?title=&author=&genre=&year=.
func (h *BookHandler) Search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := models.BookFilter{
		Title:  q.Get("title"),
		Author: q.Get("author"),
		Genre:  q.Get("genre"),
	}
	if yearStr := q.Get("year"); yearStr != "" {
		year, err := strconv.Atoi(yearStr)
		if err != nil {
			response.FromError(w, apperror.Validation("INVALID_QUERY", "Параметр year должен быть числом"))
			return
		}
		filter.Year = year
	}
	books, err := h.svc.Search(r.Context(), filter)
	reply(w, http.StatusOK, books, err)
}
