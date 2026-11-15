package board

import (
	"errors"
	"fmt"
)

// Sentinels the application layer maps onto HTTP 404 responses.
var (
	ErrBoardNotFound = errors.New("board not found")
	ErrStageNotFound = errors.New("stage not found")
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

// InvalidStageOrderError reports a stage_ids list that is not a permutation of
// the board's stages. Reason is a stable English code.
type InvalidStageOrderError struct {
	Reason string
}

func (e *InvalidStageOrderError) Error() string {
	return "invalid stage order: " + e.Reason
}
