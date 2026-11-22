package application

import (
	"context"
	"errors"
)

// ErrUnauthenticated reports a use case that needs an identity but was called
// without one. The HTTP layer maps it to 401 invalid_token.
var ErrUnauthenticated = errors.New("unauthenticated")

type userIDKey struct{}

// WithUserID stores the authenticated user id in the request context. The HTTP
// auth middleware sets it after validating the bearer token.
func WithUserID(ctx context.Context, userID int64) context.Context {
	return context.WithValue(ctx, userIDKey{}, userID)
}

// UserIDFromContext returns the authenticated user id, if the middleware put
// one there.
func UserIDFromContext(ctx context.Context) (int64, bool) {
	userID, ok := ctx.Value(userIDKey{}).(int64)
	if !ok || userID <= 0 {
		return 0, false
	}
	return userID, true
}
