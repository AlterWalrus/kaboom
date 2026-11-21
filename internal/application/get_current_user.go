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

// Execute returns the active user. In the current phase without auth tokens,
// it resolves to the default root user (id: 1).
func (uc *GetCurrentUser) Execute(ctx context.Context) (board.User, error) {
	const defaultUserID = 1
	return uc.repo.FindUser(ctx, defaultUserID)
}