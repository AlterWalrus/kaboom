package board

import "context"

// Repository is the persistence contract for the Board aggregate. The
// infrastructure layer implements it; it must not leak storage details.
type Repository interface {
	// List returns every live board as a summary, newest first.
	List(ctx context.Context) ([]BoardSummary, error)
}
