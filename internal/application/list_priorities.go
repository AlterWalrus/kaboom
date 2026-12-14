package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// ListPriorities returns the catalogue of priorities ordered by level.
type ListPriorities struct {
	repo board.PriorityRepository
}

// NewListPriorities wires the use case to its repository.
func NewListPriorities(repo board.PriorityRepository) *ListPriorities {
	return &ListPriorities{repo: repo}
}

// Execute queries and returns all priorities.
func (uc *ListPriorities) Execute(ctx context.Context) ([]board.Priority, error) {
	return uc.repo.ListPriorities(ctx)
}