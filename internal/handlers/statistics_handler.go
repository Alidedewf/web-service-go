package handlers

import (
	"net/http"

	"library-management-api/internal/services"
)

// StatisticsHandler обрабатывает запросы к /api/statistics.
type StatisticsHandler struct {
	svc *services.StatisticsService
}

// NewStatisticsHandler создаёт обработчик статистики.
func NewStatisticsHandler(svc *services.StatisticsService) *StatisticsHandler {
	return &StatisticsHandler{svc: svc}
}

// Get обрабатывает GET /api/statistics.
func (h *StatisticsHandler) Get(w http.ResponseWriter, r *http.Request) {
	stats, err := h.svc.Get(r.Context())
	reply(w, http.StatusOK, stats, err)
}
