package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	content, err := os.ReadFile("backend/internal/orm/computed/recompute.go")
	if err != nil {
		panic(err)
	}
	
	str := string(content)
	
	replaceTarget := `	// Mark each dependent for recomputation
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
		// Different model dependencies are skipped - they need their own record IDs
	}`
		
	replacement := `	// Mark each dependent for recomputation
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
	}`

	str = strings.Replace(str, replaceTarget, replacement, 1)

	os.WriteFile("backend/internal/orm/computed/recompute.go", []byte(str), 0644)
	fmt.Println("recompute.go patched")
}
