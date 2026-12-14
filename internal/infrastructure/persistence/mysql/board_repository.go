package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"kanban-dashboard/internal/domain/board"
	"kanban-dashboard/internal/domain/user"
)

// BoardRepository is the MySQL implementation of board.BoardRepository.
type BoardRepository struct {
	db *sql.DB
}

var _ board.BoardRepository = (*BoardRepository)(nil)

// NewBoardRepository builds the repository around the connection pool.
func NewBoardRepository(db *sql.DB) *BoardRepository {
	return &BoardRepository{db: db}
}

// querier is satisfied by both *sql.DB and *sql.Tx, so the read helpers below
// can run inside a snapshot transaction or straight against the pool.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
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

const (
	findBoardQuery     = "SELECT id, board_name, description, created_at, updated_at FROM board WHERE id = ? AND deleted_at IS NULL"
	insertBoardSQL     = "INSERT INTO board (board_name, description) VALUES (?, ?)"
	softDeleteBoardSQL = "UPDATE board SET deleted_at = CURRENT_TIMESTAMP(6) WHERE id = ? AND deleted_at IS NULL"
)

// Tasks are ordered by the workflow: stage position first, then position
// inside the stage. The id breaks ties so the order is deterministic even if a
// position invariant were ever broken.
const listTasksQuery = `
SELECT t.id, t.board_id, t.stage_id, t.title, t.description, t.position,
       t.created_at, t.updated_at,
       p.id, p.priority_name, p.level, p.color,
       t.assignee_id, u.user_name
FROM task AS t
JOIN stage AS s ON s.id = t.stage_id
JOIN priority AS p ON p.id = t.priority_id
LEFT JOIN ` + "`user`" + ` AS u ON u.id = t.assignee_id
WHERE t.board_id = ? AND t.deleted_at IS NULL
ORDER BY s.position, t.position, t.id`

// listTaskLabelsQuery reads the labels of every live task of a board in one
// pass. The board filters on both sides: a task_label row never carries a board
// id, so the join is what keeps labels from another board out.
const listTaskLabelsQuery = `
SELECT tl.task_id, l.id, l.board_id, l.name, l.color
FROM task_label AS tl
JOIN label AS l ON l.id = tl.label_id
JOIN task AS t ON t.id = tl.task_id
WHERE t.board_id = ? AND t.deleted_at IS NULL AND l.board_id = ?
ORDER BY tl.task_id, l.name`

const listBoardLabelsQuery = `
SELECT id, board_id, name, color
FROM label
WHERE board_id = ?
ORDER BY name`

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

// FindBoardDetail reads the board screen payload. The read-only transaction
// gives all four queries one snapshot, so a task moved concurrently cannot show
// up under a stage that is missing from the same response.
func (r *BoardRepository) FindBoardDetail(ctx context.Context, boardID int64) (board.BoardDetail, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return board.BoardDetail{}, fmt.Errorf("begin read board %d: %w", boardID, err)
	}
	defer tx.Rollback()

	found, err := findBoard(ctx, tx, boardID)
	if err != nil {
		return board.BoardDetail{}, err
	}

	stages, err := listStages(ctx, tx, boardID)
	if err != nil {
		return board.BoardDetail{}, err
	}

	tasks, err := listTasks(ctx, tx, boardID)
	if err != nil {
		return board.BoardDetail{}, err
	}

	labels, err := listLabels(ctx, tx, boardID)
	if err != nil {
		return board.BoardDetail{}, err
	}

	if err := tx.Commit(); err != nil {
		return board.BoardDetail{}, fmt.Errorf("commit read board %d: %w", boardID, err)
	}

	return board.BoardDetail{
		Board:  found,
		Stages: stages,
		Tasks:  tasks,
		Labels: labels,
	}, nil
}

// CreateBoard stores a new board and reads it back, so the answer carries the
// database generated timestamps.
func (r *BoardRepository) CreateBoard(ctx context.Context, b board.Board, userID int64) (board.Board, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return board.Board{}, fmt.Errorf("begin create board: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, insertBoardSQL, b.Name, b.Description)
	if err != nil {
		return board.Board{}, fmt.Errorf("insert board: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return board.Board{}, fmt.Errorf("board id: %w", err)
	}

	if err := logAction(ctx, tx, id, nil, &userID, board.ActionBoardCreated, map[string]any{
		"board_name": b.Name,
	}); err != nil {
		return board.Board{}, err
	}

	if err := tx.Commit(); err != nil {
		return board.Board{}, fmt.Errorf("commit create board: %w", err)
	}

	return findBoard(ctx, r.db, id)
}

// UpdateBoard writes only the provided fields. Building the SET clause from
// them, instead of writing both columns from a previously read copy, is what
// keeps two simultaneous partial updates from overwriting each other.
func (r *BoardRepository) UpdateBoard(ctx context.Context, boardID int64, name, description *string, userID int64) error {
	sets := make([]string, 0, 2)
	args := make([]any, 0, 3)
	payload := make(map[string]any, 2)

	if name != nil {
		sets = append(sets, "board_name = ?")
		args = append(args, *name)
		payload["board_name"] = *name
	}
	if description != nil {
		sets = append(sets, "description = ?")
		args = append(args, *description)
		payload["description"] = *description
	}

	// Nothing to write: the request was empty. Reading the row still reports a
	// missing board, and updated_at stays untouched.
	if len(sets) == 0 {
		_, err := findBoard(ctx, r.db, boardID)
		return err
	}

	query := "UPDATE board SET " + strings.Join(sets, ", ") + " WHERE id = ? AND deleted_at IS NULL"
	args = append(args, boardID)

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin update board %d: %w", boardID, err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("update board %d: %w", boardID, err)
	}

	// ClientFoundRows makes RowsAffected count matched rows, so an update that
	// stores identical values still proves the board exists.
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("update board %d rows: %w", boardID, err)
	}
	if affected == 0 {
		return board.ErrBoardNotFound
	}

	if err := logAction(ctx, tx, boardID, nil, &userID, board.ActionBoardUpdated, payload); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit update board %d: %w", boardID, err)
	}
	return nil
}

