package models

import (
	"context"
	"fmt"

	"github.com/rs/zerolog/log"

	"github.com/buya-v/godo/internal/auth"
	"github.com/buya-v/godo/internal/db"
)

// CreateTestUser creates a test user with limited permissions for security testing
func CreateTestUser(ctx context.Context, dbPool *db.Pool) error {
	// Check if test user already exists
	var existingID int64
	err := dbPool.QueryRow(ctx, `
		SELECT id FROM res_users WHERE login = 'test'
	`).Scan(&existingID)

	if err == nil {
		// User exists, update password
		hashedPassword, err := auth.HashPassword("test")
		if err != nil {
			return fmt.Errorf("failed to hash password: %w", err)
		}

		_, err = dbPool.Exec(ctx, `
			UPDATE res_users 
			SET password = $1, active = true, write_date = NOW()
			WHERE id = $2
		`, hashedPassword, existingID)

		if err != nil {
			return fmt.Errorf("failed to update test user: %w", err)
		}

		return nil
	}

	// Create new test user
	hashedPassword, err := auth.HashPassword("test")
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}

	var userID int64
	err = dbPool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active, create_date, write_date)
		VALUES ('Test User', 'test', 'test@example.com', $1, true, NOW(), NOW())
		RETURNING id
	`, hashedPassword).Scan(&userID)

	if err != nil {
		return fmt.Errorf("failed to create test user: %w", err)
	}

	return nil
}

// CreateTestGroup creates a test group for limited permissions
// Uses "Test User Group" to match bootstrap_security.go
func CreateTestGroup(ctx context.Context, dbPool *db.Pool) (int64, error) {
	// Check if test group already exists (try both names for compatibility)
	var groupID int64
	err := dbPool.QueryRow(ctx, `
		SELECT id FROM res_groups WHERE name IN ('Test Group', 'Test User Group') LIMIT 1
	`).Scan(&groupID)

	if err == nil {
		// Update name to "Test User Group" if it's "Test Group"
		_, _ = dbPool.Exec(ctx, `
			UPDATE res_groups SET name = 'Test User Group' WHERE id = $1 AND name = 'Test Group'
		`, groupID)
		return groupID, nil
	}

	// Create new test group with consistent name
	err = dbPool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment, create_date, write_date)
		VALUES ('Test User Group', 'Limited access test users', NOW(), NOW())
		RETURNING id
	`).Scan(&groupID)

	if err != nil {
		return 0, fmt.Errorf("failed to create test group: %w", err)
	}

	return groupID, nil
}

// AssignUserToGroup assigns a user to a group
func AssignUserToGroup(ctx context.Context, dbPool *db.Pool, userID, groupID int64) error {
	_, err := dbPool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (uid, gid)
		VALUES ($1, $2)
		ON CONFLICT (uid, gid) DO NOTHING
	`, userID, groupID)

	if err != nil {
		return fmt.Errorf("failed to assign user to group: %w", err)
	}

	return nil
}

// CreateLimitedAccessRights creates limited access rights for test user
func CreateLimitedAccessRights(ctx context.Context, dbPool *db.Pool, groupID int64) error {
	// Get model IDs
	models := []struct {
		name   string
		read   bool
		write  bool
		create bool
		unlink bool
	}{
		{"res.partner", true, false, false, false},      // Read only
		{"res.company", true, true, false, false},       // Read and write, no create/delete
		{"res.users", false, false, false, false},       // No access
		{"ir.model.access", false, false, false, false}, // No access to security settings
		{"ir.rule", false, false, false, false},         // No access to record rules
	}

	for _, modelInfo := range models {
		// Get model ID
		var modelID int64
		err := dbPool.QueryRow(ctx, `
			SELECT id FROM ir_model WHERE model = $1
		`, modelInfo.name).Scan(&modelID)

		if err != nil {
			// Model not found, skip
			continue
		}

		// Check if access right already exists
		var exists bool
		err = dbPool.QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM ir_model_access 
				WHERE model_id = $1 AND group_id = $2
			)
		`, modelID, groupID).Scan(&exists)

		if err != nil {
			continue
		}

		if exists {
			// Update existing
			_, err = dbPool.Exec(ctx, `
				UPDATE ir_model_access
				SET perm_read = $1, perm_write = $2, perm_create = $3, perm_unlink = $4,
				    write_date = NOW()
				WHERE model_id = $5 AND group_id = $6
			`, modelInfo.read, modelInfo.write, modelInfo.create, modelInfo.unlink, modelID, groupID)
		} else {
			// Create new
			_, err = dbPool.Exec(ctx, `
				INSERT INTO ir_model_access (
					name, model_id, group_id, 
					perm_read, perm_write, perm_create, perm_unlink,
					active, create_date, write_date
				) VALUES (
					$1, $2, $3, $4, $5, $6, $7, true, NOW(), NOW()
				)
			`, fmt.Sprintf("access_%s_test", modelInfo.name), modelID, groupID,
				modelInfo.read, modelInfo.write, modelInfo.create, modelInfo.unlink)
		}

		if err != nil {
			return fmt.Errorf("failed to create access right for %s: %w", modelInfo.name, err)
		}
	}

	return nil
}

