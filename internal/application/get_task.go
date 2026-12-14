package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// GetTask returns one task, expanded.
type GetTask struct {
	boards board.TaskRepository
}

// NewGetTask wires the use case to its repository.
func NewGetTask(boards board.TaskRepository) *GetTask {
	return &GetTask{boards: boards}
}

// Execute loads the task.
func (uc *GetTask) Execute(ctx context.Context, taskID int64) (board.Task, error) {
	return uc.boards.FindTask(ctx, taskID)
}
