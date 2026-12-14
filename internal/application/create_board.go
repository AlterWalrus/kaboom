package application

import (
	"context"

	"kanban-dashboard/internal/domain/board"
)

// CreateBoard creates an empty board. Stages are created afterwards by the
// frontend, so a new board has nothing to show yet.
type CreateBoard struct {
	boards board.BoardRepository
}

// NewCreateBoard wires the use case to its repository.
func NewCreateBoard(boards board.BoardRepository) *CreateBoard {
	return &CreateBoard{boards: boards}
}

// CreateBoardInput is what the HTTP layer passes in.
type CreateBoardInput struct {
	Name        string
	Description string
	UserID      int64
}

// Execute stores the board and returns the detail shape the API answers with.
func (uc *CreateBoard) Execute(ctx context.Context, in CreateBoardInput) (board.BoardDetail, error) {
	created, err := uc.boards.CreateBoard(ctx, board.Board{
		Name:        in.Name,
		Description: in.Description,
	}, in.UserID)
	if err != nil {
		return board.BoardDetail{}, err
	}

	return board.BoardDetail{
		Board:  created,
		Stages: []board.StageView{},
		Tasks:  []board.Task{},
		Labels: []board.Label{},
	}, nil
}
