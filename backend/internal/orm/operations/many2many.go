package operations

import (
	"context"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
)

// HandleMany2manyFields processes many2many fields in values map
// It extracts many2many fields, updates junction table relationships,
// and removes them from the values map to avoid ORM issues
func HandleMany2manyFields(
	ctx context.Context,
	dbPool *db.Pool,
	reg *registry.Registry,
	model string,
	recordID int64,
	values map[string]interface{},
) (map[string]interface{}, error) {
	if reg == nil {
		return values, nil
	}

	modelDef, ok := reg.Get(model)
	if !ok {
		return values, nil // Model not found, skip many2many handling
	}

	// Separate many2many fields from regular fields
	many2manyValues := make(map[string]interface{})
	regularValues := make(map[string]interface{})

	for fieldName, value := range values {
		field, ok := modelDef.Fields()[fieldName]
		if ok && field.Type() == "many2many" {
			many2manyValues[fieldName] = value
		} else {
			regularValues[fieldName] = value
		}
	}

	// Process each many2many field
	for fieldName, value := range many2manyValues {
		field := modelDef.Fields()[fieldName]
		if err := processMany2manyField(
			ctx,
			dbPool,
			reg,
			model,
			modelDef.Table(),
			fieldName,
			field,
			recordID,
			value,
		); err != nil {
			return nil, fmt.Errorf("failed to process many2many field %s: %w", fieldName, err)
		}
	}

	return regularValues, nil
}

// processMany2manyField processes a single many2many field
// Value format: [[6, 0, [id1, id2, id3]]] (replace all)
// Or: [[5, id]] (remove), [[4, id]] (add), [[6, 0, []]] (clear all)
func processMany2manyField(
	ctx context.Context,
	dbPool *db.Pool,
	reg *registry.Registry,
	model string,
	modelTable string,
	fieldName string,
	field *registry.Field,
	recordID int64,
	value interface{},
) error {
	// Get relation model
	relationModel := field.Relation()
	if relationModel == "" {
		return fmt.Errorf("many2many field %s has no relation", fieldName)
	}

	relationModelDef, ok := reg.Get(relationModel)
	if !ok {
		return fmt.Errorf("relation model %s not found", relationModel)
	}

	relationTable := relationModelDef.Table()
	store, err := many2manyStoreFor(modelTable, relationTable, field)
	if err != nil {
		return err
	}

	// Parse value - should be array of commands
	commands, ok := parseMany2manyCommands(value)
	if !ok {
		return fmt.Errorf("invalid many2many value format for field %s", fieldName)
	}

	// Process commands in order
	for _, cmd := range commands {
		opcode, validOpcode := coerceInt64(cmd[0])
		if !validOpcode {
			return fmt.Errorf("invalid many2many command opcode")
		}
		switch opcode {
		case 0: // CREATE - create target and link it
			if len(cmd) < 3 {
				return fmt.Errorf("create command requires values")
			}
			createValues, ok := cmd[2].(map[string]interface{})
			if !ok {
				return fmt.Errorf("create command requires values map")
			}
			relatedID, err := Create(ctx, dbPool, reg, nil, nil, relationModel, relationModelDef.Table(), createValues)
			if err != nil {
				return fmt.Errorf("failed to create related record: %w", err)
			}
			if err := store.add(ctx, dbPool, recordID, relatedID); err != nil {
				return fmt.Errorf("failed to link created relation: %w", err)
			}

		case 1: // UPDATE - update target record, keep relation
			if len(cmd) < 3 {
				return fmt.Errorf("update command requires id and values")
			}
			relatedID, validID := coerceInt64(cmd[1])
			updateValues, valuesOK := cmd[2].(map[string]interface{})
			if !validID || relatedID <= 0 || !valuesOK {
				return fmt.Errorf("update command requires valid id and values map")
			}
			if err := WriteOne(ctx, dbPool, reg, nil, nil, relationModel, relationModelDef.Table(), relatedID, updateValues); err != nil {
				return fmt.Errorf("failed to update related record: %w", err)
			}

		case 2: // DELETE - delete target record and relation
			if len(cmd) < 2 {
				return fmt.Errorf("delete command requires id")
			}
			relatedID, validID := coerceInt64(cmd[1])
			if !validID || relatedID <= 0 {
				return fmt.Errorf("delete command requires a valid id")
			}
			if err := Unlink(ctx, dbPool, reg, nil, relationModel, relationModelDef.Table(), []int64{relatedID}); err != nil {
				return fmt.Errorf("failed to delete related record: %w", err)
			}

		case 4: // ADD - add relationship
			if len(cmd) < 2 {
				return fmt.Errorf("add command requires id")
			}
			relatedID, validID := coerceInt64(cmd[1])
			if !validID || relatedID <= 0 {
				return fmt.Errorf("add command requires a valid id")
			}
			if err := validateRelationTargetCompanyAccess(ctx, dbPool, reg, relationModel, relatedID); err != nil {
				return fmt.Errorf("failed to add many2many relation: %w", err)
			}
			if err := validateRelationCompanyMatch(ctx, dbPool, reg, model, recordID, relationModel, relatedID); err != nil {
				return fmt.Errorf("failed to add many2many relation: %w", err)
			}
			if err := store.add(ctx, dbPool, recordID, relatedID); err != nil {
				return fmt.Errorf("failed to add many2many relation: %w", err)
			}

		case 3: // UNLINK - remove one relationship, keep target record
			if len(cmd) < 2 {
				return fmt.Errorf("unlink command requires id")
			}
			relatedID, validID := coerceInt64(cmd[1])
			if !validID || relatedID <= 0 {
				return fmt.Errorf("unlink command requires a valid id")
			}
			if err := store.remove(ctx, dbPool, recordID, relatedID); err != nil {
				return fmt.Errorf("failed to unlink many2many relation: %w", err)
			}

		case 5: // CLEAR - remove all relationships, keep target records
			if err := validateMany2manyClearCompanyIsolation(ctx, dbPool, reg, model, fieldName, field, relationModel, recordID); err != nil {
				return err
			}
			if err := store.replace(ctx, dbPool, recordID, []int64{}); err != nil {
				return fmt.Errorf("failed to clear many2many relations: %w", err)
			}

		case 6: // REPLACE - replace all relationships
			if len(cmd) < 3 {
				return fmt.Errorf("replace command requires mode and ids array")
			}
			// Mode is usually 0 (replace all)
			idsArray, ok := cmd[2].([]interface{})
			if !ok {
				return fmt.Errorf("replace command requires ids array")
			}
			relatedIDs := make([]int64, 0, len(idsArray))
			for _, id := range idsArray {
				switch v := id.(type) {
				case int:
					relatedIDs = append(relatedIDs, int64(v))
				case int64:
					relatedIDs = append(relatedIDs, v)
				case float64:
					relatedIDs = append(relatedIDs, int64(v))
				}
			}
			for _, relatedID := range relatedIDs {
				if err := validateRelationTargetCompanyAccess(ctx, dbPool, reg, relationModel, relatedID); err != nil {
					return fmt.Errorf("failed to replace many2many relations: %w", err)
				}
				if err := validateRelationCompanyMatch(ctx, dbPool, reg, model, recordID, relationModel, relatedID); err != nil {
					return fmt.Errorf("failed to replace many2many relations: %w", err)
				}
			}
			if err := store.replace(ctx, dbPool, recordID, relatedIDs); err != nil {
				return fmt.Errorf("failed to replace many2many relations: %w", err)
			}

		default:
			return fmt.Errorf("unknown many2many command: %d", opcode)
		}
	}

	return nil
}

