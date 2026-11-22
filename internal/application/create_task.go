package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// defaultPriorityID is Media, the catalogue entry every task starts with.
const defaultPriorityID = 2

// CreateTask adds a task to a stage. The board is derived from the stage, so a
// client can never create a task in another board's stage.
type CreateTask struct {
	boards board.Repository
}

// NewCreateTask wires the use case to its repository.
func NewCreateTask(boards board.Repository) *CreateTask {
	return &CreateTask{boards: boards}
}

// CreateTaskInput is what the HTTP layer passes in. Nil pointers mean the field
// was omitted: priority falls back to Media, assignee means unassigned and
// position means append.
type CreateTaskInput struct {
	StageID     int64
	Title       string
	Description string
	PriorityID  *int64
	AssigneeID  *int64
	LabelIDs    []int64
	Position    *int
	UserID      int64
}

// Execute validates the references the task needs and stores it.
func (uc *CreateTask) Execute(ctx context.Context, in CreateTaskInput) (board.Task, error) {
	stage, err := uc.boards.FindStage(ctx, in.StageID)
	if err != nil {
		return board.Task{}, err
	}

	priorityID := int64(defaultPriorityID)
	if in.PriorityID != nil {
		priorityID = *in.PriorityID
	}

	priority, err := uc.boards.FindPriority(ctx, priorityID)
	if err != nil {
		return board.Task{}, err
	}

	var assignee *board.Assignee
	if in.AssigneeID != nil {
		found, err := uc.boards.FindAssignee(ctx, *in.AssigneeID)
		if err != nil {
			return board.Task{}, err
		}
		assignee = &found
	}

	return uc.boards.CreateTask(ctx, board.Task{
		BoardID:     stage.BoardID,
		StageID:     stage.ID,
		Title:       in.Title,
		Description: in.Description,
		Priority:    priority,
		Assignee:    assignee,
	}, in.Position, in.LabelIDs, in.UserID)
}
