package board

import "time"

// Board is the aggregate root of a Kanban board. It owns its stages and tasks,
// which means every read must filter soft-deleted rows out.
type Board struct {
	ID          int64
	Name        string
	Description string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	DeletedAt   *time.Time
}

// BoardSummary is the read model behind the board list: a board plus the
// counters the home screen needs, without loading stages and tasks.
type BoardSummary struct {
	Board
	StageCount int
	TaskCount  int
}
