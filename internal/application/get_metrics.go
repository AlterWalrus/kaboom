package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// GetMetrics builds the per-board dashboard.
type GetMetrics struct {
	boards board.MetricsRepository
}

// NewGetMetrics wires the use case to its repository.
func NewGetMetrics(boards board.MetricsRepository) *GetMetrics {
	return &GetMetrics{boards: boards}
}

// Execute reads the source data and lets the domain compute the numbers, so the
// formulas stay out of the persistence layer.
func (uc *GetMetrics) Execute(ctx context.Context, boardID int64) (board.Metrics, error) {
	source, err := uc.boards.LoadMetrics(ctx, boardID)
	if err != nil {
		return board.Metrics{}, err
	}

	return board.BuildMetrics(boardID, source), nil
}
