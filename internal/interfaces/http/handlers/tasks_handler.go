package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"unicode/utf8"

	"kanban-dashboard/internal/application"
)

// Boundary limits for task fields. title mirrors the column definition;
// position is capped like wip_limit so an absurd index is a clear 400.
const (
	maxTitleLen = 200
	maxPosition = 1_000_000
)

// Tasks serves the task endpoints. Stage changes live in the move endpoint.
type Tasks struct {
	create        *application.CreateTask
	get           *application.GetTask
	update        *application.UpdateTask
	move          *application.MoveTask
	replaceLabels *application.ReplaceTaskLabels
	remove        *application.DeleteTask
	notifier      BoardNotifier
}

// SetNotifier attaches a real-time broadcaster for task mutations.
func (h *Tasks) SetNotifier(n BoardNotifier) { h.notifier = n }

// NewTasks builds the handler around its use cases.
func NewTasks(
	create *application.CreateTask,
	get *application.GetTask,
	update *application.UpdateTask,
	move *application.MoveTask,
	replaceLabels *application.ReplaceTaskLabels,
	remove *application.DeleteTask,
) *Tasks {
	return &Tasks{
		create:        create,
		get:           get,
		update:        update,
		move:          move,
		replaceLabels: replaceLabels,
		remove:        remove,
	}
}

type createTaskRequest struct {
	Title       string  `json:"title"`
	Description string  `json:"description"`
	PriorityID  *int64  `json:"priority_id"`
	AssigneeID  *int64  `json:"assignee_id"`
	LabelIDs    []int64 `json:"label_ids"`
	Position    *int    `json:"position"`
}

