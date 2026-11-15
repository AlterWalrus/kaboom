package handlers

import (
	"errors"
	"net/http"

	"kanban-dashboard/internal/domain/board"
)

// Error codes are stable identifiers the frontend switches on, so they stay in
// English. The messages are user facing and therefore in Spanish.
const (
	CodeNotFound         = "not_found"
	CodeMethodNotAllowed = "method_not_allowed"
	CodeInternalError    = "internal_error"

	CodeValidationError   = "validation_error"
	CodeBoardNotFound     = "board_not_found"
	CodeStageNotFound     = "stage_not_found"
	CodeWipLimitExceeded  = "wip_limit_exceeded"
	CodeStageInUse        = "stage_in_use"
	CodeStageOrderInvalid = "stage_order_invalid"
)

var errorMessages = map[string]string{
	CodeNotFound:         "El recurso no existe.",
	CodeMethodNotAllowed: "Método no permitido.",
	CodeInternalError:    "Ocurrió un error inesperado.",

	CodeValidationError:   "Los datos enviados no son válidos.",
	CodeBoardNotFound:     "El tablero no existe.",
	CodeStageNotFound:     "La etapa no existe.",
	CodeWipLimitExceeded:  "El límite WIP no puede ser menor que las tareas actuales de la etapa.",
	CodeStageInUse:        "La etapa tiene tareas o historial asociado.",
	CodeStageOrderInvalid: "El orden de etapas no es válido.",
}

// ErrorBody is the object carried inside the "error" key of every failure.
type ErrorBody struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

type errorEnvelope struct {
	Error ErrorBody `json:"error"`
}

// RespondError writes the standard error envelope described in docs/api.md.
// details may be nil; an unknown code falls back to a generic message.
func RespondError(w http.ResponseWriter, status int, code string, details map[string]any) {
	message, ok := errorMessages[code]
	if !ok {
		message = errorMessages[CodeInternalError]
	}

	respondJSON(w, status, errorEnvelope{
		Error: ErrorBody{
			Code:    code,
			Message: message,
			Details: details,
		},
	})
}

// errorIDs carries the ids a not-found error should echo back.
type errorIDs struct {
	BoardID int64
	StageID int64
}

// respondDomainError maps domain errors onto the catalogue in docs/api.md. It
// reports whether the error was handled; anything else is an internal failure.
func respondDomainError(w http.ResponseWriter, err error, ids errorIDs) bool {
	switch {
	case errors.Is(err, board.ErrBoardNotFound):
		RespondError(w, http.StatusNotFound, CodeBoardNotFound, idDetails("board_id", ids.BoardID))
		return true
	case errors.Is(err, board.ErrStageNotFound):
		RespondError(w, http.StatusNotFound, CodeStageNotFound, idDetails("stage_id", ids.StageID))
		return true
	}

	var inUse *board.StageInUseError
	if errors.As(err, &inUse) {
		RespondError(w, http.StatusConflict, CodeStageInUse, map[string]any{
			"stage_id":  inUse.StageID,
			"tasks":     inUse.Tasks,
			"movements": inUse.Movements,
		})
		return true
	}

	var exceeded *board.WipLimitExceededError
	if errors.As(err, &exceeded) {
		RespondError(w, http.StatusConflict, CodeWipLimitExceeded, map[string]any{
			"stage_id": exceeded.StageID,
			"limit":    exceeded.Limit,
			"current":  exceeded.Current,
		})
		return true
	}

	var order *board.InvalidStageOrderError
	if errors.As(err, &order) {
		RespondError(w, http.StatusBadRequest, CodeStageOrderInvalid, map[string]any{
			"reason": order.Reason,
		})
		return true
	}

	return false
}

func idDetails(key string, value int64) map[string]any {
	if value == 0 {
		return nil
	}
	return map[string]any{key: value}
}
