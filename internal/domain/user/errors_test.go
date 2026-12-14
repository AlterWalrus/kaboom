package user

import (
	"errors"
	"testing"
)

func TestUserNameTakenErrorMatchesItsSentinel(t *testing.T) {
	err := error(&UserNameTakenError{UserName: "ana"})

	if !errors.Is(err, ErrUserNameTaken) {
		t.Fatalf("errors.Is(%v, ErrUserNameTaken) = false, want true", err)
	}
	if errors.Is(err, ErrEmailTaken) {
		t.Fatal("a user name conflict must not match the email sentinel")
	}

	var taken *UserNameTakenError
	if !errors.As(err, &taken) {
		t.Fatalf("errors.As(%v, *UserNameTakenError) = false, want true", err)
	}
	if taken.UserName != "ana" {
		t.Fatalf("UserName = %q, want ana", taken.UserName)
	}
}

func TestEmailTakenErrorMatchesItsSentinel(t *testing.T) {
	err := error(&EmailTakenError{Email: "ana@example.com"})

	if !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("errors.Is(%v, ErrEmailTaken) = false, want true", err)
	}
	if errors.Is(err, ErrUserNameTaken) {
		t.Fatal("an email conflict must not match the user name sentinel")
	}

	var taken *EmailTakenError
	if !errors.As(err, &taken) {
		t.Fatalf("errors.As(%v, *EmailTakenError) = false, want true", err)
	}
	if taken.Email != "ana@example.com" {
		t.Fatalf("Email = %q, want ana@example.com", taken.Email)
	}
}
