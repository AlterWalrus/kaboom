package board

import (
	"math"
	"testing"
	"time"
)

// timeAt builds a fixed UTC timestamp, so the assertions read like the fixture.
func timeAt(hour, minute int) time.Time {
	return time.Date(2026, 11, 10, hour, minute, 0, 0, time.UTC)
}

func TestBuildMetrics(t *testing.T) {
	stages := []StageView{
		{Stage: Stage{ID: 10, Name: "Backlog", Position: 0, WipLimit: 0}, TaskCount: 1},
		{Stage: Stage{ID: 20, Name: "En curso", Position: 1, WipLimit: 2}, TaskCount: 2},
		{Stage: Stage{ID: 30, Name: "Pruebas", Position: 2, WipLimit: 3}, TaskCount: 1},
		{Stage: Stage{ID: 40, Name: "Hecho", Position: 3, WipLimit: 0}, TaskCount: 3},
	}

	tasks := []TaskPlacement{
		{TaskID: 1, StageID: 10, Position: 0, CreatedAt: timeAt(8, 0)},
		{TaskID: 2, StageID: 20, Position: 0, CreatedAt: timeAt(8, 0)},
		{TaskID: 3, StageID: 30, Position: 0, CreatedAt: timeAt(8, 0)},
		{TaskID: 4, StageID: 40, Position: 0, CreatedAt: timeAt(9, 0)},
		{TaskID: 5, StageID: 40, Position: 1, CreatedAt: timeAt(10, 0)},
		{TaskID: 6, StageID: 40, Position: 2, CreatedAt: timeAt(11, 0)},
		// A row pointing at a stage of another board: it must not poison the
		// completion average.
		{TaskID: 7, StageID: 99, Position: 0, CreatedAt: timeAt(12, 0)},
	}

	departed := timeAt(8, 0)
	entered := timeAt(17, 0)
	lateDeparture := timeAt(15, 0)
	earlyEntry := timeAt(12, 0)
	spans := []CycleSpan{
		{TaskID: 4, DepartedFirstStage: &departed, EnteredLastStage: &entered},
		// A history that says the task entered the last stage before leaving
		// the first one: the elapsed time is clamped to zero.
		{TaskID: 6, DepartedFirstStage: &lateDeparture, EnteredLastStage: &earlyEntry},
	}

	got := BuildMetrics(7, MetricsSource{Stages: stages, Tasks: tasks, Spans: spans})

	if got.BoardID != 7 {
		t.Errorf("BoardID = %d, want 7", got.BoardID)
	}
	if got.StageCount != 4 {
		t.Errorf("StageCount = %d, want 4", got.StageCount)
	}
	if got.TotalTasks != 7 {
		t.Errorf("TotalTasks = %d, want 7", got.TotalTasks)
	}

	wantStatuses := []string{WipStatusUnlimited, WipStatusAtLimit, WipStatusBelowLimit, WipStatusUnlimited}
	wantCounts := []int{1, 2, 1, 3}
	if len(got.Stages) != len(stages) {
		t.Fatalf("Stages has %d entries, want %d", len(got.Stages), len(stages))
	}
	for index, stage := range got.Stages {
		if stage.StageID != stages[index].ID {
			t.Errorf("Stages[%d].StageID = %d, want %d", index, stage.StageID, stages[index].ID)
		}
		if stage.Position != stages[index].Position {
			t.Errorf("Stages[%d].Position = %d, want %d", index, stage.Position, stages[index].Position)
		}
		if stage.WipStatus != wantStatuses[index] {
			t.Errorf("Stages[%d].WipStatus = %q, want %q", index, stage.WipStatus, wantStatuses[index])
		}
		if stage.TaskCount != wantCounts[index] {
			t.Errorf("Stages[%d].TaskCount = %d, want %d", index, stage.TaskCount, wantCounts[index])
		}
	}

	wantPercentages := []float64{0, 33.33, 66.67, 100, 100, 100}
	wantPositions := []int{0, 1, 2, 3, 3, 3}
	if len(got.CompletionTasks) != len(wantPercentages) {
		t.Fatalf("CompletionTasks has %d entries, want %d", len(got.CompletionTasks), len(wantPercentages))
	}
	for index, task := range got.CompletionTasks {
		if task.Percentage != wantPercentages[index] {
			t.Errorf("CompletionTasks[%d].Percentage = %v, want %v", index, task.Percentage, wantPercentages[index])
		}
		if task.StagePosition != wantPositions[index] {
			t.Errorf("CompletionTasks[%d].StagePosition = %d, want %d", index, task.StagePosition, wantPositions[index])
		}
	}
	if got.AveragePercentage == nil {
		t.Fatal("AveragePercentage = nil, want a value")
	}
	if *got.AveragePercentage != 66.67 {
		t.Errorf("AveragePercentage = %v, want 66.67", *got.AveragePercentage)
	}

	if got.CompletedTasks != 3 {
		t.Errorf("CompletedTasks = %d, want 3", got.CompletedTasks)
	}
	wantHours := []float64{9, 0, 0}
	wantFinished := []time.Time{entered, timeAt(10, 0), earlyEntry}
	if len(got.CycleTasks) != len(wantHours) {
		t.Fatalf("CycleTasks has %d entries, want %d", len(got.CycleTasks), len(wantHours))
	}
	for index, task := range got.CycleTasks {
		if task.Hours != wantHours[index] {
			t.Errorf("CycleTasks[%d].Hours = %v, want %v", index, task.Hours, wantHours[index])
		}
		if !task.FinishedAt.Equal(wantFinished[index]) {
			t.Errorf("CycleTasks[%d].FinishedAt = %v, want %v", index, task.FinishedAt, wantFinished[index])
		}
	}
	if got.AverageHours == nil {
		t.Fatal("AverageHours = nil, want a value")
	}
	if *got.AverageHours != 3 {
		t.Errorf("AverageHours = %v, want 3", *got.AverageHours)
	}
}

