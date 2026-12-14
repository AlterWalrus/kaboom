package user

import (
	"context"
	"time"
)

// User is a registered account. It is its own aggregate: nothing in the board
// workflow owns a user, tasks only reference one through Assignee.
type User struct {
	ID           int64
	UserName     string
	Email        string
	PasswordHash string
	CreatedAt    time.Time
}

// Assignee is the minimal user identity a task carries. Carrying only these two
// fields is what keeps a password hash from ever leaking through a task.
type Assignee struct {
	ID   int64
	Name string
}

// Repository is the persistence contract for the user aggregate.
type Repository interface {
	// List returns every registered user ordered by user_name.
	List(ctx context.Context) ([]User, error)

	// Find returns one user by id, or ErrUserNotFound.
	Find(ctx context.Context, userID int64) (User, error)

	// FindByEmail returns one user by email, or ErrUserNotFound.
	FindByEmail(ctx context.Context, email string) (User, error)

	// Create stores a new user and returns it with database defaults applied.
	Create(ctx context.Context, user User) (User, error)

	// FindAssignee returns the user a task can be assigned to, or
	// ErrUserNotFound.
	FindAssignee(ctx context.Context, userID int64) (Assignee, error)
}
