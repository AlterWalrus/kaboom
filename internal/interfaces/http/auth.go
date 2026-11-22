package http

import (
	"net/http"
	"strings"

	"kanban-dashboard/internal/application"
	"kanban-dashboard/internal/interfaces/http/handlers"
)

// TokenValidator verifies a bearer token and returns the user id it carries.
// The composition root supplies the concrete implementation.
type TokenValidator interface {
	ValidateToken(token string) (int64, error)
}

// requireAuth rejects a request without a valid bearer token. Public routes are
// registered without it, so only protected handlers pay the cost.
func requireAuth(tokens TokenValidator, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r)
		if !ok {
			handlers.RespondError(w, http.StatusUnauthorized, handlers.CodeMissingToken, nil)
			return
		}

		userID, err := tokens.ValidateToken(token)
		if err != nil {
			handlers.RespondError(w, http.StatusUnauthorized, handlers.CodeInvalidToken, nil)
			return
		}

		next(w, r.WithContext(application.WithUserID(r.Context(), userID)))
	}
}

// bearerToken extracts the token from "Authorization: Bearer <token>".
func bearerToken(r *http.Request) (string, bool) {
	parts := strings.Fields(r.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return "", false
	}
	return parts[1], true
}
