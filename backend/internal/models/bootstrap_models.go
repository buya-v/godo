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

	// One transaction for models and fields so a half-mirrored state is
	// impossible.
	tx, err := dbPool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin ir_model mirror transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after a successful Commit

	// Parallel column arrays for the single batched ir_model_fields upsert.
	var (
		fModel, fName, fDesc, fType, fRel, fIndex, fHelp []string
		fReq, fRO, fStore                                []bool
	)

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
		_, err := tx.Exec(ctx, `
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

		for key, f := range model.Fields() {
			fModel = append(fModel, modelName)
			fName = append(fName, key)
			fDesc = append(fDesc, f.Description())
			fType = append(fType, f.Type())
			fRel = append(fRel, f.Relation())
			fIndex = append(fIndex, f.Index())
			fHelp = append(fHelp, f.Help())
			fReq = append(fReq, f.Required())
			fRO = append(fRO, f.Readonly())
			fStore = append(fStore, f.Store())
		}
	}

	// Mirror the registry's fields into ir_model_fields in one statement,
	// resolving model_id by joining ir_model. Rows the registry no longer
	// declares are NOT pruned. state is 'base' on both paths, giving field rows
	// the same self-healing property the ir_model upsert above gives model
	// rows: if a module migration ever seeds a 'manual' row for a field the
	// registry declares, the next start corrects it. As of 2026-10-15 that
	// clause is DEFENSIVE AND UNEXERCISED -- the only non-'base' field rows in
	// the dev database are the eight 'ir.filters' rows seeded by migration
	// 000014, and 'ir.filters' is not a registered model, so this statement
	// never emits a row for it and cannot reach them. Nothing in the tree reads
	// ir_model_fields.state. Labels and help are never blanked.
	if len(fName) > 0 {
		_, err = tx.Exec(ctx, `
			INSERT INTO ir_model_fields
				(model_id, name, field_description, ttype, relation, required, readonly, store, "index", help, state, create_date, write_date)
			SELECT m.id, t.name, t.descr, t.ttype, NULLIF(t.rel, ''), t.req, t.ro, t.store, NULLIF(t.idx, ''), NULLIF(t.help, ''), 'base', NOW(), NOW()
			FROM unnest($1::varchar[], $2::varchar[], $3::text[], $4::varchar[], $5::varchar[], $6::bool[], $7::bool[], $8::bool[], $9::varchar[], $10::text[])
				AS t(model, name, descr, ttype, rel, req, ro, store, idx, help)
			JOIN ir_model m ON m.model = t.model
			ON CONFLICT (model_id, name) DO UPDATE SET
				field_description = COALESCE(NULLIF(EXCLUDED.field_description, ''), ir_model_fields.field_description),
				ttype = EXCLUDED.ttype,
				relation = EXCLUDED.relation,
				required = EXCLUDED.required,
				readonly = EXCLUDED.readonly,
				store = EXCLUDED.store,
				"index" = EXCLUDED."index",
				help = COALESCE(EXCLUDED.help, ir_model_fields.help),
				state = 'base',
				write_date = NOW()
		`, fModel, fName, fDesc, fType, fRel, fReq, fRO, fStore, fIndex, fHelp)
		if err != nil {
			return fmt.Errorf("failed to mirror fields into ir_model_fields: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit ir_model mirror: %w", err)
	}
	return nil
}
