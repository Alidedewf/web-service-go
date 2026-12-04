// Package handlers содержит HTTP-обработчики.
package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"library-management-api/internal/apperror"
	"library-management-api/internal/response"
)

// maxBodyBytes ограничивает размер тела запроса (1 МБ).
const maxBodyBytes = 1 << 20

// parseID читает {id} из пути запроса.
func parseID(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 {
		return 0, apperror.Validation("INVALID_ID", "ID должен быть положительным целым числом")
	}
	return id, nil
}

// decodeJSON читает из тела запроса один JSON-объект и запрещает неизвестные поля.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return apperror.Validation("INVALID_JSON", "Тело запроса пустое")
		}
		return apperror.Validation("INVALID_JSON", "Некорректный JSON: "+err.Error())
	}
	if dec.More() {
		return apperror.Validation("INVALID_JSON", "Тело запроса должно содержать один JSON-объект")
	}
	return nil
}

// reply отправляет результат или ошибку.
func reply(w http.ResponseWriter, status int, result any, err error) {
	if err != nil {
		response.FromError(w, err)
		return
	}
	response.Success(w, status, result)
}
