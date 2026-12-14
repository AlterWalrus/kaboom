package board

import (
	"errors"
	"testing"
)

func moveState() MoveState {
	return MoveState{
		CurrentStageID: 1,
		CurrentBoardID: 9,
		TargetBoardID:  9,
		TargetWipLimit: 0,
		CurrentOrder:   []int64{10, 11},
		TargetOrder:    []int64{20, 21},
	}
}

func positionOf(value int) *int {
	return &value
}

func equalIDs(got, want []int64) bool {
	if len(got) != len(want) {
		return false
	}
	for index := range want {
		if got[index] != want[index] {
			return false
		}
	}
	return true
}

func TestPlanMoveToAnotherStage(t *testing.T) {
	plan, err := PlanMove(
		MoveCommand{TaskID: 10, TargetStageID: 2},
		moveState(),
	)
	if err != nil {
		t.Fatalf("PlanMove returned error: %v", err)
	}

	if !plan.StageChanged {
		t.Error("StageChanged = false, want true")
	}
	if plan.Skip {
		t.Error("Skip = true, want false")
	}
	if plan.Position != 2 {
		t.Errorf("Position = %d, want the end of the target (2)", plan.Position)
	}
	if !equalIDs(plan.TargetOrder, []int64{20, 21, 10}) {
		t.Errorf("TargetOrder = %v, want [20 21 10]", plan.TargetOrder)
	}
	if !equalIDs(plan.SourceOrder, []int64{11}) {
		t.Errorf("SourceOrder = %v, want [11]", plan.SourceOrder)
	}
}

func TestPlanMoveUsesTheRequestedPosition(t *testing.T) {
	tests := []struct {
		name     string
		position int
		want     []int64
	}{
		{"the head", 0, []int64{10, 20, 21}},
		{"the middle", 1, []int64{20, 10, 21}},
		{"the end", 2, []int64{20, 21, 10}},
		{"past the end is clamped", 99, []int64{20, 21, 10}},
		{"a negative index is clamped", -1, []int64{10, 20, 21}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, err := PlanMove(
				MoveCommand{TaskID: 10, TargetStageID: 2, Position: positionOf(tt.position)},
				moveState(),
			)
			if err != nil {
				t.Fatalf("PlanMove returned error: %v", err)
			}
			if !equalIDs(plan.TargetOrder, tt.want) {
				t.Fatalf("TargetOrder = %v, want %v", plan.TargetOrder, tt.want)
			}
			if plan.Position != indexOf(tt.want, 10) {
				t.Errorf("Position = %d, want %d", plan.Position, indexOf(tt.want, 10))
			}
		})
	}
}

func TestPlanMoveEnforcesTheWipLimit(t *testing.T) {
	state := moveState()
	state.TargetWipLimit = 2 // the target already holds two tasks

	_, err := PlanMove(MoveCommand{TaskID: 10, TargetStageID: 2}, state)

	var reached *WipLimitReachedError
	if !errors.As(err, &reached) {
		t.Fatalf("PlanMove returned %v, want *WipLimitReachedError", err)
	}
	if reached.StageID != 2 || reached.Limit != 2 || reached.Current != 2 {
		t.Errorf("error = %+v, want stage 2 with limit 2 and current 2", reached)
	}
}

func TestPlanMoveAllowsTheLastFreeSlot(t *testing.T) {
	state := moveState()
	state.TargetWipLimit = 2
	state.TargetOrder = []int64{20}

	plan, err := PlanMove(MoveCommand{TaskID: 10, TargetStageID: 2}, state)
	if err != nil {
		t.Fatalf("PlanMove returned error: %v", err)
	}
	if !equalIDs(plan.TargetOrder, []int64{20, 10}) {
		t.Errorf("TargetOrder = %v, want [20 10]", plan.TargetOrder)
	}
}

func TestPlanMoveIgnoresTheWipLimitWhenUnlimited(t *testing.T) {
	state := moveState()
	state.TargetWipLimit = 0
	state.TargetOrder = []int64{20, 21, 22, 23, 24}

	plan, err := PlanMove(MoveCommand{TaskID: 10, TargetStageID: 2}, state)
	if err != nil {
		t.Fatalf("PlanMove returned error: %v", err)
	}
	if len(plan.TargetOrder) != 6 {
		t.Fatalf("TargetOrder = %v, want six tasks", plan.TargetOrder)
	}
}

