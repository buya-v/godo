package computed

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"

	"github.com/rs/zerolog/log"
)

// RecomputeManager manages field recomputation.
//
// The dependency graph and the compute-method registry are process-wide and
// read-only, so every manager shares them. Pending work is the only mutable
// state and it belongs to the manager, so the REST and JSON-RPC routers create
// one manager per request, next to their Create/Write/Unlink calls. A single
// process-wide manager let one request's ProcessPending drain records another
// request had marked and recompute them under the first request's context.
type RecomputeManager struct {
	graph   *DependencyGraph
	methods *MethodRegistry
	dbPool  *db.Pool

	// mu guards pending. A manager is normally private to one request, but the
	// API still permits concurrent Mark/Process on the same manager; without
	// the lock two simultaneous operators crashed the whole server with
	// "fatal error: concurrent map writes", which recover() cannot catch.
	mu      sync.Mutex
	pending map[string]map[int64]bool // model.field -> record IDs set
}

// NewRecomputeManager creates a recompute manager with its own pending set.
// Routers call it once per request so pending work cannot leak between them;
// the dependency graph and method registry it consults stay shared.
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
	rm.mu.Lock()
	defer rm.mu.Unlock()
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
// It returns a copy: handing out the live map would let a caller read it while
// another request writes it.
func (rm *RecomputeManager) GetPending() map[string]map[int64]bool {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	copied := make(map[string]map[int64]bool, len(rm.pending))
	for key, ids := range rm.pending {
		set := make(map[int64]bool, len(ids))
		for id := range ids {
			set[id] = true
		}
		copied[key] = set
	}
	return copied
}

// ClearPending clears pending recomputations for a field
func (rm *RecomputeManager) ClearPending(model, field string) {
	key := fmt.Sprintf("%s.%s", model, field)
	rm.mu.Lock()
	defer rm.mu.Unlock()
	delete(rm.pending, key)
}

// ClearAllPending clears all pending recomputations
func (rm *RecomputeManager) ClearAllPending() {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	rm.pending = make(map[string]map[int64]bool)
}

// takePending atomically snapshots the pending work -- keys in dependency
// order and each key's ids -- and clears it, so work marked concurrently lands
// in a fresh map for a later pass instead of being lost or double-counted.
func (rm *RecomputeManager) takePending() ([]string, map[string][]int64) {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	if len(rm.pending) == 0 {
		return nil, nil
	}
	keys := rm.orderedPendingKeys()
	toProcess := make(map[string][]int64, len(keys))
	for _, key := range keys {
		toProcess[key] = rm.snapshotIDs(key)
	}
	rm.pending = make(map[string]map[int64]bool)
	return keys, toProcess
}

