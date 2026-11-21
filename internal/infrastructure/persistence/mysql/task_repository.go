package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"

	"kanban-dashboard/internal/domain/board"
)

const findTaskQuery = `
SELECT t.id, t.board_id, t.stage_id, t.title, t.description, t.position,
       t.created_at, t.updated_at,
       p.id, p.priority_name, p.level, p.color,
       t.assignee_id, u.user_name
FROM task AS t
JOIN stage AS s ON s.id = t.stage_id
JOIN board AS b ON b.id = t.board_id AND b.deleted_at IS NULL
JOIN priority AS p ON p.id = t.priority_id
LEFT JOIN ` + "`user`" + ` AS u ON u.id = t.assignee_id
WHERE t.id = ? AND t.deleted_at IS NULL`

// taskLabelsQuery reads one task's labels, filtered to its board so a stray
// task_label row can never leak a label from another board.
const taskLabelsQuery = `
SELECT l.id, l.board_id, l.name, l.color
FROM task_label AS tl
JOIN label AS l ON l.id = tl.label_id
JOIN task AS t ON t.id = tl.task_id
WHERE tl.task_id = ? AND t.deleted_at IS NULL AND l.board_id = t.board_id
ORDER BY l.name`

const (
	lockStageSQL = "SELECT board_id, wip_limit FROM stage WHERE id = ? FOR UPDATE"
	liveBoardSQL = "SELECT 1 FROM board WHERE id = ? AND deleted_at IS NULL"

	taskIDsSQL = `
SELECT id FROM task
WHERE stage_id = ? AND deleted_at IS NULL
ORDER BY position, id`

	setTaskPositionSQL = "UPDATE task SET position = ? WHERE id = ?"
	softDeleteTaskSQL  = "UPDATE task SET deleted_at = CURRENT_TIMESTAMP(6) WHERE id = ? AND deleted_at IS NULL"
	moveTaskStageSQL   = "UPDATE task SET stage_id = ? WHERE id = ? AND deleted_at IS NULL"
	lockTaskSQL        = "SELECT stage_id FROM task WHERE id = ? AND deleted_at IS NULL FOR UPDATE"

	insertMovementSQL = `
INSERT INTO task_movement (task_id, user_id, from_stage_id, to_stage_id)
VALUES (?, ?, ?, ?)`

	findPrioritySQL = "SELECT id, priority_name, level, color FROM priority WHERE id = ?"
	findAssigneeSQL = "SELECT id, user_name FROM `user` WHERE id = ?"
	listPrioritiesSQL = "SELECT id, priority_name, level, color FROM priority ORDER BY level ASC"
	listUsersSQL = "SELECT id, user_name, email, created_at FROM `user` ORDER BY user_name ASC"
	findUserSQL = "SELECT id, user_name, email, created_at FROM `user` WHERE id = ?"
	findLabelSQL   = "SELECT id, board_id, name, color FROM label WHERE id = ?"
	updateLabelSQL = "UPDATE label SET name = COALESCE(?, name), color = COALESCE(?, color) WHERE id = ?"
	deleteLabelSQL = "DELETE FROM label WHERE id = ?"
)

// FindTask returns one live task, expanded with priority, assignee and labels.
func (r *BoardRepository) FindTask(ctx context.Context, taskID int64) (board.Task, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return board.Task{}, fmt.Errorf("begin read task %d: %w", taskID, err)
	}
	defer tx.Rollback()

	task, err := findTask(ctx, tx, taskID)
	if err != nil {
		return board.Task{}, err
	}

	if err := tx.Commit(); err != nil {
		return board.Task{}, fmt.Errorf("commit read task %d: %w", taskID, err)
	}
	return task, nil
}

