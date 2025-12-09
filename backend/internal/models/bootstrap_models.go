package models

import (
	"context"
	"fmt"

	"github.com/odoo-core/platform/internal/db"
	"github.com/odoo-core/platform/internal/orm/registry"
)

// BootstrapModels creates ir_model entries for all registered models
func BootstrapModels(ctx context.Context, dbPool *db.Pool, reg *registry.Registry) error {
	modelNames := reg.List()

	for _, modelName := range modelNames {
		// Check if model already exists
		var exists bool
		err := dbPool.QueryRow(ctx, `
			SELECT EXISTS(SELECT 1 FROM ir_model WHERE model = $1)
		`, modelName).Scan(&exists)
		
		if err != nil {
			return fmt.Errorf("failed to check model existence: %w", err)
		}

		if exists {
			continue
		}

		// Get model info from registry
		model, err := reg.Get(modelName)
		if err != nil {
			continue
		}

		// Insert model into ir_model table
		// Note: ir_model table doesn't have UNIQUE constraint on model, so we check first
		_, err = dbPool.Exec(ctx, `
			INSERT INTO ir_model (model, name, state, created_at, updated_at)
			SELECT $1, $2, 'manual', NOW(), NOW()
			WHERE NOT EXISTS (SELECT 1 FROM ir_model WHERE model = $1)
		`, modelName, model.Description)
		
		if err != nil {
			return fmt.Errorf("failed to create model entry for %s: %w", modelName, err)
		}
	}

	return nil
}

