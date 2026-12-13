package handlers

import (
	"log"
	"net/http"
	"strings"
	"unicode/utf8"

	"kanban-dashboard/internal/application"
	"kanban-dashboard/internal/domain/board"
)

// Boundary limits for stage fields; they mirror the column definitions in
// scripts/schema.sql.
const (
	maxStageNameLen = 100
	maxWipLimit     = 1_000_000
)

// Stages serves stage creation, edition, deletion and ordering.
type Stages struct {
	create   *application.CreateStage
	update   *application.UpdateStage
	remove   *application.DeleteStage
	reorder  *application.ReorderStages
	notifier BoardNotifier
}

// SetNotifier attaches a real-time broadcaster for stage mutations.
func (h *Stages) SetNotifier(n BoardNotifier) { h.notifier = n }

// NewStages builds the handler around its use cases.
func NewStages(create *application.CreateStage, update *application.UpdateStage, remove *application.DeleteStage, reorder *application.ReorderStages) *Stages {
	return &Stages{create: create, update: update, remove: remove, reorder: reorder}
}

// stageResponse is the JSON shape of a stage in docs/api.md.
type stageResponse struct {
	ID        int64  `json:"id"`
	BoardID   int64  `json:"board_id"`
	Name      string `json:"stage_name"`
	Position  int    `json:"position"`
	WipLimit  int    `json:"wip_limit"`
	TaskCount int    `json:"task_count"`
}

type stageListResponse struct {
	Stages []stageResponse `json:"stages"`
}

func newStageResponse(view board.StageView) stageResponse {
	return stageResponse{
		ID:        view.ID,
		BoardID:   view.BoardID,
		Name:      view.Name,
		Position:  view.Position,
		WipLimit:  int(view.WipLimit),
		TaskCount: view.TaskCount,
	}
}

type createStageRequest struct {
	StageName string `json:"stage_name"`
	WipLimit  *int   `json:"wip_limit"`
}

// Create answers POST /boards/{id}/stages.
func (h *Stages) Create(w http.ResponseWriter, r *http.Request) {
	boardID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	var req createStageRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	name := strings.TrimSpace(req.StageName)
	if !validateStageName(w, name) {
		return
	}

	wipLimit := 0
	if req.WipLimit != nil {
		if !validateWipLimit(w, *req.WipLimit) {
			return
		}
		wipLimit = *req.WipLimit
	}

	view, err := h.create.Execute(r.Context(), application.CreateStageInput{
		BoardID:  boardID,
		Name:     name,
		WipLimit: wipLimit,
		UserID:   currentUserID(r),
	})
	if err != nil {
		if respondDomainError(w, err, errorIDs{BoardID: boardID}) {
			return
		}
		log.Printf("create stage: %v", err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	notifyBoard(h.notifier, boardID, "stage_created")
	respondJSON(w, http.StatusCreated, newStageResponse(view))
}

type updateStageRequest struct {
	StageName *string `json:"stage_name"`
	WipLimit  *int    `json:"wip_limit"`
}

// Update answers PUT /stages/{id}.
func (h *Stages) Update(w http.ResponseWriter, r *http.Request) {
	stageID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	var req updateStageRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	input := application.UpdateStageInput{StageID: stageID, UserID: currentUserID(r)}

	if req.StageName != nil {
		name := strings.TrimSpace(*req.StageName)
		if !validateStageName(w, name) {
			return
		}
		input.Name = &name
	}

	if req.WipLimit != nil {
		if !validateWipLimit(w, *req.WipLimit) {
			return
		}
		limit := *req.WipLimit
		input.WipLimit = &limit
	}

	view, err := h.update.Execute(r.Context(), input)
	if err != nil {
		if respondDomainError(w, err, errorIDs{StageID: stageID}) {
			return
		}
		log.Printf("update stage %d: %v", stageID, err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	notifyBoard(h.notifier, view.BoardID, "stage_updated")
	respondJSON(w, http.StatusOK, newStageResponse(view))
}

// Delete answers DELETE /stages/{id}.
func (h *Stages) Delete(w http.ResponseWriter, r *http.Request) {
	stageID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	if err := h.remove.Execute(r.Context(), stageID, currentUserID(r)); err != nil {
		if respondDomainError(w, err, errorIDs{StageID: stageID}) {
			return
		}
		log.Printf("delete stage %d: %v", stageID, err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	notifyBoard(h.notifier, 0, "stage_deleted")
	respondJSON(w, http.StatusNoContent, nil)
}

type reorderStagesRequest struct {
	StageIDs []int64 `json:"stage_ids"`
}

// Reorder answers PUT /boards/{id}/stages/order.
func (h *Stages) Reorder(w http.ResponseWriter, r *http.Request) {
	boardID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	var req reorderStagesRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.StageIDs == nil {
		respondField(w, "stage_ids", "required")
		return
	}

	views, err := h.reorder.Execute(r.Context(), boardID, req.StageIDs)
	if err != nil {
		if respondDomainError(w, err, errorIDs{BoardID: boardID}) {
			return
		}
		log.Printf("reorder stages of board %d: %v", boardID, err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	payload := make([]stageResponse, 0, len(views))
	for _, view := range views {
		payload = append(payload, newStageResponse(view))
	}

	notifyBoard(h.notifier, boardID, "stages_reordered")
	respondJSON(w, http.StatusOK, stageListResponse{Stages: payload})
}

func validateStageName(w http.ResponseWriter, name string) bool {
	switch {
	case name == "":
		respondField(w, "stage_name", "required")
		return false
	case utf8.RuneCountInString(name) > maxStageNameLen:
		respondField(w, "stage_name", "too_long")
		return false
	}
	return true
}

func validateWipLimit(w http.ResponseWriter, limit int) bool {
	switch {
	case limit < 0:
		respondField(w, "wip_limit", "negative")
		return false
	case limit > maxWipLimit:
		respondField(w, "wip_limit", "too_large")
		return false
	}
	return true
}