// CreateTask inserts a task in its stage. Locking the stage row serializes
// creation, so two concurrent requests cannot both pass the WIP check or pick
// the same position.
func (r *BoardRepository) CreateTask(ctx context.Context, task board.Task, position *int, labelIDs []int64) (board.Task, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return board.Task{}, fmt.Errorf("begin create task: %w", err)
	}
	defer tx.Rollback()

	_, limit, err := lockStage(ctx, tx, task.StageID)
	if err != nil {
		return board.Task{}, err
	}

	ids, err := taskIDs(ctx, tx, task.StageID, true)
	if err != nil {
		return board.Task{}, err
	}

	if limit > 0 && len(ids) >= limit {
		return board.Task{}, &board.WipLimitReachedError{
			StageID: task.StageID,
			Limit:   limit,
			Current: len(ids),
		}
	}

	labels, err := validateTaskLabels(ctx, tx, task.BoardID, labelIDs)
	if err != nil {
		return board.Task{}, err
	}

	// There is no unique key on (stage_id, position), so the row is inserted at
	// the end and every position is rewritten afterwards to match the order.
	result, err := tx.ExecContext(ctx, `
INSERT INTO task (board_id, stage_id, title, description, priority_id, assignee_id, position)
VALUES (?, ?, ?, ?, ?, ?, ?)`,
		task.BoardID, task.StageID, task.Title, task.Description, task.Priority.ID,
		assigneeID(task.Assignee), len(ids))
	if err != nil {
		return board.Task{}, fmt.Errorf("insert task: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return board.Task{}, fmt.Errorf("task id: %w", err)
	}

	index := len(ids)
	if position != nil {
		index = board.ClampPosition(*position, len(ids))
	}
	if err := renumberTasks(ctx, tx, insertAt(ids, id, index)); err != nil {
		return board.Task{}, err
	}

	for _, labelID := range labels {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO task_label (task_id, label_id) VALUES (?, ?)", id, labelID); err != nil {
			return board.Task{}, fmt.Errorf("link label %d to task %d: %w", labelID, id, err)
		}
	}

	if err := logAction(ctx, tx, task.BoardID, &id, nil, board.ActionTaskCreated, map[string]any{
		"stage_id": task.StageID,
		"title":    task.Title,
		"position": index,
	}); err != nil {
		return board.Task{}, err
	}

	created, err := findTask(ctx, tx, id)
	if err != nil {
		return board.Task{}, fmt.Errorf("read created task %d: %w", id, err)
	}

	if err := tx.Commit(); err != nil {
		return board.Task{}, fmt.Errorf("commit create task: %w", err)
	}
	return created, nil
}

// UpdateTask writes the fields present in the patch. The stage never changes
// here: MoveTask owns that, with the WIP check and the movement record.
func (r *BoardRepository) UpdateTask(ctx context.Context, taskID int64, patch board.TaskPatch) (board.Task, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return board.Task{}, fmt.Errorf("begin update task %d: %w", taskID, err)
	}
	defer tx.Rollback()

	stageID, _, _, err := taskContext(ctx, tx, taskID)
	if err != nil {
		return board.Task{}, err
	}

	// Locking the stage before touching positions keeps two concurrent reorders
	// of the same stage from producing a duplicate index.
	if _, _, err := lockStage(ctx, tx, stageID); err != nil {
		return board.Task{}, err
	}

	sets := make([]string, 0, 5)
	args := make([]any, 0, 6)

	if patch.Title != nil {
		sets = append(sets, "title = ?")
		args = append(args, *patch.Title)
	}
	if patch.Description != nil {
		sets = append(sets, "description = ?")
		args = append(args, *patch.Description)
	}
	if patch.PriorityID != nil {
		sets = append(sets, "priority_id = ?")
		args = append(args, *patch.PriorityID)
	}
	if patch.Unassign {
		sets = append(sets, "assignee_id = NULL")
	} else if patch.AssigneeID != nil {
		sets = append(sets, "assignee_id = ?")
		args = append(args, *patch.AssigneeID)
	}

	if len(sets) > 0 {
		args = append(args, taskID)
		query := "UPDATE task SET " + strings.Join(sets, ", ") + " WHERE id = ? AND deleted_at IS NULL"

		result, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return board.Task{}, fmt.Errorf("update task %d: %w", taskID, err)
		}

		affected, err := result.RowsAffected()
		if err != nil {
			return board.Task{}, fmt.Errorf("update task %d rows: %w", taskID, err)
		}
		if affected == 0 {
			return board.Task{}, board.ErrTaskNotFound
		}
	}

	if patch.Position != nil {
		ids, err := taskIDs(ctx, tx, stageID, true)
		if err != nil {
			return board.Task{}, err
		}

		remaining := make([]int64, 0, len(ids))
		for _, id := range ids {
			if id != taskID {
				remaining = append(remaining, id)
			}
		}
		index := board.ClampPosition(*patch.Position, len(remaining))
		if err := renumberTasks(ctx, tx, insertAt(remaining, taskID, index)); err != nil {
			return board.Task{}, err
		}
	}

	updated, err := findTask(ctx, tx, taskID)
	if err != nil {
		return board.Task{}, fmt.Errorf("read updated task %d: %w", taskID, err)
	}

	if err := logTaskUpdate(ctx, tx, updated, patch); err != nil {
		return board.Task{}, err
	}

	if err := tx.Commit(); err != nil {
		return board.Task{}, fmt.Errorf("commit update task %d: %w", taskID, err)
	}
	return updated, nil
}

