package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// ListTaskMovements returns the stage changes of one live task, newest first.
type ListTaskMovements struct {
	boards board.HistoryRepository
}

// NewListTaskMovements wires the use case to its repository.
func NewListTaskMovements(boards board.HistoryRepository) *ListTaskMovements {
	return &ListTaskMovements{boards: boards}
}

// Execute reads the task history.
func (uc *ListTaskMovements) Execute(ctx context.Context, taskID int64) ([]board.Movement, error) {
	return uc.boards.ListTaskMovements(ctx, taskID)
}
