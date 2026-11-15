package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// ListBoards returns the boards shown on the home screen.
type ListBoards struct {
	boards board.Repository
}

// NewListBoards wires the use case to its repository.
func NewListBoards(boards board.Repository) *ListBoards {
	return &ListBoards{boards: boards}
}

// Execute returns every live board as a summary, newest first.
func (uc *ListBoards) Execute(ctx context.Context) ([]board.BoardSummary, error) {
	return uc.boards.List(ctx)
}
