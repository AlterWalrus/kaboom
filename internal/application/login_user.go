package application

import (
	"context"
	"errors"
	"fmt"

	"kanban-dashboard/internal/domain/board"
)

// LoginUser handles user authentication using email and password,
// returning a signed token and the authenticated user.
type LoginUser struct {
	repo           board.Repository
	tokenGenerator TokenGenerator
	hasher         PasswordHasher
}

// NewLoginUser creates a new LoginUser use case.
func NewLoginUser(repo board.Repository, tokenGenerator TokenGenerator, hasher PasswordHasher) *LoginUser {
	return &LoginUser{
		repo:           repo,
		tokenGenerator: tokenGenerator,
		hasher:         hasher,
	}
}

// Execute verifies user credentials and returns an auth token.
func (uc *LoginUser) Execute(ctx context.Context, email, password string) (AuthResult, error) {
	u, err := uc.repo.FindUserByEmail(ctx, email)
	if errors.Is(err, board.ErrUserNotFound) {
		return AuthResult{}, board.ErrInvalidCredentials
	}
	if err != nil {
		return AuthResult{}, err
	}

	if !uc.hasher.CheckPassword(u.PasswordHash, password) {
		return AuthResult{}, board.ErrInvalidCredentials
	}

	token, err := uc.tokenGenerator.GenerateToken(u)
	if err != nil {
		return AuthResult{}, fmt.Errorf("generate token: %w", err)
	}

	return AuthResult{
		Token: token,
		User:  u,
	}, nil
}
