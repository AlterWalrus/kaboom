package board

// MoveCommand is a request to move a task, or to reorder it inside its current
// stage. A nil Position means "append" on a stage change and "keep the current
// order" on a same-stage move.
type MoveCommand struct {
	TaskID        int64
	TargetStageID int64
	Position      *int
}

// MoveState is the snapshot the move decision runs on. The repository reads it
// inside the transaction that holds the stage locks, so PlanMove never guesses:
// it decides on rows nobody else can touch until the plan is persisted.
type MoveState struct {
	// CurrentStageID is the stage the task is in right now.
	CurrentStageID int64
	// CurrentBoardID and TargetBoardID are the owners of both stages. A task can
	// only travel inside its own board.
	CurrentBoardID int64
	TargetBoardID  int64
	// TargetWipLimit is the limit of the target stage, zero meaning unlimited.
	TargetWipLimit WipLimit
	// CurrentOrder and TargetOrder are the live task ids of each stage, in
	// position order. They are the same order when both stages are the same.
	CurrentOrder []int64
	TargetOrder  []int64
}

// MovePlan is the decision PlanMove returns. The repository only persists it:
// it does not decide whether the move is legal nor where the task lands.
type MovePlan struct {
	// Skip means there is nothing to persist: the task is already in the target
	// stage and no new index was requested.
	Skip bool
	// StageChanged reports whether the task actually changes stage, which is
	// what makes the movement record and the source renumbering necessary.
	StageChanged bool
	// Position is the index the task takes inside the target stage.
	Position int
	// TargetOrder is the full new order of the target stage.
	TargetOrder []int64
	// SourceOrder is the full new order of the source stage, without the task.
	// It is nil when the stage did not change.
	SourceOrder []int64
}

// PlanMove is the domain service behind the star rule: it decides whether a
// move is allowed and what each affected stage looks like afterwards.
//
// It is a pure function on purpose. The atomicity (locks and one transaction)
// belongs to the repository, but the business rule that a stage cannot exceed
// its WIP limit lives here, where it can be tested without a database.
func PlanMove(cmd MoveCommand, state MoveState) (MovePlan, error) {
	if state.TargetBoardID != state.CurrentBoardID {
		return MovePlan{}, &StageNotInBoardError{StageID: cmd.TargetStageID}
	}

	changed := cmd.TargetStageID != state.CurrentStageID

	// Same stage and no index: the task is already where it was asked to be.
	if !changed && cmd.Position == nil {
		return MovePlan{Skip: true, Position: indexOf(state.CurrentOrder, cmd.TaskID)}, nil
	}

	// The target without the task: it is already there on a same-stage reorder
	// and absent from it on a real move.
	target := RemoveID(state.TargetOrder, cmd.TaskID)

	if changed {
		if err := state.TargetWipLimit.AdmissionError(cmd.TargetStageID, len(target)); err != nil {
			return MovePlan{}, err
		}
	}

	index := len(target)
	if cmd.Position != nil {
		index = ClampPosition(*cmd.Position, len(target))
	}

	plan := MovePlan{
		StageChanged: changed,
		Position:     index,
		TargetOrder:  InsertAt(target, cmd.TaskID, index),
	}
	if changed {
		plan.SourceOrder = RemoveID(state.CurrentOrder, cmd.TaskID)
	}

	return plan, nil
}

// InsertAt places id at index, clamping an out of range index like every other
// insertion. It returns a new slice and never mutates the input.
func InsertAt(ids []int64, id int64, index int) []int64 {
	index = ClampPosition(index, len(ids))

	ordered := make([]int64, 0, len(ids)+1)
	ordered = append(ordered, ids[:index]...)
	ordered = append(ordered, id)
	ordered = append(ordered, ids[index:]...)
	return ordered
}

// RemoveID returns the ids without the first occurrence of id. It returns a new
// slice and never mutates the input.
func RemoveID(ids []int64, id int64) []int64 {
	remaining := make([]int64, 0, len(ids))
	for _, candidate := range ids {
		if candidate != id {
			remaining = append(remaining, candidate)
		}
	}
	return remaining
}

// indexOf returns the position of id, or -1 when it is absent.
func indexOf(ids []int64, id int64) int {
	for index, candidate := range ids {
		if candidate == id {
			return index
		}
	}
	return -1
}
