package board

import "time"

// WipLimit is the maximum number of live tasks a stage may hold. Zero means
// unlimited: there is no way to express "no tasks allowed".
type WipLimit int

// WouldExclude reports whether the limit is too low for the tasks already in
// the stage, which is what makes lowering it a conflict instead of an update.
func (l WipLimit) WouldExclude(tasks int) bool {
	return l > 0 && int(l) < tasks
}

// Reached reports whether the stage already holds its limit, which is what
// blocks a task from entering it. Zero means unlimited, so it is never reached.
func (l WipLimit) Reached(tasks int) bool {
	return l > 0 && tasks >= int(l)
}

// AdmissionError reports whether one more task fits in the stage: nil when it
// does, the conflict error the API answers with otherwise. Both task creation
// and task movement ask this question, and both must answer it the same way.
func (l WipLimit) AdmissionError(stageID int64, tasks int) error {
	if !l.Reached(tasks) {
		return nil
	}
	return &WipLimitReachedError{StageID: stageID, Limit: int(l), Current: tasks}
}

// Stage is a workflow step of a board. Position is dense (0..n-1) and unique
// per board; it is what defines the workflow order.
type Stage struct {
	ID        int64
	BoardID   int64
	Name      string
	Position  int
	WipLimit  WipLimit
	CreatedAt time.Time
	UpdatedAt time.Time
}

// StageView is a stage plus the live task counter the API exposes.
type StageView struct {
	Stage
	TaskCount int
}
