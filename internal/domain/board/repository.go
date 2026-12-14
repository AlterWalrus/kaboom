package board

import "context"

// The persistence contracts are split per aggregate part: each use case depends
// only on the methods it actually calls. A single implementation (the MySQL
// package) may satisfy several of them, but nothing forces it to.

// BoardRepository is the persistence contract for the Board aggregate itself.
type BoardRepository interface {
	// List returns every live board as a summary, newest first.
	List(ctx context.Context) ([]BoardSummary, error)

	// FindBoardDetail returns the board screen payload: the board, its stages,
	// its live tasks and its labels, read as one consistent snapshot.
	FindBoardDetail(ctx context.Context, boardID int64) (BoardDetail, error)

	// CreateBoard stores a new board and returns it with database defaults
	// (timestamps) applied. userID is the authenticated actor recorded on the
	// activity entry.
	CreateBoard(ctx context.Context, board Board, userID int64) (Board, error)

	// UpdateBoard writes only the fields that were provided; nil means "leave it
	// alone". A missing or soft-deleted board reports ErrBoardNotFound.
	UpdateBoard(ctx context.Context, boardID int64, name, description *string, userID int64) error

	// DeleteBoard soft deletes a board: it disappears from every read while its
	// rows stay for history.
	DeleteBoard(ctx context.Context, boardID int64) error

	// BoardExists reports whether a live board exists.
	BoardExists(ctx context.Context, boardID int64) (bool, error)
}

// StageRepository is the persistence contract for a board's workflow stages.
type StageRepository interface {
	// ListStages returns the board's stages in workflow order.
	ListStages(ctx context.Context, boardID int64) ([]StageView, error)

	// FindStage returns one stage with its live task count.
	FindStage(ctx context.Context, stageID int64) (StageView, error)

	// CreateStage appends a stage at the end of the workflow.
	CreateStage(ctx context.Context, stage Stage, userID int64) (StageView, error)

	// UpdateStage persists the stage name and WIP limit. Position is not
	// touched: ordering goes through ReorderStages.
	UpdateStage(ctx context.Context, stage Stage, userID int64) (StageView, error)

	// DeleteStage removes a stage and keeps the remaining positions dense.
	DeleteStage(ctx context.Context, stageID int64, userID int64) error

	// ReorderStages rewrites positions to match the given order and returns the
	// stages in their new order.
	ReorderStages(ctx context.Context, boardID int64, stageIDs []int64) ([]StageView, error)
}

// TaskRepository is the persistence contract for tasks and their movement.
type TaskRepository interface {
	// FindTask returns one live task, expanded with priority, assignee and
	// labels. Tasks of soft-deleted boards are not found.
	FindTask(ctx context.Context, taskID int64) (Task, error)

	// CreateTask inserts a task in its stage, at the given index (nil appends),
	// and links the labels. The WIP check and the position renumbering happen
	// inside one transaction.
	CreateTask(ctx context.Context, task Task, position *int, labelIDs []int64, userID int64) (Task, error)

	// UpdateTask writes the fields present in the patch. A stage change is not
	// part of the patch: that is MoveTask's job.
	UpdateTask(ctx context.Context, taskID int64, patch TaskPatch, userID int64) (Task, error)

	// MoveTask moves a task to another stage of the same board, or reorders it
	// inside its current stage when the target is the current one. The WIP
	// decision comes from PlanMove and, together with the renumbering and the
	// movement record, is applied in one transaction.
	MoveTask(ctx context.Context, taskID, stageID int64, position *int, userID int64) (Task, error)

	// ReplaceTaskLabels swaps the task's whole label set for the given ids,
	// which must all belong to the task's board. An empty list detaches every
	// label. The task and its board must be live.
	ReplaceTaskLabels(ctx context.Context, taskID int64, labelIDs []int64) (Task, error)

	// DeleteTask soft deletes a task and keeps the remaining positions dense.
	DeleteTask(ctx context.Context, taskID int64, userID int64) error
}

// LabelRepository is the persistence contract for board scoped labels.
type LabelRepository interface {
	// CreateLabel stores a new label on a board and returns it with database
	// defaults applied. A duplicate name in the board reports
	// ErrLabelNameTaken; a missing or soft-deleted board reports
	// ErrBoardNotFound.
	CreateLabel(ctx context.Context, label Label, userID int64) (Label, error)

	// UpdateLabel modifies the name and/or color of a label. A label whose
	// board was soft deleted reports ErrLabelNotFound, like every other child.
	UpdateLabel(ctx context.Context, labelID int64, name, color *string) (Label, error)

	// DeleteLabel removes a label and records the label_removed action. A
	// label whose board was soft deleted reports ErrLabelNotFound.
	DeleteLabel(ctx context.Context, labelID int64, userID int64) error
}

// PriorityRepository is the persistence contract for the priority catalogue.
type PriorityRepository interface {
	// FindPriority returns catalogue entry, or ErrPriorityNotFound.
	FindPriority(ctx context.Context, priorityID int64) (Priority, error)

	// ListPriorities returns every catalogue entry ordered by level.
	ListPriorities(ctx context.Context) ([]Priority, error)
}

// HistoryRepository is the persistence contract for movement and activity logs.
type HistoryRepository interface {
	// ListMovements returns every stage change of the board's live tasks, newest
	// first.
	ListMovements(ctx context.Context, boardID int64) ([]Movement, error)

	// ListTaskMovements returns the stage changes of one live task, newest first.
	ListTaskMovements(ctx context.Context, taskID int64) ([]Movement, error)

	// ListActivity returns the board's action log, newest first.
	ListActivity(ctx context.Context, boardID int64) ([]Activity, error)
}

// MetricsRepository is the persistence contract for the dashboard source data.
type MetricsRepository interface {
	// LoadMetrics reads what the dashboard needs: the stages with their live
	// counts, the live tasks and the cycle spans reduced from the movement
	// history.
	LoadMetrics(ctx context.Context, boardID int64) (MetricsSource, error)
}
