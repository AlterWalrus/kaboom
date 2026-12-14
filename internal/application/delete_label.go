package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// DeleteLabel removes a label.
type DeleteLabel struct {
	repo board.LabelRepository
}

// NewDeleteLabel builds the use case.
func NewDeleteLabel(repo board.LabelRepository) *DeleteLabel {
	return &DeleteLabel{repo: repo}
}

// Execute removes the label by id and records the actor.
func (uc *DeleteLabel) Execute(ctx context.Context, labelID int64, userID int64) error {
	return uc.repo.DeleteLabel(ctx, labelID, userID)
}
