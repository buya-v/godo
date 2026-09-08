package operations

import (
	"context"
	"fmt"
	"strings"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/constraint"
	"github.com/buya-v/godo/internal/orm/registry"
)

// splitDelegatedValues partitions values into delegated fields (stored on a
// parent record via Odoo _inherits delegation) and local fields.
func splitDelegatedValues(modelDef *registry.Model, values map[string]interface{}) (map[string]map[string]interface{}, map[string]interface{}) {
	delegated := make(map[string]map[string]interface{})
	local := make(map[string]interface{}, len(values))
	for fieldName, value := range values {
		if parent, ok := modelDef.DelegatedParent(fieldName); ok {
			if delegated[parent] == nil {
				delegated[parent] = make(map[string]interface{})
			}
			delegated[parent][fieldName] = value
			continue
		}
		local[fieldName] = value
	}
	return delegated, local
}

// delegatedParentTable returns the storage table for a delegated parent model.
func delegatedParentTable(reg *registry.Registry, parentModel string) (string, error) {
	parentDef, ok := reg.Get(parentModel)
	if !ok {
		return "", fmt.Errorf("delegated parent model %s not found", parentModel)
	}
	table := parentDef.Table()
	if table == "" {
		table = strings.ReplaceAll(parentModel, ".", "_")
	}
	return table, nil
}

// createDelegatedParents creates (or updates) the parent records that back
// delegated field values and links them through the delegate many2one field.
func createDelegatedParents(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, recomputeMgr *computed.RecomputeManager, constraintValidator *constraint.Validator, modelDef *registry.Model, delegated map[string]map[string]interface{}, local map[string]interface{}) error {
	if len(delegated) == 0 {
		return nil
	}
	for parentModel, delegateField := range modelDef.Inherits() {
		parentValues, ok := delegated[parentModel]
		if !ok || len(parentValues) == 0 {
			continue
		}
		parentTable, err := delegatedParentTable(reg, parentModel)
		if err != nil {
			return err
		}
		// If the caller already supplied the delegate link, update the existing
		// parent record instead of creating a new one.
		if rawParent, ok := local[delegateField]; ok {
			parentID, valid := coerceInt64(rawParent)
			if !valid || parentID <= 0 {
				return fmt.Errorf("invalid delegate field %s value", delegateField)
			}
			if err := Write(ctx, dbPool, reg, recomputeMgr, constraintValidator, parentModel, parentTable, []int64{parentID}, parentValues); err != nil {
				return fmt.Errorf("failed to update delegated parent %s: %w", parentModel, err)
			}
			continue
		}
		parentID, err := Create(ctx, dbPool, reg, recomputeMgr, constraintValidator, parentModel, parentTable, parentValues)
		if err != nil {
			return fmt.Errorf("failed to create delegated parent %s: %w", parentModel, err)
		}
		local[delegateField] = parentID
	}
	return nil
}

// proxyDelegatedWrites applies delegated field writes to the linked parent
// records after the child's local columns have been updated.
func proxyDelegatedWrites(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, recomputeMgr *computed.RecomputeManager, constraintValidator *constraint.Validator, modelDef *registry.Model, table string, ids []int64, delegated map[string]map[string]interface{}) error {
	if len(delegated) == 0 {
		return nil
	}
	for parentModel, delegateField := range modelDef.Inherits() {
		parentValues, ok := delegated[parentModel]
		if !ok || len(parentValues) == 0 {
			continue
		}
		parentTable, err := delegatedParentTable(reg, parentModel)
		if err != nil {
			return err
		}
		parentIDs, err := getParentIDs(ctx, dbPool, table, delegateField, ids)
		if err != nil {
			return fmt.Errorf("failed to resolve delegated parent ids: %w", err)
		}
		if len(parentIDs) == 0 {
			continue
		}
		if err := Write(ctx, dbPool, reg, recomputeMgr, constraintValidator, parentModel, parentTable, parentIDs, parentValues); err != nil {
			return fmt.Errorf("failed to write delegated fields to parent %s: %w", parentModel, err)
		}
	}
	return nil
}

// proxyDelegatedReads fills delegated (_inherits) fields on child records by
// reading them from the linked parent records. delegatedFields maps each parent
// model to the field names delegated from it.
func proxyDelegatedReads(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, modelDef *registry.Model, results []map[string]interface{}, delegatedFields map[string][]string) error {
	if len(results) == 0 || len(delegatedFields) == 0 {
		return nil
	}
	for parentModel, delegateField := range modelDef.Inherits() {
		fieldNames, ok := delegatedFields[parentModel]
		if !ok || len(fieldNames) == 0 {
			continue
		}
		parentTable, err := delegatedParentTable(reg, parentModel)
		if err != nil {
			return err
		}
		parentIDs := make([]int64, 0, len(results))
		childIndexes := make([]int, 0, len(results))
		for i, record := range results {
			parentID := extractRecordID(record[delegateField])
			if parentID <= 0 {
				continue
			}
			parentIDs = append(parentIDs, parentID)
			childIndexes = append(childIndexes, i)
		}
		if len(parentIDs) == 0 {
			continue
		}
		parentRecords, err := Read(ctx, dbPool, reg, parentModel, parentTable, parentIDs, fieldNames)
		if err != nil {
			return fmt.Errorf("failed to read delegated fields from parent %s: %w", parentModel, err)
		}
		parentByID := make(map[int64]map[string]interface{}, len(parentRecords))
		for _, pr := range parentRecords {
			parentByID[extractRecordID(pr["id"])] = pr
		}
		for idx, childIdx := range childIndexes {
			parentRecord, ok := parentByID[parentIDs[idx]]
			if !ok {
				continue
			}
			for _, f := range fieldNames {
				if v, exists := parentRecord[f]; exists {
					results[childIdx][f] = v
				}
			}
		}
	}
	return nil
}
