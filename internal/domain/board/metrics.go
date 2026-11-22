package board

import (
	"math"
	"time"
)

// WIP status values the dashboard exposes. They are English on purpose: the
// frontend switches on them and translates.
const (
	WipStatusUnlimited  = "unlimited"
	WipStatusAtLimit    = "at_limit"
	WipStatusBelowLimit = "below_limit"
)

// StageMetric is one row of the dashboard: the stage, its live task count and
// how that count compares to the WIP limit.
type StageMetric struct {
	StageID   int64
	Name      string
	Position  int
	WipLimit  int
	TaskCount int
	WipStatus string
}

// TaskPlacement is the minimum a metric needs from a live task: where it is and
// when it was created. It is deliberately not a Task: metrics never need the
// priority, the assignee or the labels.
type TaskPlacement struct {
	TaskID    int64
	StageID   int64
	Position  int
	CreatedAt time.Time
}

// CycleSpan carries the two timestamps cycle time needs for one task, already
// reduced from its whole movement history.
type CycleSpan struct {
	TaskID             int64
	DepartedFirstStage *time.Time
	EnteredLastStage   *time.Time
}

// CompletionTask is one task's progress through the workflow.
type CompletionTask struct {
	TaskID        int64
	StagePosition int
	Percentage    float64
}

// CycleTask is one task that counts as finished according to the current state.
type CycleTask struct {
	TaskID     int64
	Hours      float64
	FinishedAt time.Time
}

// Metrics is the dashboard for one board. The averages are nil when there is
// nothing to average, which is what the API renders as null.
type Metrics struct {
	BoardID           int64
	StageCount        int
	TotalTasks        int
	Stages            []StageMetric
	AveragePercentage *float64
	CompletionTasks   []CompletionTask
	AverageHours      *float64
	CompletedTasks    int
	CycleTasks        []CycleTask
}

// MetricsSource is the data the dashboard is computed from. The repository only
// reads it; every formula lives in BuildMetrics.
type MetricsSource struct {
	Stages []StageView
	Tasks  []TaskPlacement
	Spans  []CycleSpan
}

// BuildMetrics assembles the dashboard. It only looks at the current state:
// a task is completed when it is in the last stage right now, and completion
// is the rank of its stage, so the numbers shrink when a task regresses.
func BuildMetrics(boardID int64, source MetricsSource) Metrics {
	metrics := Metrics{
		BoardID:         boardID,
		StageCount:      len(source.Stages),
		TotalTasks:      len(source.Tasks),
		Stages:          make([]StageMetric, 0, len(source.Stages)),
		CompletionTasks: make([]CompletionTask, 0, len(source.Tasks)),
		CycleTasks:      make([]CycleTask, 0, len(source.Tasks)),
	}

	rankByStage := make(map[int64]int, len(source.Stages))
	for rank, stage := range source.Stages {
		rankByStage[stage.ID] = rank
		metrics.Stages = append(metrics.Stages, StageMetric{
			StageID:   stage.ID,
			Name:      stage.Name,
			Position:  stage.Position,
			WipLimit:  int(stage.WipLimit),
			TaskCount: stage.TaskCount,
			WipStatus: wipStatus(stage),
		})
	}

	percentages := make([]float64, 0, len(source.Tasks))
	for _, task := range source.Tasks {
		rank, ok := rankByStage[task.StageID]
		if !ok {
			// A task always belongs to a stage of its board; skipping keeps a
			// broken row from poisoning the average.
			continue
		}

		percentage := 0.0
		switch {
		case len(source.Stages) == 1:
			// A single stage means the workflow is already over.
			percentage = 100
		case len(source.Stages) > 1:
			percentage = float64(rank) / float64(len(source.Stages)-1) * 100
		}

		percentages = append(percentages, percentage)
		metrics.CompletionTasks = append(metrics.CompletionTasks, CompletionTask{
			TaskID:        task.TaskID,
			StagePosition: source.Stages[rank].Position,
			Percentage:    round2(percentage),
		})
	}
	metrics.AveragePercentage = average(percentages)

	if len(source.Stages) == 0 {
		return metrics
	}

	// Cycle time is current-state based: only tasks sitting in the last stage
	// count, so a regression removes them from the dashboard.
	lastStageID := source.Stages[len(source.Stages)-1].ID
	spans := make(map[int64]CycleSpan, len(source.Spans))
	for _, span := range source.Spans {
		spans[span.TaskID] = span
	}

	hours := make([]float64, 0, len(source.Tasks))
	for _, task := range source.Tasks {
		if task.StageID != lastStageID {
			continue
		}

		span := spans[task.TaskID]
		finishedAt := task.CreatedAt
		if span.EnteredLastStage != nil {
			finishedAt = *span.EnteredLastStage
		}

		elapsed := 0.0
		if span.DepartedFirstStage != nil {
			elapsed = finishedAt.Sub(*span.DepartedFirstStage).Hours()
			if elapsed < 0 {
				elapsed = 0
			}
		}

		hours = append(hours, elapsed)
		metrics.CycleTasks = append(metrics.CycleTasks, CycleTask{
			TaskID:     task.TaskID,
			Hours:      round2(elapsed),
			FinishedAt: finishedAt,
		})
	}
	metrics.CompletedTasks = len(metrics.CycleTasks)
	metrics.AverageHours = average(hours)

	return metrics
}

// wipStatus compares a stage with its own limit. Zero means unlimited and there
// is no way to express "no tasks allowed".
func wipStatus(stage StageView) string {
	switch {
	case stage.WipLimit == 0:
		return WipStatusUnlimited
	case stage.WipLimit.Reached(stage.TaskCount):
		return WipStatusAtLimit
	default:
		return WipStatusBelowLimit
	}
}

// average rounds the mean to two decimals and returns nil for an empty set.
func average(values []float64) *float64 {
	if len(values) == 0 {
		return nil
	}

	sum := 0.0
	for _, value := range values {
		sum += value
	}

	result := round2(sum / float64(len(values)))
	return &result
}

// round2 keeps the API at two decimals, which is all a dashboard shows.
func round2(value float64) float64 {
	return math.Round(value*100) / 100
}
