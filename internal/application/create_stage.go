package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// CreateStage appends a stage to a board.
type CreateStage struct {
	boards board.StageRepository
}

// NewCreateStage wires the use case to its repository.
func NewCreateStage(boards board.StageRepository) *CreateStage {
	return &CreateStage{boards: boards}
}

// CreateStageInput is what the HTTP layer passes in.
type CreateStageInput struct {
	BoardID  int64
	Name     string
	WipLimit int
	UserID   int64
}

// Execute appends the stage at the end of the workflow.
func (uc *CreateStage) Execute(ctx context.Context, in CreateStageInput) (board.StageView, error) {
	return uc.boards.CreateStage(ctx, board.Stage{
		BoardID:  in.BoardID,
		Name:     in.Name,
		WipLimit: board.WipLimit(in.WipLimit),
	}, in.UserID)
}
