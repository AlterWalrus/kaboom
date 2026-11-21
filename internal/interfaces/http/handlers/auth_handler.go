package handlers

import (
	"errors"
	"net/http"

	"kanban-dashboard/internal/application"
	"kanban-dashboard/internal/domain/board"
)

// Auth serves the authentication and session endpoints.
type Auth struct {
	getCurrentUser *application.GetCurrentUser
}

// NewAuth builds the handler with its use case.
func NewAuth(getCurrentUser *application.GetCurrentUser) *Auth {
	return &Auth{getCurrentUser: getCurrentUser}
}

// Me handles GET /auth/me.
func (h *Auth) Me(w http.ResponseWriter, r *http.Request) {
	user, err := h.getCurrentUser.Execute(r.Context())
	if errors.Is(err, board.ErrUserNotFound) {
		RespondError(w, http.StatusNotFound, CodeNotFound, nil)
		return
	}
	if err != nil {
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	respondJSON(w, http.StatusOK, newUserResponse(user))
}