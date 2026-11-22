package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// ListUsers returns every registered user.
type ListUsers struct {
	repo board.Repository
}

// NewListUsers wires the use case to its repository.
func NewListUsers(repo board.Repository) *ListUsers {
	return &ListUsers{repo: repo}
}

// Execute queries and returns all users ordered by user_name.
func (uc *ListUsers) Execute(ctx context.Context) ([]board.User, error) {
	return uc.repo.ListUsers(ctx)
}