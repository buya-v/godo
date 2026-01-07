package models_test

import (
	"context"
	"testing"

	"godo/internal/models"
	"godo/internal/testutil"
)

// TestBootstrapDefaultUserAlreadyExists tests when admin user already exists
func TestBootstrapDefaultUserAlreadyExists(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Admin user should already exist from test DB setup
	// Running bootstrap should be a no-op
	err := models.BootstrapDefaultUser(ctx, pool)
	if err != nil {
		t.Errorf("BootstrapDefaultUser should succeed when admin exists: %v", err)
	}

	// Verify only one admin exists
	var count int
	err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE login = 'admin'").Scan(&count)
	if err != nil {
		t.Fatalf("Failed to count admin users: %v", err)
	}

	if count != 1 {
		t.Errorf("Expected exactly 1 admin user, got %d", count)
	}
}

// TestDebugSecurityState tests debug security output
func TestDebugSecurityState(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// DebugSecurityState should run without error (outputs to stdout)
	err := models.DebugSecurityState(ctx, pool)
	if err != nil {
		t.Errorf("DebugSecurityState failed: %v", err)
	}
}

// TestDebugSecurityStateWithTestUser tests when test user exists
func TestDebugSecurityStateWithTestUser(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create a test user
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (login) DO NOTHING
	`, "Test User", "test", "test@test.com", true)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// DebugSecurityState should run without error
	err = models.DebugSecurityState(ctx, pool)
	if err != nil {
		t.Errorf("DebugSecurityState failed: %v", err)
	}
}
