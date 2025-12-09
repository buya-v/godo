package auth

import (
	"context"
	"testing"

	"github.com/odoo-core/platform/internal/testutil"
)

func TestAuthenticate(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test user
	login := "testuser"
	password := "testpass123"
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
	`, "Test User", login, "test@example.com", password, true)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// Authenticate
	resp, err := Authenticate(ctx, pool, login, password)
	if err != nil {
		t.Fatalf("Failed to authenticate: %v", err)
	}

	if resp.Token == "" {
		t.Error("Expected non-empty token")
	}

	if resp.UserID <= 0 {
		t.Errorf("Expected positive UserID, got %d", resp.UserID)
	}

	if resp.User == nil {
		t.Error("Expected user data in response")
	}

	if resp.Message != "Login successful" {
		t.Errorf("Expected message 'Login successful', got '%s'", resp.Message)
	}
}

func TestAuthenticateInvalidLogin(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Try to authenticate with non-existent user
	_, err := Authenticate(ctx, pool, "nonexistent", "password")
	if err == nil {
		t.Error("Expected error for invalid login")
	}
}

func TestAuthenticateInvalidPassword(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test user
	login := "testuser2"
	password := "correctpass"
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
	`, "Test User 2", login, "test2@example.com", password, true)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// Try to authenticate with wrong password
	_, err = Authenticate(ctx, pool, login, "wrongpassword")
	if err == nil {
		t.Error("Expected error for invalid password")
	}
}

func TestAuthenticateInactiveUser(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create inactive user
	login := "inactiveuser"
	password := "password123"
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
	`, "Inactive User", login, "inactive@example.com", password, false)
	if err != nil {
		t.Fatalf("Failed to create inactive user: %v", err)
	}

	// Try to authenticate inactive user
	_, err = Authenticate(ctx, pool, login, password)
	if err == nil {
		t.Error("Expected error for inactive user")
	}
}

func TestAuthenticateEmptyPassword(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create user with empty password
	login := "emptypassuser"
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
	`, "Empty Pass User", login, "empty@example.com", "", true)
	if err != nil {
		t.Fatalf("Failed to create user: %v", err)
	}

	// Try to authenticate
	_, err = Authenticate(ctx, pool, login, "anypassword")
	if err == nil {
		t.Error("Expected error for empty password")
	}
}

func TestAuthenticateUserData(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test user
	login := "datatestuser"
	password := "password123"
	name := "Data Test User"
	email := "datatest@example.com"
	
	var userID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, name, login, email, password, true).Scan(&userID)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// Authenticate
	resp, err := Authenticate(ctx, pool, login, password)
	if err != nil {
		t.Fatalf("Failed to authenticate: %v", err)
	}

	// Verify user data
	if resp.UserID != userID {
		t.Errorf("Expected UserID %d, got %d", userID, resp.UserID)
	}

	user := resp.User
	if user["id"].(int64) != userID {
		t.Errorf("Expected user id %d, got %v", userID, user["id"])
	}

	if user["name"] != name {
		t.Errorf("Expected name '%s', got '%v'", name, user["name"])
	}

	if user["login"] != login {
		t.Errorf("Expected login '%s', got '%v'", login, user["login"])
	}

	if user["email"] != email {
		t.Errorf("Expected email '%s', got '%v'", email, user["email"])
	}

	if user["active"] != true {
		t.Errorf("Expected active true, got %v", user["active"])
	}
}

func TestAuthenticateTokenGeneration(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test user
	login := "tokentestuser"
	password := "password123"
	email := "token@example.com"
	
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
	`, "Token Test User", login, email, password, true)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// Authenticate
	resp, err := Authenticate(ctx, pool, login, password)
	if err != nil {
		t.Fatalf("Failed to authenticate: %v", err)
	}

	// Verify token is valid
	claims, err := ValidateToken(resp.Token)
	if err != nil {
		t.Fatalf("Failed to validate generated token: %v", err)
	}

	if claims.UserID != resp.UserID {
		t.Errorf("Expected UserID %d in token, got %d", resp.UserID, claims.UserID)
	}

	if claims.Login != login {
		t.Errorf("Expected Login '%s' in token, got '%s'", login, claims.Login)
	}

	if claims.Email != email {
		t.Errorf("Expected Email '%s' in token, got '%s'", email, claims.Email)
	}
}

