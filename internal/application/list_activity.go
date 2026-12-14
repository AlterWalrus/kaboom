package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// ListActivity returns the board action log, newest first.
type ListActivity struct {
	boards board.HistoryRepository
}

// NewListActivity wires the use case to its repository.
func NewListActivity(boards board.HistoryRepository) *ListActivity {
	return &ListActivity{boards: boards}
}

// Execute reads the board feed.
func (uc *ListActivity) Execute(ctx context.Context, boardID int64) ([]board.Activity, error) {
	return uc.boards.ListActivity(ctx, boardID)
}
