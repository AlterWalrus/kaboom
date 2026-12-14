package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// UpdateStage edits the name and the WIP limit of a stage.
type UpdateStage struct {
	boards board.StageRepository
}

// NewUpdateStage wires the use case to its repository.
func NewUpdateStage(boards board.StageRepository) *UpdateStage {
	return &UpdateStage{boards: boards}
}

// UpdateStageInput carries the fields that were present in the request: nil
// means "leave it alone", which is what makes PUT partial.
type UpdateStageInput struct {
	StageID  int64
	Name     *string
	WipLimit *int
	UserID   int64
}

// Execute applies the present fields and enforces the WIP rule.
func (uc *UpdateStage) Execute(ctx context.Context, in UpdateStageInput) (board.StageView, error) {
	view, err := uc.boards.FindStage(ctx, in.StageID)
	if err != nil {
		return board.StageView{}, err
	}

	// An empty PUT changes nothing: no write, no activity entry, no bumped
	// updated_at. That keeps it consistent with the other partial updates.
	if in.Name == nil && in.WipLimit == nil {
		return view, nil
	}

	stage := view.Stage
	if in.Name != nil {
		stage.Name = *in.Name
	}
	if in.WipLimit != nil {
		stage.WipLimit = board.WipLimit(*in.WipLimit)
	}

	if stage.WipLimit.WouldExclude(view.TaskCount) {
		return board.StageView{}, &board.WipLimitExceededError{
			StageID: stage.ID,
			Limit:   int(stage.WipLimit),
			Current: view.TaskCount,
		}
	}

	return uc.boards.UpdateStage(ctx, stage, in.UserID)
}
