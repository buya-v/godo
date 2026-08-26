package computed

import (
	"context"
	"fmt"
	"strings"

	"github.com/buya-v/godo/internal/db"

	"github.com/rs/zerolog/log"
)

// RecomputeManager manages field recomputation
type RecomputeManager struct {
	graph   *DependencyGraph
	methods *MethodRegistry
	dbPool  *db.Pool
	pending map[string]map[int64]bool // model.field -> record IDs set
}

// NewRecomputeManager creates a new recompute manager
func NewRecomputeManager(dbPool *db.Pool) *RecomputeManager {
	return &RecomputeManager{
		graph:   GetGraph(),
		methods: GetMethodRegistry(),
		dbPool:  dbPool,
		pending: make(map[string]map[int64]bool),
	}
}

// MarkForRecompute marks fields for recomputation
func (rm *RecomputeManager) MarkForRecompute(model, field string, recordIDs []int64) {
	key := fmt.Sprintf("%s.%s", model, field)
	if rm.pending[key] == nil {
		rm.pending[key] = make(map[int64]bool)
	}
	
	for _, id := range recordIDs {
		rm.pending[key][id] = true
	}
}

// MarkDependents marks dependent fields for recomputation
func (rm *RecomputeManager) MarkDependents(model, changedField string, recordIDs []int64) {
	// Use model.field format for dependency lookup
	fullFieldName := fmt.Sprintf("%s.%s", model, changedField)
	
	// Get all fields that depend on the changed field (check both formats)
	dependents := rm.graph.GetAllDependents(fullFieldName)
	// Also check without model prefix for backward compatibility
	dependents2 := rm.graph.GetAllDependents(changedField)
	
	// Combine and deduplicate
	allDependents := make(map[string]bool)
	for _, dep := range dependents {
		allDependents[dep] = true
	}
	for _, dep := range dependents2 {
		allDependents[dep] = true
	}
	
	// Mark each dependent for recomputation
	for dep := range allDependents {
		// Extract model and field name from dependent (e.g., "res.partner.display_name")
		lastDot := strings.LastIndex(dep, ".")
		if lastDot == -1 {
			// No dot, use as-is for the current model
			rm.MarkForRecompute(model, dep, recordIDs)
			continue
		}

		depModel := dep[:lastDot]
		depField := dep[lastDot+1:]

		// Only mark dependents for the same model
		if depModel == model {
			rm.MarkForRecompute(model, depField, recordIDs)
		}
		// Different model dependencies are handled via related dependencies
	}

	// Handle cross-model related dependencies
	// e.g. when res.partner.country_id changes, find sale.order records linking to it
	if len(recordIDs) > 0 {
		relDeps := rm.graph.GetRelatedDependencies(model, changedField)
		for _, relDep := range relDeps {
			// Need to find records in relDep.TargetModel where relDep.RelField IN (recordIDs)
			tableName := strings.ReplaceAll(relDep.TargetModel, ".", "_")
			
			placeholders := make([]string, len(recordIDs))
			args := make([]interface{}, len(recordIDs))
			for i, id := range recordIDs {
				placeholders[i] = fmt.Sprintf("$%d", i+1)
				args[i] = id
			}
			
			sql := fmt.Sprintf("SELECT id FROM \"%s\" WHERE \"%s\" IN (%s)", tableName, relDep.RelField, strings.Join(placeholders, ","))
			// Create a background context for DB query
			ctx := context.Background()
			rows, err := rm.dbPool.Query(ctx, sql, args...)
			if err != nil {
				log.Error().Err(err).Str("model", relDep.TargetModel).Msg("Failed to query related records for recomputation")
				continue
			}
			
			var relatedIDs []int64
			for rows.Next() {
				var id int64
				if err := rows.Scan(&id); err == nil {
					relatedIDs = append(relatedIDs, id)
				}
			}
			rows.Close()
			
			if len(relatedIDs) > 0 {
				rm.MarkForRecompute(relDep.TargetModel, relDep.TargetField, relatedIDs)
				// Cascade to dependents of the newly marked field
				rm.MarkDependents(relDep.TargetModel, relDep.TargetField, relatedIDs)
			}
		}
	}
}

// GetPending returns pending recomputations
func (rm *RecomputeManager) GetPending() map[string]map[int64]bool {
	return rm.pending
}

