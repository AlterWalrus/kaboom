package handlers

import (
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"kanban-dashboard/internal/application"
	"kanban-dashboard/internal/domain/board"
)

// Boundary limits for board fields. board_name mirrors the column definition;
// description is capped well below the TEXT limit so an oversized body is a
// clear 400 instead of a database error.
const (
	maxBoardNameLen   = 160
	maxDescriptionLen = 2000
)

// Boards serves the board collection and the board screen.
type Boards struct {
	list     *application.ListBoards
	get      *application.GetBoard
	create   *application.CreateBoard
	update   *application.UpdateBoard
	remove   *application.DeleteBoard
	notifier BoardNotifier
}

// SetNotifier attaches a real-time broadcaster for board mutations.
func (h *Boards) SetNotifier(n BoardNotifier) { h.notifier = n }

// NewBoards builds the handler around its use cases.
func NewBoards(
	list *application.ListBoards,
	get *application.GetBoard,
	create *application.CreateBoard,
	update *application.UpdateBoard,
	remove *application.DeleteBoard,
) *Boards {
	return &Boards{list: list, get: get, create: create, update: update, remove: remove}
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

// boardDetailResponse is the JSON shape of the board screen: the board plus its
// stages, tasks and labels, all flat.
type boardDetailResponse struct {
	ID          int64           `json:"id"`
	Name        string          `json:"board_name"`
	Description string          `json:"description"`
	CreatedAt   string          `json:"created_at"`
	UpdatedAt   string          `json:"updated_at"`
	Stages      []stageResponse `json:"stages"`
	Tasks       []taskResponse  `json:"tasks"`
	Labels      []labelResponse `json:"labels"`
}

// List answers GET /boards with every live board, newest first.
func (h *Boards) List(w http.ResponseWriter, r *http.Request) {
	summaries, err := h.list.Execute(r.Context())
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

type createBoardRequest struct {
	BoardName   string `json:"board_name"`
	Description string `json:"description"`
}

// Create answers POST /boards. The board is created empty on purpose: the
// frontend adds the stages.
func (h *Boards) Create(w http.ResponseWriter, r *http.Request) {
	var req createBoardRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	name := strings.TrimSpace(req.BoardName)
	if !validateBoardName(w, name) {
		return
	}

	description := strings.TrimSpace(req.Description)
	if !validateDescription(w, description) {
		return
	}

	detail, err := h.create.Execute(r.Context(), application.CreateBoardInput{
		Name:        name,
		Description: description,
		UserID:      currentUserID(r),
	})
	if err != nil {
		log.Printf("create board: %v", err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	respondJSON(w, http.StatusCreated, newBoardDetailResponse(detail))
}

// Get answers GET /boards/{id}.
func (h *Boards) Get(w http.ResponseWriter, r *http.Request) {
	boardID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	detail, err := h.get.Execute(r.Context(), boardID)
	if err != nil {
		if respondDomainError(w, err, errorIDs{BoardID: boardID}) {
			return
		}
		log.Printf("get board %d: %v", boardID, err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	respondJSON(w, http.StatusOK, newBoardDetailResponse(detail))
}

type updateBoardRequest struct {
	BoardName   *string `json:"board_name"`
	Description *string `json:"description"`
}

// Update answers PUT /boards/{id}. Only the fields present change.
func (h *Boards) Update(w http.ResponseWriter, r *http.Request) {
	boardID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	var req updateBoardRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	input := application.UpdateBoardInput{BoardID: boardID, UserID: currentUserID(r)}

	if req.BoardName != nil {
		name := strings.TrimSpace(*req.BoardName)
		if !validateBoardName(w, name) {
			return
		}
		input.Name = &name
	}

	if req.Description != nil {
		description := strings.TrimSpace(*req.Description)
		if !validateDescription(w, description) {
			return
		}
		input.Description = &description
	}

	detail, err := h.update.Execute(r.Context(), input)
	if err != nil {
		if respondDomainError(w, err, errorIDs{BoardID: boardID}) {
			return
		}
		log.Printf("update board %d: %v", boardID, err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	notifyBoard(h.notifier, boardID, "board_updated")
	respondJSON(w, http.StatusOK, newBoardDetailResponse(detail))
}

// Delete answers DELETE /boards/{id} with a soft delete.
func (h *Boards) Delete(w http.ResponseWriter, r *http.Request) {
	boardID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	if err := h.remove.Execute(r.Context(), boardID); err != nil {
		if respondDomainError(w, err, errorIDs{BoardID: boardID}) {
			return
		}
		log.Printf("delete board %d: %v", boardID, err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	notifyBoard(h.notifier, boardID, "board_deleted")
	respondJSON(w, http.StatusNoContent, nil)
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

func newBoardDetailResponse(detail board.BoardDetail) boardDetailResponse {
	stages := make([]stageResponse, 0, len(detail.Stages))
	for _, stage := range detail.Stages {
		stages = append(stages, newStageResponse(stage))
	}

	tasks := make([]taskResponse, 0, len(detail.Tasks))
	for _, task := range detail.Tasks {
		tasks = append(tasks, newTaskResponse(task))
	}

	labels := make([]labelResponse, 0, len(detail.Labels))
	for _, label := range detail.Labels {
		labels = append(labels, newLabelResponse(label))
	}

	return boardDetailResponse{
		ID:          detail.ID,
		Name:        detail.Name,
		Description: detail.Description,
		CreatedAt:   detail.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:   detail.UpdatedAt.UTC().Format(time.RFC3339),
		Stages:      stages,
		Tasks:       tasks,
		Labels:      labels,
	}
}

func validateBoardName(w http.ResponseWriter, name string) bool {
	switch {
	case name == "":
		respondField(w, "board_name", "required")
		return false
	case utf8.RuneCountInString(name) > maxBoardNameLen:
		respondField(w, "board_name", "too_long")
		return false
	}
	return true
}

func validateDescription(w http.ResponseWriter, description string) bool {
	if utf8.RuneCountInString(description) > maxDescriptionLen {
		respondField(w, "description", "too_long")
		return false
	}
	return true
}
