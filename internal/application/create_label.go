package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// CreateLabel adds a label to a board.
type CreateLabel struct {
	boards board.LabelRepository
}

// NewCreateLabel wires the use case to its repository.
func NewCreateLabel(boards board.LabelRepository) *CreateLabel {
	return &CreateLabel{boards: boards}
}

// CreateLabelInput is what the HTTP layer passes in.
type CreateLabelInput struct {
	BoardID int64
	Name    string
	Color   string
	UserID  int64
}

// Execute stores the label on its board.
func (uc *CreateLabel) Execute(ctx context.Context, in CreateLabelInput) (board.Label, error) {
	return uc.boards.CreateLabel(ctx, board.Label{
		BoardID: in.BoardID,
		Name:    in.Name,
		Color:   in.Color,
	}, in.UserID)
}
