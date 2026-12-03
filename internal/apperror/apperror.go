// Package apperror описывает ошибки бизнес-логики, не зависящие от HTTP.
package apperror

// Kind — вид ошибки; по нему пакет response выбирает HTTP-статус.
type Kind int

const (
	KindValidation Kind = iota
	KindNotFound
	KindConflict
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

// NotFound создаёт ошибку отсутствующего ресурса (404).
func NotFound(code, message string) *AppError {
	return &AppError{Kind: KindNotFound, Code: code, Message: message}
}

// Conflict создаёт ошибку нарушения бизнес-правила (409).
func Conflict(code, message string) *AppError {
	return &AppError{Kind: KindConflict, Code: code, Message: message}
}
