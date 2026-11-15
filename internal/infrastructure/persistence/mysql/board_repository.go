package mysql

import (
	"context"
	"database/sql"
	"fmt"

	"kanban-dashboard/internal/domain/board"
)

// BoardRepository is the MySQL implementation of board.Repository.
type BoardRepository struct {
	db *sql.DB
}

var _ board.Repository = (*BoardRepository)(nil)

// NewBoardRepository builds the repository around the connection pool.
func NewBoardRepository(db *sql.DB) *BoardRepository {
	return &BoardRepository{db: db}
}

// listBoardsQuery counts stages and live tasks per board in a single pass.
// The task join filters deleted rows, so both counters ignore soft-deleted
// tasks; the board filter hides soft-deleted boards.
const listBoardsQuery = `
SELECT b.id,
       b.board_name,
       b.description,
       b.created_at,
       b.updated_at,
       COUNT(DISTINCT s.id) AS stage_count,
       COUNT(t.id)          AS task_count
FROM board AS b
LEFT JOIN stage AS s ON s.board_id = b.id
LEFT JOIN task AS t ON t.stage_id = s.id AND t.deleted_at IS NULL
WHERE b.deleted_at IS NULL
GROUP BY b.id, b.board_name, b.description, b.created_at, b.updated_at
ORDER BY b.created_at DESC, b.id DESC`

// List returns every live board as a summary, newest first.
func (r *BoardRepository) List(ctx context.Context) ([]board.BoardSummary, error) {
	rows, err := r.db.QueryContext(ctx, listBoardsQuery)
	if err != nil {
		return nil, fmt.Errorf("query boards: %w", err)
	}
	defer rows.Close()

	summaries := make([]board.BoardSummary, 0, 8)
	for rows.Next() {
		var summary board.BoardSummary
		if err := rows.Scan(
			&summary.ID,
			&summary.Name,
			&summary.Description,
			&summary.CreatedAt,
			&summary.UpdatedAt,
			&summary.StageCount,
			&summary.TaskCount,
		); err != nil {
			return nil, fmt.Errorf("scan board: %w", err)
		}
		summaries = append(summaries, summary)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate boards: %w", err)
	}

	return summaries, nil
}
