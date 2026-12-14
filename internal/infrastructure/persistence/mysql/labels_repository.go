package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"kanban-dashboard/internal/domain/board"
)

const (
	findLabelSQL   = "SELECT id, board_id, name, color FROM label WHERE id = ?"
	insertLabelSQL = "INSERT INTO label (board_id, name, color) VALUES (?, ?, ?)"
	updateLabelSQL = "UPDATE label SET name = COALESCE(?, name), color = COALESCE(?, color) WHERE id = ?"
	deleteLabelSQL = "DELETE FROM label WHERE id = ?"
)

// LabelRepository is the MySQL implementation of board.LabelRepository.
type LabelRepository struct {
	db *sql.DB
}

var _ board.LabelRepository = (*LabelRepository)(nil)

// NewLabelRepository builds the repository around the connection pool.
func NewLabelRepository(db *sql.DB) *LabelRepository {
	return &LabelRepository{db: db}
}

// CreateLabel stores a new label on its board. It locks the board so a
// concurrent creation cannot slip past the unique (board_id, name) index, and
// records the label_added action in the same transaction.
func (r *LabelRepository) CreateLabel(ctx context.Context, label board.Label, userID int64) (board.Label, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return board.Label{}, fmt.Errorf("begin create label: %w", err)
	}
	defer tx.Rollback()

	if err := lockBoard(ctx, tx, label.BoardID); err != nil {
		return board.Label{}, err
	}

	result, err := tx.ExecContext(ctx, insertLabelSQL, label.BoardID, label.Name, label.Color)
	if err != nil {
		if strings.Contains(err.Error(), "1062") || strings.Contains(err.Error(), "Duplicate entry") {
			return board.Label{}, &board.LabelNameTakenError{Name: label.Name}
		}
		return board.Label{}, fmt.Errorf("insert label: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return board.Label{}, fmt.Errorf("label id: %w", err)
	}

	if err := logAction(ctx, tx, label.BoardID, nil, &userID, board.ActionLabelAdded, map[string]any{
		"label_id": id,
		"name":     label.Name,
		"color":    label.Color,
	}); err != nil {
		return board.Label{}, err
	}

	if err := tx.Commit(); err != nil {
		return board.Label{}, fmt.Errorf("commit create label: %w", err)
	}

	label.ID = id
	return label, nil
}

// UpdateLabel updates an existing label. A label whose board was soft deleted
// is unreachable, so it reports ErrLabelNotFound like every other child.
func (r *LabelRepository) UpdateLabel(ctx context.Context, labelID int64, name, color *string) (board.Label, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return board.Label{}, fmt.Errorf("begin update label: %w", err)
	}
	defer tx.Rollback()

	if _, _, err := labelOnLiveBoard(ctx, tx, labelID); err != nil {
		return board.Label{}, err
	}

	if _, err := tx.ExecContext(ctx, updateLabelSQL, name, color, labelID); err != nil {
		if strings.Contains(err.Error(), "1062") || strings.Contains(err.Error(), "Duplicate entry") {
			if name != nil {
				return board.Label{}, &board.LabelNameTakenError{Name: *name}
			}
			return board.Label{}, board.ErrLabelNameTaken
		}
		return board.Label{}, fmt.Errorf("update label %d: %w", labelID, err)
	}

	var l board.Label
	err = tx.QueryRowContext(ctx, findLabelSQL, labelID).Scan(&l.ID, &l.BoardID, &l.Name, &l.Color)
	if errors.Is(err, sql.ErrNoRows) {
		return board.Label{}, board.ErrLabelNotFound
	}
	if err != nil {
		return board.Label{}, fmt.Errorf("find updated label: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return board.Label{}, fmt.Errorf("commit update label: %w", err)
	}
	return l, nil
}

// DeleteLabel removes a label and records the label_removed action in the same
// transaction. A label whose board was soft deleted reports ErrLabelNotFound.
func (r *LabelRepository) DeleteLabel(ctx context.Context, labelID int64, userID int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete label: %w", err)
	}
	defer tx.Rollback()

	boardID, name, err := labelOnLiveBoard(ctx, tx, labelID)
	if err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, deleteLabelSQL, labelID); err != nil {
		return fmt.Errorf("delete label %d: %w", labelID, err)
	}

	if err := logAction(ctx, tx, boardID, nil, &userID, board.ActionLabelRemoved, map[string]any{
		"label_id": labelID,
		"name":     name,
	}); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete label %d: %w", labelID, err)
	}
	return nil
}

// labelOnLiveBoard returns a label's board and name, joined to a live board so
// a label on a soft-deleted board is reported as ErrLabelNotFound.
func labelOnLiveBoard(ctx context.Context, q querier, labelID int64) (int64, string, error) {
	var (
		boardID int64
		name    string
	)

	err := q.QueryRowContext(ctx, `
SELECT l.board_id, l.name
FROM label AS l
JOIN board AS b ON b.id = l.board_id AND b.deleted_at IS NULL
WHERE l.id = ?`, labelID).Scan(&boardID, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", board.ErrLabelNotFound
	}
	if err != nil {
		return 0, "", fmt.Errorf("find label %d: %w", labelID, err)
	}

	return boardID, name, nil
}
