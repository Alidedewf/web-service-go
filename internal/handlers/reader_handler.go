package handlers

import (
	"net/http"

	"library-management-api/internal/response"
	"library-management-api/internal/services"
)

// ReaderHandler обрабатывает запросы к /api/readers.
type ReaderHandler struct {
	svc *services.ReaderService
}

// NewReaderHandler создаёт обработчик читателей.
func NewReaderHandler(svc *services.ReaderService) *ReaderHandler {
	return &ReaderHandler{svc: svc}
}

// GetAll обрабатывает GET /api/readers; параметр name — поиск по имени.
func (h *ReaderHandler) GetAll(w http.ResponseWriter, r *http.Request) {
	response.Success(w, http.StatusOK, h.svc.GetAll(r.URL.Query().Get("name")))
}

// GetByID обрабатывает GET /api/readers/{id}.
func (h *ReaderHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		response.FromError(w, err)
		return
	}
	reader, err := h.svc.GetByID(id)
	if err != nil {
		response.FromError(w, err)
		return
	}
	response.Success(w, http.StatusOK, reader)
}

// Create обрабатывает POST /api/readers.
func (h *ReaderHandler) Create(w http.ResponseWriter, r *http.Request) {
	var input services.ReaderInput
	if err := decodeJSON(w, r, &input); err != nil {
		response.FromError(w, err)
		return
	}
	reader, err := h.svc.Create(&input)
	if err != nil {
		response.FromError(w, err)
		return
	}
	response.Success(w, http.StatusCreated, reader)
}

// Update обрабатывает PUT /api/readers/{id}.
func (h *ReaderHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		response.FromError(w, err)
		return
	}
	var input services.ReaderInput
	if err := decodeJSON(w, r, &input); err != nil {
		response.FromError(w, err)
		return
	}
	reader, err := h.svc.Update(id, &input)
	if err != nil {
		response.FromError(w, err)
		return
	}
	response.Success(w, http.StatusOK, reader)
}

// Delete обрабатывает DELETE /api/readers/{id}.
func (h *ReaderHandler) Delete(w http.ResponseWriter, r *http.Request) {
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

// Loans обрабатывает GET /api/readers/{id}/loans.
func (h *ReaderHandler) Loans(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		response.FromError(w, err)
		return
	}
	loans, err := h.svc.Loans(id)
	if err != nil {
		response.FromError(w, err)
		return
	}
	response.Success(w, http.StatusOK, loans)
}
