package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// GetCurrentUser returns the currently authenticated user.
type GetCurrentUser struct {
	repo board.Repository
}

// NewGetCurrentUser wires the use case to its repository.
func NewGetCurrentUser(repo board.Repository) *GetCurrentUser {
	return &GetCurrentUser{repo: repo}
}

// Execute returns the user carried by the request context. The auth middleware
// resolves the bearer token to an id before the handler runs.
func (uc *GetCurrentUser) Execute(ctx context.Context) (board.User, error) {
	userID, ok := UserIDFromContext(ctx)
	if !ok {
		return board.User{}, ErrUnauthenticated
	}

	return uc.repo.FindUser(ctx, userID)
}
