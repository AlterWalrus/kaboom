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

// dummyPasswordHash is a valid bcrypt hash compared against when the email is
// not found, so login costs the same time whether or not the account exists.
// Without it the timing difference would reveal which emails are registered.
const dummyPasswordHash = "$2a$10$N4ozvG4u5JZpApgBdKWgueAmHkBwrWaCTYucXJBJlq3XrUx.ttXAy"

// Execute verifies user credentials and returns an auth token.
func (uc *LoginUser) Execute(ctx context.Context, email, password string) (AuthResult, error) {
	u, err := uc.repo.FindUserByEmail(ctx, email)
	if errors.Is(err, board.ErrUserNotFound) {
		// Burn the same time a real password check would, so the response time
		// does not leak whether the email is registered.
		uc.hasher.CheckPassword(dummyPasswordHash, password)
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
