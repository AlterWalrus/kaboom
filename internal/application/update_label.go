package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// UpdateLabel updates a label's name or color.
type UpdateLabel struct {
	repo board.LabelRepository
}

// NewUpdateLabel builds the use case.
func NewUpdateLabel(repo board.LabelRepository) *UpdateLabel {
	return &UpdateLabel{repo: repo}
}

// Execute modifies the label.
func (uc *UpdateLabel) Execute(ctx context.Context, labelID int64, name, color *string) (board.Label, error) {
	return uc.repo.UpdateLabel(ctx, labelID, name, color)
}