package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"kanban-dashboard/internal/domain/board"
)

// positionOffset keeps the two-phase renumber from colliding with the unique
// (board_id, position) key while positions are being rewritten.
const positionOffset = 100000

// stageSelect reads a stage with its live task count. Stages of a soft-deleted
// board are invisible, which is what makes their children return 404.
const stageSelect = `
SELECT s.id, s.board_id, s.stage_name, s.position, s.wip_limit,
       s.created_at, s.updated_at, COUNT(t.id) AS task_count
FROM stage AS s
JOIN board AS b ON b.id = s.board_id AND b.deleted_at IS NULL
LEFT JOIN task AS t ON t.stage_id = s.id AND t.deleted_at IS NULL`

const stageGroupBy = `
GROUP BY s.id, s.board_id, s.stage_name, s.position, s.wip_limit, s.created_at, s.updated_at`

const (
	findStageQuery   = stageSelect + "\nWHERE s.id = ?" + stageGroupBy
	listStagesQuery  = stageSelect + "\nWHERE s.board_id = ?" + stageGroupBy + "\nORDER BY s.position"
	stageIDsQuery    = "SELECT id FROM stage WHERE board_id = ? ORDER BY position"
	lockStageIDsSQL  = "SELECT id FROM stage WHERE board_id = ? ORDER BY position FOR UPDATE"
	lockBoardSQL     = "SELECT id FROM board WHERE id = ? AND deleted_at IS NULL FOR UPDATE"
	nextPositionSQL  = "SELECT COALESCE(MAX(position) + 1, 0) FROM stage WHERE board_id = ?"
	offsetStagesSQL  = "UPDATE stage SET position = position + ? WHERE board_id = ?"
	setStageOrderSQL = "UPDATE stage SET position = ? WHERE id = ?"
)

