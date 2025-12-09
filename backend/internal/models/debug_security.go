package models

import (
	"context"
	"fmt"

	"github.com/odoo-core/platform/internal/db"
)

// DebugSecurityState prints current security state for debugging
func DebugSecurityState(ctx context.Context, dbPool *db.Pool) error {
	// Check test user
	var testUserID int64
	var testUserName string
	err := dbPool.QueryRow(ctx, `
		SELECT id, name FROM res_users WHERE login = 'test'
	`).Scan(&testUserID, &testUserName)
	
	if err != nil {
		fmt.Printf("❌ Test user not found: %v\n", err)
	} else {
		fmt.Printf("✅ Test user found: ID=%d, Name=%s\n", testUserID, testUserName)
		if testUserID == 1 {
			fmt.Printf("⚠️  WARNING: Test user has ID 1 (superuser bypass!)\n")
		}
	}

	// Check test user groups
	rows, err := dbPool.Query(ctx, `
		SELECT g.name
		FROM res_groups g
		JOIN res_groups_users_rel rgu ON g.id = rgu.gid
		JOIN res_users u ON rgu.uid = u.id
		WHERE u.login = 'test'
	`)
	if err != nil {
		fmt.Printf("❌ Failed to get test user groups: %v\n", err)
	} else {
		defer rows.Close()
		fmt.Printf("📋 Test user groups:\n")
		hasGroups := false
		for rows.Next() {
			var groupName string
			if err := rows.Scan(&groupName); err == nil {
				fmt.Printf("   - %s\n", groupName)
				hasGroups = true
			}
		}
		if !hasGroups {
			fmt.Printf("   ⚠️  No groups assigned!\n")
		}
	}

	// Check test group permissions (check both "Test Group" and "Test User Group" for compatibility)
	rows, err = dbPool.Query(ctx, `
		SELECT im.model, ima.perm_read, ima.perm_write, ima.perm_create, ima.perm_unlink, g.name as group_name
		FROM ir_model_access ima
		JOIN ir_model im ON ima.model_id = im.id
		JOIN res_groups g ON ima.group_id = g.id
		WHERE g.name IN ('Test Group', 'Test User Group')
		ORDER BY g.name, im.model
	`)
	if err != nil {
		fmt.Printf("❌ Failed to get test group permissions: %v\n", err)
	} else {
		defer rows.Close()
		fmt.Printf("🔒 Test Group permissions:\n")
		hasPerms := false
		for rows.Next() {
			var model string
			var read, write, create, unlink bool
			var groupName string
			if err := rows.Scan(&model, &read, &write, &create, &unlink, &groupName); err == nil {
				fmt.Printf("   - [%s] %s: R=%v W=%v C=%v D=%v\n", groupName, model, read, write, create, unlink)
				hasPerms = true
			}
		}
		if !hasPerms {
			fmt.Printf("   ⚠️  No permissions defined for Test Group!\n")
		}
	}

	// Check models in database
	var modelCount int
	err = dbPool.QueryRow(ctx, `SELECT COUNT(*) FROM ir_model`).Scan(&modelCount)
	if err != nil {
		fmt.Printf("❌ Failed to count models: %v\n", err)
	} else {
		fmt.Printf("📊 Models in database: %d\n", modelCount)
		if modelCount == 0 {
			fmt.Printf("   ⚠️  WARNING: No models in database! Dropdown will be empty.\n")
		}
	}

	return nil
}

