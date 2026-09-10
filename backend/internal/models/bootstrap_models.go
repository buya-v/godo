package models

import (
	"context"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
)

// BootstrapModels creates ir_model entries for all registered models
func BootstrapModels(ctx context.Context, dbPool *db.Pool, reg *registry.Registry) error {
	modelNames := reg.List()

	for _, modelName := range modelNames {
		// Get model info from registry
		model, ok := reg.Get(modelName)
		if !ok {
			continue
		}

		// Insert model into ir_model table
		// Use ON CONFLICT to avoid duplicate key errors and type inference issues
		_, err := dbPool.Exec(ctx, `
			INSERT INTO ir_model (model, name, state, create_date, write_date)
			VALUES ($1::VARCHAR, $2::VARCHAR, 'manual', NOW(), NOW())
			ON CONFLICT (model) DO NOTHING
		`, modelName, model.Description())

		if err != nil {
			return fmt.Errorf("failed to create model entry for %s: %w", modelName, err)
		}
	}

	return nil
}
