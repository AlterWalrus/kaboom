package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// DeleteStage removes a stage that no task or movement references.
type DeleteStage struct {
	boards board.StageRepository
}

// NewDeleteStage wires the use case to its repository.
func NewDeleteStage(boards board.StageRepository) *DeleteStage {
	return &DeleteStage{boards: boards}
}

// Execute deletes the stage and keeps the remaining positions dense.
func (uc *DeleteStage) Execute(ctx context.Context, stageID int64, userID int64) error {
	return uc.boards.DeleteStage(ctx, stageID, userID)
}
