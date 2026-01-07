package company_test

import (
	"context"
	"strings"
	"testing"

	"godo/internal/db"
	"godo/internal/orm/company"
	"godo/internal/testutil"
)

// hasCompanyIDColumn checks if res_users table has company_id column
func hasCompanyIDColumn(ctx context.Context, pool *db.Pool) bool {
	var exists bool
	err := pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_name = 'res_users' AND column_name = 'company_id'
		)
	`).Scan(&exists)
	return err == nil && exists
}

// TestGetUserCompany_UserWithCompany tests getting company for user with company set
func TestGetUserCompany_UserWithCompany(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Check if company_id column exists
	if !hasCompanyIDColumn(ctx, pool) {
		t.Skip("company_id column not present in res_users table, skipping")
	}

	// First, ensure we have a company in res_company table
	var companyID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_company (name, active)
		VALUES ($1, $2)
		RETURNING id
	`, "Test Company Integration", true).Scan(&companyID)
	if err != nil {
		// Table might not exist
		if strings.Contains(err.Error(), "does not exist") {
			t.Skip("res_company table not present, skipping")
		}
		t.Fatalf("Failed to create company: %v", err)
	}

	// Create a user with company_id set
	var userID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, active, company_id)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, "Company Test User", "company_test_user_int", "company_test_int@test.com", true, companyID).Scan(&userID)
	if err != nil {
		t.Fatalf("Failed to create user: %v", err)
	}

	// Get user company
	result, err := company.GetUserCompany(ctx, pool, userID)
	if err != nil {
		t.Fatalf("GetUserCompany failed: %v", err)
	}

	if result != companyID {
		t.Errorf("Expected company ID %d, got %d", companyID, result)
	}

	// Cleanup
	pool.Exec(ctx, "DELETE FROM res_users WHERE id = $1", userID)
	pool.Exec(ctx, "DELETE FROM res_company WHERE id = $1", companyID)
}

// TestGetUserCompany_UserWithoutCompany tests getting company for user without company
func TestGetUserCompany_UserWithoutCompany(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Check if company_id column exists
	if !hasCompanyIDColumn(ctx, pool) {
		t.Skip("company_id column not present in res_users table, skipping")
	}

	// Create a user without company_id
	var userID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, active, company_id)
		VALUES ($1, $2, $3, $4, NULL)
		RETURNING id
	`, "No Company User", "no_company_user_int", "no_company_int@test.com", true).Scan(&userID)
	if err != nil {
		t.Fatalf("Failed to create user: %v", err)
	}

	// Get user company - should return 0 for null
	result, err := company.GetUserCompany(ctx, pool, userID)
	if err != nil {
		t.Fatalf("GetUserCompany failed: %v", err)
	}

	if result != 0 {
		t.Errorf("Expected company ID 0 for user without company, got %d", result)
	}

	// Cleanup
	pool.Exec(ctx, "DELETE FROM res_users WHERE id = $1", userID)
}

// TestGetUserCompany_NonExistentUser tests getting company for non-existent user
func TestGetUserCompany_NonExistentUser(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Check if company_id column exists - if not, the function will fail differently
	if !hasCompanyIDColumn(ctx, pool) {
		t.Skip("company_id column not present in res_users table, skipping")
	}

	// Try to get company for non-existent user
	_, err := company.GetUserCompany(ctx, pool, 999999999)
	if err == nil {
		t.Error("Expected error for non-existent user, got nil")
	}
}

// TestGetUserCompany_AdminUser tests getting company for admin user
func TestGetUserCompany_AdminUser(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Check if company_id column exists
	if !hasCompanyIDColumn(ctx, pool) {
		t.Skip("company_id column not present in res_users table, skipping")
	}

	// Get admin user ID
	var adminID int64
	err := pool.QueryRow(ctx, `SELECT id FROM res_users WHERE login = 'admin' LIMIT 1`).Scan(&adminID)
	if err != nil {
		t.Skipf("Admin user not found: %v", err)
	}

	// Get admin's company - should work without error
	companyID, err := company.GetUserCompany(ctx, pool, adminID)
	if err != nil {
		t.Fatalf("GetUserCompany failed for admin: %v", err)
	}

	// Log the result (admin may or may not have a company)
	t.Logf("Admin user (ID %d) has company ID: %d", adminID, companyID)
}