// logTaskUpdate records an edit. Assignments get their own action type because
// the feed calls them out; every other field shares task_updated.
func logTaskUpdate(ctx context.Context, tx *sql.Tx, task board.Task, patch board.TaskPatch) error {
	if patch.Unassign || patch.AssigneeID != nil {
		var assignee any
		if patch.AssigneeID != nil {
			assignee = *patch.AssigneeID
		}
		if err := logAction(ctx, tx, task.BoardID, &task.ID, nil, board.ActionTaskAssigned, map[string]any{
			"assignee_id": assignee,
		}); err != nil {
			return err
		}
	}

	fields := make([]string, 0, 4)
	if patch.Title != nil {
		fields = append(fields, "title")
	}
	if patch.Description != nil {
		fields = append(fields, "description")
	}
	if patch.PriorityID != nil {
		fields = append(fields, "priority_id")
	}
	if patch.Position != nil {
		fields = append(fields, "position")
	}
	if len(fields) == 0 {
		return nil
	}

	return logAction(ctx, tx, task.BoardID, &task.ID, nil, board.ActionTaskUpdated, map[string]any{
		"fields": fields,
	})
}

// MoveTask moves a task to another stage of the same board, or reorders it
// inside its current stage.
//
// Stage rows are locked before the task row, the same order every other write
// path uses, so a create in the source stage and a move cannot deadlock. The
// task's stage is read before the locks are taken, so it can be stale by the
// time the locks are held; that rare case is retried with fresh data.
func (r *BoardRepository) MoveTask(ctx context.Context, taskID, stageID int64, position *int, userID *int64) (board.Task, error) {
	const attempts = 3

	for attempt := 1; ; attempt++ {
		task, err := r.moveTask(ctx, taskID, stageID, position, userID)
		if !errors.Is(err, errStageChanged) || attempt == attempts {
			return task, err
		}
	}
}

// errStageChanged signals a stale source stage read inside a move, which is
// safe to retry because the transaction has been rolled back.
var errStageChanged = errors.New("task stage changed during move")

