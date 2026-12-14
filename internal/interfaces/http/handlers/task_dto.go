package handlers

import (
	"time"

	"kanban-dashboard/internal/domain/board"
	"kanban-dashboard/internal/domain/user"
)

// priorityResponse is the expanded priority carried by every task.
type priorityResponse struct {
	ID    int64  `json:"id"`
	Name  string `json:"priority_name"`
	Level int    `json:"level"`
	Color string `json:"color"`
}

// assigneeResponse is the trimmed user carried by an assigned task: no email,
// no password hash.
type assigneeResponse struct {
	ID   int64  `json:"id"`
	Name string `json:"user_name"`
}

// labelResponse is the label as tasks and boards expose it.
type labelResponse struct {
	ID      int64  `json:"id"`
	BoardID int64  `json:"board_id"`
	Name    string `json:"name"`
	Color   string `json:"color"`
}

// taskResponse is the JSON shape of a task in every board and task payload.
type taskResponse struct {
	ID          int64             `json:"id"`
	BoardID     int64             `json:"board_id"`
	StageID     int64             `json:"stage_id"`
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Position    int               `json:"position"`
	Priority    priorityResponse  `json:"priority"`
	Assignee    *assigneeResponse `json:"assignee"`
	Labels      []labelResponse   `json:"labels"`
	CreatedAt   string            `json:"created_at"`
	UpdatedAt   string            `json:"updated_at"`
}

func newPriorityResponse(priority board.Priority) priorityResponse {
	return priorityResponse{
		ID:    priority.ID,
		Name:  priority.Name,
		Level: priority.Level,
		Color: priority.Color,
	}
}

func newAssigneeResponse(assignee *user.Assignee) *assigneeResponse {
	if assignee == nil {
		return nil
	}
	return &assigneeResponse{ID: assignee.ID, Name: assignee.Name}
}

func newLabelResponse(label board.Label) labelResponse {
	return labelResponse{
		ID:      label.ID,
		BoardID: label.BoardID,
		Name:    label.Name,
		Color:   label.Color,
	}
}

func newTaskResponse(task board.Task) taskResponse {
	labels := make([]labelResponse, 0, len(task.Labels))
	for _, label := range task.Labels {
		labels = append(labels, newLabelResponse(label))
	}

	return taskResponse{
		ID:          task.ID,
		BoardID:     task.BoardID,
		StageID:     task.StageID,
		Title:       task.Title,
		Description: task.Description,
		Position:    task.Position,
		Priority:    newPriorityResponse(task.Priority),
		Assignee:    newAssigneeResponse(task.Assignee),
		Labels:      labels,
		CreatedAt:   task.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:   task.UpdatedAt.UTC().Format(time.RFC3339),
	}
}
