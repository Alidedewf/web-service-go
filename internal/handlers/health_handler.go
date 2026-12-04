package handlers

import (
	"context"
	"net/http"

	"library-management-api/internal/response"
)

// Pinger проверяет соединение с базой.
type Pinger interface {
	Ping(ctx context.Context) error
}

// HealthHandler обрабатывает /api/health и /api/health/db.
type HealthHandler struct {
	db Pinger
}

// NewHealthHandler создаёт обработчик проверки работоспособности.
func NewHealthHandler(db Pinger) *HealthHandler {
	return &HealthHandler{db: db}
}

// Health обрабатывает GET /api/health.
func (h *HealthHandler) Health(w http.ResponseWriter, r *http.Request) {
	response.Success(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Database обрабатывает GET /api/health/db; возвращает только состояние подключения.
func (h *HealthHandler) Database(w http.ResponseWriter, r *http.Request) {
	if err := h.db.Ping(r.Context()); err != nil {
		response.Error(w, http.StatusServiceUnavailable, "DB_UNAVAILABLE", "База данных недоступна")
		return
	}
	response.Success(w, http.StatusOK, map[string]string{"database": "up"})
}
