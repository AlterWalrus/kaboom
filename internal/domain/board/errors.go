package board

import (
	"errors"
	"fmt"
)

// Sentinels the application layer maps onto HTTP 404 responses.
var (
	ErrBoardNotFound      = errors.New("board not found")
	ErrStageNotFound      = errors.New("stage not found")
	ErrTaskNotFound       = errors.New("task not found")
	ErrPriorityNotFound   = errors.New("priority not found")
	ErrUserNotFound       = errors.New("user not found")
	ErrLabelNotFound      = errors.New("label not found")
	ErrLabelNameTaken     = errors.New("label name taken")
	ErrUserNameTaken      = errors.New("user name taken")
	ErrEmailTaken         = errors.New("email taken")
	ErrInvalidCredentials = errors.New("invalid credentials")
)

// StageInUseError reports why a stage cannot be deleted: deleting it would
// destroy task or movement history.
type StageInUseError struct {
	StageID   int64
	Tasks     int
	Movements int
}

func (e *StageInUseError) Error() string {
	return fmt.Sprintf("stage %d is in use: %d tasks, %d movements", e.StageID, e.Tasks, e.Movements)
}

// WipLimitExceededError reports a limit that would exclude tasks already in the
// stage.
type WipLimitExceededError struct {
	StageID int64
	Limit   int
	Current int
}

func (e *WipLimitExceededError) Error() string {
	return fmt.Sprintf("stage %d holds %d tasks, wip limit %d is too low", e.StageID, e.Current, e.Limit)
}

// WipLimitReachedError reports a stage that cannot accept one more task.
type WipLimitReachedError struct {
	StageID int64
	Limit   int
	Current int
}

func (e *WipLimitReachedError) Error() string {
	return fmt.Sprintf("stage %d reached its wip limit of %d with %d tasks", e.StageID, e.Limit, e.Current)
}

// StageNotInBoardError reports a move to a stage of another board. The task
// can only travel inside its own board.
type StageNotInBoardError struct {
	StageID int64
}

func (e *StageNotInBoardError) Error() string {
	return fmt.Sprintf("stage %d does not belong to the task's board", e.StageID)
}

// LabelNotInBoardError reports label ids that do not belong to the task's
// board, so the request cannot be trusted.
type LabelNotInBoardError struct {
	IDs []int64
}

func (e *LabelNotInBoardError) Error() string {
	return fmt.Sprintf("labels %v do not belong to the board", e.IDs)
}

// InvalidStageOrderError reports a stage_ids list that is not a permutation of
// the board's stages. Reason is a stable English code.
type InvalidStageOrderError struct {
	Reason string
}

func (e *InvalidStageOrderError) Error() string {
	return "invalid stage order: " + e.Reason
}

// UserNameTakenError reports that a username is already registered.
type UserNameTakenError struct {
	UserName string
}

func (e *UserNameTakenError) Error() string {
	return fmt.Sprintf("user name %q is already taken", e.UserName)
}

func (e *UserNameTakenError) Is(target error) bool {
	return target == ErrUserNameTaken
}

// EmailTakenError reports that an email is already registered.
type EmailTakenError struct {
	Email string
}

func (e *EmailTakenError) Error() string {
	return fmt.Sprintf("email %q is already taken", e.Email)
}

func (e *EmailTakenError) Is(target error) bool {
	return target == ErrEmailTaken
}

// LabelNameTakenError reports that a label name is already used on the board.
type LabelNameTakenError struct {
	Name string
}

func (e *LabelNameTakenError) Error() string {
	return fmt.Sprintf("label name %q is already taken", e.Name)
}

func (e *LabelNameTakenError) Is(target error) bool {
	return target == ErrLabelNameTaken
}
