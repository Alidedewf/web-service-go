package handlers

import (
	"net/http"

	"library-management-api/internal/response"
	"library-management-api/internal/services"
)

// LoanHandler обрабатывает запросы к /api/loans.
type LoanHandler struct {
	svc *services.LoanService
}

// NewLoanHandler создаёт обработчик выдач.
func NewLoanHandler(svc *services.LoanService) *LoanHandler {
	return &LoanHandler{svc: svc}
}

// GetAll обрабатывает GET /api/loans.
func (h *LoanHandler) GetAll(w http.ResponseWriter, r *http.Request) {
	response.Success(w, http.StatusOK, h.svc.GetAll())
}

// GetActive обрабатывает GET /api/loans/active.
func (h *LoanHandler) GetActive(w http.ResponseWriter, r *http.Request) {
	response.Success(w, http.StatusOK, h.svc.GetActive())
}

// GetByID обрабатывает GET /api/loans/{id}.
func (h *LoanHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		response.FromError(w, err)
		return
	}
	loan, err := h.svc.GetByID(id)
	if err != nil {
		response.FromError(w, err)
		return
	}
	response.Success(w, http.StatusOK, loan)
}

// Create обрабатывает POST /api/loans.
func (h *LoanHandler) Create(w http.ResponseWriter, r *http.Request) {
	var input services.LoanInput
	if err := decodeJSON(w, r, &input); err != nil {
		response.FromError(w, err)
		return
	}
	loan, err := h.svc.Create(&input)
	if err != nil {
		response.FromError(w, err)
		return
	}
	response.Success(w, http.StatusCreated, loan)
}

// Return обрабатывает PUT /api/loans/{id}/return.
func (h *LoanHandler) Return(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		response.FromError(w, err)
		return
	}
	loan, err := h.svc.Return(id)
	if err != nil {
		response.FromError(w, err)
		return
	}
	response.Success(w, http.StatusOK, loan)
}
