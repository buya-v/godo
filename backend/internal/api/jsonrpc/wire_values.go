package jsonrpc

import (
	"context"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
	"github.com/rs/zerolog/log"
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
	// target the caller may not read still shows its name -- including a target
	// in another company, which the environment's company scope would otherwise
	// filter out of this read.
	readCtx := security.WithSuperuser(ctx, true)
	if envObj, ok := env.FromContext(readCtx); ok && envObj != nil {
		readCtx = env.WithEnv(readCtx, envObj.WithUnscopedRead())
	}
	related, err := operations.Read(readCtx, dbPool, reg, relation, modelDef.Table(), uniqueIDs(ids), operations.LabelReadFields(modelDef))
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
				record[name] = emptyWireValueFor(model, name, field.Type())
			}
		}
	}
}

// emptyWireValueFor returns the reference's JSON-RPC form for a null field. It
// normally defers to emptyWireValue, but a few reference fields are NOT NULL
// with a non-False default and so never read as False: Odoo declares
// ir.actions.act_window.context required with default "{}" (addons/base/models/
// ir_actions.py), so an action stored without a context reads back "{}", while
// godo's nullable column scans NULL. The override stays in this JSON-RPC layer,
// like the rest of the wire normalization; the REST API and React client keep
// the Go-native null.
func emptyWireValueFor(model *registry.Model, fieldName, fieldType string) interface{} {
	if model != nil && model.Name() == "ir.actions.act_window" && fieldName == "context" && fieldType == "text" {
		return "{}"
	}
	return emptyWireValue(fieldType)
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

// formatOnchangeValues renders an onchange result in the pinned reference's
// value shape. It deliberately does NOT use formatRelationalFields: Odoo 18
// answers a set many2one as a bare id over onchange, not the read-side
// [id, display_name] pair, and answers an empty field as False/0/[] rather than
// JSON null. The one exception is a many2one whose fields_spec entry carries a
// "fields" sub-spec, e.g. {"company_id": {"fields": {"display_name": {}}}},
// which the reference answers as {"id": ..., <subfields>}; a plain {} spec
// stays a bare id.
func formatOnchangeValues(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, model *registry.Model, values, spec map[string]interface{}) {
	if model == nil || values == nil {
		return
	}
	formatOnchangeWireFields(reg, model, values)
	fields := model.Fields()
	for name, value := range values {
		field, ok := fields[name]
		if !ok {
			continue
		}
		switch field.Type() {
		case "many2one":
			id, isID := many2oneID(value)
			if !isID {
				if value == nil {
					values[name] = false
				}
				continue
			}
			if subfields, wantsObject := onchangeMany2oneSubfields(spec, name); wantsObject {
				values[name] = onchangeMany2oneObject(ctx, dbPool, reg, field.Relation(), id, subfields)
			}
		case "one2many", "many2many":
			if value == nil {
				values[name] = []interface{}{}
			}
		default:
			if value == nil {
				values[name] = emptyWireValue(field.Type())
			}
		}
	}
}

// onchangeMany2oneSubfields reports whether a many2one's fields_spec entry asks
// for subfields. The reference switches to an object answer whenever the entry
// carries a "fields" key, even an empty one.
func onchangeMany2oneSubfields(spec map[string]interface{}, name string) (map[string]interface{}, bool) {
	if spec == nil {
		return nil, false
	}
	entry, ok := spec[name].(map[string]interface{})
	if !ok {
		return nil, false
	}
	subfields, ok := entry["fields"].(map[string]interface{})
	return subfields, ok
}

// onchangeMany2oneObject builds the {"id": ..., <subfields>} answer the
// reference uses when a many2one's spec asks for subfields.
//
// The subfields are read with the caller's own context: the caller's read ACL
// on the relation, then operations.Read, which applies the record rules, the
// Organisation scope, the parent-document scope and field access. Reading them
// as superuser let onchange on any form return any field of any record (T12).
// When the caller may not read the target -- no ACL, a rule or scope hides it,
// the read fails or returns nothing -- the answer is {id, display_name} only,
// display_name being the same superuser label relationLabels puts in a read's
// (id, display_name) pair, and only when the spec asked for it. A field the
// caller's field access withholds is left out of the answer.
func onchangeMany2oneObject(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, relation string, id int64, subfields map[string]interface{}) map[string]interface{} {
	object := map[string]interface{}{"id": id}
	if len(subfields) == 0 || dbPool == nil || reg == nil {
		return object
	}
	modelDef, ok := reg.Get(relation)
	if !ok || modelDef.Table() == "" {
		return object
	}
	requested := make([]string, 0, len(subfields))
	for name := range subfields {
		requested = append(requested, name)
	}
	wantsLabel := containsString(requested, "display_name")

	row, readable := readMany2oneSubfields(ctx, dbPool, reg, relation, modelDef, id, requested)
	if !readable {
		if wantsLabel {
			if label := onchangeMany2oneLabel(ctx, dbPool, reg, relation, id); label != "" {
				object["display_name"] = label
			}
		}
		return object
	}
	for _, name := range requested {
		if value, present := row[name]; present {
			object[name] = value
		}
	}
	if wantsLabel {
		if label, _ := object["display_name"].(string); label == "" {
			if name, _ := row["name"].(string); name != "" {
				object["display_name"] = name
			} else if label := onchangeMany2oneLabel(ctx, dbPool, reg, relation, id); label != "" {
				object["display_name"] = label
			}
		}
	}
	formatWireRecord(reg, modelDef.Fields(), object)
	return object
}

// readMany2oneSubfields reads the requested fields of one many2one target as
// the caller. readable is false when the caller lacks the relation's read ACL,
// the read is refused (record rule, parent scope) or the record is not
// returned (Organisation scope, missing record); the caller must then answer
// no field values at all.
func readMany2oneSubfields(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, relation string, modelDef *registry.Model, id int64, requested []string) (map[string]interface{}, bool) {
	if err := operations.RequireModelAccess(ctx, relation, security.PermRead); err != nil {
		log.Debug().Err(err).Str("model", relation).Int64("id", id).Msg("onchange many2one subfields withheld: no read access")
		return nil, false
	}
	// display_name is computed from the record's name, and Read only resolves
	// it when name is in the projection; read name too and fall back to it, as
	// the read-side relation labeller does. name is not added to the answer
	// unless the caller asked for it.
	readFields := append([]string{}, requested...)
	if _, hasNameField := modelDef.Fields()["name"]; hasNameField && !containsString(readFields, "name") {
		readFields = append(readFields, "name")
	}
	rows, err := operations.Read(ctx, dbPool, reg, relation, modelDef.Table(), []int64{id}, readFields)
	if err != nil {
		log.Debug().Err(err).Str("model", relation).Int64("id", id).Msg("onchange many2one subfields withheld: read refused")
		return nil, false
	}
	if len(rows) != 1 {
		return nil, false
	}
	return rows[0], true
}

// onchangeMany2oneLabel is the target's display label as relationLabels
// resolves it for a read's (id, display_name) pair: a superuser name lookup
// that returns the label and nothing else. A lookup error yields no label.
func onchangeMany2oneLabel(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, relation string, id int64) string {
	labels, err := relationLabels(ctx, dbPool, reg, relation, []int64{id})
	if err != nil {
		log.Warn().Err(err).Str("model", relation).Int64("id", id).Msg("onchange many2one label lookup failed")
		return ""
	}
	return labels[id]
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

// clearableWriteFieldTypes are the field types Odoo treats as cleared by a False
// write. A boolean field is deliberately absent: there False is a stored value,
// not a clear, and turning it into NULL would lose it.
var clearableWriteFieldTypes = map[string]bool{
	"char":      true,
	"text":      true,
	"html":      true,
	"selection": true,
	"date":      true,
	"datetime":  true,
	"many2one":  true,
}

// numericWriteFieldTypes are the field types Odoo coerces a False write to 0
// rather than clearing to NULL. A boolean field is deliberately absent: there
// False is a stored value, not a clear.
var numericWriteFieldTypes = map[string]bool{
	"integer":  true,
	"float":    true,
	"monetary": true,
}

// normalizeEmptyWriteValues matches the reference's handling of a False write --
// and a JSON null, which arrives as a nil interface. For char/text/html/
// selection/date/datetime/many2one the reference empties the column, so both
// markers become SQL NULL. For integer/float/monetary it converts False to 0 and
// reads it back as 0 (Odoo's field converters turn False into 0), so False
// becomes a numeric zero there, not NULL. The reference answers write
// {"email": False} by emptying the column and reads it back as False; godo bound
// the bool straight to a varchar/date/bigint parameter and failed with "unable
// to encode false into text format for varchar" (or "into binary format for
// int4" for a numeric column). nil is already the SQL NULL godo stores, so only
// false is rewritten.
func normalizeEmptyWriteValues(model *registry.Model, values map[string]interface{}) {
	if model == nil || values == nil {
		return
	}
	fields := model.Fields()
	for name, value := range values {
		field, ok := fields[name]
		if !ok {
			continue
		}
		if numericWriteFieldTypes[field.Type()] {
			// A JSON null is left alone: the reference rejects null on these
			// fields, and godo's existing NULL storage is a separate divergence.
			if isFalseWrite(value) {
				values[name] = numericZero(field.Type())
			}
			continue
		}
		if !clearableWriteFieldTypes[field.Type()] {
			continue
		}
		if clearedWriteValue(value) {
			values[name] = nil
		}
	}
}

// numericZero is the Go value godo binds for the reference's coerced False on a
// numeric field: an integer column takes an int64, a float/monetary column a
// float64.
func numericZero(fieldType string) interface{} {
	if fieldType == "integer" {
		return int64(0)
	}
	return float64(0)
}

// clearedWriteValue reports whether a write value is the reference's clear
// marker for a clearable type: False, or JSON null already decoded to nil.
func clearedWriteValue(value interface{}) bool {
	if value == nil {
		return true
	}
	return isFalseWrite(value)
}

// isFalseWrite reports whether value is the reference's False marker (a Go bool
// false).
func isFalseWrite(value interface{}) bool {
	falseValue, ok := value.(bool)
	return ok && !falseValue
}
