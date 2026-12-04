package handlers

import (
	"net/http"

	"library-management-api/internal/apperror"
	"library-management-api/internal/auth"
	"library-management-api/internal/response"
	"library-management-api/internal/services"
)

// AuthHandler обрабатывает запросы к /api/auth.
type AuthHandler struct {
	svc *services.AuthService
}

// NewAuthHandler создаёт обработчик аутентификации.
func NewAuthHandler(svc *services.AuthService) *AuthHandler {
	return &AuthHandler{svc: svc}
}

// Register обрабатывает POST /api/auth/register.
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var input services.RegisterInput
	if err := decodeJSON(w, r, &input); err != nil {
		response.FromError(w, err)
		return
	}
	user, err := h.svc.Register(r.Context(), &input)
	reply(w, http.StatusCreated, user, err)
}

// Login обрабатывает POST /api/auth/login.
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var input services.LoginInput
	if err := decodeJSON(w, r, &input); err != nil {
		response.FromError(w, err)
		return
	}
	result, err := h.svc.Login(r.Context(), &input)
	reply(w, http.StatusOK, result, err)
}

// Me обрабатывает GET /api/auth/me.
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	identity, ok := auth.FromContext(r.Context())
	if !ok {
		response.FromError(w, apperror.Unauthorized("AUTH_REQUIRED", "Требуется авторизация"))
		return
	}
	user, err := h.svc.Me(r.Context(), identity.UserID)
	reply(w, http.StatusOK, user, err)
}
