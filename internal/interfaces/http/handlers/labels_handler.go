package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"

	"kanban-dashboard/internal/application"
	"kanban-dashboard/internal/domain/board"
)

var hexColorRegex = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// Labels serves label endpoints.
type Labels struct {
	update *application.UpdateLabel
	delete *application.DeleteLabel
}

// NewLabels builds the handler.
func NewLabels(update *application.UpdateLabel, delete *application.DeleteLabel) *Labels {
	return &Labels{update: update, delete: delete}
}

type updateLabelRequest struct {
	Name  *string `json:"name"`
	Color *string `json:"color"`
}

// Update handles PUT /labels/{id}.
func (h *Labels) Update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		RespondError(w, http.StatusNotFound, CodeNotFound, nil)
		return
	}

	var req updateLabelRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		RespondError(w, http.StatusBadRequest, CodeValidationError, nil)
		return
	}

	if req.Name != nil && (len(*req.Name) < 1 || len(*req.Name) > 50) {
		RespondError(w, http.StatusBadRequest, CodeValidationError, nil)
		return
	}
	if req.Color != nil && !hexColorRegex.MatchString(*req.Color) {
		RespondError(w, http.StatusBadRequest, CodeValidationError, nil)
		return
	}

	label, err := h.update.Execute(r.Context(), id, req.Name, req.Color)
	if errors.Is(err, board.ErrLabelNotFound) {
		RespondError(w, http.StatusNotFound, "label_not_found", nil)
		return
	}
	if errors.Is(err, board.ErrLabelNameTaken) {
		RespondError(w, http.StatusConflict, "label_name_taken", nil)
		return
	}
	if err != nil {
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	respondJSON(w, http.StatusOK, labelResponse{
		ID:      label.ID,
		BoardID: label.BoardID,
		Name:    label.Name,
		Color:   label.Color,
	})
}

// Delete handles DELETE /labels/{id}.
func (h *Labels) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		RespondError(w, http.StatusNotFound, CodeNotFound, nil)
		return
	}

	err = h.delete.Execute(r.Context(), id)
	if errors.Is(err, board.ErrLabelNotFound) {
		RespondError(w, http.StatusNotFound, "label_not_found", nil)
		return
	}
	if err != nil {
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}