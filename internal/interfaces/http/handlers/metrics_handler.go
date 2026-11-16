package handlers

import (
	"log"
	"net/http"

	"kanban-dashboard/internal/application"
)

// Metrics serves the per-board dashboard.
type Metrics struct {
	getMetrics *application.GetMetrics
}

// NewMetrics builds the handler around its use case.
func NewMetrics(getMetrics *application.GetMetrics) *Metrics {
	return &Metrics{getMetrics: getMetrics}
}

// Get answers GET /boards/{id}/metrics.
func (h *Metrics) Get(w http.ResponseWriter, r *http.Request) {
	boardID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	metrics, err := h.getMetrics.Execute(r.Context(), boardID)
	if err != nil {
		if respondDomainError(w, err, errorIDs{BoardID: boardID}) {
			return
		}
		log.Printf("metrics of board %d: %v", boardID, err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	respondJSON(w, http.StatusOK, newMetricsResponse(metrics))
}
