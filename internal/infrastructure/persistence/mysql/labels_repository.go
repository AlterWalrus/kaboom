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
	updateLabelSQL = "UPDATE label SET name = COALESCE(?, name), color = COALESCE(?, color) WHERE id = ?"
	deleteLabelSQL = "DELETE FROM label WHERE id = ?"
)

// UpdateLabel updates an existing label.
func (r *BoardRepository) UpdateLabel(ctx context.Context, labelID int64, name, color *string) (board.Label, error) {
	res, err := r.db.ExecContext(ctx, updateLabelSQL, name, color, labelID)
	if err != nil {
		if strings.Contains(err.Error(), "1062") || strings.Contains(err.Error(), "Duplicate entry") {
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