// rowScanner is satisfied by both *sql.Row and *sql.Rows.
type rowScanner interface {
	Scan(dest ...any) error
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

// ListStages returns the board's stages in workflow order.
func (r *BoardRepository) ListStages(ctx context.Context, boardID int64) ([]board.StageView, error) {
	return listStages(ctx, r.db, boardID)
}

// FindStage returns one stage with its live task count.
func (r *BoardRepository) FindStage(ctx context.Context, stageID int64) (board.StageView, error) {
	view, err := scanStageView(r.db.QueryRowContext(ctx, findStageQuery, stageID))
	if errors.Is(err, sql.ErrNoRows) {
		return board.StageView{}, board.ErrStageNotFound
	}
	if err != nil {
		return board.StageView{}, fmt.Errorf("find stage %d: %w", stageID, err)
	}
	return view, nil
}

// CreateStage appends a stage at the end of the workflow.
func (r *BoardRepository) CreateStage(ctx context.Context, stage board.Stage, userID int64) (board.StageView, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return board.StageView{}, fmt.Errorf("begin create stage: %w", err)
	}
	defer tx.Rollback()

	// Locking the board serializes structural changes, so two concurrent
	// creations cannot pick the same position.
	if err := lockBoard(ctx, tx, stage.BoardID); err != nil {
		return board.StageView{}, err
	}

	var position int
	if err := tx.QueryRowContext(ctx, nextPositionSQL, stage.BoardID).Scan(&position); err != nil {
		return board.StageView{}, fmt.Errorf("next stage position: %w", err)
	}

	result, err := tx.ExecContext(ctx,
		"INSERT INTO stage (board_id, stage_name, position, wip_limit) VALUES (?, ?, ?, ?)",
		stage.BoardID, stage.Name, position, int(stage.WipLimit))
	if err != nil {
		return board.StageView{}, fmt.Errorf("insert stage: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return board.StageView{}, fmt.Errorf("stage id: %w", err)
	}

	if err := logAction(ctx, tx, stage.BoardID, nil, &userID, board.ActionStageCreated, map[string]any{
		"stage_id":   id,
		"stage_name": stage.Name,
		"position":   position,
		"wip_limit":  int(stage.WipLimit),
	}); err != nil {
		return board.StageView{}, err
	}

	if err := tx.Commit(); err != nil {
		return board.StageView{}, fmt.Errorf("commit create stage: %w", err)
	}

	stage.ID = id
	stage.Position = position

	return board.StageView{Stage: stage}, nil
}

// UpdateStage persists the stage name and WIP limit.
func (r *BoardRepository) UpdateStage(ctx context.Context, stage board.Stage, userID int64) (board.StageView, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return board.StageView{}, fmt.Errorf("begin update stage: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
UPDATE stage AS s
JOIN board AS b ON b.id = s.board_id AND b.deleted_at IS NULL
SET s.stage_name = ?, s.wip_limit = ?
WHERE s.id = ?`, stage.Name, int(stage.WipLimit), stage.ID)
	if err != nil {
		return board.StageView{}, fmt.Errorf("update stage %d: %w", stage.ID, err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return board.StageView{}, fmt.Errorf("update stage %d rows: %w", stage.ID, err)
	}
	if affected == 0 {
		return board.StageView{}, board.ErrStageNotFound
	}

	view, err := scanStageView(tx.QueryRowContext(ctx, findStageQuery, stage.ID))
	if err != nil {
		return board.StageView{}, fmt.Errorf("read updated stage %d: %w", stage.ID, err)
	}

	if err := logAction(ctx, tx, view.BoardID, nil, &userID, board.ActionStageUpdated, map[string]any{
		"stage_id":   view.ID,
		"stage_name": view.Name,
		"wip_limit":  int(view.WipLimit),
	}); err != nil {
		return board.StageView{}, err
	}

	if err := tx.Commit(); err != nil {
		return board.StageView{}, fmt.Errorf("commit update stage: %w", err)
	}

	return view, nil
}

// DeleteStage removes a stage that no task or movement references, then keeps
// the remaining positions dense.
func (r *BoardRepository) DeleteStage(ctx context.Context, stageID int64, userID int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete stage: %w", err)
	}
	defer tx.Rollback()

	var (
		boardID   int64
		stageName string
	)
	err = tx.QueryRowContext(ctx, `
SELECT s.board_id, s.stage_name FROM stage AS s
JOIN board AS b ON b.id = s.board_id AND b.deleted_at IS NULL
WHERE s.id = ?`, stageID).Scan(&boardID, &stageName)
	if errors.Is(err, sql.ErrNoRows) {
		return board.ErrStageNotFound
	}
	if err != nil {
		return fmt.Errorf("find stage %d: %w", stageID, err)
	}

	if err := lockBoard(ctx, tx, boardID); err != nil {
		return err
	}

	// Every task counts, including soft-deleted ones: the foreign key still
	// points at the stage and deleting it would cascade the rows away.
	var tasks int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM task WHERE stage_id = ?", stageID).Scan(&tasks); err != nil {
		return fmt.Errorf("count tasks of stage %d: %w", stageID, err)
	}

	var movements int
	if err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM task_movement WHERE from_stage_id = ? OR to_stage_id = ?",
		stageID, stageID).Scan(&movements); err != nil {
		return fmt.Errorf("count movements of stage %d: %w", stageID, err)
	}

	if tasks > 0 || movements > 0 {
		return &board.StageInUseError{StageID: stageID, Tasks: tasks, Movements: movements}
	}

	result, err := tx.ExecContext(ctx, "DELETE FROM stage WHERE id = ?", stageID)
	if err != nil {
		return fmt.Errorf("delete stage %d: %w", stageID, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete stage %d rows: %w", stageID, err)
	}
	if affected == 0 {
		return board.ErrStageNotFound
	}

	ordered, err := stageIDs(ctx, tx, boardID, false)
	if err != nil {
		return err
	}
	if err := renumberStages(ctx, tx, boardID, ordered); err != nil {
		return err
	}

	if err := logAction(ctx, tx, boardID, nil, &userID, board.ActionStageDeleted, map[string]any{
		"stage_id":   stageID,
		"stage_name": stageName,
	}); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete stage: %w", err)
	}
	return nil
}

// ReorderStages rewrites positions to match the given order.
func (r *BoardRepository) ReorderStages(ctx context.Context, boardID int64, stageIDsInOrder []int64) ([]board.StageView, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin reorder stages: %w", err)
	}
	defer tx.Rollback()

	if err := lockBoard(ctx, tx, boardID); err != nil {
		return nil, err
	}

	// Re-check inside the transaction: a stage created or deleted between the
	// use case validation and this point would otherwise be left out of the
	// renumber and keep an offset position.
	existing, err := stageIDs(ctx, tx, boardID, true)
	if err != nil {
		return nil, err
	}
	if err := board.ValidateStageOrder(existing, stageIDsInOrder); err != nil {
		return nil, err
	}

	if err := renumberStages(ctx, tx, boardID, stageIDsInOrder); err != nil {
		return nil, err
	}

	views, err := listStages(ctx, tx, boardID)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit reorder stages: %w", err)
	}
	return views, nil
}

// lockBoard takes the board row lock and reports a missing (or soft-deleted)
// board as ErrBoardNotFound.
func lockBoard(ctx context.Context, tx *sql.Tx, boardID int64) error {
	var id int64
	err := tx.QueryRowContext(ctx, lockBoardSQL, boardID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return board.ErrBoardNotFound
	}
	if err != nil {
		return fmt.Errorf("lock board %d: %w", boardID, err)
	}
	return nil
}

// stageIDs returns the board's stage ids in workflow order, optionally locking
// them.
func stageIDs(ctx context.Context, tx *sql.Tx, boardID int64, lock bool) ([]int64, error) {
	query := stageIDsQuery
	if lock {
		query = lockStageIDsSQL
	}

	rows, err := tx.QueryContext(ctx, query, boardID)
	if err != nil {
		return nil, fmt.Errorf("query stage ids of board %d: %w", boardID, err)
	}
	defer rows.Close()

	ids := make([]int64, 0, 8)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan stage id: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate stage ids: %w", err)
	}
	return ids, nil
}

// renumberStages rewrites positions to 0..n-1 in two phases, so the unique key
// never sees a duplicate while rows are moving.
func renumberStages(ctx context.Context, tx *sql.Tx, boardID int64, orderedIDs []int64) error {
	if len(orderedIDs) == 0 {
		return nil
	}

	if _, err := tx.ExecContext(ctx, offsetStagesSQL, positionOffset, boardID); err != nil {
		return fmt.Errorf("offset stage positions: %w", err)
	}
	for index, id := range orderedIDs {
		if _, err := tx.ExecContext(ctx, setStageOrderSQL, index, id); err != nil {
			return fmt.Errorf("set position of stage %d: %w", id, err)
		}
	}
	return nil
}

func listStages(ctx context.Context, q querier, boardID int64) ([]board.StageView, error) {
	rows, err := q.QueryContext(ctx, listStagesQuery, boardID)
	if err != nil {
		return nil, fmt.Errorf("query stages of board %d: %w", boardID, err)
	}
	defer rows.Close()

	views := make([]board.StageView, 0, 8)
	for rows.Next() {
		view, err := scanStageView(rows)
		if err != nil {
			return nil, fmt.Errorf("scan stage: %w", err)
		}
		views = append(views, view)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate stages: %w", err)
	}
	return views, nil
}

func scanStageView(scanner rowScanner) (board.StageView, error) {
	var (
		view     board.StageView
		wipLimit int
	)

	err := scanner.Scan(
		&view.ID,
		&view.BoardID,
		&view.Name,
		&view.Position,
		&wipLimit,
		&view.CreatedAt,
		&view.UpdatedAt,
		&view.TaskCount,
	)
	if err != nil {
		return board.StageView{}, err
	}

	view.WipLimit = board.WipLimit(wipLimit)
	return view, nil
}
