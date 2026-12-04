// Package apperror описывает ошибки бизнес-логики, не зависящие от HTTP.
package apperror

// Kind — вид ошибки; по нему пакет response выбирает HTTP-статус.
type Kind int

const (
	KindValidation   Kind = iota // 400
	KindUnauthorized             // 401
	KindForbidden                // 403
	KindNotFound                 // 404
	KindConflict                 // 409
	KindUnavailable              // 503
)

// AppError — ошибка бизнес-логики с машинным кодом и сообщением для пользователя.
type AppError struct {
	Kind    Kind
	Code    string
	Message string
}

func (e *AppError) Error() string {
	return e.Message
}

// Validation создаёт ошибку некорректных данных (400).
func Validation(code, message string) *AppError {
	return &AppError{Kind: KindValidation, Code: code, Message: message}
}

// Unauthorized создаёт ошибку отсутствующей или недействительной аутентификации (401).
func Unauthorized(code, message string) *AppError {
	return &AppError{Kind: KindUnauthorized, Code: code, Message: message}
}

// Forbidden создаёт ошибку недостаточных прав (403).
func Forbidden(code, message string) *AppError {
	return &AppError{Kind: KindForbidden, Code: code, Message: message}
}

// NotFound создаёт ошибку отсутствующего ресурса (404).
func NotFound(code, message string) *AppError {
	return &AppError{Kind: KindNotFound, Code: code, Message: message}
}

// Conflict создаёт ошибку нарушения бизнес-правила (409).
func Conflict(code, message string) *AppError {
	return &AppError{Kind: KindConflict, Code: code, Message: message}
}

// Unavailable создаёт ошибку недоступности базы данных (503).
func Unavailable(code, message string) *AppError {
	return &AppError{Kind: KindUnavailable, Code: code, Message: message}
}
