package middleware

import (
	"log"
	"net/http"
	"runtime/debug"

	"library-management-api/internal/response"
)

// Recover перехватывает panic в обработчике и отвечает 500 в едином формате.
func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				log.Printf("panic: %v\n%s", err, debug.Stack())
				response.Error(w, http.StatusInternalServerError,
					"INTERNAL_ERROR", "Внутренняя ошибка сервера")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