// SetupTestSecurity creates test user and limited permissions for security
// testing. It provisions the well-known test/test credential, so the server
// calls it only through SetupDevelopmentSecurity.
func SetupTestSecurity(ctx context.Context, dbPool *db.Pool) error {
	// Check if admin user exists and get its ID
	var adminUserID int64
	err := dbPool.QueryRow(ctx, `
		SELECT id FROM res_users WHERE login = 'admin' ORDER BY id LIMIT 1
	`).Scan(&adminUserID)

	if err != nil {
		return fmt.Errorf("admin user not found: %w", err)
	}

	// Create test user (ensure it's not ID 1)
	if err := CreateTestUser(ctx, dbPool); err != nil {
		return fmt.Errorf("failed to create test user: %w", err)
	}

	// Get test user ID
	var testUserID int64
	err = dbPool.QueryRow(ctx, `
		SELECT id FROM res_users WHERE login = 'test'
	`).Scan(&testUserID)

	if err != nil {
		return fmt.Errorf("failed to get test user ID: %w", err)
	}

	// Ensure test user is NOT ID 1 (superuser bypass)
	if testUserID == 1 {
		// Delete and recreate with explicit ID > 1
		_, err = dbPool.Exec(ctx, `DELETE FROM res_users WHERE login = 'test'`)
		if err != nil {
			return fmt.Errorf("failed to delete test user: %w", err)
		}

		// Create with explicit ID
		hashedPassword, err := auth.HashPassword("test")
		if err != nil {
			return fmt.Errorf("failed to hash password: %w", err)
		}

		// Insert with explicit ID (use admin ID + 1 to ensure it's not 1)
		nextID := adminUserID + 1
		err = dbPool.QueryRow(ctx, `
			INSERT INTO res_users (id, name, login, email, password, active, create_date, write_date)
			VALUES ($1, 'Test User', 'test', 'test@example.com', $2, true, NOW(), NOW())
			RETURNING id
		`, nextID, hashedPassword).Scan(&testUserID)

		if err != nil {
			return fmt.Errorf("failed to create test user with explicit ID: %w", err)
		}
	}

	// Create test group
	groupID, err := CreateTestGroup(ctx, dbPool)
	if err != nil {
		return fmt.Errorf("failed to create test group: %w", err)
	}

	// Remove test user from any existing groups first
	_, err = dbPool.Exec(ctx, `
		DELETE FROM res_groups_users_rel WHERE uid = $1
	`, testUserID)
	if err != nil {
		return fmt.Errorf("failed to remove existing group assignments: %w", err)
	}

	// Assign user to group
	if err := AssignUserToGroup(ctx, dbPool, testUserID, groupID); err != nil {
		return fmt.Errorf("failed to assign user to group: %w", err)
	}

	// Create limited access rights
	if err := CreateLimitedAccessRights(ctx, dbPool, groupID); err != nil {
		return fmt.Errorf("failed to create limited access rights: %w", err)
	}

	return nil
}

// SetupDevelopmentSecurity provisions the test/test user and its limited
// permissions (SetupTestSecurity) in development mode only, and reports
// whether it did. Outside development mode no test user is created, its
// password is not reset and it is not reactivated; an active test user left
// by an earlier development boot whose password is still "test" is
// deactivated.
func SetupDevelopmentSecurity(ctx context.Context, dbPool *db.Pool, development bool) (bool, error) {
	if !development {
		return false, deactivateDevelopmentTestUser(ctx, dbPool)
	}
	if err := SetupTestSecurity(ctx, dbPool); err != nil {
		return true, err
	}
	return true, nil
}

// deactivateDevelopmentTestUser deactivates an active "test" user whose
// stored password (hashed or plaintext) is still "test". A test user with any
// other password is left alone.
func deactivateDevelopmentTestUser(ctx context.Context, dbPool *db.Pool) error {
	rows, err := dbPool.Query(ctx, `SELECT id, COALESCE(password, '') FROM res_users WHERE login = 'test' AND active = true`)
	if err != nil {
		return fmt.Errorf("failed to look up test user: %w", err)
	}
	type candidate struct {
		id     int64
		stored string
	}
	var found []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.id, &c.stored); err != nil {
			rows.Close()
			return fmt.Errorf("failed to read test user: %w", err)
		}
		found = append(found, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("failed to read test user: %w", err)
	}

	for _, c := range found {
		if !isDefaultCredential(c.stored, "test") {
			continue
		}
		if _, err := dbPool.Exec(ctx, `UPDATE res_users SET active = false, write_date = NOW() WHERE id = $1`, c.id); err != nil {
			return fmt.Errorf("failed to deactivate test user: %w", err)
		}
		log.Warn().Int64("user_id", c.id).Str("login", "test").Msg("Deactivated user 'test': its password is still the development default 'test' and development mode is off")
	}
	return nil
}