func (r *BoardRepository) moveTask(ctx context.Context, taskID, stageID int64, position *int, userID *int64) (board.Task, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return board.Task{}, fmt.Errorf("begin move task %d: %w", taskID, err)
	}
	defer tx.Rollback()

	sourceStage, _, _, err := taskContext(ctx, tx, taskID)
	if err != nil {
		return board.Task{}, err
	}

	stages, err := lockStages(ctx, tx, sourceStage, stageID)
	if err != nil {
		return board.Task{}, err
	}

	boardID := stages[sourceStage].boardID
	if stages[stageID].boardID != boardID {
		return board.Task{}, &board.StageNotInBoardError{StageID: stageID}
	}

	// Holding the source stage lock no other transaction can move the task, so
	// this read is the one that counts.
	current, err := lockTaskStage(ctx, tx, taskID)
	if err != nil {
		return board.Task{}, err
	}
	if current != sourceStage {
		return board.Task{}, errStageChanged
	}

	changed := stageID != sourceStage
	if !changed && position == nil {
		// The task is already in the requested stage and no index was asked
		// for: rewriting the stage would move the task for no reason.
		return finishMove(ctx, tx, taskID)
	}

	targetIDs, err := taskIDs(ctx, tx, stageID, true)
	if err != nil {
		return board.Task{}, err
	}

	// The target without the task: it is already there on a same-stage
	// reorder, and absent from it on a real move.
	targetTasks := make([]int64, 0, len(targetIDs)+1)
	for _, id := range targetIDs {
		if id != taskID {
			targetTasks = append(targetTasks, id)
		}
	}

	limit := stages[stageID].wipLimit
	if changed && limit > 0 && len(targetTasks) >= limit {
		return board.Task{}, &board.WipLimitReachedError{
			StageID: stageID,
			Limit:   limit,
			Current: len(targetTasks),
		}
	}

	index := len(targetTasks)
	if position != nil {
		index = board.ClampPosition(*position, len(targetTasks))
	}

	if changed {
		if _, err := tx.ExecContext(ctx, moveTaskStageSQL, stageID, taskID); err != nil {
			return board.Task{}, fmt.Errorf("move task %d to stage %d: %w", taskID, stageID, err)
		}
		if _, err := tx.ExecContext(ctx, insertMovementSQL,
			taskID, optionalID(userID), sourceStage, stageID); err != nil {
			return board.Task{}, fmt.Errorf("record movement of task %d: %w", taskID, err)
		}
		if err := logAction(ctx, tx, boardID, &taskID, userID, board.ActionTaskMoved, map[string]any{
			"from_stage_id": sourceStage,
			"to_stage_id":   stageID,
			"position":      index,
		}); err != nil {
			return board.Task{}, err
		}
	}

	if err := renumberTasks(ctx, tx, insertAt(targetTasks, taskID, index)); err != nil {
		return board.Task{}, err
	}

	if changed {
		sourceIDs, err := taskIDs(ctx, tx, sourceStage, true)
		if err != nil {
			return board.Task{}, err
		}
		if err := renumberTasks(ctx, tx, sourceIDs); err != nil {
			return board.Task{}, err
		}
	}

	return finishMove(ctx, tx, taskID)
}

// finishMove reads the task and commits, which is what every successful move
// returns.
func finishMove(ctx context.Context, tx *sql.Tx, taskID int64) (board.Task, error) {
	task, err := findTask(ctx, tx, taskID)
	if err != nil {
		return board.Task{}, fmt.Errorf("read moved task %d: %w", taskID, err)
	}

	if err := tx.Commit(); err != nil {
		return board.Task{}, fmt.Errorf("commit move task %d: %w", taskID, err)
	}
	return task, nil
}

// DeleteTask soft deletes a task and renumbers what is left in its stage.
func (r *BoardRepository) DeleteTask(ctx context.Context, taskID int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete task %d: %w", taskID, err)
	}
	defer tx.Rollback()

	stageID, boardID, title, err := taskContext(ctx, tx, taskID)
	if err != nil {
		return err
	}

	if _, _, err := lockStage(ctx, tx, stageID); err != nil {
		return err
	}

	result, err := tx.ExecContext(ctx, softDeleteTaskSQL, taskID)
	if err != nil {
		return fmt.Errorf("delete task %d: %w", taskID, err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete task %d rows: %w", taskID, err)
	}
	if affected == 0 {
		return board.ErrTaskNotFound
	}

	remaining, err := taskIDs(ctx, tx, stageID, false)
	if err != nil {
		return err
	}
	if err := renumberTasks(ctx, tx, remaining); err != nil {
		return err
	}

	if err := logAction(ctx, tx, boardID, &taskID, nil, board.ActionTaskDeleted, map[string]any{
		"stage_id": stageID,
		"title":    title,
	}); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete task %d: %w", taskID, err)
	}
	return nil
}