func TestBuildMetricsOnAnEmptyBoard(t *testing.T) {
	got := BuildMetrics(3, MetricsSource{})

	if got.BoardID != 3 || got.StageCount != 0 || got.TotalTasks != 0 {
		t.Fatalf("empty board metrics = %+v", got)
	}
	if got.Stages == nil || got.CompletionTasks == nil || got.CycleTasks == nil {
		t.Fatal("empty collections must be empty slices, never nil")
	}
	if got.AveragePercentage != nil {
		t.Errorf("AveragePercentage = %v, want nil", *got.AveragePercentage)
	}
	if got.AverageHours != nil {
		t.Errorf("AverageHours = %v, want nil", *got.AverageHours)
	}
	if got.CompletedTasks != 0 {
		t.Errorf("CompletedTasks = %d, want 0", got.CompletedTasks)
	}
}

func TestBuildMetricsWithASingleStage(t *testing.T) {
	stages := []StageView{
		{Stage: Stage{ID: 1, Name: "Solo", Position: 0}, TaskCount: 2},
	}
	tasks := []TaskPlacement{
		{TaskID: 10, StageID: 1, Position: 0, CreatedAt: timeAt(7, 0)},
		{TaskID: 11, StageID: 1, Position: 1, CreatedAt: timeAt(7, 0)},
	}
	entered := timeAt(9, 0)
	spans := []CycleSpan{
		{TaskID: 10, EnteredLastStage: &entered},
	}

	got := BuildMetrics(1, MetricsSource{Stages: stages, Tasks: tasks, Spans: spans})

	for index, task := range got.CompletionTasks {
		if task.Percentage != 100 {
			t.Errorf("CompletionTasks[%d].Percentage = %v, want 100", index, task.Percentage)
		}
	}
	if got.AveragePercentage == nil || *got.AveragePercentage != 100 {
		t.Fatalf("AveragePercentage = %v, want 100", got.AveragePercentage)
	}
	if got.CompletedTasks != 2 {
		t.Errorf("CompletedTasks = %d, want 2", got.CompletedTasks)
	}
	if got.CycleTasks[0].Hours != 0 {
		t.Errorf("a task with no departure has 0 hours, got %v", got.CycleTasks[0].Hours)
	}
	if !got.CycleTasks[0].FinishedAt.Equal(entered) {
		t.Errorf("FinishedAt = %v, want the entry timestamp %v", got.CycleTasks[0].FinishedAt, entered)
	}
	if !got.CycleTasks[1].FinishedAt.Equal(timeAt(7, 0)) {
		t.Errorf("FinishedAt = %v, want created_at %v", got.CycleTasks[1].FinishedAt, timeAt(7, 0))
	}
	if got.AverageHours == nil || *got.AverageHours != 0 {
		t.Fatalf("AverageHours = %v, want 0", got.AverageHours)
	}
}

func TestBuildMetricsClampsNegativeElapsedTime(t *testing.T) {
	stages := []StageView{
		{Stage: Stage{ID: 1, Position: 0, WipLimit: 0}},
		{Stage: Stage{ID: 2, Position: 1, WipLimit: 0}},
	}
	tasks := []TaskPlacement{
		{TaskID: 1, StageID: 2, Position: 0, CreatedAt: timeAt(6, 0)},
	}
	departed := timeAt(15, 0)
	entered := timeAt(12, 0)

	got := BuildMetrics(1, MetricsSource{
		Stages: stages,
		Tasks:  tasks,
		Spans:  []CycleSpan{{TaskID: 1, DepartedFirstStage: &departed, EnteredLastStage: &entered}},
	})

	if got.CycleTasks[0].Hours != 0 {
		t.Errorf("Hours = %v, want 0 for a negative span", got.CycleTasks[0].Hours)
	}
	if got.AverageHours == nil || *got.AverageHours != 0 {
		t.Errorf("AverageHours = %v, want 0", got.AverageHours)
	}
}

func TestAverageAndRound2(t *testing.T) {
	if got := average(nil); got != nil {
		t.Fatalf("average(nil) = %v, want nil", got)
	}

	got := average([]float64{1, 2, 2})
	if got == nil || math.Abs(*got-1.67) > 1e-9 {
		t.Fatalf("average([1 2 2]) = %v, want 1.67", got)
	}

	if value := round2(2.0 / 3.0 * 100); math.Abs(value-66.67) > 1e-9 {
		t.Fatalf("round2(66.66...) = %v, want 66.67", value)
	}
}
