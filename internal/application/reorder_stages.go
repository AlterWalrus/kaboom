package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// ReorderStages rewrites the workflow order of a board's stages.
type ReorderStages struct {
	boards board.BoardRepository
	stages board.StageRepository
}

// NewReorderStages wires the use case to the two contracts it needs: the board
// for the existence check and the stages for the reorder itself.
func NewReorderStages(boards board.BoardRepository, stages board.StageRepository) *ReorderStages {
	return &ReorderStages{boards: boards, stages: stages}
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

	stages, err := uc.stages.ListStages(ctx, boardID)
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

	return uc.stages.ReorderStages(ctx, boardID, stageIDs)
}
