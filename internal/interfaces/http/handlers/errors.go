package handlers

import "net/http"

// Error codes are stable identifiers the frontend switches on, so they stay in
// English. The messages are user facing and therefore in Spanish.
const (
	CodeNotFound         = "not_found"
	CodeMethodNotAllowed = "method_not_allowed"
	CodeInternalError    = "internal_error"
)

var errorMessages = map[string]string{
	CodeNotFound:         "El recurso no existe.",
	CodeMethodNotAllowed: "Método no permitido.",
	CodeInternalError:    "Ocurrió un error inesperado.",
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
