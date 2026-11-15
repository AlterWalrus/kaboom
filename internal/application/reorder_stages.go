package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// ReorderStages rewrites the workflow order of a board's stages.
type ReorderStages struct {
	boards board.Repository
}

// NewReorderStages wires the use case to its repository.
func NewReorderStages(boards board.Repository) *ReorderStages {
	return &ReorderStages{boards: boards}
}

// Execute validates that stageIDs is a permutation of the board's stages and
// then applies it.
func (uc *ReorderStages) Execute(ctx context.Context, boardID int64, stageIDs []int64) ([]board.StageView, error) {
	exists, err := uc.boards.BoardExists(ctx, boardID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, board.ErrBoardNotFound
	}

	stages, err := uc.boards.ListStages(ctx, boardID)
	if err != nil {
		return nil, err
	}

	existing := make([]int64, 0, len(stages))
	for _, stage := range stages {
		existing = append(existing, stage.ID)
	}

	if err := board.ValidateStageOrder(existing, stageIDs); err != nil {
		return nil, err
	}

	return uc.boards.ReorderStages(ctx, boardID, stageIDs)
}