// DeleteBoard soft deletes a board. Its stages, tasks and labels stay in place
// and become unreachable through the deleted_at filter on the board.
func (r *BoardRepository) DeleteBoard(ctx context.Context, boardID int64) error {
	result, err := r.db.ExecContext(ctx, softDeleteBoardSQL, boardID)
	if err != nil {
		return fmt.Errorf("delete board %d: %w", boardID, err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete board %d rows: %w", boardID, err)
	}
	if affected == 0 {
		return board.ErrBoardNotFound
	}

	return nil
}

// BoardExists reports whether a live board exists.
func (r *BoardRepository) BoardExists(ctx context.Context, boardID int64) (bool, error) {
	var found int
	err := r.db.QueryRowContext(ctx,
		"SELECT 1 FROM board WHERE id = ? AND deleted_at IS NULL", boardID).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check board %d: %w", boardID, err)
	}
	return true, nil
}

// findBoard reads one live board row.
func findBoard(ctx context.Context, q querier, boardID int64) (board.Board, error) {
	var b board.Board

	err := q.QueryRowContext(ctx, findBoardQuery, boardID).Scan(
		&b.ID,
		&b.Name,
		&b.Description,
		&b.CreatedAt,
		&b.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return board.Board{}, board.ErrBoardNotFound
	}
	if err != nil {
		return board.Board{}, fmt.Errorf("find board %d: %w", boardID, err)
	}

	return b, nil
}

// listTasks returns the board's live tasks with priority, assignee and labels.
func listTasks(ctx context.Context, q querier, boardID int64) ([]board.Task, error) {
	rows, err := q.QueryContext(ctx, listTasksQuery, boardID)
	if err != nil {
		return nil, fmt.Errorf("query tasks of board %d: %w", boardID, err)
	}
	defer rows.Close()

	tasks := make([]board.Task, 0, 16)
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, fmt.Errorf("scan task: %w", err)
		}
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tasks: %w", err)
	}

	labelsByTask, err := listTaskLabels(ctx, q, boardID)
	if err != nil {
		return nil, err
	}
	for index := range tasks {
		if labels, ok := labelsByTask[tasks[index].ID]; ok {
			tasks[index].Labels = labels
		}
	}

	return tasks, nil
}

func scanTask(scanner rowScanner) (board.Task, error) {
	var (
		task         board.Task
		assigneeID   sql.NullInt64
		assigneeName sql.NullString
	)

	err := scanner.Scan(
		&task.ID,
		&task.BoardID,
		&task.StageID,
		&task.Title,
		&task.Description,
		&task.Position,
		&task.CreatedAt,
		&task.UpdatedAt,
		&task.Priority.ID,
		&task.Priority.Name,
		&task.Priority.Level,
		&task.Priority.Color,
		&assigneeID,
		&assigneeName,
	)
	if err != nil {
		return board.Task{}, err
	}

	if assigneeID.Valid {
		task.Assignee = &user.Assignee{ID: assigneeID.Int64, Name: assigneeName.String}
	}

	// A nil slice would encode as JSON null; the contract promises [].
	task.Labels = []board.Label{}

	return task, nil
}

// listTaskLabels groups every live task's labels by task id.
func listTaskLabels(ctx context.Context, q querier, boardID int64) (map[int64][]board.Label, error) {
	rows, err := q.QueryContext(ctx, listTaskLabelsQuery, boardID, boardID)
	if err != nil {
		return nil, fmt.Errorf("query task labels of board %d: %w", boardID, err)
	}
	defer rows.Close()

	byTask := make(map[int64][]board.Label, 16)
	for rows.Next() {
		var (
			taskID int64
			label  board.Label
		)

		if err := rows.Scan(&taskID, &label.ID, &label.BoardID, &label.Name, &label.Color); err != nil {
			return nil, fmt.Errorf("scan task label: %w", err)
		}

		byTask[taskID] = append(byTask[taskID], label)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate task labels: %w", err)
	}

	return byTask, nil
}

// listLabels returns the board's labels ordered by name.
func listLabels(ctx context.Context, q querier, boardID int64) ([]board.Label, error) {
	rows, err := q.QueryContext(ctx, listBoardLabelsQuery, boardID)
	if err != nil {
		return nil, fmt.Errorf("query labels of board %d: %w", boardID, err)
	}
	defer rows.Close()

	labels := make([]board.Label, 0, 8)
	for rows.Next() {
		var label board.Label
		if err := rows.Scan(&label.ID, &label.BoardID, &label.Name, &label.Color); err != nil {
			return nil, fmt.Errorf("scan label: %w", err)
		}
		labels = append(labels, label)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate labels: %w", err)
	}

	return labels, nil
}
