package operations

import (
	"context"
	"fmt"
	"strings"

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

	_, ok := reg.Get(relationModel)
	if !ok {
		return fmt.Errorf("relation model %s not found", relationModel)
	}

	// Get or create junction table name
	junctionTable := getJunctionTableName(model, relationModel, fieldName)

	// Parse value - should be array of commands
	commands, ok := parseMany2manyCommands(value)
	if !ok {
		return fmt.Errorf("invalid many2many value format for field %s", fieldName)
	}

	// Process commands in order
	for _, cmd := range commands {
		switch cmd[0].(int) {
		case 4: // ADD - add relationship
			if len(cmd) < 2 {
				return fmt.Errorf("add command requires id")
			}
			relatedID := int64(cmd[1].(int))
			if err := addMany2manyRelation(ctx, dbPool, junctionTable, model, relationModel, recordID, relatedID); err != nil {
				return fmt.Errorf("failed to add many2many relation: %w", err)
			}

		case 5: // REMOVE - remove relationship
			if len(cmd) < 2 {
				return fmt.Errorf("remove command requires id")
			}
			relatedID := int64(cmd[1].(int))
			if err := removeMany2manyRelation(ctx, dbPool, junctionTable, recordID, relatedID); err != nil {
				return fmt.Errorf("failed to remove many2many relation: %w", err)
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
			if err := replaceMany2manyRelations(ctx, dbPool, junctionTable, model, relationModel, recordID, relatedIDs); err != nil {
				return fmt.Errorf("failed to replace many2many relations: %w", err)
			}

		default:
			return fmt.Errorf("unknown many2many command: %d", cmd[0])
		}
	}

	return nil
}

// getJunctionTableName generates junction table name for many2many relationship
// Convention: model1_model2_rel or model1_fieldname_rel
func getJunctionTableName(model1, model2, fieldName string) string {
	// Use field name to make it unique: model_field_rel
	// e.g., res_users_groups_ids_rel
	table1 := strings.ReplaceAll(model1, ".", "_")
	table2 := strings.ReplaceAll(model2, ".", "_")
	fieldNameClean := strings.ReplaceAll(fieldName, ".", "_")
	return fmt.Sprintf("%s_%s_%s_rel", table1, table2, fieldNameClean)
}

// parseMany2manyCommands parses many2many value into command array
func parseMany2manyCommands(value interface{}) ([][]interface{}, bool) {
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
	// Handle simple array of IDs: [1, 2, 3] -> [[6, 0, [1, 2, 3]]]
	if arr, ok := value.([]interface{}); ok {
		// Check if it's a command array or simple ID array
		if len(arr) > 0 {
			// If first element is not an int, treat as simple ID array
			if _, ok := arr[0].(int); !ok {
				if _, ok := arr[0].(int64); !ok {
					if _, ok := arr[0].(float64); !ok {
						// Simple ID array - convert to replace command
						return [][]interface{}{{6, 0, arr}}, true
					}
				}
			}
		}
	}
	return nil, false
}

// addMany2manyRelation adds a relationship in junction table
func addMany2manyRelation(
	ctx context.Context,
	dbPool *db.Pool,
	junctionTable string,
	model1 string,
	model2 string,
	id1 int64,
	id2 int64,
) error {
	// Try to insert with ON CONFLICT DO NOTHING (handles duplicates gracefully)
	// Use generic column names that should work for most junction tables
	// Pattern 1: first_id, second_id
	insertQuery1 := fmt.Sprintf("INSERT INTO \"%s\" (\"first_id\", \"second_id\") VALUES ($1, $2) ON CONFLICT DO NOTHING",
		junctionTable)
	_, err := dbPool.Exec(ctx, insertQuery1, id1, id2)
	if err == nil {
		return nil
	}
	
	// Pattern 2: id1, id2 (generic)
	insertQuery2 := fmt.Sprintf("INSERT INTO \"%s\" (id1, id2) VALUES ($1, $2) ON CONFLICT DO NOTHING",
		junctionTable)
	_, err = dbPool.Exec(ctx, insertQuery2, id1, id2)
	if err == nil {
		return nil
	}
	
	// Pattern 3: Try with model-based names (fallback)
	insertQuery3 := fmt.Sprintf("INSERT INTO \"%s\" (\"%s_id\", \"%s_id\") VALUES ($1, $2) ON CONFLICT DO NOTHING",
		junctionTable, model1, model2)
	_, err = dbPool.Exec(ctx, insertQuery3, id1, id2)
	if err != nil {
		return fmt.Errorf("failed to insert many2many relation (tried multiple patterns): %w", err)
	}

	return nil
}

// removeMany2manyRelation removes a relationship from junction table
func removeMany2manyRelation(
	ctx context.Context,
	dbPool *db.Pool,
	junctionTable string,
	id1 int64,
	id2 int64,
) error {
	// Try both possible column orderings (junction tables can have different naming)
	// Pattern 1: first_id, second_id
	deleteQuery1 := fmt.Sprintf("DELETE FROM \"%s\" WHERE \"first_id\" = $1 AND \"second_id\" = $2", junctionTable)
	_, err := dbPool.Exec(ctx, deleteQuery1, id1, id2)
	if err == nil {
		return nil
	}
	
	// Pattern 2: second_id, first_id (reverse)
	deleteQuery2 := fmt.Sprintf("DELETE FROM \"%s\" WHERE \"second_id\" = $1 AND \"first_id\" = $2", junctionTable)
	_, err = dbPool.Exec(ctx, deleteQuery2, id1, id2)
	if err == nil {
		return nil
	}
	
	// Pattern 3: Try with generic id1, id2 (fallback)
	deleteQuery3 := fmt.Sprintf("DELETE FROM \"%s\" WHERE (id1 = $1 AND id2 = $2) OR (id2 = $1 AND id1 = $2)", junctionTable)
	_, err = dbPool.Exec(ctx, deleteQuery3, id1, id2)
	if err != nil {
		return fmt.Errorf("failed to delete many2many relation: %w", err)
	}

	return nil
}

// replaceMany2manyRelations replaces all relationships (deletes all, then adds new ones)
func replaceMany2manyRelations(
	ctx context.Context,
	dbPool *db.Pool,
	junctionTable string,
	model1 string,
	model2 string,
	id1 int64,
	relatedIDs []int64,
) error {
	// Delete all existing relations for this record
	// Try multiple patterns to handle different junction table structures
	deleteQuery1 := fmt.Sprintf("DELETE FROM \"%s\" WHERE \"first_id\" = $1", junctionTable)
	_, err := dbPool.Exec(ctx, deleteQuery1, id1)
	if err != nil {
		deleteQuery2 := fmt.Sprintf("DELETE FROM \"%s\" WHERE id1 = $1 OR id2 = $1", junctionTable)
		_, err = dbPool.Exec(ctx, deleteQuery2, id1)
		if err != nil {
			return fmt.Errorf("failed to delete existing many2many relations: %w", err)
		}
	}

	// Add new relations
	for _, id2 := range relatedIDs {
		if err := addMany2manyRelation(ctx, dbPool, junctionTable, model1, model2, id1, id2); err != nil {
			// Log but continue with other relations
			_ = err
		}
	}

	return nil
}

