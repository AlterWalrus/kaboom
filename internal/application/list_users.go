package application

import (
	"context"

	"kanban-dashboard/internal/domain/user"
)

// ListUsers returns every registered user.
type ListUsers struct {
	repo user.Repository
}

// NewListUsers wires the use case to its repository.
func NewListUsers(repo user.Repository) *ListUsers {
	return &ListUsers{repo: repo}
}

// Execute queries and returns all users ordered by user_name.
func (uc *ListUsers) Execute(ctx context.Context) ([]user.User, error) {
	return uc.repo.List(ctx)
}
