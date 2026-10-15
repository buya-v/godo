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

		// Upsert the model into ir_model so Go stays the source of truth.
		// name: only written when Description() is non-empty; many models carry
		// a seeded label with no Go description, which must never be blanked.
		// A brand-new row with no description falls back to the model name.
		// state: 'base' on both paths, so every start re-corrects rows that a
		// module install labelled 'manual'.
		_, err := dbPool.Exec(ctx, `
			INSERT INTO ir_model (model, name, state, create_date, write_date)
			VALUES ($1::VARCHAR, COALESCE(NULLIF($2::VARCHAR, ''), $1::VARCHAR), 'base', NOW(), NOW())
			ON CONFLICT (model) DO UPDATE SET
				name = COALESCE(NULLIF($2::VARCHAR, ''), ir_model.name),
				state = 'base',
				write_date = NOW()
		`, modelName, model.Description())

		if err != nil {
			return fmt.Errorf("failed to create model entry for %s: %w", modelName, err)
		}
	}

	return nil
}
