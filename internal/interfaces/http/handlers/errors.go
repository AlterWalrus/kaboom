package handlers

import (
	"errors"
	"net/http"

	"kanban-dashboard/internal/domain/board"
	"kanban-dashboard/internal/domain/user"
)

// Error codes are stable identifiers the frontend switches on, so they stay in
// English. The messages are user facing and therefore in Spanish.
const (
	CodeNotFound         = "not_found"
	CodeMethodNotAllowed = "method_not_allowed"
	CodeInternalError    = "internal_error"

	CodeMissingToken = "missing_token"
	CodeInvalidToken = "invalid_token"

	CodeValidationError    = "validation_error"
	CodeBoardNotFound      = "board_not_found"
	CodeStageNotFound      = "stage_not_found"
	CodeTaskNotFound       = "task_not_found"
	CodeUserNotFound       = "user_not_found"
	CodeInvalidPriority    = "invalid_priority"
	CodeLabelNotInBoard    = "label_not_in_board"
	CodeLabelNotFound      = "label_not_found"
	CodeLabelNameTaken     = "label_name_taken"
	CodeStageNotInBoard    = "stage_not_in_board"
	CodeUseMoveEndpoint    = "use_move_endpoint"
	CodeWipLimitExceeded   = "wip_limit_exceeded"
	CodeWipLimitReached    = "wip_limit_reached"
	CodeStageInUse         = "stage_in_use"
	CodeStageOrderInvalid  = "stage_order_invalid"
	CodeUserNameTaken      = "user_name_taken"
	CodeEmailTaken         = "email_taken"
	CodeInvalidCredentials = "invalid_credentials"
)

var errorMessages = map[string]string{
	CodeNotFound:         "El recurso no existe.",
	CodeMethodNotAllowed: "Método no permitido.",
	CodeInternalError:    "Ocurrió un error inesperado.",

	CodeMissingToken: "Falta el token de autenticación.",
	CodeInvalidToken: "El token de autenticación no es válido.",

	CodeValidationError:    "Los datos enviados no son válidos.",
	CodeBoardNotFound:      "El tablero no existe.",
	CodeStageNotFound:      "La etapa no existe.",
	CodeTaskNotFound:       "La tarea no existe.",
	CodeUserNotFound:       "El usuario no existe.",
	CodeInvalidPriority:    "La prioridad no existe.",
	CodeLabelNotInBoard:    "Alguna etiqueta no pertenece al tablero.",
	CodeLabelNotFound:      "La etiqueta no existe.",
	CodeLabelNameTaken:     "Ya existe una etiqueta con ese nombre en el tablero.",
	CodeStageNotInBoard:    "La etapa no pertenece al tablero de la tarea.",
	CodeUseMoveEndpoint:    "Para cambiar de etapa use el endpoint de movimiento.",
	CodeWipLimitExceeded:   "El límite WIP no puede ser menor que las tareas actuales de la etapa.",
	CodeWipLimitReached:    "La etapa alcanzó su límite WIP.",
	CodeStageInUse:         "La etapa tiene tareas o historial asociado.",
	CodeStageOrderInvalid:  "El orden de etapas no es válido.",
	CodeUserNameTaken:      "El nombre de usuario ya está en uso.",
	CodeEmailTaken:         "El correo electrónico ya está registrado.",
	CodeInvalidCredentials: "Las credenciales no son válidas.",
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

// errorIDs carries the ids a domain error should echo back.
type errorIDs struct {
	BoardID    int64
	StageID    int64
	TaskID     int64
	UserID     int64
	PriorityID int64
	LabelID    int64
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
	case errors.Is(err, board.ErrTaskNotFound):
		RespondError(w, http.StatusNotFound, CodeTaskNotFound, idDetails("task_id", ids.TaskID))
		return true
	case errors.Is(err, user.ErrUserNotFound):
		RespondError(w, http.StatusNotFound, CodeUserNotFound, idDetails("user_id", ids.UserID))
		return true
	case errors.Is(err, board.ErrPriorityNotFound):
		RespondError(w, http.StatusBadRequest, CodeInvalidPriority, idDetails("priority_id", ids.PriorityID))
		return true
	case errors.Is(err, board.ErrLabelNotFound):
		RespondError(w, http.StatusNotFound, CodeLabelNotFound, idDetails("label_id", ids.LabelID))
		return true
	case errors.Is(err, user.ErrInvalidCredentials):
		RespondError(w, http.StatusUnauthorized, CodeInvalidCredentials, nil)
		return true
	}

	var userNameTaken *user.UserNameTakenError
	if errors.As(err, &userNameTaken) {
		RespondError(w, http.StatusConflict, CodeUserNameTaken, map[string]any{
			"user_name": userNameTaken.UserName,
		})
		return true
	}
	if errors.Is(err, user.ErrUserNameTaken) {
		RespondError(w, http.StatusConflict, CodeUserNameTaken, nil)
		return true
	}

	var emailTaken *user.EmailTakenError
	if errors.As(err, &emailTaken) {
		RespondError(w, http.StatusConflict, CodeEmailTaken, map[string]any{
			"email": emailTaken.Email,
		})
		return true
	}
	if errors.Is(err, user.ErrEmailTaken) {
		RespondError(w, http.StatusConflict, CodeEmailTaken, nil)
		return true
	}

	var labelName *board.LabelNameTakenError
	if errors.As(err, &labelName) {
		RespondError(w, http.StatusConflict, CodeLabelNameTaken, map[string]any{
			"name": labelName.Name,
		})
		return true
	}
	if errors.Is(err, board.ErrLabelNameTaken) {
		RespondError(w, http.StatusConflict, CodeLabelNameTaken, nil)
		return true
	}

	var label *board.LabelNotInBoardError
	if errors.As(err, &label) {
		RespondError(w, http.StatusBadRequest, CodeLabelNotInBoard, map[string]any{
			"label_ids": label.IDs,
		})
		return true
	}

	var otherStage *board.StageNotInBoardError
	if errors.As(err, &otherStage) {
		RespondError(w, http.StatusBadRequest, CodeStageNotInBoard, map[string]any{
			"stage_id": otherStage.StageID,
		})
		return true
	}

	var reached *board.WipLimitReachedError
	if errors.As(err, &reached) {
		RespondError(w, http.StatusConflict, CodeWipLimitReached, map[string]any{
			"stage_id": reached.StageID,
			"limit":    reached.Limit,
			"current":  reached.Current,
		})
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
