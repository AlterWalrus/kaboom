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

// CreateLabel stores a new label on its board. It locks the board so a
// concurrent creation cannot slip past the unique (board_id, name) index, and
// records the label_added action in the same transaction.
func (r *BoardRepository) CreateLabel(ctx context.Context, label board.Label, userID int64) (board.Label, error) {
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

// UpdateLabel updates an existing label.
func (r *BoardRepository) UpdateLabel(ctx context.Context, labelID int64, name, color *string) (board.Label, error) {
	res, err := r.db.ExecContext(ctx, updateLabelSQL, name, color, labelID)
	if err != nil {
		if strings.Contains(err.Error(), "1062") || strings.Contains(err.Error(), "Duplicate entry") {
			if name != nil {
				return board.Label{}, &board.LabelNameTakenError{Name: *name}
			}
			return board.Label{}, board.ErrLabelNameTaken
		}
		return board.Label{}, fmt.Errorf("update label %d: %w", labelID, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return board.Label{}, fmt.Errorf("check affected rows: %w", err)
	}
	if affected == 0 {
		// Check if it exists
		var exists int
		if err := r.db.QueryRowContext(ctx, "SELECT 1 FROM label WHERE id = ?", labelID).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
			return board.Label{}, board.ErrLabelNotFound
		}
	}

	var l board.Label
	err = r.db.QueryRowContext(ctx, findLabelSQL, labelID).Scan(&l.ID, &l.BoardID, &l.Name, &l.Color)
	if errors.Is(err, sql.ErrNoRows) {
		return board.Label{}, board.ErrLabelNotFound
	}
	if err != nil {
		return board.Label{}, fmt.Errorf("find updated label: %w", err)
	}
	return l, nil
}

// DeleteLabel removes a label.
func (r *BoardRepository) DeleteLabel(ctx context.Context, labelID int64) error {
	res, err := r.db.ExecContext(ctx, deleteLabelSQL, labelID)
	if err != nil {
		return fmt.Errorf("delete label %d: %w", labelID, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check affected rows: %w", err)
	}
	if affected == 0 {
		return board.ErrLabelNotFound
	}
	return nil
}
