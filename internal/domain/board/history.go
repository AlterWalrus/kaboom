package board

import "time"

// Action types written to action_log. They are part of the API contract, so
// they stay in English and match the database enum.
const (
	ActionBoardCreated = "board_created"
	ActionBoardUpdated = "board_updated"

	ActionStageCreated = "stage_created"
	ActionStageUpdated = "stage_updated"
	ActionStageDeleted = "stage_deleted"

	ActionTaskCreated  = "task_created"
	ActionTaskUpdated  = "task_updated"
	ActionTaskMoved    = "task_moved"
	ActionTaskDeleted  = "task_deleted"
	ActionTaskAssigned = "task_assigned"

	ActionLabelAdded   = "label_added"
	ActionLabelRemoved = "label_removed"
)

// StageRef is the minimal stage identity a history entry shows: enough to
// render "Backlog → En Progreso" without a second lookup.
type StageRef struct {
	ID   int64
	Name string
}

// Actor is the user behind a recorded action. The write endpoints record the
// authenticated actor, so API-written history always carries one; only rows
// written outside the API (seeded history) have a nil actor.
type Actor struct {
	ID   int64
	Name string
}

// Movement is one recorded stage change of a task. From is nil when the source
// stage is unknown; the move endpoint always knows it, so this is a safety net
// for rows written outside the API.
type Movement struct {
	ID        int64
	TaskID    int64
	TaskTitle string
	From      *StageRef
	To        StageRef
	User      *Actor
	MovedAt   time.Time
}

// Activity is one entry of a board's action log. Payload is the raw JSON object
// stored with the action, so the frontend decides how much detail to show.
type Activity struct {
	ID         int64
	BoardID    int64
	TaskID     *int64
	User       *Actor
	ActionType string
	Payload    []byte
	CreatedAt  time.Time
}