// FindPriority returns the catalogue entry a task points at.
func (r *BoardRepository) FindPriority(ctx context.Context, priorityID int64) (board.Priority, error) {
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
func (r *BoardRepository) ListPriorities(ctx context.Context) ([]board.Priority, error) {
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

// ListUsers returns every registered user ordered by user_name.
func (r *BoardRepository) ListUsers(ctx context.Context) ([]board.User, error) {
	rows, err := r.db.QueryContext(ctx, listUsersSQL)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	var users []board.User
	for rows.Next() {
		var u board.User
		if err := rows.Scan(&u.ID, &u.UserName, &u.Email, &u.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate users: %w", err)
	}
	return users, nil
}

// FindUser returns one registered user by id.
func (r *BoardRepository) FindUser(ctx context.Context, userID int64) (board.User, error) {
	var u board.User
	err := r.db.QueryRowContext(ctx, findUserSQL, userID).Scan(&u.ID, &u.UserName, &u.Email, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return board.User{}, board.ErrUserNotFound
	}
	if err != nil {
		return board.User{}, fmt.Errorf("find user %d: %w", userID, err)
	}
	return u, nil
}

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

// FindAssignee returns the user a task can be assigned to.
func (r *BoardRepository) FindAssignee(ctx context.Context, userID int64) (board.Assignee, error) {
	var assignee board.Assignee

	err := r.db.QueryRowContext(ctx, findAssigneeSQL, userID).Scan(&assignee.ID, &assignee.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return board.Assignee{}, board.ErrUserNotFound
	}
	if err != nil {
		return board.Assignee{}, fmt.Errorf("find user %d: %w", userID, err)
	}

	return assignee, nil
}

// findTask reads one live task and its labels.
func findTask(ctx context.Context, q querier, taskID int64) (board.Task, error) {
	var (
		assigneeID   sql.NullInt64
		assigneeName sql.NullString
		task         board.Task
	)

	err := q.QueryRowContext(ctx, findTaskQuery, taskID).Scan(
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
	if errors.Is(err, sql.ErrNoRows) {
		return board.Task{}, board.ErrTaskNotFound
	}
	if err != nil {
		return board.Task{}, fmt.Errorf("find task %d: %w", taskID, err)
	}

	if assigneeID.Valid {
		task.Assignee = &board.Assignee{ID: assigneeID.Int64, Name: assigneeName.String}
	}

	labels, err := taskLabels(ctx, q, taskID)
	if err != nil {
		return board.Task{}, err
	}
	task.Labels = labels

	return task, nil
}

// taskLabels returns the labels of one task, ordered by name.
func taskLabels(ctx context.Context, q querier, taskID int64) ([]board.Label, error) {
	rows, err := q.QueryContext(ctx, taskLabelsQuery, taskID)
	if err != nil {
		return nil, fmt.Errorf("query labels of task %d: %w", taskID, err)
	}
	defer rows.Close()

	labels := make([]board.Label, 0, 4)
	for rows.Next() {
		var label board.Label
		if err := rows.Scan(&label.ID, &label.BoardID, &label.Name, &label.Color); err != nil {
			return nil, fmt.Errorf("scan task label: %w", err)
		}
		labels = append(labels, label)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate task labels: %w", err)
	}

	return labels, nil
}

// taskContext returns the stage, board and title of a live task whose board is
// also live.
func taskContext(ctx context.Context, tx *sql.Tx, taskID int64) (stageID, boardID int64, title string, err error) {
	err = tx.QueryRowContext(ctx, `
SELECT t.stage_id, t.board_id, t.title
FROM task AS t
JOIN board AS b ON b.id = t.board_id AND b.deleted_at IS NULL
WHERE t.id = ? AND t.deleted_at IS NULL`, taskID).Scan(&stageID, &boardID, &title)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, "", board.ErrTaskNotFound
	}
	if err != nil {
		return 0, 0, "", fmt.Errorf("find context of task %d: %w", taskID, err)
	}

	return stageID, boardID, title, nil
}

// lockStage locks a stage of a live board and returns its board and WIP limit.
func lockStage(ctx context.Context, tx *sql.Tx, stageID int64) (int64, int, error) {
	var (
		boardID  int64
		wipLimit int
	)

	err := tx.QueryRowContext(ctx, lockStageSQL, stageID).Scan(&boardID, &wipLimit)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, board.ErrStageNotFound
	}
	if err != nil {
		return 0, 0, fmt.Errorf("lock stage %d: %w", stageID, err)
	}

	var found int
	err = tx.QueryRowContext(ctx, liveBoardSQL, boardID).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, board.ErrStageNotFound
	}
	if err != nil {
		return 0, 0, fmt.Errorf("check board %d: %w", boardID, err)
	}

	return boardID, wipLimit, nil
}

// lockedStage is what a stage lock reveals about its owner and capacity.
type lockedStage struct {
	boardID  int64
	wipLimit int
}

// lockStages locks stages in ascending id order. Every writer takes stage locks
// before touching task rows, and the id order keeps two moves that touch the
// same pair of stages from deadlocking each other.
func lockStages(ctx context.Context, tx *sql.Tx, stageIDs ...int64) (map[int64]lockedStage, error) {
	ordered := make([]int64, 0, len(stageIDs))
	seen := make(map[int64]struct{}, len(stageIDs))
	for _, id := range stageIDs {
		if _, duplicate := seen[id]; duplicate {
			continue
		}
		seen[id] = struct{}{}
		ordered = append(ordered, id)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i] < ordered[j] })

	locked := make(map[int64]lockedStage, len(ordered))
	for _, id := range ordered {
		boardID, wipLimit, err := lockStage(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		locked[id] = lockedStage{boardID: boardID, wipLimit: wipLimit}
	}

	return locked, nil
}

