package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// ListBoardMovements returns every stage change recorded for the board's live
// tasks, newest first.
type ListBoardMovements struct {
	boards board.HistoryRepository
}

// NewListBoardMovements wires the use case to its repository.
func NewListBoardMovements(boards board.HistoryRepository) *ListBoardMovements {
	return &ListBoardMovements{boards: boards}
}

// Execute reads the board history.
func (uc *ListBoardMovements) Execute(ctx context.Context, boardID int64) ([]board.Movement, error) {
	return uc.boards.ListMovements(ctx, boardID)
}
