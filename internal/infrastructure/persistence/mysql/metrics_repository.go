package mysql

import (
	"context"
	"database/sql"
	"fmt"

	"kanban-dashboard/internal/domain/board"
)

// listTaskPlacementsQuery reads only what a metric needs from a task, ordered
// the way the board screen shows them. Labels and priorities are not read.
const listTaskPlacementsQuery = `
SELECT t.id, t.stage_id, t.position, t.created_at
FROM task AS t
JOIN stage AS s ON s.id = t.stage_id
WHERE t.board_id = ? AND t.deleted_at IS NULL
ORDER BY s.position, t.position, t.id`

// listCycleSpansQuery reduces the movement history to the two timestamps cycle
// time needs: the first departure from the first stage and the latest entry
// into the last stage. Conditionals inside the aggregate keep it to one pass.
const listCycleSpansQuery = `
SELECT m.task_id,
       MIN(CASE WHEN m.from_stage_id = ? THEN m.moved_at END) AS departed_first,
       MAX(CASE WHEN m.to_stage_id = ? THEN m.moved_at END) AS entered_last
FROM task_movement AS m
JOIN task AS t ON t.id = m.task_id AND t.deleted_at IS NULL
WHERE t.board_id = ?
GROUP BY m.task_id
ORDER BY m.task_id`

// MetricsRepository is the MySQL implementation of board.MetricsRepository.
type MetricsRepository struct {
	db *sql.DB
}

var _ board.MetricsRepository = (*MetricsRepository)(nil)

// NewMetricsRepository builds the repository around the connection pool.
func NewMetricsRepository(db *sql.DB) *MetricsRepository {
	return &MetricsRepository{db: db}
}

// LoadMetrics reads the dashboard source in one snapshot, so stage counts,
// tasks and spans agree with each other.
func (r *MetricsRepository) LoadMetrics(ctx context.Context, boardID int64) (board.MetricsSource, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return board.MetricsSource{}, fmt.Errorf("begin read metrics of board %d: %w", boardID, err)
	}
	defer tx.Rollback()

	if _, err := findBoard(ctx, tx, boardID); err != nil {
		return board.MetricsSource{}, err
	}

	stages, err := listStages(ctx, tx, boardID)
	if err != nil {
		return board.MetricsSource{}, err
	}

	tasks, err := listTaskPlacements(ctx, tx, boardID)
	if err != nil {
		return board.MetricsSource{}, err
	}

	var spans []board.CycleSpan
	if len(stages) > 0 {
		firstStage := stages[0].ID
		lastStage := stages[len(stages)-1].ID

		spans, err = listCycleSpans(ctx, tx, boardID, firstStage, lastStage)
		if err != nil {
			return board.MetricsSource{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return board.MetricsSource{}, fmt.Errorf("commit read metrics of board %d: %w", boardID, err)
	}

	return board.MetricsSource{Stages: stages, Tasks: tasks, Spans: spans}, nil
}

func listTaskPlacements(ctx context.Context, q querier, boardID int64) ([]board.TaskPlacement, error) {
	rows, err := q.QueryContext(ctx, listTaskPlacementsQuery, boardID)
	if err != nil {
		return nil, fmt.Errorf("query tasks of board %d: %w", boardID, err)
	}
	defer rows.Close()

	tasks := make([]board.TaskPlacement, 0, 16)
	for rows.Next() {
		var task board.TaskPlacement
		if err := rows.Scan(&task.TaskID, &task.StageID, &task.Position, &task.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan task placement: %w", err)
		}
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate task placements: %w", err)
	}

	return tasks, nil
}

func listCycleSpans(ctx context.Context, q querier, boardID, firstStageID, lastStageID int64) ([]board.CycleSpan, error) {
	rows, err := q.QueryContext(ctx, listCycleSpansQuery, firstStageID, lastStageID, boardID)
	if err != nil {
		return nil, fmt.Errorf("query cycle spans of board %d: %w", boardID, err)
	}
	defer rows.Close()

	spans := make([]board.CycleSpan, 0, 16)
	for rows.Next() {
		var (
			span     board.CycleSpan
			departed sql.NullTime
			entered  sql.NullTime
		)

		if err := rows.Scan(&span.TaskID, &departed, &entered); err != nil {
			return nil, fmt.Errorf("scan cycle span: %w", err)
		}

		if departed.Valid {
			at := departed.Time
			span.DepartedFirstStage = &at
		}
		if entered.Valid {
			at := entered.Time
			span.EnteredLastStage = &at
		}

		spans = append(spans, span)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate cycle spans: %w", err)
	}

	return spans, nil
}