// Recompute recomputes a field on records
func (rm *RecomputeManager) Recompute(ctx context.Context, model, table, field string, recordIDs []int64) error {
	// A non-stored computed field has no column to write, so persisting it is
	// not merely wasted work -- it fails. res.partner.display_name is declared
	// store=false and matches the reference, which has no display_name column
	// either, so every partner write logged
	// `column "display_name" ... does not exist` as a warning that nothing
	// surfaced.
	//
	// Read applies exactly this predicate in reverse: a field with a compute
	// and store=false is computed per record on read and its column is never
	// selected. Skipping it here keeps the two halves consistent.
	if !storesComputedField(model, field) {
		return nil
	}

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

// ProcessPending processes all pending recomputations in deterministic
// dependency order so a dependent field is always recomputed after the fields
// it depends on. The model/table arguments remain accepted for backwards
// compatibility; the per-model table is derived from the pending key's model.
func (rm *RecomputeManager) ProcessPending(ctx context.Context, model, table string, maxIterations int) error {
	for iteration := 0; iteration < maxIterations; iteration++ {
		// Snapshot and clear the pending work in one locked step (keys in
		// dependency order, ids captured first), then recompute outside the
		// lock so requests do not serialize on each other's queries. Work
		// marked meanwhile is handled by a subsequent iteration.
		keys, toProcess := rm.takePending()
		if len(keys) == 0 {
			break
		}

		// Process each pending field in topological order.
		for _, key := range keys {
			fieldModel, fieldName, ok := splitModelField(key)
			if !ok {
				continue
			}

			// Derive the per-model table name. For the primary model the
			// caller-supplied table takes precedence (preserving historical
			// behavior); cross-model keys use their own model-derived table.
			tableName := tableForModel(fieldModel)
			if fieldModel == model && table != "" {
				tableName = table
			}

			recordIDs := toProcess[key]

			if err := rm.Recompute(ctx, fieldModel, tableName, fieldName, recordIDs); err != nil {
				return fmt.Errorf("failed to process pending recomputation for %s: %w", key, err)
			}
		}
	}

	return nil
}

// orderedPendingKeys returns the pending keys sorted into dependency order.
// The caller must hold rm.mu.
// Within the same model, a field that depends on another is emitted after its
// dependency; ties are broken lexically for determinism.
func (rm *RecomputeManager) orderedPendingKeys() []string {
	keys := make([]string, 0, len(rm.pending))
	for key := range rm.pending {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	keySet := make(map[string]bool, len(keys))
	for _, key := range keys {
		keySet[key] = true
	}

	// Build edges dep -> dependent, restricted to pending keys.
	edges := make(map[string][]string, len(keys))
	inDegree := make(map[string]int, len(keys))
	for _, key := range keys {
		model, field, ok := splitModelField(key)
		if !ok {
			continue
		}
		for _, dep := range rm.depsOf(model, field) {
			if keySet[dep] && dep != key {
				edges[dep] = append(edges[dep], key)
				inDegree[key]++
			}
		}
	}

	// Kahn's algorithm with lexical tie-break.
	ready := make([]string, 0, len(keys))
	for _, key := range keys {
		if inDegree[key] == 0 {
			ready = append(ready, key)
		}
	}
	sort.Strings(ready)

	order := make([]string, 0, len(keys))
	for len(ready) > 0 {
		node := ready[0]
		ready = ready[1:]
		order = append(order, node)

		next := append([]string(nil), edges[node]...)
		sort.Strings(next)
		for _, dependent := range next {
			inDegree[dependent]--
			if inDegree[dependent] == 0 {
				ready = append(ready, dependent)
				sort.Strings(ready)
			}
		}
	}

	// Defensively append any keys not reachable due to a cycle so they are not
	// silently dropped.
	if len(order) != len(keys) {
		for _, key := range keys {
			if !containsString(order, key) {
				order = append(order, key)
			}
		}
	}

	return order
}

// depsOf returns the normalized dependency keys (model.field form) for a field
// within a model. It checks both the fully-qualified and short dependency names
// registered in the graph.
func (rm *RecomputeManager) depsOf(model, field string) []string {
	full := model + "." + field
	short := field

	seen := make(map[string]bool)
	var deps []string
	for _, dep := range rm.graph.GetDependencies(full) {
		dep = normalizeDependency(model, dep)
		if dep != "" && !seen[dep] {
			seen[dep] = true
			deps = append(deps, dep)
		}
	}
	for _, dep := range rm.graph.GetDependencies(short) {
		dep = normalizeDependency(model, dep)
		if dep != "" && !seen[dep] {
			seen[dep] = true
			deps = append(deps, dep)
		}
	}
	return deps
}

// snapshotIDs returns the record IDs pending for the given key, in sorted
// order, without disturbing the pending map. The caller must hold rm.mu.
func (rm *RecomputeManager) snapshotIDs(key string) []int64 {
	idSet := rm.pending[key]
	ids := make([]int64, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// splitModelField splits a pending key into its model and field components.
// The last dot separates the field from the (possibly dotted) model name.
func splitModelField(key string) (string, string, bool) {
	lastDot := strings.LastIndex(key, ".")
	if lastDot == -1 {
		return "", "", false
	}
	model := key[:lastDot]
	field := key[lastDot+1:]
	if model == "" || field == "" {
		return "", "", false
	}
	return model, field, true
}

// normalizeDependency converts a dependency name into the model.field form
// used by pending keys. A dependency without a dot is treated as belonging to
// the same model as the dependent.
func normalizeDependency(model, dep string) string {
	if dep == "" {
		return ""
	}
	if strings.Contains(dep, ".") {
		return dep
	}
	return model + "." + dep
}

// tableForModel derives the database table name from a dotted model name.
func tableForModel(model string) string {
	return strings.ReplaceAll(model, ".", "_")
}

// storesComputedField reports whether a recomputed value should be persisted.
//
// Only a computed field the model declares as stored has a column behind it.
// A model or field the registry does not know is left alone: this guard exists
// to skip a write that cannot succeed, not to decide what is computable, and
// tests register ad-hoc models whose fields are not in the global registry.
func storesComputedField(model, field string) bool {
	reg := registry.GetRegistry()
	if reg == nil {
		return true
	}
	modelDef, ok := reg.Get(model)
	if !ok {
		return true
	}
	fieldDef, ok := modelDef.Fields()[field]
	if !ok {
		return true
	}
	if fieldDef.Compute() == "" {
		return true
	}
	return fieldDef.Store()
}
