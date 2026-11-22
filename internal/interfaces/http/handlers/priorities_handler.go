package handlers

import (
	"net/http"

	"kanban-dashboard/internal/application"
)

// Priorities serves the priority catalogue endpoints.
type Priorities struct {
	list *application.ListPriorities
}

// NewPriorities builds the handler with its use case.
func NewPriorities(list *application.ListPriorities) *Priorities {
	return &Priorities{list: list}
}

// List handles GET /priorities.
func (h *Priorities) List(w http.ResponseWriter, r *http.Request) {
	priorities, err := h.list.Execute(r.Context())
	if err != nil {
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	response := make([]priorityResponse, len(priorities))
	for i, p := range priorities {
		response[i] = newPriorityResponse(p)
	}

	respondJSON(w, http.StatusOK, response)
}