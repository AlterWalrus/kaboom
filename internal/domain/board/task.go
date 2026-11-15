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
