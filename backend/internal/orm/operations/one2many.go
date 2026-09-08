package operations

import (
	"context"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/constraint"
	"github.com/buya-v/godo/internal/orm/registry"
)

// HandleOne2manyFields processes one2many fields in values map
// It extracts one2many fields, creates/updates/deletes related records,
// and removes them from the values map to avoid ORM issues
func HandleOne2manyFields(
	ctx context.Context,
	dbPool *db.Pool,
	reg *registry.Registry,
	recomputeMgr *computed.RecomputeManager,
	constraintValidator *constraint.Validator,
	model string,
	parentID int64,
	values map[string]interface{},
) (map[string]interface{}, error) {
	if reg == nil {
		return values, nil
	}

	modelDef, ok := reg.Get(model)
	if !ok {
		return values, nil // Model not found, skip one2many handling
	}

	// Separate one2many fields from regular fields
	one2manyValues := make(map[string]interface{})
	regularValues := make(map[string]interface{})

	for fieldName, value := range values {
		field, ok := modelDef.Fields()[fieldName]
		if ok && field.Type() == "one2many" {
			one2manyValues[fieldName] = value
		} else {
			regularValues[fieldName] = value
		}
	}

	// Process each one2many field
	for fieldName, value := range one2manyValues {
		field := modelDef.Fields()[fieldName]
		relationModelDef, ok := reg.Get(field.Relation())
		if !ok {
			return nil, fmt.Errorf("relation model %s not found for field %s", field.Relation(), fieldName)
		}

		if err := processOne2manyField(
			ctx,
			dbPool,
			reg,
			recomputeMgr,
			constraintValidator,
			model,
			fieldName,
			field,
			relationModelDef,
			parentID,
			value,
		); err != nil {
			return nil, fmt.Errorf("failed to process one2many field %s: %w", fieldName, err)
		}
	}

	return regularValues, nil
}

