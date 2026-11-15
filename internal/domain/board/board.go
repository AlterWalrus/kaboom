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

// BoardDetail is the read model behind the board screen: the board and its
// children in one flat payload. Tasks are not nested inside stages, so the
// frontend groups them by stage_id.
type BoardDetail struct {
	Board
	Stages []StageView
	Tasks  []Task
	Labels []Label
}