// ClearPending clears pending recomputations for a field
func (rm *RecomputeManager) ClearPending(model, field string) {
	key := fmt.Sprintf("%s.%s", model, field)
	delete(rm.pending, key)
}

// ClearAllPending clears all pending recomputations
func (rm *RecomputeManager) ClearAllPending() {
	rm.pending = make(map[string]map[int64]bool)
}

// Recompute recomputes a field on records
func (rm *RecomputeManager) Recompute(ctx context.Context, model, table, field string, recordIDs []int64) error {
	// Get compute function
	computeFunc, ok := rm.methods.Get(model, field)
	if !ok {
		return fmt.Errorf("no compute method registered for %s.%s", model, field)
	}

	// Read records directly from DB to avoid recursion
	placeholders := make([]string, len(recordIDs))
	args := make([]interface{}, len(recordIDs))
	for i, id := range recordIDs {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = id
	}

	sql := fmt.Sprintf(`SELECT * FROM "%s" WHERE id IN (%s)`, table, strings.Join(placeholders, ", "))
	rows, err := rm.dbPool.Query(ctx, sql, args...)
	if err != nil {
		return fmt.Errorf("failed to read records for recomputation: %w", err)
	}
	defer rows.Close()

	// Get column names
	fieldDescriptions := rows.FieldDescriptions()
	columns := make([]string, len(fieldDescriptions))
	for i, fd := range fieldDescriptions {
		columns[i] = string(fd.Name)
	}

	// Collect results
	var records []map[string]interface{}
	for rows.Next() {
		values := make([]interface{}, len(columns))
		valuePtrs := make([]interface{}, len(columns))
		for i := range values {
			valuePtrs[i] = &values[i]
		}

		if err := rows.Scan(valuePtrs...); err != nil {
			return fmt.Errorf("failed to scan row: %w", err)
		}

		record := make(map[string]interface{})
		for i, col := range columns {
			record[col] = values[i]
		}
		records = append(records, record)
	}
	if err != nil {
		return fmt.Errorf("failed to read records for recomputation: %w", err)
	}

	// Compute values for each record
	updates := make(map[int64]interface{})
	for _, record := range records {
		var recordID int64
		switch id := record["id"].(type) {
		case int64:
			recordID = id
		case int32:
			recordID = int64(id)
		case int:
			recordID = int64(id)
		case float64:
			recordID = int64(id)
		default:
			log.Warn().Interface("id", record["id"]).Msg("Recompute: unknown id type, skipping")
			continue
		}

		value, err := computeFunc(ctx, recordID, record)
		if err != nil {
			return fmt.Errorf("failed to compute field %s for record %d: %w", field, recordID, err)
		}
		updates[recordID] = value
	}

	// Update records with computed values
	for recordID, value := range updates {
		updateSQL := fmt.Sprintf(`UPDATE "%s" SET "%s" = $1 WHERE id = $2`, table, field)
		_, err := rm.dbPool.Exec(ctx, updateSQL, value, recordID)
		if err != nil {
			return fmt.Errorf("failed to update computed field %s for record %d: %w", field, recordID, err)
		}
	}

	return nil
}

// ProcessPending processes all pending recomputations
func (rm *RecomputeManager) ProcessPending(ctx context.Context, model, table string, maxIterations int) error {
	for iteration := 0; iteration < maxIterations; iteration++ {
		if len(rm.pending) == 0 {
			break
		}

		// Copy pending to process
		toProcess := make(map[string][]int64)
		for key, idSet := range rm.pending {
			ids := make([]int64, 0, len(idSet))
			for id := range idSet {
				ids = append(ids, id)
			}
			toProcess[key] = ids
		}

		// Clear pending before processing
		rm.ClearAllPending()

		// Process each pending field
		for key, recordIDs := range toProcess {
			// Parse model.field from key (e.g., "test.product3.total" -> model="test.product3", field="total")
			lastDot := strings.LastIndex(key, ".")
			if lastDot == -1 {
				continue
			}
			fieldModel := key[:lastDot]
			fieldName := key[lastDot+1:]
			if fieldModel == "" || fieldName == "" {
				continue
			}

			// Recompute field
			if err := rm.Recompute(ctx, fieldModel, table, fieldName, recordIDs); err != nil {
				return fmt.Errorf("failed to process pending recomputation for %s: %w", key, err)
			}
		}
	}

	return nil
}

