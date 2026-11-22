package handlers

import (
	"encoding/json"
	"time"

	"kanban-dashboard/internal/domain/board"
)

// stageRefResponse is the trimmed stage a movement points at.
type stageRefResponse struct {
	ID   int64  `json:"id"`
	Name string `json:"stage_name"`
}

// actorResponse is the user behind a recorded action. It is null only for rows
// written outside the API; the write endpoints record the authenticated actor.
type actorResponse struct {
	ID   int64  `json:"id"`
	Name string `json:"user_name"`
}

// movementResponse is one entry of the movement history.
type movementResponse struct {
	ID        int64             `json:"id"`
	TaskID    int64             `json:"task_id"`
	TaskTitle string            `json:"task_title"`
	FromStage *stageRefResponse `json:"from_stage"`
	ToStage   stageRefResponse  `json:"to_stage"`
	User      *actorResponse    `json:"user"`
	MovedAt   string            `json:"moved_at"`
}

// activityResponse is one entry of the board action log. Payload is passed
// through as stored, so the frontend sees the exact object the backend wrote.
type activityResponse struct {
	ID         int64           `json:"id"`
	BoardID    int64           `json:"board_id"`
	TaskID     *int64          `json:"task_id"`
	User       *actorResponse  `json:"user"`
	ActionType string          `json:"action_type"`
	Payload    json.RawMessage `json:"payload"`
	CreatedAt  string          `json:"created_at"`
}

func newActorResponse(actor *board.Actor) *actorResponse {
	if actor == nil {
		return nil
	}
	return &actorResponse{ID: actor.ID, Name: actor.Name}
}

func newMovementResponses(movements []board.Movement) []movementResponse {
	responses := make([]movementResponse, 0, len(movements))
	for _, movement := range movements {
		var from *stageRefResponse
		if movement.From != nil {
			from = &stageRefResponse{ID: movement.From.ID, Name: movement.From.Name}
		}

		responses = append(responses, movementResponse{
			ID:        movement.ID,
			TaskID:    movement.TaskID,
			TaskTitle: movement.TaskTitle,
			FromStage: from,
			ToStage:   stageRefResponse{ID: movement.To.ID, Name: movement.To.Name},
			User:      newActorResponse(movement.User),
			MovedAt:   movement.MovedAt.UTC().Format(time.RFC3339),
		})
	}
	return responses
}

func newActivityResponses(entries []board.Activity) []activityResponse {
	responses := make([]activityResponse, 0, len(entries))
	for _, entry := range entries {
		var payload json.RawMessage
		if len(entry.Payload) > 0 {
			payload = json.RawMessage(entry.Payload)
		}

		responses = append(responses, activityResponse{
			ID:         entry.ID,
			BoardID:    entry.BoardID,
			TaskID:     entry.TaskID,
			User:       newActorResponse(entry.User),
			ActionType: entry.ActionType,
			Payload:    payload,
			CreatedAt:  entry.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return responses
}
