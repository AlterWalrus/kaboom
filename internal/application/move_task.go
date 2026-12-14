package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// MoveTask changes a task's stage, or reorders it inside its current stage.
type MoveTask struct {
	boards board.TaskRepository
}

// NewMoveTask wires the use case to its repository.
func NewMoveTask(boards board.TaskRepository) *MoveTask {
	return &MoveTask{boards: boards}
}

// MoveTaskInput is what the HTTP layer passes in. A nil Position appends to the
// target stage when the stage changes; on a same-stage move it means "keep the
// current order". UserID records who moved the task.
type MoveTaskInput struct {
	TaskID   int64
	StageID  int64
	Position *int
	UserID   int64
}

// Execute delegates to the repository, which reads the locked snapshot, asks the
// board.PlanMove domain service for the decision and persists the plan inside
// one transaction.
func (uc *MoveTask) Execute(ctx context.Context, in MoveTaskInput) (board.Task, error) {
	return uc.boards.MoveTask(ctx, in.TaskID, in.StageID, in.Position, in.UserID)
}
