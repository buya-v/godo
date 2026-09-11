package auth_test

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/auth"
	"github.com/buya-v/godo/internal/testutil"
)

// loginTestCounter provides unique identifiers for test isolation
var loginTestCounter int64

// uniqueLoginName generates a unique login for test isolation
func uniqueLoginName(prefix string) string {
	return fmt.Sprintf("%s_%d_%d", prefix, time.Now().UnixNano(), atomic.AddInt64(&loginTestCounter, 1))
}

func TestAuthenticate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test user with unique login
	login := uniqueLoginName("testuser")
	password := "testpass123"
	hashedPassword, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("Failed to hash password: %v", err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
	`, "Test User", login, login+"@example.com", hashedPassword, true)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// Authenticate
	resp, err := auth.Authenticate(ctx, pool, login, password)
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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Try to authenticate with non-existent user
	_, err := auth.Authenticate(ctx, pool, "nonexistent", "password")
	if err == nil {
		t.Error("Expected error for invalid login")
	}
}

func TestAuthenticateInvalidPassword(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test user with unique login
	login := uniqueLoginName("testuser2")
	password := "correctpass"
	hashedPassword, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("Failed to hash password: %v", err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
	`, "Test User 2", login, login+"@example.com", hashedPassword, true)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// Try to authenticate with wrong password
	_, err = auth.Authenticate(ctx, pool, login, "wrongpassword")
	if err == nil {
		t.Error("Expected error for invalid password")
	}
}

func TestAuthenticateInactiveUser(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create inactive user with unique login
	login := uniqueLoginName("inactiveuser")
	password := "password123"
	hashedPassword, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("Failed to hash password: %v", err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
	`, "Inactive User", login, login+"@example.com", hashedPassword, false)
	if err != nil {
		t.Fatalf("Failed to create inactive user: %v", err)
	}

	// Try to authenticate inactive user
	_, err = auth.Authenticate(ctx, pool, login, password)
	if err == nil {
		t.Error("Expected error for inactive user")
	}
}

func TestAuthenticateEmptyPassword(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create user with empty password and unique login
	login := uniqueLoginName("emptypassuser")
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
	`, "Empty Pass User", login, login+"@example.com", "", true)
	if err != nil {
		t.Fatalf("Failed to create user: %v", err)
	}

	// Try to authenticate
	_, err = auth.Authenticate(ctx, pool, login, "anypassword")
	if err == nil {
		t.Error("Expected error for empty password")
	}
}

func TestAuthenticateUserData(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test user with unique login
	login := uniqueLoginName("datatestuser")
	password := "password123"
	name := "Data Test User"
	email := login + "@example.com"

	hashedPassword, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("Failed to hash password: %v", err)
	}

	var userID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, name, login, email, hashedPassword, true).Scan(&userID)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// Authenticate
	resp, err := auth.Authenticate(ctx, pool, login, password)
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
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test user with unique login
	login := uniqueLoginName("tokentestuser")
	password := "password123"
	email := login + "@example.com"

	hashedPassword, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("Failed to hash password: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
	`, "Token Test User", login, email, hashedPassword, true)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// Authenticate
	resp, err := auth.Authenticate(ctx, pool, login, password)
	if err != nil {
		t.Fatalf("Failed to authenticate: %v", err)
	}

	// Verify token is valid
	claims, err := auth.ValidateToken(resp.Token)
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

func TestAuthenticateUserWithoutEmail(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// REST-created principals have no res_partner and therefore a NULL
	// res_users.email. Odoo authenticates by login/password only and does not
	// require an email, so such a user must be able to log in.
	login := uniqueLoginName("noemail")
	password := "passw0rd-null-email"
	hashedPassword, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("Failed to hash password: %v", err)
	}
	_, err = pool.Exec(ctx, `
INSERT INTO res_users (name, login, email, password, active)
VALUES ($1, $2, NULL, $3, $4)
`, "No-Email User", login, hashedPassword, true)
	if err != nil {
		t.Fatalf("Failed to create test user with NULL email: %v", err)
	}

	resp, err := auth.Authenticate(ctx, pool, login, password)
	if err != nil {
		t.Fatalf("Authenticate failed for user with NULL email: %v", err)
	}
	if resp.Token == "" {
		t.Error("Expected non-empty token")
	}
	if got, ok := resp.User["email"]; !ok {
		t.Error("Expected user map to contain an email key")
	} else if got != "" {
		t.Errorf("Expected empty-string email for NULL column, got %#v", got)
	}

	claims, err := auth.ValidateToken(resp.Token)
	if err != nil {
		t.Fatalf("Failed to validate generated token: %v", err)
	}
	if claims.Email != "" {
		t.Errorf("Expected empty claims.Email, got %q", claims.Email)
	}
}

// TestAuthenticateIncludesCompanyContext verifies the login response carries
// the user's default company and explicit memberships so the frontend can show
// the effective company in the switcher.
func TestAuthenticateIncludesCompanyContext(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	login := uniqueLoginName("companyuser")
	password := "companypass123"
	hashedPassword, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("Failed to hash password: %v", err)
	}

	var companyA, companyB int64
	if err := pool.QueryRow(ctx, "INSERT INTO res_company (name) VALUES ($1) RETURNING id", login+" A").Scan(&companyA); err != nil {
		t.Fatalf("Failed to create company A: %v", err)
	}
	if err := pool.QueryRow(ctx, "INSERT INTO res_company (name) VALUES ($1) RETURNING id", login+" B").Scan(&companyB); err != nil {
		t.Fatalf("Failed to create company B: %v", err)
	}

	var userID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active, company_id)
		VALUES ($1, $2, $3, $4, TRUE, $5) RETURNING id
	`, "Company User", login, login+"@example.com", hashedPassword, companyA).Scan(&userID); err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO res_users_company_rel (user_id, company_id) VALUES ($1, $2), ($1, $3)
	`, userID, companyA, companyB); err != nil {
		t.Fatalf("Failed to create memberships: %v", err)
	}
	defer func() {
		pool.Exec(ctx, "DELETE FROM res_users_company_rel WHERE user_id = $1", userID)
		pool.Exec(ctx, "DELETE FROM res_users WHERE id = $1", userID)
		pool.Exec(ctx, "DELETE FROM res_company WHERE id IN ($1, $2)", companyA, companyB)
	}()

	resp, err := auth.Authenticate(ctx, pool, login, password)
	if err != nil {
		t.Fatalf("Authenticate failed: %v", err)
	}

	if got := resp.User["company_id"]; got != companyA {
		t.Errorf("company_id = %#v, want %d", got, companyA)
	}
	ids, ok := resp.User["company_ids"].([]int64)
	if !ok {
		t.Fatalf("company_ids = %#v, want []int64", resp.User["company_ids"])
	}
	if len(ids) != 2 || ids[0] != companyA || ids[1] != companyB {
		t.Errorf("company_ids = %v, want [%d %d]", ids, companyA, companyB)
	}
}
