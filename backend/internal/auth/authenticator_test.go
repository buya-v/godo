package auth

import (
	"context"
	"errors"
	"testing"
)

// mockUserStore is a mock implementation of UserStore for testing
type mockUserStore struct {
	users map[string]*User
	err   error
}

func (m *mockUserStore) GetByLogin(ctx context.Context, login string) (*User, error) {
	if m.err != nil {
		return nil, m.err
	}
	user, ok := m.users[login]
	if !ok {
		return nil, errors.New("user not found")
	}
	return user, nil
}

func (m *mockUserStore) GetByID(ctx context.Context, id int64) (*User, error) {
	if m.err != nil {
		return nil, m.err
	}
	for _, user := range m.users {
		if user.ID == id {
			return user, nil
		}
	}
	return nil, errors.New("user not found")
}

func TestNewAuthenticator(t *testing.T) {
	store := &mockUserStore{}
	auth := NewAuthenticator(store)

	if auth == nil {
		t.Error("expected non-nil authenticator")
	}
	if auth.userStore != store {
		t.Error("expected userStore to be set")
	}
}

func TestAuthenticator_Authenticate_Success(t *testing.T) {
	// Create a hashed password
	hashedPassword, err := HashPassword("password123")
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}

	store := &mockUserStore{
		users: map[string]*User{
			"testuser": {
				ID:       1,
				Login:    "testuser",
				Password: hashedPassword,
				Name:     "Test User",
				Email:    "test@example.com",
				Active:   true,
			},
		},
	}

	auth := NewAuthenticator(store)
	ctx := context.Background()

	user, err := auth.Authenticate(ctx, "testuser", "password123")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if user == nil {
		t.Error("expected user to be returned")
	}
	if user.Login != "testuser" {
		t.Errorf("expected login 'testuser', got '%s'", user.Login)
	}
}

func TestAuthenticator_Authenticate_InvalidLogin(t *testing.T) {
	store := &mockUserStore{
		users: map[string]*User{},
	}

	auth := NewAuthenticator(store)
	ctx := context.Background()

	user, err := auth.Authenticate(ctx, "nonexistent", "password")
	if err != ErrInvalidCredentials {
		t.Errorf("expected ErrInvalidCredentials, got %v", err)
	}
	if user != nil {
		t.Error("expected nil user")
	}
}

func TestAuthenticator_Authenticate_InvalidPassword(t *testing.T) {
	hashedPassword, _ := HashPassword("correctpassword")

	store := &mockUserStore{
		users: map[string]*User{
			"testuser": {
				ID:       1,
				Login:    "testuser",
				Password: hashedPassword,
				Active:   true,
			},
		},
	}

	auth := NewAuthenticator(store)
	ctx := context.Background()

	user, err := auth.Authenticate(ctx, "testuser", "wrongpassword")
	if err != ErrInvalidCredentials {
		t.Errorf("expected ErrInvalidCredentials, got %v", err)
	}
	if user != nil {
		t.Error("expected nil user")
	}
}

func TestAuthenticator_Authenticate_InactiveUser(t *testing.T) {
	hashedPassword, _ := HashPassword("password123")

	store := &mockUserStore{
		users: map[string]*User{
			"inactive": {
				ID:       1,
				Login:    "inactive",
				Password: hashedPassword,
				Active:   false,
			},
		},
	}

	auth := NewAuthenticator(store)
	ctx := context.Background()

	user, err := auth.Authenticate(ctx, "inactive", "password123")
	if err != ErrUserInactive {
		t.Errorf("expected ErrUserInactive, got %v", err)
	}
	if user != nil {
		t.Error("expected nil user")
	}
}

func TestAuthenticator_Authenticate_StoreError(t *testing.T) {
	store := &mockUserStore{
		err: errors.New("database error"),
	}

	auth := NewAuthenticator(store)
	ctx := context.Background()

	user, err := auth.Authenticate(ctx, "testuser", "password")
	if err != ErrInvalidCredentials {
		t.Errorf("expected ErrInvalidCredentials, got %v", err)
	}
	if user != nil {
		t.Error("expected nil user")
	}
}

func TestErrorVariables(t *testing.T) {
	// Test that error variables are properly defined
	if ErrInvalidCredentials == nil {
		t.Error("ErrInvalidCredentials should not be nil")
	}
	if ErrUserNotFound == nil {
		t.Error("ErrUserNotFound should not be nil")
	}
	if ErrUserInactive == nil {
		t.Error("ErrUserInactive should not be nil")
	}

	// Test error messages
	if ErrInvalidCredentials.Error() != "invalid credentials" {
		t.Errorf("unexpected error message: %s", ErrInvalidCredentials.Error())
	}
	if ErrUserNotFound.Error() != "user not found" {
		t.Errorf("unexpected error message: %s", ErrUserNotFound.Error())
	}
	if ErrUserInactive.Error() != "user is inactive" {
		t.Errorf("unexpected error message: %s", ErrUserInactive.Error())
	}
}

func TestUserStruct(t *testing.T) {
	user := User{
		ID:             1,
		Login:          "testuser",
		Password:       "hashedpassword",
		Name:           "Test User",
		Email:          "test@example.com",
		Active:         true,
		OrganisationID: 1,
		Lang:           "en_US",
	}

	if user.ID != 1 {
		t.Errorf("expected ID 1, got %d", user.ID)
	}
	if user.Login != "testuser" {
		t.Errorf("expected Login 'testuser', got '%s'", user.Login)
	}
	if user.Name != "Test User" {
		t.Errorf("expected Name 'Test User', got '%s'", user.Name)
	}
	if user.Email != "test@example.com" {
		t.Errorf("expected Email 'test@example.com', got '%s'", user.Email)
	}
	if !user.Active {
		t.Error("expected Active to be true")
	}
	if user.OrganisationID != 1 {
		t.Errorf("expected CompanyID 1, got %d", user.OrganisationID)
	}
	if user.Lang != "en_US" {
		t.Errorf("expected Lang 'en_US', got '%s'", user.Lang)
	}
}
