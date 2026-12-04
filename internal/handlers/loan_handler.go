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
	loans, err := h.svc.GetAll(r.Context())
	reply(w, http.StatusOK, loans, err)
}

// GetActive обрабатывает GET /api/loans/active.
func (h *LoanHandler) GetActive(w http.ResponseWriter, r *http.Request) {
	loans, err := h.svc.GetActive(r.Context())
	reply(w, http.StatusOK, loans, err)
}

// GetByID обрабатывает GET /api/loans/{id}.
func (h *LoanHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		response.FromError(w, err)
		return
	}
	loan, err := h.svc.GetByID(r.Context(), id)
	reply(w, http.StatusOK, loan, err)
}

// Create обрабатывает POST /api/loans.
func (h *LoanHandler) Create(w http.ResponseWriter, r *http.Request) {
	var input services.LoanInput
	if err := decodeJSON(w, r, &input); err != nil {
		response.FromError(w, err)
		return
	}
	loan, err := h.svc.Create(r.Context(), &input)
	reply(w, http.StatusCreated, loan, err)
}

// Return обрабатывает PUT /api/loans/{id}/return.
func (h *LoanHandler) Return(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		response.FromError(w, err)
		return
	}
	loan, err := h.svc.Return(r.Context(), id)
	reply(w, http.StatusOK, loan, err)
}
