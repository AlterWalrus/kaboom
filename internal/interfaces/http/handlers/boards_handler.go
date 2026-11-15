package handlers

import (
	"log"
	"net/http"
	"time"

	"kanban-dashboard/internal/application"
	"kanban-dashboard/internal/domain/board"
)

// Boards serves the board collection.
type Boards struct {
	listBoards *application.ListBoards
}

// NewBoards builds the handler around its use case.
func NewBoards(listBoards *application.ListBoards) *Boards {
	return &Boards{listBoards: listBoards}
}

// boardSummaryResponse is the JSON shape of GET /boards. The domain model keeps
// timestamps as time.Time; the wire format is RFC 3339 in UTC.
type boardSummaryResponse struct {
	ID          int64  `json:"id"`
	Name        string `json:"board_name"`
	Description string `json:"description"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
	StageCount  int    `json:"stage_count"`
	TaskCount   int    `json:"task_count"`
}

// List answers GET /boards with every live board, newest first.
func (h *Boards) List(w http.ResponseWriter, r *http.Request) {
	summaries, err := h.listBoards.Execute(r.Context())
	if err != nil {
		log.Printf("list boards: %v", err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	// A nil slice would encode as JSON null; the contract promises [].
	payload := make([]boardSummaryResponse, 0, len(summaries))
	for _, summary := range summaries {
		payload = append(payload, newBoardSummaryResponse(summary))
	}

	respondJSON(w, http.StatusOK, payload)
}

func newBoardSummaryResponse(summary board.BoardSummary) boardSummaryResponse {
	return boardSummaryResponse{
		ID:          summary.ID,
		Name:        summary.Name,
		Description: summary.Description,
		CreatedAt:   summary.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:   summary.UpdatedAt.UTC().Format(time.RFC3339),
		StageCount:  summary.StageCount,
		TaskCount:   summary.TaskCount,
	}
}
