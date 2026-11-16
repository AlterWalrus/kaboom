package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// MoveTask changes a task's stage, or reorders it inside its current stage.
type MoveTask struct {
	boards board.Repository
}

// NewMoveTask wires the use case to its repository.
func NewMoveTask(boards board.Repository) *MoveTask {
	return &MoveTask{boards: boards}
}

// MoveTaskInput is what the HTTP layer passes in. A nil Position appends to the
// target stage when the stage changes; on a same-stage move it means "keep the
// current order". UserID records who moved the task; it is nil until
// authentication exists.
type MoveTaskInput struct {
	TaskID   int64
	StageID  int64
	Position *int
	UserID   *int64
}

// Execute delegates the WIP check and the renumbering to the repository, which
// runs them inside one transaction.
func (uc *MoveTask) Execute(ctx context.Context, in MoveTaskInput) (board.Task, error) {
	return uc.boards.MoveTask(ctx, in.TaskID, in.StageID, in.Position, in.UserID)
}
