package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// UpdateTask edits the fields of a task without changing its stage.
type UpdateTask struct {
	boards board.Repository
}

// NewUpdateTask wires the use case to its repository.
func NewUpdateTask(boards board.Repository) *UpdateTask {
	return &UpdateTask{boards: boards}
}

// UpdateTaskInput carries the fields that were present in the request. For
// assignee_id there are three states: absent (AssigneeSet false), a user id, or
// an explicit null (AssigneeSet true, AssigneeID nil) that unassigns.
type UpdateTaskInput struct {
	TaskID      int64
	Title       *string
	Description *string
	PriorityID  *int64
	AssigneeSet bool
	AssigneeID  *int64
	Position    *int
	UserID      int64
}

// Execute validates the new references and applies the patch.
func (uc *UpdateTask) Execute(ctx context.Context, in UpdateTaskInput) (board.Task, error) {
	if in.PriorityID != nil {
		if _, err := uc.boards.FindPriority(ctx, *in.PriorityID); err != nil {
			return board.Task{}, err
		}
	}

	if in.AssigneeSet && in.AssigneeID != nil {
		if _, err := uc.boards.FindAssignee(ctx, *in.AssigneeID); err != nil {
			return board.Task{}, err
		}
	}

	return uc.boards.UpdateTask(ctx, in.TaskID, board.TaskPatch{
		Title:       in.Title,
		Description: in.Description,
		PriorityID:  in.PriorityID,
		AssigneeID:  in.AssigneeID,
		Unassign:    in.AssigneeSet && in.AssigneeID == nil,
		Position:    in.Position,
	}, in.UserID)
}
