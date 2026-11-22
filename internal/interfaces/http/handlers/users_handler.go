package handlers

import (
	"net/http"
	"time"

	"kanban-dashboard/internal/application"
	"kanban-dashboard/internal/domain/board"
)

// userResponse is the JSON representation of a user.
type userResponse struct {
	ID        int64  `json:"id"`
	UserName  string `json:"user_name"`
	Email     string `json:"email"`
	CreatedAt string `json:"created_at"`
}

func newUserResponse(u board.User) userResponse {
	return userResponse{
		ID:        u.ID,
		UserName:  u.UserName,
		Email:     u.Email,
		CreatedAt: u.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// Users serves the user endpoints.
type Users struct {
	list *application.ListUsers
}

// NewUsers builds the handler with its use case.
func NewUsers(list *application.ListUsers) *Users {
	return &Users{list: list}
}

// List handles GET /users.
func (h *Users) List(w http.ResponseWriter, r *http.Request) {
	users, err := h.list.Execute(r.Context())
	if err != nil {
		RespondError(w, http.StatusInternalServerError, CodeInternalError, nil)
		return
	}

	response := make([]userResponse, len(users))
	for i, u := range users {
		response[i] = newUserResponse(u)
	}

	respondJSON(w, http.StatusOK, response)
}