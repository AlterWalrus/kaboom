package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// DeleteTask soft deletes a task.
type DeleteTask struct {
	boards board.TaskRepository
}

// NewDeleteTask wires the use case to its repository.
func NewDeleteTask(boards board.TaskRepository) *DeleteTask {
	return &DeleteTask{boards: boards}
}

// Execute removes the task from the board and keeps the stage positions dense.
func (uc *DeleteTask) Execute(ctx context.Context, taskID int64, userID int64) error {
	return uc.boards.DeleteTask(ctx, taskID, userID)
}
