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
	response.Success(w, http.StatusOK, h.svc.GetAll())
}

// GetByID обрабатывает GET /api/books/{id}.
func (h *BookHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		response.FromError(w, err)
		return
	}
	book, err := h.svc.GetByID(id)
	if err != nil {
		response.FromError(w, err)
		return
	}
	response.Success(w, http.StatusOK, book)
}

// Create обрабатывает POST /api/books.
func (h *BookHandler) Create(w http.ResponseWriter, r *http.Request) {
	var book models.Book
	if err := decodeJSON(w, r, &book); err != nil {
		response.FromError(w, err)
		return
	}
	if err := h.svc.Create(&book); err != nil {
		response.FromError(w, err)
		return
	}
	response.Success(w, http.StatusCreated, book)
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
	book, err := h.svc.Update(id, &input)
	if err != nil {
		response.FromError(w, err)
		return
	}
	response.Success(w, http.StatusOK, book)
}

// Delete обрабатывает DELETE /api/books/{id}.
func (h *BookHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		response.FromError(w, err)
		return
	}
	if err := h.svc.Delete(id); err != nil {
		response.FromError(w, err)
		return
	}
	response.Success(w, http.StatusOK, map[string]int{"deletedId": id})
}

// Search обрабатывает GET /api/books/search?title=&author=&genre=&year=.
func (h *BookHandler) Search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := services.BookFilter{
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
	response.Success(w, http.StatusOK, h.svc.Search(filter))
}
