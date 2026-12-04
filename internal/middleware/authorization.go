package middleware

import (
	"net/http"
	"slices"

	"library-management-api/internal/apperror"
	"library-management-api/internal/auth"
	"library-management-api/internal/response"
)

// RequireRole пропускает запрос только для ролей из allowed; иначе отвечает 403.
func RequireRole(allowed ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			identity, ok := auth.FromContext(r.Context())
			if !ok {
				response.FromError(w, apperror.Unauthorized("AUTH_REQUIRED", "Требуется авторизация"))
				return
			}
			if !slices.Contains(allowed, identity.Role) {
				response.FromError(w, apperror.Forbidden("FORBIDDEN", "Недостаточно прав для этой операции"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