// Create answers POST /stages/{id}/tasks. The board comes from the stage.
func (h *Tasks) Create(w http.ResponseWriter, r *http.Request) {
	stageID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	var req createTaskRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	title := strings.TrimSpace(req.Title)
	if !validateTitle(w, title) {
		return
	}

	description := strings.TrimSpace(req.Description)
	if !validateDescription(w, description) {
		return
	}

	if !validateIDs(w, req.PriorityID, "priority_id") {
		return
	}
	if !validateIDs(w, req.AssigneeID, "assignee_id") {
		return
	}
	if !validatePosition(w, req.Position) {
		return
	}

	task, err := h.create.Execute(r.Context(), application.CreateTaskInput{
		StageID:     stageID,
		Title:       title,
		Description: description,
		PriorityID:  req.PriorityID,
		AssigneeID:  req.AssigneeID,
		LabelIDs:    req.LabelIDs,
		Position:    req.Position,
		UserID:      currentUserID(r),
	})
	if err != nil {
		if respondDomainError(w, err, errorIDs{
			StageID:    stageID,
			PriorityID: deref(req.PriorityID),
			UserID:     deref(req.AssigneeID),
		}) {
			return
		}
		log.Printf("create task in stage %d: %v", stageID, err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	notifyBoard(h.notifier, task.BoardID, "task_created")
	respondJSON(w, http.StatusCreated, newTaskResponse(task))
}

// Get answers GET /tasks/{id}.
func (h *Tasks) Get(w http.ResponseWriter, r *http.Request) {
	taskID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	task, err := h.get.Execute(r.Context(), taskID)
	if err != nil {
		if respondDomainError(w, err, errorIDs{TaskID: taskID}) {
			return
		}
		log.Printf("get task %d: %v", taskID, err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	respondJSON(w, http.StatusOK, newTaskResponse(task))
}

type moveTaskRequest struct {
	StageID  *int64 `json:"stage_id"`
	Position *int   `json:"position"`
}

type updateTaskRequest struct {
	Title       *string         `json:"title"`
	Description *string         `json:"description"`
	PriorityID  *int64          `json:"priority_id"`
	AssigneeID  nullableInt     `json:"assignee_id"`
	Position    *int            `json:"position"`
	StageID     json.RawMessage `json:"stage_id"`
}

// Update answers PUT /tasks/{id}. Changing stage is rejected on purpose: only
// the move endpoint validates WIP and records the movement.
func (h *Tasks) Update(w http.ResponseWriter, r *http.Request) {
	taskID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	var req updateTaskRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	if len(req.StageID) > 0 {
		RespondError(w, http.StatusBadRequest, CodeUseMoveEndpoint, nil)
		return
	}

	input := application.UpdateTaskInput{TaskID: taskID, UserID: currentUserID(r)}

	if req.Title != nil {
		title := strings.TrimSpace(*req.Title)
		if !validateTitle(w, title) {
			return
		}
		input.Title = &title
	}

	if req.Description != nil {
		description := strings.TrimSpace(*req.Description)
		if !validateDescription(w, description) {
			return
		}
		input.Description = &description
	}

	if !validateIDs(w, req.PriorityID, "priority_id") {
		return
	}
	input.PriorityID = req.PriorityID

	if req.AssigneeID.Set {
		input.AssigneeSet = true
		if req.AssigneeID.Value != nil {
			if !validateIDs(w, req.AssigneeID.Value, "assignee_id") {
				return
			}
			input.AssigneeID = req.AssigneeID.Value
		}
	}

	if !validatePosition(w, req.Position) {
		return
	}
	input.Position = req.Position

	task, err := h.update.Execute(r.Context(), input)
	if err != nil {
		if respondDomainError(w, err, errorIDs{
			TaskID:     taskID,
			PriorityID: deref(req.PriorityID),
			UserID:     deref(req.AssigneeID.Value),
		}) {
			return
		}
		log.Printf("update task %d: %v", taskID, err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	notifyBoard(h.notifier, task.BoardID, "task_updated")
	respondJSON(w, http.StatusOK, newTaskResponse(task))
}

type replaceLabelsRequest struct {
	LabelIDs *[]int64 `json:"label_ids"`
}

// ReplaceLabels answers PUT /tasks/{id}/labels. The whole set is replaced, so
// an empty array detaches every label.
func (h *Tasks) ReplaceLabels(w http.ResponseWriter, r *http.Request) {
	taskID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	var req replaceLabelsRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	if req.LabelIDs == nil {
		respondField(w, "label_ids", "required")
		return
	}
	for _, id := range *req.LabelIDs {
		if id <= 0 {
			respondField(w, "label_ids", "negative")
			return
		}
	}

	task, err := h.replaceLabels.Execute(r.Context(), application.ReplaceTaskLabelsInput{
		TaskID:   taskID,
		LabelIDs: *req.LabelIDs,
	})
	if err != nil {
		if respondDomainError(w, err, errorIDs{TaskID: taskID}) {
			return
		}
		log.Printf("replace labels of task %d: %v", taskID, err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	notifyBoard(h.notifier, task.BoardID, "task_labels_updated")
	respondJSON(w, http.StatusOK, newTaskResponse(task))
}

// Move answers POST /tasks/{id}/move. The stage must belong to the task's
// board; the WIP check only applies when the stage actually changes.
func (h *Tasks) Move(w http.ResponseWriter, r *http.Request) {
	taskID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	var req moveTaskRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	if req.StageID == nil {
		respondField(w, "stage_id", "required")
		return
	}
	if *req.StageID <= 0 {
		respondField(w, "stage_id", "negative")
		return
	}
	if !validatePosition(w, req.Position) {
		return
	}

	task, err := h.move.Execute(r.Context(), application.MoveTaskInput{
		TaskID:   taskID,
		StageID:  *req.StageID,
		Position: req.Position,
		UserID:   currentUserID(r),
	})
	if err != nil {
		if respondDomainError(w, err, errorIDs{TaskID: taskID, StageID: *req.StageID}) {
			return
		}
		log.Printf("move task %d to stage %d: %v", taskID, *req.StageID, err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	notifyBoard(h.notifier, task.BoardID, "task_moved")
	respondJSON(w, http.StatusOK, newTaskResponse(task))
}

// Delete answers DELETE /tasks/{id} with a soft delete.
func (h *Tasks) Delete(w http.ResponseWriter, r *http.Request) {
	taskID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	if err := h.remove.Execute(r.Context(), taskID, currentUserID(r)); err != nil {
		if respondDomainError(w, err, errorIDs{TaskID: taskID}) {
			return
		}
		log.Printf("delete task %d: %v", taskID, err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	notifyBoard(h.notifier, 0, "task_deleted")
	respondJSON(w, http.StatusNoContent, nil)
}

func validateTitle(w http.ResponseWriter, title string) bool {
	switch {
	case title == "":
		respondField(w, "title", "required")
		return false
	case utf8.RuneCountInString(title) > maxTitleLen:
		respondField(w, "title", "too_long")
		return false
	}
	return true
}

// validateIDs rejects non-positive ids before they reach a query: no row can
// have id 0, and a negative one is a client bug, not a missing reference.
func validateIDs(w http.ResponseWriter, value *int64, field string) bool {
	if value == nil {
		return true
	}
	if *value <= 0 {
		respondField(w, field, "negative")
		return false
	}
	return true
}

func validatePosition(w http.ResponseWriter, position *int) bool {
	if position == nil {
		return true
	}
	switch {
	case *position < 0:
		respondField(w, "position", "negative")
		return false
	case *position > maxPosition:
		respondField(w, "position", "too_large")
		return false
	}
	return true
}

func deref(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}
