package handlers

import (
	"log"
	"net/http"

	"kanban-dashboard/internal/application"
)

// History serves the read-only views of what already happened on a board:
// task movements (the raw material for cycle time) and the action log.
type History struct {
	boardMovements *application.ListBoardMovements
	taskMovements  *application.ListTaskMovements
	activity       *application.ListActivity
}

// NewHistory builds the handler around its use cases.
func NewHistory(
	boardMovements *application.ListBoardMovements,
	taskMovements *application.ListTaskMovements,
	activity *application.ListActivity,
) *History {
	return &History{
		boardMovements: boardMovements,
		taskMovements:  taskMovements,
		activity:       activity,
	}
}

// BoardMovements answers GET /boards/{id}/movements.
func (h *History) BoardMovements(w http.ResponseWriter, r *http.Request) {
	boardID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	movements, err := h.boardMovements.Execute(r.Context(), boardID)
	if err != nil {
		if respondDomainError(w, err, errorIDs{BoardID: boardID}) {
			return
		}
		log.Printf("list movements of board %d: %v", boardID, err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	respondJSON(w, http.StatusOK, newMovementResponses(movements))
}

// TaskMovements answers GET /tasks/{id}/movements.
func (h *History) TaskMovements(w http.ResponseWriter, r *http.Request) {
	taskID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	movements, err := h.taskMovements.Execute(r.Context(), taskID)
	if err != nil {
		if respondDomainError(w, err, errorIDs{TaskID: taskID}) {
			return
		}
		log.Printf("list movements of task %d: %v", taskID, err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	respondJSON(w, http.StatusOK, newMovementResponses(movements))
}

// Activity answers GET /boards/{id}/activity.
func (h *History) Activity(w http.ResponseWriter, r *http.Request) {
	boardID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	entries, err := h.activity.Execute(r.Context(), boardID)
	if err != nil {
		if respondDomainError(w, err, errorIDs{BoardID: boardID}) {
			return
		}
		log.Printf("list activity of board %d: %v", boardID, err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	respondJSON(w, http.StatusOK, newActivityResponses(entries))
}
