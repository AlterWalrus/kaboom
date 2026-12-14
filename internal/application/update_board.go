package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// UpdateBoard edits the name and the description of a board.
type UpdateBoard struct {
	boards board.BoardRepository
}

// NewUpdateBoard wires the use case to its repository.
func NewUpdateBoard(boards board.BoardRepository) *UpdateBoard {
	return &UpdateBoard{boards: boards}
}

// UpdateBoardInput carries the fields that were present in the request: nil
// means "leave it alone", which is what makes PUT partial.
type UpdateBoardInput struct {
	BoardID     int64
	Name        *string
	Description *string
	UserID      int64
}

// Execute writes the present fields and returns the full board detail, so the
// frontend can refresh the screen from the response alone.
func (uc *UpdateBoard) Execute(ctx context.Context, in UpdateBoardInput) (board.BoardDetail, error) {
	if err := uc.boards.UpdateBoard(ctx, in.BoardID, in.Name, in.Description, in.UserID); err != nil {
		return board.BoardDetail{}, err
	}

	return uc.boards.FindBoardDetail(ctx, in.BoardID)
}
