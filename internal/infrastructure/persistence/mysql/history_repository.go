package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"kanban-dashboard/internal/domain/board"
)

// movementSelect is shared by the board and task histories. Tasks and boards
// filter deleted rows, so a soft-deleted task takes its movements out of the
// feed while the rows stay in the database.
const movementSelect = `
SELECT m.id, m.task_id, t.title,
       m.from_stage_id, fs.stage_name,
       m.to_stage_id, ts.stage_name,
       m.user_id, u.user_name,
       m.moved_at
FROM task_movement AS m
JOIN task AS t ON t.id = m.task_id AND t.deleted_at IS NULL
JOIN board AS b ON b.id = t.board_id AND b.deleted_at IS NULL
LEFT JOIN stage AS fs ON fs.id = m.from_stage_id
JOIN stage AS ts ON ts.id = m.to_stage_id
LEFT JOIN ` + "`user`" + ` AS u ON u.id = m.user_id`

const (
	listBoardMovementsQuery = movementSelect + `
WHERE t.board_id = ?
ORDER BY m.moved_at DESC, m.id DESC`
	listTaskMovementsQuery = movementSelect + `
WHERE t.id = ?
ORDER BY m.moved_at DESC, m.id DESC`
)

// listActivityQuery joins the board so a soft-deleted board hides its feed.
const listActivityQuery = `
SELECT a.id, a.board_id, a.task_id, a.user_id, u.user_name,
       a.action_type, a.payload, a.created_at
FROM action_log AS a
JOIN board AS b ON b.id = a.board_id AND b.deleted_at IS NULL
LEFT JOIN ` + "`user`" + ` AS u ON u.id = a.user_id
WHERE a.board_id = ?
ORDER BY a.created_at DESC, a.id DESC`

// taskVisibleSQL reports whether a live task of a live board exists.
const taskVisibleSQL = `
SELECT 1
FROM task AS t
JOIN board AS b ON b.id = t.board_id AND b.deleted_at IS NULL
WHERE t.id = ? AND t.deleted_at IS NULL`

const insertActionSQL = `
INSERT INTO action_log (board_id, task_id, user_id, action_type, payload)
VALUES (?, ?, ?, ?, ?)`

// HistoryRepository is the MySQL implementation of board.HistoryRepository.
type HistoryRepository struct {
	db *sql.DB
}

var _ board.HistoryRepository = (*HistoryRepository)(nil)

// NewHistoryRepository builds the repository around the connection pool.
func NewHistoryRepository(db *sql.DB) *HistoryRepository {
	return &HistoryRepository{db: db}
}

// ListMovements returns every stage change of the board's live tasks, newest
// first.
func (r *HistoryRepository) ListMovements(ctx context.Context, boardID int64) ([]board.Movement, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("begin read movements of board %d: %w", boardID, err)
	}
	defer tx.Rollback()

	if _, err := findBoard(ctx, tx, boardID); err != nil {
		return nil, err
	}

	movements, err := listMovements(ctx, tx, listBoardMovementsQuery, boardID)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit read movements of board %d: %w", boardID, err)
	}
	return movements, nil
}

// ListTaskMovements returns the stage changes of one live task, newest first.
func (r *HistoryRepository) ListTaskMovements(ctx context.Context, taskID int64) ([]board.Movement, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("begin read movements of task %d: %w", taskID, err)
	}
	defer tx.Rollback()

	if err := taskVisible(ctx, tx, taskID); err != nil {
		return nil, err
	}

	movements, err := listMovements(ctx, tx, listTaskMovementsQuery, taskID)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit read movements of task %d: %w", taskID, err)
	}
	return movements, nil
}

// ListActivity returns the board's action log, newest first.
func (r *HistoryRepository) ListActivity(ctx context.Context, boardID int64) ([]board.Activity, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("begin read activity of board %d: %w", boardID, err)
	}
	defer tx.Rollback()

	if _, err := findBoard(ctx, tx, boardID); err != nil {
		return nil, err
	}

	rows, err := tx.QueryContext(ctx, listActivityQuery, boardID)
	if err != nil {
		return nil, fmt.Errorf("query activity of board %d: %w", boardID, err)
	}
	defer rows.Close()

	entries := make([]board.Activity, 0, 32)
	for rows.Next() {
		var (
			entry    board.Activity
			taskID   sql.NullInt64
			userID   sql.NullInt64
			userName sql.NullString
			payload  []byte
		)

		if err := rows.Scan(
			&entry.ID,
			&entry.BoardID,
			&taskID,
			&userID,
			&userName,
			&entry.ActionType,
			&payload,
			&entry.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan activity entry: %w", err)
		}

		if taskID.Valid {
			id := taskID.Int64
			entry.TaskID = &id
		}
		if userID.Valid {
			entry.User = &board.Actor{ID: userID.Int64, Name: userName.String}
		}
		entry.Payload = payload

		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate activity: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit read activity of board %d: %w", boardID, err)
	}
	return entries, nil
}

// listMovements runs one of the movement selects and maps the rows.
func listMovements(ctx context.Context, q querier, query string, id int64) ([]board.Movement, error) {
	rows, err := q.QueryContext(ctx, query, id)
	if err != nil {
		return nil, fmt.Errorf("query movements: %w", err)
	}
	defer rows.Close()

	movements := make([]board.Movement, 0, 32)
	for rows.Next() {
		var (
			movement     board.Movement
			fromStageID  sql.NullInt64
			fromStageNam sql.NullString
			userID       sql.NullInt64
			userName     sql.NullString
		)

		if err := rows.Scan(
			&movement.ID,
			&movement.TaskID,
			&movement.TaskTitle,
			&fromStageID,
			&fromStageNam,
			&movement.To.ID,
			&movement.To.Name,
			&userID,
			&userName,
			&movement.MovedAt,
		); err != nil {
			return nil, fmt.Errorf("scan movement: %w", err)
		}

		if fromStageID.Valid {
			movement.From = &board.StageRef{ID: fromStageID.Int64, Name: fromStageNam.String}
		}
		if userID.Valid {
			movement.User = &board.Actor{ID: userID.Int64, Name: userName.String}
		}

		movements = append(movements, movement)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate movements: %w", err)
	}

	return movements, nil
}

// taskVisible reports a soft-deleted task (or one on a deleted board) as
// ErrTaskNotFound, which is how every other read treats it.
func taskVisible(ctx context.Context, q querier, taskID int64) error {
	var found int

	err := q.QueryRowContext(ctx, taskVisibleSQL, taskID).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return board.ErrTaskNotFound
	}
	if err != nil {
		return fmt.Errorf("find task %d: %w", taskID, err)
	}
	return nil
}

// logAction appends one entry to the board's activity feed inside the caller's
// transaction, so the log can never disagree with the change it describes.
func logAction(ctx context.Context, tx *sql.Tx, boardID int64, taskID, actorID *int64, actionType string, payload map[string]any) error {
	var body any
	if len(payload) > 0 {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("encode %s payload: %w", actionType, err)
		}
		body = string(encoded)
	}

	if _, err := tx.ExecContext(ctx, insertActionSQL,
		boardID, optionalID(taskID), optionalID(actorID), actionType, body); err != nil {
		return fmt.Errorf("log %s: %w", actionType, err)
	}
	return nil
}
