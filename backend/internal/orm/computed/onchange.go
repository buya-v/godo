package computed

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/buya-v/godo/internal/orm/registry"
)

// NewOnchangeHandler builds the transient onchange hook for a model.
//
// Odoo's onchange answers a form-level question: given the values the user has
// typed so far and which field they just edited, what else should change on
// screen before anything is saved. godo already knows which computed fields
// depend on which, and already has their compute functions; what was missing
// was anything connecting the two to the RPC. The JSON-RPC "onchange" envelope
// existed but no model ever registered a handler, so it echoed the caller's
// values straight back.
//
// The handler recomputes exactly the computed fields reachable from the edited
// fields, against the in-flight values, and returns the ones whose value
// actually moved. It touches no database rows: a form being edited has not been
// saved, and may have no id at all.
func NewOnchangeHandler(modelName string, model *registry.Model) registry.OnchangeHandler {
	return func(ctx context.Context, values map[string]interface{}, changed []string, _ map[string]interface{}) (map[string]interface{}, map[string]interface{}, interface{}, error) {
		if values == nil {
			values = map[string]interface{}{}
		}

		targets := dependentComputedFields(modelName, changed)
		if len(targets) == 0 {
			return map[string]interface{}{}, nil, nil, nil
		}

		// The record passed to a compute function is the in-flight form state,
		// so a chain of computed fields sees the values earlier links produced.
		record := make(map[string]interface{}, len(values))
		for k, v := range values {
			record[k] = v
		}
		recordID := toRecordID(values["id"])

		// The reference answers with only the fields that moved, e.g.
		// {"value": {"display_name": "Acme"}} rather than the whole form, so a
		// client can apply the result without diffing it.
		registryOfMethods := GetMethodRegistry()
		result := map[string]interface{}{}

		for _, fieldName := range targets {
			if model != nil {
				if _, known := model.Fields()[fieldName]; !known {
					continue
				}
			}
			computeFunc, ok := registryOfMethods.Get(modelName, fieldName)
			if !ok {
				continue
			}
			computedValue, err := computeFunc(ctx, recordID, record)
			if err != nil {
				// A compute function that cannot produce a value for a
				// half-filled form is normal while typing; the field is left
				// as-is rather than failing the whole onchange.
				continue
			}
			record[fieldName] = computedValue
			if !sameValue(values[fieldName], computedValue) {
				result[fieldName] = computedValue
			}
		}

		return result, nil, nil, nil
	}
}

// dependentComputedFields returns the computed fields of one model that need
// recomputing when the named fields change, ordered so a field is recomputed
// after anything it depends on.
//
// The dependency graph keys computed fields as "model.field" but registers
// their dependencies under bare field names, so "name" collects dependents from
// every model that has a computed field depending on a field called "name".
// Filtering by the model prefix is what keeps res.partner's onchange from
// running product.product's compute functions.
func dependentComputedFields(modelName string, changed []string) []string {
	if len(changed) == 0 {
		return nil
	}

	graph := GetGraph()
	prefix := modelName + "."

	seen := make(map[string]bool)
	for _, changedField := range changed {
		if changedField == "" {
			continue
		}
		candidates := append([]string{}, graph.GetAllDependents(changedField)...)
		// A computed field may also be registered as a dependency by its full
		// key, so both spellings are followed.
		candidates = append(candidates, graph.GetAllDependents(prefix+changedField)...)
		for _, candidate := range candidates {
			if !strings.HasPrefix(candidate, prefix) {
				continue
			}
			fieldName := strings.TrimPrefix(candidate, prefix)
			// Only a leaf field name; "model.a.b" is not a field of this model.
			if strings.Contains(fieldName, ".") {
				continue
			}
			seen[fieldName] = true
		}
	}
	if len(seen) == 0 {
		return nil
	}

	// Order by the graph's topological order so a computed field that feeds
	// another is evaluated first; anything the graph does not rank is appended
	// in a stable order rather than dropped.
	ranking := make(map[string]int)
	for i, key := range graph.TopologicalOrder() {
		if strings.HasPrefix(key, prefix) {
			ranking[strings.TrimPrefix(key, prefix)] = i
		}
	}

	ordered := make([]string, 0, len(seen))
	for fieldName := range seen {
		ordered = append(ordered, fieldName)
	}
	sort.Slice(ordered, func(i, j int) bool {
		ri, iOK := ranking[ordered[i]]
		rj, jOK := ranking[ordered[j]]
		if iOK && jOK && ri != rj {
			return ri < rj
		}
		if iOK != jOK {
			return iOK
		}
		return ordered[i] < ordered[j]
	})
	return ordered
}

// toRecordID reads the id out of in-flight form values. An unsaved form has no
// id, which is not an error: compute functions receive 0.
func toRecordID(value interface{}) int64 {
	switch v := value.(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		return int64(v)
	}
	return 0
}

// sameValue reports whether a recomputed value is indistinguishable from what
// the caller already had, so unchanged fields stay out of the response.
// Comparison is on the rendered value: form values arrive from JSON, where an
// integer may be a float64 and the compute function may return an int.
func sameValue(before, after interface{}) bool {
	if before == nil && after == nil {
		return true
	}
	if before == nil || after == nil {
		return false
	}
	return fmt.Sprintf("%v", before) == fmt.Sprintf("%v", after)
}