// validateMany2manyClearCompanyIsolation enforces the multi-company invariant
// before a many2many CLEAR (opcode 5) severs every link of a record. A
// non-superuser may not clear links to company-aware targets outside their
// explicit membership set, mirroring the many2many add/replace and one2many
// unlink guards. Models without a company_id field, shared/neutral targets
// (company_id NULL/0), and superusers are exempt.
func validateMany2manyClearCompanyIsolation(
	ctx context.Context,
	dbPool *db.Pool,
	reg *registry.Registry,
	model string,
	fieldName string,
	field *registry.Field,
	relationModel string,
	recordID int64,
) error {
	if reg == nil {
		return nil
	}
	target, ok := reg.Get(relationModel)
	if !ok || target.Fields()["company_id"] == nil {
		return nil
	}
	currentIDs, err := loadMany2manyField(ctx, dbPool, model, fieldName, field, recordID)
	if err != nil {
		return fmt.Errorf("failed to clear many2many relations: %w", err)
	}
	for _, relatedID := range currentIDs {
		if err := validateRelationTargetCompanyAccess(ctx, dbPool, reg, relationModel, relatedID); err != nil {
			return fmt.Errorf("failed to clear many2many relations: %w", err)
		}
	}
	return nil
}

// parseMany2manyCommands parses many2many value into command array
func parseMany2manyCommands(value interface{}) ([][]interface{}, bool) {
	arr, ok := value.([]interface{})
	if !ok {
		return nil, false
	}
	if len(arr) == 0 {
		return [][]interface{}{}, true
	}
	// Nested arrays are explicit ORM commands.
	if _, nested := arr[0].([]interface{}); nested {
		commands := make([][]interface{}, 0, len(arr))
		for _, item := range arr {
			cmd, ok := item.([]interface{})
			if !ok || len(cmd) == 0 {
				return nil, false
			}
			commands = append(commands, cmd)
		}
		return commands, true
	}
	// A flat ID array is Odoo's shorthand for replace-all.
	ids := make([]interface{}, len(arr))
	for i, raw := range arr {
		id, valid := coerceInt64(raw)
		if !valid || id <= 0 {
			return nil, false
		}
		ids[i] = id
	}
	return [][]interface{}{{6, 0, ids}}, true
}
