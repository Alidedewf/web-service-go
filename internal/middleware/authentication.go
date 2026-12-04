package middleware

import (
	"errors"
	"net/http"
	"strings"

	"library-management-api/internal/apperror"
	"library-management-api/internal/auth"
	"library-management-api/internal/response"
)

// Authenticate проверяет JWT из заголовка Authorization и кладёт данные
// пользователя в контекст запроса; при ошибке отвечает 401.
func Authenticate(tokens *auth.TokenManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := r.Header.Get("Authorization")
			if header == "" {
				response.FromError(w, apperror.Unauthorized("AUTH_REQUIRED", "Требуется авторизация"))
				return
			}
			scheme, token, ok := strings.Cut(header, " ")
			if !ok || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(token) == "" {
				response.FromError(w, apperror.Unauthorized("INVALID_TOKEN", "Ожидается заголовок Authorization: Bearer <token>"))
				return
			}

			identity, err := tokens.Parse(strings.TrimSpace(token))
			if errors.Is(err, auth.ErrTokenExpired) {
				response.FromError(w, apperror.Unauthorized("TOKEN_EXPIRED", "Срок действия токена истёк"))
				return
			}
			if err != nil {
				response.FromError(w, apperror.Unauthorized("INVALID_TOKEN", "Недействительный токен"))
				return
			}

			next.ServeHTTP(w, r.WithContext(auth.WithIdentity(r.Context(), identity)))
		})
	}
}
