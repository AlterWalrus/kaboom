package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// DeleteBoard soft deletes a board and everything reachable through it.
type DeleteBoard struct {
	boards board.BoardRepository
}

// NewDeleteBoard wires the use case to its repository.
func NewDeleteBoard(boards board.BoardRepository) *DeleteBoard {
	return &DeleteBoard{boards: boards}
}

// Execute marks the board as deleted.
func (uc *DeleteBoard) Execute(ctx context.Context, boardID int64) error {
	return uc.boards.DeleteBoard(ctx, boardID)
}