func TestPlanMoveRejectsAStageFromAnotherBoard(t *testing.T) {
	state := moveState()
	state.TargetBoardID = 8

	_, err := PlanMove(MoveCommand{TaskID: 10, TargetStageID: 2}, state)

	var foreign *StageNotInBoardError
	if !errors.As(err, &foreign) {
		t.Fatalf("PlanMove returned %v, want *StageNotInBoardError", err)
	}
	if foreign.StageID != 2 {
		t.Errorf("StageID = %d, want 2", foreign.StageID)
	}
}

func TestPlanMoveReorderInsideTheCurrentStage(t *testing.T) {
	state := moveState()
	state.CurrentStageID = 2
	state.TargetWipLimit = 1 // at the limit, yet the task is already counted
	state.CurrentOrder = []int64{10, 20}
	state.TargetOrder = []int64{10, 20}

	plan, err := PlanMove(
		MoveCommand{TaskID: 20, TargetStageID: 2, Position: positionOf(0)},
		state,
	)
	if err != nil {
		t.Fatalf("a same-stage reorder must ignore the WIP limit: %v", err)
	}

	if plan.StageChanged {
		t.Error("StageChanged = true, want false")
	}
	if plan.SourceOrder != nil {
		t.Errorf("SourceOrder = %v, want nil", plan.SourceOrder)
	}
	if !equalIDs(plan.TargetOrder, []int64{20, 10}) {
		t.Errorf("TargetOrder = %v, want [20 10]", plan.TargetOrder)
	}
	if plan.Position != 0 {
		t.Errorf("Position = %d, want 0", plan.Position)
	}
}

func TestPlanMoveSameStageWithoutPositionIsANoOp(t *testing.T) {
	state := moveState()
	state.CurrentStageID = 2
	state.TargetWipLimit = 0
	state.CurrentOrder = []int64{10, 20}
	state.TargetOrder = []int64{10, 20}

	plan, err := PlanMove(MoveCommand{TaskID: 20, TargetStageID: 2}, state)
	if err != nil {
		t.Fatalf("PlanMove returned error: %v", err)
	}

	if !plan.Skip {
		t.Error("Skip = false, want true")
	}
	if plan.StageChanged {
		t.Error("StageChanged = true, want false")
	}
	if plan.Position != 1 {
		t.Errorf("Position = %d, want the current index (1)", plan.Position)
	}
	if plan.TargetOrder != nil || plan.SourceOrder != nil {
		t.Errorf("a skipped move must plan no renumber, got %+v", plan)
	}
}

func TestPlanMoveDoesNotDuplicateTheMovingTask(t *testing.T) {
	state := moveState()
	state.CurrentStageID = 2
	state.CurrentOrder = []int64{10, 20}
	// A target order that still contains the task, as a same-stage move sees it.
	state.TargetOrder = []int64{10, 20}

	plan, err := PlanMove(
		MoveCommand{TaskID: 20, TargetStageID: 2, Position: positionOf(1)},
		state,
	)
	if err != nil {
		t.Fatalf("PlanMove returned error: %v", err)
	}
	if !equalIDs(plan.TargetOrder, []int64{10, 20}) {
		t.Errorf("TargetOrder = %v, want [10 20] with no duplicate", plan.TargetOrder)
	}
}

func TestPlanMoveDoesNotMutateTheSnapshot(t *testing.T) {
	state := moveState()

	if _, err := PlanMove(MoveCommand{TaskID: 10, TargetStageID: 2}, state); err != nil {
		t.Fatalf("PlanMove returned error: %v", err)
	}

	if !equalIDs(state.CurrentOrder, []int64{10, 11}) {
		t.Errorf("CurrentOrder was mutated: %v", state.CurrentOrder)
	}
	if !equalIDs(state.TargetOrder, []int64{20, 21}) {
		t.Errorf("TargetOrder was mutated: %v", state.TargetOrder)
	}
}
