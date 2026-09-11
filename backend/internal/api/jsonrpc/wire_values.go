package jsonrpc

import (
	"context"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
)

// The pinned Odoo 18 reference answers a JSON-RPC read of a many2one field with
// the (id, display_name) pair and of a null field with False -- an empty char,
// many2one, date, datetime or selection field reads False, a numeric field
// reads 0 and an x2many field reads []. godo scans such columns into a bare id
// and a nil, and its REST API and React client depend on those Go-native forms,
// so the reference shape is synthesized here, in the JSON-RPC layer only,
// next to date_format.go.
//
// Label resolution is batched by relation: all ids seen for one relation across
// every returned record (including nested one2many children) are read in one
// query, never one query per row. The label is the relation's display_name when
// the computed field yields one, else its name, mirroring the reference's
// _rec_name and the read_group labelling path in operations.

// formatRelationalFields rewrites many2one values into (id, display_name) pairs
// and null values into the reference's empty form for every record. It resolves
// labels with one batched read per relation and recurses into one2many children
// so nested many2one fields are converted too.
func formatRelationalFields(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, model *registry.Model, records []map[string]interface{}) error {
	if model == nil || len(records) == 0 {
		return nil
	}

	idsByRelation := map[string][]int64{}
	for _, record := range records {
		collectRelationalIDs(reg, model, record, idsByRelation)
	}

	labelsByRelation := make(map[string]map[int64]string, len(idsByRelation))
	for relation, ids := range idsByRelation {
		labels, err := relationLabels(ctx, dbPool, reg, relation, ids)
		if err != nil {
			return err
		}
		labelsByRelation[relation] = labels
	}

	for _, record := range records {
		applyRelationalFields(reg, model, record, labelsByRelation)
	}
	return nil
}

// collectRelationalIDs walks a record and its one2many children, recording the
// id of every many2one value under its relation name. Values already in pair
// form are skipped so a second pass is a no-op.
func collectRelationalIDs(reg *registry.Registry, model *registry.Model, record map[string]interface{}, idsByRelation map[string][]int64) {
	fields := model.Fields()
	for name, value := range record {
		field, ok := fields[name]
		if !ok {
			continue
		}
		switch field.Type() {
		case "many2one":
			relation := field.Relation()
			if relation == "" {
				continue
			}
			if _, alreadyPair := value.([]interface{}); alreadyPair {
				continue
			}
			if id, ok := many2oneID(value); ok {
				idsByRelation[relation] = append(idsByRelation[relation], id)
			}
		case "one2many":
			children, ok := value.([]map[string]interface{})
			if !ok {
				continue
			}
			child, found := reg.Get(field.Relation())
			if !found {
				continue
			}
			for _, childRecord := range children {
				collectRelationalIDs(reg, child, childRecord, idsByRelation)
			}
		}
	}
}

// relationLabels reads every requested id of one relation in a single query and
// returns id -> label. A label is the computed display_name when non-empty,
// else name; an id the read does not return (a model with no table, a record
// hidden by a record rule) keeps an empty label so the pair shape still holds.
func relationLabels(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, relation string, ids []int64) (map[int64]string, error) {
	labels := map[int64]string{}
	modelDef, ok := reg.Get(relation)
	if !ok || modelDef.Table() == "" || len(ids) == 0 {
		return labels, nil
	}
	// The reference labels a many2one with its target's display_name read as
	// superuser (fields.Many2one.convert_to_read uses value.sudo()), so a
	// target the caller may not read still shows its name.
	related, err := operations.Read(security.WithSuperuser(ctx, true), dbPool, reg, relation, modelDef.Table(), uniqueIDs(ids), []string{"display_name", "name"})
	if err != nil {
		return nil, fmt.Errorf("failed to resolve %s display names: %w", relation, err)
	}
	for _, rec := range related {
		id, ok := many2oneID(rec["id"])
		if !ok {
			continue
		}
		if label, _ := rec["display_name"].(string); label != "" {
			labels[id] = label
		} else if label, _ := rec["name"].(string); label != "" {
			labels[id] = label
		}
	}
	return labels, nil
}

// applyRelationalFields rewrites the many2one and null values of a record and
// recurses into one2many children.
func applyRelationalFields(reg *registry.Registry, model *registry.Model, record map[string]interface{}, labelsByRelation map[string]map[int64]string) {
	fields := model.Fields()
	for name, value := range record {
		field, ok := fields[name]
		if !ok {
			continue
		}
		switch field.Type() {
		case "many2one":
			if id, ok := many2oneID(value); ok {
				if field.Relation() != "" {
					record[name] = []interface{}{id, labelsByRelation[field.Relation()][id]}
				}
				continue
			}
			if value == nil {
				record[name] = false
			}
		case "one2many":
			children, ok := value.([]map[string]interface{})
			if !ok {
				continue
			}
			child, found := reg.Get(field.Relation())
			if !found {
				continue
			}
			for _, childRecord := range children {
				applyRelationalFields(reg, child, childRecord, labelsByRelation)
			}
		default:
			if value == nil {
				record[name] = emptyWireValue(field.Type())
			}
		}
	}
}

// emptyWireValue returns the reference's JSON-RPC form for a null value of the
// given field type: an x2many field reads [], a numeric field reads 0, and every
// other field reads False.
func emptyWireValue(fieldType string) interface{} {
	switch fieldType {
	case "one2many", "many2many":
		return []interface{}{}
	case "integer", "float", "monetary":
		return 0
	default:
		return false
	}
}

// many2oneID reads a scanned integer id. A nil (empty relation) or an
// already-paired value has no bare id, so it reports false.
func many2oneID(value interface{}) (int64, bool) {
	switch v := value.(type) {
	case int64:
		return v, true
	case int32:
		return int64(v), true
	case int:
		return int64(v), true
	case float64:
		return int64(v), true
	}
	return 0, false
}

// uniqueIDs preserves order while dropping ids that appeared in more than one
// record, so the batched label read binds each id once.
func uniqueIDs(ids []int64) []int64 {
	seen := make(map[int64]bool, len(ids))
	unique := make([]int64, 0, len(ids))
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		unique = append(unique, id)
	}
	return unique
}

// normalizeMany2oneWriteValues accepts the reference's (id, name) pair on
// create/write and unwraps it to the bare id godo stores. Any other shape --
// a bare id, false, or nil -- is left alone.
func normalizeMany2oneWriteValues(model *registry.Model, values map[string]interface{}) {
	if model == nil || values == nil {
		return
	}
	fields := model.Fields()
	for name, value := range values {
		field, ok := fields[name]
		if !ok || field.Type() != "many2one" {
			continue
		}
		pair, ok := value.([]interface{})
		if !ok || len(pair) == 0 {
			continue
		}
		if id, ok := many2oneID(pair[0]); ok {
			values[name] = id
		}
	}
}
