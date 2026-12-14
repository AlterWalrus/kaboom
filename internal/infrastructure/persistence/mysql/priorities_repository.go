package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"kanban-dashboard/internal/domain/board"
)

const (
	findPrioritySQL   = "SELECT id, priority_name, level, color FROM priority WHERE id = ?"
	listPrioritiesSQL = "SELECT id, priority_name, level, color FROM priority ORDER BY level ASC"
)

// PriorityRepository is the MySQL implementation of board.PriorityRepository.
type PriorityRepository struct {
	db *sql.DB
}

var _ board.PriorityRepository = (*PriorityRepository)(nil)

// NewPriorityRepository builds the repository around the connection pool.
func NewPriorityRepository(db *sql.DB) *PriorityRepository {
	return &PriorityRepository{db: db}
}

// FindPriority returns the catalogue entry a task points at.
func (r *PriorityRepository) FindPriority(ctx context.Context, priorityID int64) (board.Priority, error) {
	var priority board.Priority

	err := r.db.QueryRowContext(ctx, findPrioritySQL, priorityID).Scan(
		&priority.ID,
		&priority.Name,
		&priority.Level,
		&priority.Color,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return board.Priority{}, board.ErrPriorityNotFound
	}
	if err != nil {
		return board.Priority{}, fmt.Errorf("find priority %d: %w", priorityID, err)
	}

	return priority, nil
}

// ListPriorities returns the catalogue entries ordered by level.
func (r *PriorityRepository) ListPriorities(ctx context.Context) ([]board.Priority, error) {
	rows, err := r.db.QueryContext(ctx, listPrioritiesSQL)
	if err != nil {
		return nil, fmt.Errorf("list priorities: %w", err)
	}
	defer rows.Close()

	var priorities []board.Priority
	for rows.Next() {
		var p board.Priority
		if err := rows.Scan(&p.ID, &p.Name, &p.Level, &p.Color); err != nil {
			return nil, fmt.Errorf("scan priority: %w", err)
		}
		priorities = append(priorities, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate priorities: %w", err)
	}
	return priorities, nil
}
