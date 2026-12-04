// Package response формирует ответы API в едином JSON-формате.
package response

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"library-management-api/internal/apperror"
)

// APIResponse — единый формат ответа. ErrorCode и ErrorMessage — указатели,
// чтобы при успешном ответе в JSON был null.
type APIResponse struct {
	StatusCode   int     `json:"statusCode"`
	IsSuccess    bool    `json:"isSuccess"`
	Result       any     `json:"result"`
	ErrorCode    *string `json:"errorCode"`
	ErrorMessage *string `json:"errorMessage"`
}

// Success отправляет успешный ответ с данными.
func Success(w http.ResponseWriter, status int, result any) {
	write(w, APIResponse{
		StatusCode: status,
		IsSuccess:  true,
		Result:     result,
	})
}

// Error отправляет ответ с ошибкой.
func Error(w http.ResponseWriter, status int, code, message string) {
	write(w, APIResponse{
		StatusCode:   status,
		IsSuccess:    false,
		ErrorCode:    &code,
		ErrorMessage: &message,
	})
}

// statusByKind сопоставляет вид ошибки и HTTP-код.
var statusByKind = map[apperror.Kind]int{
	apperror.KindValidation:   http.StatusBadRequest,
	apperror.KindUnauthorized: http.StatusUnauthorized,
	apperror.KindForbidden:    http.StatusForbidden,
	apperror.KindNotFound:     http.StatusNotFound,
	apperror.KindConflict:     http.StatusConflict,
	apperror.KindUnavailable:  http.StatusServiceUnavailable,
}

// FromError преобразует ошибку в HTTP-ответ; неизвестные ошибки дают 500.
func FromError(w http.ResponseWriter, err error) {
	var appErr *apperror.AppError
	if !errors.As(err, &appErr) {
		log.Printf("internal error: %v", err)
		Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Внутренняя ошибка сервера")
		return
	}
	status, ok := statusByKind[appErr.Kind]
	if !ok {
		status = http.StatusInternalServerError
	}
	Error(w, status, appErr.Code, appErr.Message)
}

func write(w http.ResponseWriter, resp APIResponse) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(resp.StatusCode)
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		log.Printf("failed to write response: %v", err)
	}
}
