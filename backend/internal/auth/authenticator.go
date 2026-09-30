package auth

import (
	"context"
	"errors"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrUserNotFound       = errors.New("user not found")
	ErrUserInactive       = errors.New("user is inactive")
)

// User represents a user
type User struct {
	ID             int64
	Login          string
	Password       string
	Name           string
	Email          string
	Active         bool
	OrganisationID int64
	Lang           string
}

// Authenticator handles authentication
type Authenticator struct {
	userStore UserStore
}

// UserStore defines user storage interface
type UserStore interface {
	GetByLogin(ctx context.Context, login string) (*User, error)
	GetByID(ctx context.Context, id int64) (*User, error)
}

// NewAuthenticator creates a new authenticator
func NewAuthenticator(userStore UserStore) *Authenticator {
	return &Authenticator{
		userStore: userStore,
	}
}

// Authenticate authenticates a user by login and password
func (a *Authenticator) Authenticate(ctx context.Context, login string, password string) (*User, error) {
	user, err := a.userStore.GetByLogin(ctx, login)
	if err != nil {
		return nil, ErrInvalidCredentials
	}

	if !user.Active {
		return nil, ErrUserInactive
	}

	// Verify password (VerifyPassword expects: password, hash)
	valid, err := VerifyPassword(password, user.Password)
	if err != nil || !valid {
		return nil, ErrInvalidCredentials
	}

	return user, nil
}
