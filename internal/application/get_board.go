package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// GetBoard loads one board with its stages, tasks and labels.
type GetBoard struct {
	boards board.BoardRepository
}

// NewGetBoard wires the use case to its repository.
func NewGetBoard(boards board.BoardRepository) *GetBoard {
	return &GetBoard{boards: boards}
}

// Execute returns the board screen payload.
func (uc *GetBoard) Execute(ctx context.Context, boardID int64) (board.BoardDetail, error) {
	return uc.boards.FindBoardDetail(ctx, boardID)
}