// lockTaskStage locks a task row and returns its current stage.
func lockTaskStage(ctx context.Context, tx *sql.Tx, taskID int64) (int64, error) {
	var stageID int64

	err := tx.QueryRowContext(ctx, lockTaskSQL, taskID).Scan(&stageID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, board.ErrTaskNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("lock task %d: %w", taskID, err)
	}

	return stageID, nil
}

// optionalID turns an optional id into a driver value, NULL when absent.
func optionalID(id *int64) any {
	if id == nil {
		return nil
	}
	return *id
}

// taskIDs returns the live task ids of a stage in order, optionally locking
// them.
func taskIDs(ctx context.Context, tx *sql.Tx, stageID int64, lock bool) ([]int64, error) {
	query := taskIDsSQL
	if lock {
		query += " FOR UPDATE"
	}

	rows, err := tx.QueryContext(ctx, query, stageID)
	if err != nil {
		return nil, fmt.Errorf("query task ids of stage %d: %w", stageID, err)
	}
	defer rows.Close()

	ids := make([]int64, 0, 16)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan task id: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate task ids: %w", err)
	}

	return ids, nil
}

// renumberTasks rewrites positions to match the order. Positions need no
// two-phase dance here: (stage_id, position) is not unique, the invariant is
// enforced by this function alone.
func renumberTasks(ctx context.Context, tx *sql.Tx, orderedIDs []int64) error {
	for index, id := range orderedIDs {
		if _, err := tx.ExecContext(ctx, setTaskPositionSQL, index, id); err != nil {
			return fmt.Errorf("set position of task %d: %w", id, err)
		}
	}
	return nil
}

// validateTaskLabels checks that every label belongs to the board and returns
// the ids without duplicates, which is what gets linked.
func validateTaskLabels(ctx context.Context, tx *sql.Tx, boardID int64, labelIDs []int64) ([]int64, error) {
	unique := make([]int64, 0, len(labelIDs))
	seen := make(map[int64]struct{}, len(labelIDs))
	for _, id := range labelIDs {
		if _, duplicate := seen[id]; duplicate {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}

	if len(unique) == 0 {
		return unique, nil
	}

	args := make([]any, 0, len(unique)+1)
	args = append(args, boardID)
	for _, id := range unique {
		args = append(args, id)
	}

	rows, err := tx.QueryContext(ctx,
		"SELECT id FROM label WHERE board_id = ? AND id IN ("+placeholders(len(unique))+")",
		args...)
	if err != nil {
		return nil, fmt.Errorf("query labels of board %d: %w", boardID, err)
	}
	defer rows.Close()

	found := make(map[int64]struct{}, len(unique))
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan label id: %w", err)
		}
		found[id] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate label ids: %w", err)
	}

	missing := make([]int64, 0, len(unique))
	for _, id := range unique {
		if _, ok := found[id]; !ok {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		return nil, &board.LabelNotInBoardError{IDs: missing}
	}

	return unique, nil
}

// insertAt places id at index, appending when index is the length.
func insertAt(ids []int64, id int64, index int) []int64 {
	ordered := make([]int64, 0, len(ids)+1)
	ordered = append(ordered, ids[:index]...)
	ordered = append(ordered, id)
	ordered = append(ordered, ids[index:]...)
	return ordered
}

func assigneeID(assignee *board.Assignee) any {
	if assignee == nil {
		return nil
	}
	return assignee.ID
}

// placeholders builds "?, ?, ?" for an IN clause of n values.
func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}