// processOne2manyField processes a single one2many field
// Value format: [[0, 0, {...}], [1, id, {...}], [2, id], [3, id], [4, id, {...}], [5, id], [6, 0, [ids]]]
// Where:
//   - [0, 0, {...}] = create new record
//   - [1, id, {...}] = update existing record
//   - [2, id] = delete record
//   - [3, id] = unlink record (detach, set inverse to NULL)
//   - [4, id, {...}] = link existing record
//   - [5, id] = unlink record (legacy alias for detach)
//   - [6, 0, [ids]] = replace all linked records
func processOne2manyField(
	ctx context.Context,
	dbPool *db.Pool,
	reg *registry.Registry,
	recomputeMgr *computed.RecomputeManager,
	constraintValidator *constraint.Validator,
	parentModel string,
	fieldName string,
	field *registry.Field,
	relationModelDef *registry.Model,
	parentID int64,
	value interface{},
) error {
	// Get relation model
	relationModel := field.Relation()
	if relationModel == "" {
		return fmt.Errorf("one2many field %s has no relation", fieldName)
	}

	// Find inverse field (many2one field in relation model that points back to parent)
	// Convention: if field is "line_ids", inverse is "order_id" (remove _ids, add _id)
	inverseFieldName := inferInverseFieldName(fieldName)

	// Verify inverse field exists
	inverseField, ok := relationModelDef.Fields()[inverseFieldName]
	if !ok {
		return fmt.Errorf("inverse field %s not found in model %s", inverseFieldName, relationModel)
	}

	if inverseField.Type() != "many2one" {
		return fmt.Errorf("inverse field %s must be many2one, got %s", inverseFieldName, inverseField.Type())
	}

	// Parse value - should be array of commands
	commands, ok := parseOne2manyCommands(value)
	if !ok {
		return fmt.Errorf("invalid one2many value format for field %s", fieldName)
	}

	// Process commands in order
	for _, cmd := range commands {
		opcode, validOpcode := coerceInt64(cmd[0])
		if !validOpcode {
			return fmt.Errorf("invalid one2many command opcode")
		}
		switch opcode {
		case 0: // CREATE
			if len(cmd) < 3 {
				return fmt.Errorf("create command requires values")
			}
			values, valuesOK := cmd[2].(map[string]interface{})
			if !valuesOK {
				return fmt.Errorf("create command requires values map")
			}
			values[inverseFieldName] = parentID

			// Create record using Create function
			_, err := Create(ctx, dbPool, reg, recomputeMgr, constraintValidator, relationModel, relationModelDef.Table(), values)
			if err != nil {
				return fmt.Errorf("failed to create one2many record: %w", err)
			}

		case 1: // UPDATE
			if len(cmd) < 3 {
				return fmt.Errorf("update command requires id and values")
			}
			recordID, validID := coerceInt64(cmd[1])
			values, valuesOK := cmd[2].(map[string]interface{})
			if !validID || recordID <= 0 || !valuesOK {
				return fmt.Errorf("update command requires valid id and values map")
			}

			// Update record using WriteOne function
			if err := WriteOne(ctx, dbPool, reg, recomputeMgr, constraintValidator, relationModel, relationModelDef.Table(), recordID, values); err != nil {
				return fmt.Errorf("failed to update one2many record: %w", err)
			}

		case 2: // DELETE
			if len(cmd) < 2 {
				return fmt.Errorf("delete command requires id")
			}
			recordID, validID := coerceInt64(cmd[1])
			if !validID || recordID <= 0 {
				return fmt.Errorf("delete command requires a valid id")
			}

			// Delete record using Unlink function
			if err := Unlink(ctx, dbPool, reg, recomputeMgr, relationModel, relationModelDef.Table(), []int64{recordID}); err != nil {
				return fmt.Errorf("failed to delete one2many record: %w", err)
			}

		case 3: // UNLINK (detach existing record, set inverse to NULL)
			if len(cmd) < 2 {
				return fmt.Errorf("unlink command requires id")
			}
			recordID, validID := coerceInt64(cmd[1])
			if !validID || recordID <= 0 {
				return fmt.Errorf("unlink command requires a valid id")
			}

			// Enforce multi-company isolation before detaching an existing record.
			if err := validateRelationTargetCompanyAccess(ctx, dbPool, reg, relationModel, recordID); err != nil {
				return fmt.Errorf("failed to unlink one2many record: %w", err)
			}

			values := map[string]interface{}{inverseFieldName: nil}
			if err := WriteOne(ctx, dbPool, reg, recomputeMgr, constraintValidator, relationModel, relationModelDef.Table(), recordID, values); err != nil {
				return fmt.Errorf("failed to unlink one2many record: %w", err)
			}

		case 4: // LINK (link existing record)
			if len(cmd) < 2 {
				return fmt.Errorf("link command requires id")
			}
			recordID, validID := coerceInt64(cmd[1])
			if !validID || recordID <= 0 {
				return fmt.Errorf("link command requires a valid id")
			}

			// Enforce multi-company isolation before linking an existing record.
			if err := validateRelationTargetCompanyAccess(ctx, dbPool, reg, relationModel, recordID); err != nil {
				return fmt.Errorf("failed to link one2many record: %w", err)
			}
			if err := validateRelationCompanyMatch(ctx, dbPool, reg, parentModel, parentID, relationModel, recordID); err != nil {
				return fmt.Errorf("failed to link one2many record: %w", err)
			}

			// Update record to set inverse field using WriteOne
			values := map[string]interface{}{inverseFieldName: parentID}
			if err := WriteOne(ctx, dbPool, reg, recomputeMgr, constraintValidator, relationModel, relationModelDef.Table(), recordID, values); err != nil {
				return fmt.Errorf("failed to link one2many record: %w", err)
			}

		case 5: // UNLINK (unlink record, set inverse to NULL)
			if len(cmd) < 2 {
				return fmt.Errorf("unlink command requires id")
			}
			recordID, validID := coerceInt64(cmd[1])
			if !validID || recordID <= 0 {
				return fmt.Errorf("unlink command requires a valid id")
			}

			// Update record to clear inverse field using WriteOne
			values := map[string]interface{}{inverseFieldName: nil}
			if err := WriteOne(ctx, dbPool, reg, recomputeMgr, constraintValidator, relationModel, relationModelDef.Table(), recordID, values); err != nil {
				return fmt.Errorf("failed to unlink one2many record: %w", err)
			}

		case 6: // SET (replace all linked records)
			if len(cmd) < 3 {
				return fmt.Errorf("set command requires mode and ids array")
			}
			idsArray, ok := cmd[2].([]interface{})
			if !ok {
				return fmt.Errorf("set command requires ids array")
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
					return fmt.Errorf("failed to set one2many records: %w", err)
				}
				if err := validateRelationCompanyMatch(ctx, dbPool, reg, parentModel, parentID, relationModel, relatedID); err != nil {
					return fmt.Errorf("failed to set one2many records: %w", err)
				}
			}

			// Detach all currently linked children, then link the requested set.
			if err := unlinkAllOne2manyChildren(ctx, dbPool, relationModelDef.Table(), inverseFieldName, parentID); err != nil {
				return fmt.Errorf("failed to clear one2many links: %w", err)
			}
			for _, relatedID := range relatedIDs {
				values := map[string]interface{}{inverseFieldName: parentID}
				if err := WriteOne(ctx, dbPool, reg, recomputeMgr, constraintValidator, relationModel, relationModelDef.Table(), relatedID, values); err != nil {
					return fmt.Errorf("failed to set one2many record: %w", err)
				}
			}

		default:
			return fmt.Errorf("unknown one2many command: %d", opcode)
		}
	}

	return nil
}

// inferInverseFieldName infers the inverse field name from one2many field name
// Convention: "line_ids" -> "order_id", "tag_ids" -> "tag_id"
func inferInverseFieldName(fieldName string) string {
	// Remove _ids suffix and add _id
	if len(fieldName) > 4 && fieldName[len(fieldName)-4:] == "_ids" {
		return fieldName[:len(fieldName)-4] + "_id"
	}
	// Fallback: just add _id
	return fieldName + "_id"
}

// unlinkAllOne2manyChildren clears the inverse many2one link for every child
// currently pointing at the parent, leaving the child records in place. The
// inverse field is a many2one, so its column name is the field name with an
// "_id" suffix (already present from inferInverseFieldName).
func unlinkAllOne2manyChildren(ctx context.Context, dbPool *db.Pool, table, inverseFieldName string, parentID int64) error {
	_, err := dbPool.Exec(ctx, fmt.Sprintf(`UPDATE "%s" SET "%s" = NULL WHERE "%s" = $1`, table, inverseFieldName, inverseFieldName), parentID)
	return err
}

// parseOne2manyCommands parses one2many value into command array
// Returns (commands, ok)
func parseOne2manyCommands(value interface{}) ([][]interface{}, bool) {
	// Handle array of arrays
	if arr, ok := value.([]interface{}); ok {
		commands := make([][]interface{}, 0, len(arr))
		for _, item := range arr {
			if cmd, ok := item.([]interface{}); ok {
				commands = append(commands, cmd)
			} else {
				return nil, false
			}
		}
		return commands, true
	}
	return nil, false
}
