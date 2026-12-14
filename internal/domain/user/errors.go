package user

import (
	"errors"
	"fmt"
)

// Sentinels the application layer maps onto HTTP statuses.
var (
	ErrUserNotFound       = errors.New("user not found")
	ErrUserNameTaken      = errors.New("user name taken")
	ErrEmailTaken         = errors.New("email taken")
	ErrInvalidCredentials = errors.New("invalid credentials")
)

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
