package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// ReplaceTaskLabels swaps a task's whole label set for the given ids.
type ReplaceTaskLabels struct {
	boards board.TaskRepository
}

// NewReplaceTaskLabels wires the use case to its repository.
func NewReplaceTaskLabels(boards board.TaskRepository) *ReplaceTaskLabels {
	return &ReplaceTaskLabels{boards: boards}
}

// ReplaceTaskLabelsInput is what the HTTP layer passes in.
type ReplaceTaskLabelsInput struct {
	TaskID   int64
	LabelIDs []int64
}

// Execute detaches the current labels and links the requested ones.
func (uc *ReplaceTaskLabels) Execute(ctx context.Context, in ReplaceTaskLabelsInput) (board.Task, error) {
	return uc.boards.ReplaceTaskLabels(ctx, in.TaskID, in.LabelIDs)
}
