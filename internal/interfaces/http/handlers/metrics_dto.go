package handlers

import (
	"time"

	"kanban-dashboard/internal/domain/board"
)

// stageMetricResponse is one row of the WIP table.
type stageMetricResponse struct {
	ID        int64  `json:"id"`
	Name      string `json:"stage_name"`
	Position  int    `json:"position"`
	WipLimit  int    `json:"wip_limit"`
	TaskCount int    `json:"task_count"`
	WipStatus string `json:"wip_status"`
}

// completionTaskResponse is one task's progress through the workflow.
type completionTaskResponse struct {
	TaskID        int64   `json:"task_id"`
	StagePosition int     `json:"stage_position"`
	Percentage    float64 `json:"percentage"`
}

// cycleTaskResponse is one task currently sitting in the last stage.
type cycleTaskResponse struct {
	TaskID     int64   `json:"task_id"`
	Hours      float64 `json:"hours"`
	FinishedAt string  `json:"finished_at"`
}

// completionResponse groups the workflow progress of the whole board. The
// average is a pointer because an empty board has nothing to average.
type completionResponse struct {
	AveragePercentage *float64                 `json:"average_percentage"`
	Tasks             []completionTaskResponse `json:"tasks"`
}

// cycleTimeResponse groups the tasks that count as finished right now.
type cycleTimeResponse struct {
	AverageHours   *float64            `json:"average_hours"`
	CompletedTasks int                 `json:"completed_tasks"`
	Tasks          []cycleTaskResponse `json:"tasks"`
}

// metricsResponse is the dashboard payload described in docs/api.md §10.
type metricsResponse struct {
	BoardID    int64                 `json:"board_id"`
	StageCount int                   `json:"stage_count"`
	TotalTasks int                   `json:"total_tasks"`
	Stages     []stageMetricResponse `json:"stages"`
	Completion completionResponse    `json:"completion"`
	CycleTime  cycleTimeResponse     `json:"cycle_time"`
}

// newMetricsResponse maps the domain dashboard onto the wire shape, turning
// every nil slice into an empty array so the frontend never sees null lists.
func newMetricsResponse(metrics board.Metrics) metricsResponse {
	stages := make([]stageMetricResponse, 0, len(metrics.Stages))
	for _, stage := range metrics.Stages {
		stages = append(stages, stageMetricResponse{
			ID:        stage.StageID,
			Name:      stage.Name,
			Position:  stage.Position,
			WipLimit:  stage.WipLimit,
			TaskCount: stage.TaskCount,
			WipStatus: stage.WipStatus,
		})
	}

	completionTasks := make([]completionTaskResponse, 0, len(metrics.CompletionTasks))
	for _, task := range metrics.CompletionTasks {
		completionTasks = append(completionTasks, completionTaskResponse{
			TaskID:        task.TaskID,
			StagePosition: task.StagePosition,
			Percentage:    task.Percentage,
		})
	}

	cycleTasks := make([]cycleTaskResponse, 0, len(metrics.CycleTasks))
	for _, task := range metrics.CycleTasks {
		cycleTasks = append(cycleTasks, cycleTaskResponse{
			TaskID:     task.TaskID,
			Hours:      task.Hours,
			FinishedAt: task.FinishedAt.UTC().Format(time.RFC3339),
		})
	}

	return metricsResponse{
		BoardID:    metrics.BoardID,
		StageCount: metrics.StageCount,
		TotalTasks: metrics.TotalTasks,
		Stages:     stages,
		Completion: completionResponse{
			AveragePercentage: metrics.AveragePercentage,
			Tasks:             completionTasks,
		},
		CycleTime: cycleTimeResponse{
			AverageHours:   metrics.AverageHours,
			CompletedTasks: metrics.CompletedTasks,
			Tasks:          cycleTasks,
		},
	}
}
