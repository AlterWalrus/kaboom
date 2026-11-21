package application

import (
	"context"
	"fmt"

	"kanban-dashboard/internal/domain/board"
)

// RegisterUserInput holds the fields needed to register a new user.
type RegisterUserInput struct {
	UserName string
	Email    string
	Password string
}

// AuthResult holds the generated token and user details after registration or login.
type AuthResult struct {
	Token string
	User  board.User
}

// TokenGenerator defines the contract for issuing authentication tokens.
type TokenGenerator interface {
	GenerateToken(user board.User) (string, error)
}

// PasswordHasher defines the contract for hashing and checking passwords.
type PasswordHasher interface {
	HashPassword(password string) (string, error)
	CheckPassword(hash, password string) bool
}

// RegisterUser handles registering a new user, storing their password hash,
// and returning a valid authentication token.
type RegisterUser struct {
	repo           board.Repository
	tokenGenerator TokenGenerator
	hasher         PasswordHasher
}

// NewRegisterUser creates a new RegisterUser use case.
func NewRegisterUser(repo board.Repository, tokenGenerator TokenGenerator, hasher PasswordHasher) *RegisterUser {
	return &RegisterUser{
		repo:           repo,
		tokenGenerator: tokenGenerator,
		hasher:         hasher,
	}
}

// Execute hashes the password, stores the user, and generates an auth token.
func (uc *RegisterUser) Execute(ctx context.Context, input RegisterUserInput) (AuthResult, error) {
	hash, err := uc.hasher.HashPassword(input.Password)
	if err != nil {
		return AuthResult{}, fmt.Errorf("hash password: %w", err)
	}

	createdUser, err := uc.repo.CreateUser(ctx, board.User{
		UserName:     input.UserName,
		Email:        input.Email,
		PasswordHash: hash,
	})
	if err != nil {
		return AuthResult{}, err
	}

	token, err := uc.tokenGenerator.GenerateToken(createdUser)
	if err != nil {
		return AuthResult{}, fmt.Errorf("generate token: %w", err)
	}

	return AuthResult{
		Token: token,
		User:  createdUser,
	}, nil
}
