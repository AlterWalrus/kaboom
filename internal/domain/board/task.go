package board

import "time"

// Priority is a catalogue entry attached to a task. Level orders the catalogue
// from lowest to highest and is what the backend compares; Name is the Spanish
// label the frontend shows.
type Priority struct {
	ID    int64
	Name  string
	Level int
	Color string
}

// Assignee is the user a task is assigned to. Only the fields a board screen
// needs are carried here, so a password hash can never leak through a task.
type Assignee struct {
	ID   int64
	Name string
}

// Task is a unit of work inside a stage. Position is dense (0..n-1) within its
// stage and defines the order inside the column.
type Task struct {
	ID          int64
	BoardID     int64
	StageID     int64
	Title       string
	Description string
	Position    int
	Priority    Priority
	Assignee    *Assignee
	Labels      []Label
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// TaskPatch carries the fields present in a partial update. A nil pointer means
// "leave it alone"; Unassign is the explicit null that clears assignee_id.
type TaskPatch struct {
	Title       *string
	Description *string
	PriorityID  *int64
	AssigneeID  *int64
	Unassign    bool
	Position    *int
}

// ClampPosition keeps an insertion index inside 0..length, so a client asking
// for position 99 of a three task column lands at the end instead of leaving a
// gap.
func ClampPosition(position, length int) int {
	switch {
	case position < 0:
		return 0
	case position > length:
		return length
	default:
		return position
	}
}
