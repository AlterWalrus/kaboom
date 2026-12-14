package application

import (
	"context"

	"kanban-dashboard/internal/domain/user"
)

// GetCurrentUser returns the currently authenticated user.
type GetCurrentUser struct {
	repo user.Repository
}

// NewGetCurrentUser wires the use case to its repository.
func NewGetCurrentUser(repo user.Repository) *GetCurrentUser {
	return &GetCurrentUser{repo: repo}
}

// Execute returns the user carried by the request context. The auth middleware
// resolves the bearer token to an id before the handler runs.
func (uc *GetCurrentUser) Execute(ctx context.Context) (user.User, error) {
	userID, ok := UserIDFromContext(ctx)
	if !ok {
		return user.User{}, ErrUnauthenticated
	}

	return uc.repo.Find(ctx, userID)
}
