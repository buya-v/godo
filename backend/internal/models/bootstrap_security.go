package models

import (
	"context"
	"fmt"

	"github.com/odoo-core/platform/internal/db"
	"github.com/odoo-core/platform/internal/orm/registry"
)

// BootstrapDefaultAccessRights creates default access rights for core models
func BootstrapDefaultAccessRights(ctx context.Context, dbPool *db.Pool, reg *registry.Registry) error {
	// Get or create "Administration / Access Rights" group
	var adminGroupID int64
	err := dbPool.QueryRow(ctx, `
		SELECT id FROM res_groups WHERE name = 'Administration / Access Rights'
	`).Scan(&adminGroupID)
	
	if err != nil {
		// Create the group if it doesn't exist
		err = dbPool.QueryRow(ctx, `
			INSERT INTO res_groups (name, created_at, updated_at)
			VALUES ('Administration / Access Rights', NOW(), NOW())
			RETURNING id
		`).Scan(&adminGroupID)
		if err != nil {
			return fmt.Errorf("failed to create admin group: %w", err)
		}
	}

	// Get all registered models
	modelNames := reg.List()
	
	for _, modelName := range modelNames {
		// Get model ID
		var modelID int64
		err := dbPool.QueryRow(ctx, `
			SELECT id FROM ir_model WHERE model = $1
		`, modelName).Scan(&modelID)
		
		if err != nil {
			// Model not in database yet, skip
			continue
		}

		// Check if access right already exists
		var exists bool
		err = dbPool.QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM ir_model_access 
				WHERE model_id = $1 AND group_id = $2
			)
		`, modelID, adminGroupID).Scan(&exists)
		
		if err != nil {
			continue
		}

		if !exists {
			// Create full access rights for admin group
			_, err = dbPool.Exec(ctx, `
				INSERT INTO ir_model_access (
					name, model_id, group_id, 
					perm_read, perm_write, perm_create, perm_unlink,
					active, created_at, updated_at
				) VALUES (
					$1, $2, $3, true, true, true, true, true, NOW(), NOW()
				)
			`, fmt.Sprintf("access_%s_admin", modelName), modelID, adminGroupID)
			
			if err != nil {
				return fmt.Errorf("failed to create access right for %s: %w", modelName, err)
			}
		}
	}

	return nil
}

