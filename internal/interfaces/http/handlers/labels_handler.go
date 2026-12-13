package handlers

import (
	"log"
	"net/http"
	"regexp"
	"unicode/utf8"

	"kanban-dashboard/internal/application"
)

var hexColorRegex = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

const (
	maxLabelNameLen   = 50
	defaultLabelColor = "#888888"
)

// Labels serves label endpoints.
type Labels struct {
	create   *application.CreateLabel
	update   *application.UpdateLabel
	delete   *application.DeleteLabel
	notifier BoardNotifier
}

// SetNotifier attaches a real-time broadcaster for label mutations.
func (h *Labels) SetNotifier(n BoardNotifier) { h.notifier = n }

// NewLabels builds the handler.
func NewLabels(create *application.CreateLabel, update *application.UpdateLabel, delete *application.DeleteLabel) *Labels {
	return &Labels{create: create, update: update, delete: delete}
}

type createLabelRequest struct {
	Name  *string `json:"name"`
	Color *string `json:"color"`
}

// Create answers POST /boards/{id}/labels.
func (h *Labels) Create(w http.ResponseWriter, r *http.Request) {
	boardID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	var req createLabelRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	name := ""
	if req.Name != nil {
		name = *req.Name
	}
	switch {
	case name == "":
		respondField(w, "name", "required")
		return
	case utf8.RuneCountInString(name) > maxLabelNameLen:
		respondField(w, "name", "too_long")
		return
	}

	color := defaultLabelColor
	if req.Color != nil {
		if !hexColorRegex.MatchString(*req.Color) {
			respondField(w, "color", "invalid_format")
			return
		}
		color = *req.Color
	}

	label, err := h.create.Execute(r.Context(), application.CreateLabelInput{
		BoardID: boardID,
		Name:    name,
		Color:   color,
		UserID:  currentUserID(r),
	})
	if err != nil {
		if respondDomainError(w, err, errorIDs{BoardID: boardID}) {
			return
		}
		log.Printf("create label: %v", err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	notifyBoard(h.notifier, boardID, "label_created")
	respondJSON(w, http.StatusCreated, newLabelResponse(label))
}

type updateLabelRequest struct {
	Name  *string `json:"name"`
	Color *string `json:"color"`
}

// Update handles PUT /labels/{id}.
func (h *Labels) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	var req updateLabelRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	if req.Name != nil {
		switch {
		case *req.Name == "":
			respondField(w, "name", "required")
			return
		case utf8.RuneCountInString(*req.Name) > maxLabelNameLen:
			respondField(w, "name", "too_long")
			return
		}
	}
	if req.Color != nil && !hexColorRegex.MatchString(*req.Color) {
		respondField(w, "color", "invalid_format")
		return
	}

	label, err := h.update.Execute(r.Context(), id, req.Name, req.Color)
	if err != nil {
		if respondDomainError(w, err, errorIDs{LabelID: id}) {
			return
		}
		log.Printf("update label: %v", err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	notifyBoard(h.notifier, label.BoardID, "label_updated")
	respondJSON(w, http.StatusOK, newLabelResponse(label))
}

// Delete handles DELETE /labels/{id}.
func (h *Labels) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	err := h.delete.Execute(r.Context(), id, currentUserID(r))
	if err != nil {
		if respondDomainError(w, err, errorIDs{LabelID: id}) {
			return
		}
		log.Printf("delete label: %v", err)
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	notifyBoard(h.notifier, 0, "label_deleted")
	w.WriteHeader(http.StatusNoContent)
}
