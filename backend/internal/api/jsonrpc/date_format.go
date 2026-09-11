package jsonrpc

import (
	"time"

	"github.com/buya-v/godo/internal/orm/registry"
)

// The pinned Odoo 18 reference answers JSON-RPC reads with a bare calendar day
// for a date field ("2026-10-11") and a zone-less, second-precision UTC
// timestamp for a datetime field ("2026-09-10 13:26:02"). godo stores both as
// PostgreSQL date/timestamp columns, which the driver scans into time.Time and
// encoding/json renders as RFC 3339 ("2026-10-11T00:00:00Z"), a form the
// reference never emits. The REST API and the React client parse those ISO
// strings, so the reference wire form is applied here, in the JSON-RPC layer
// only, from the registry's field type.
const (
	odooDateLayout     = "2006-01-02"
	odooDatetimeLayout = "2006-01-02 15:04:05"
)

// formatWireValue renders one scanned date/datetime value in the reference's
// wire form. It reports false for any other field type or value shape, so
// callers leave those untouched. Strings are accepted too because a non-stored
// computed date field may already carry one.
func formatWireValue(fieldType string, value interface{}) (string, bool) {
	var parsed time.Time
	switch typed := value.(type) {
	case time.Time:
		parsed = typed
	case *time.Time:
		if typed == nil {
			return "", false
		}
		parsed = *typed
	case string:
		converted, ok := parseWireString(fieldType, typed)
		if !ok {
			return "", false
		}
		parsed = converted
	default:
		return "", false
	}
	switch fieldType {
	case "date":
		return parsed.UTC().Format(odooDateLayout), true
	case "datetime":
		return parsed.UTC().Format(odooDatetimeLayout), true
	}
	return "", false
}

// parseWireString parses either wire form a client may send for a date or
// datetime field: the reference's zone-less form, or the RFC 3339 form godo
// itself previously emitted.
func parseWireString(fieldType, value string) (time.Time, bool) {
	layouts := []string{time.RFC3339Nano}
	switch fieldType {
	case "date":
		layouts = append(layouts, odooDateLayout)
	case "datetime":
		layouts = append(layouts, odooDatetimeLayout)
	}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

// formatWireFields rewrites every registered date/datetime field of records to
// the reference wire form. One2many children, when present, use the relation's
// own field registry so a date requested inside a relation is formatted too.
func formatWireFields(reg *registry.Registry, model *registry.Model, records []map[string]interface{}) {
	if model == nil {
		return
	}
	fields := model.Fields()
	for _, record := range records {
		formatWireRecord(reg, fields, record)
	}
}

// auditDatetimeFields are on every model in the reference, but godo models do
// not all register them, so their type cannot come from the registry.
var auditDatetimeFields = map[string]bool{"create_date": true, "write_date": true}

func formatWireRecord(reg *registry.Registry, fields map[string]*registry.Field, record map[string]interface{}) {
	for name, value := range record {
		field, ok := fields[name]
		if !ok {
			if auditDatetimeFields[name] {
				if formatted, ok := formatWireValue("datetime", value); ok {
					record[name] = formatted
				}
			}
			continue
		}
		if formatted, ok := formatWireValue(field.Type(), value); ok {
			record[name] = formatted
			continue
		}
		children, ok := value.([]map[string]interface{})
		if !ok || reg == nil || field.Relation() == "" {
			continue
		}
		child, found := reg.Get(field.Relation())
		if !found {
			continue
		}
		for _, childRecord := range children {
			formatWireRecord(reg, child.Fields(), childRecord)
		}
	}
}

// formatReadGroupWireFields formats a read_group result. A date/datetime group
// key appears both as the row key and inside the row's "__domain" predicate, so
// both are rewritten to keep the envelope self-consistent.
func formatReadGroupWireFields(reg *registry.Registry, model *registry.Model, rows []map[string]interface{}) {
	if model == nil {
		return
	}
	fields := model.Fields()
	for _, row := range rows {
		formatWireRecord(reg, fields, row)
		formatDomainWireFields(fields, row["__domain"])
	}
}

func formatDomainWireFields(fields map[string]*registry.Field, raw interface{}) {
	domain, ok := raw.([]interface{})
	if !ok {
		return
	}
	for _, term := range domain {
		leaf, ok := term.([]interface{})
		if !ok || len(leaf) < 3 {
			continue
		}
		name, ok := leaf[0].(string)
		if !ok {
			continue
		}
		field, ok := fields[name]
		if !ok {
			continue
		}
		if formatted, ok := formatWireValue(field.Type(), leaf[2]); ok {
			leaf[2] = formatted
		}
	}
}

// formatOnchangeWireFields applies the read-side date normalization to onchange
// values, whose keys are the fields the form may render. It deliberately does
// NOT run formatRelationalFields: the pinned Odoo 18 reference does not answer
// onchange many2one values in the read wire form. Measured against the reference
// (2026-09-11):
//
//	res.users onchange([], {}, [], {"company_id": {}})
//	  -> {"value": {"company_id": 1}}          (bare id, not [1, "..."] )
//	res.partner onchange([], {}, [], {"name": {}, "country_id": {}})
//	  -> {"value": {"name": false, "country_id": false}}   (empty m2o is false)
//
// So a bare id is already the reference shape; formatRelationalFields would
// rewrite it into an [id, display_name] pair and diverge. Empty/nil scalar and
// relational values should still become the reference's empty form (false / 0 /
// []), not JSON null. (A separate, still-open WEB-002 gap is first_call:
// the reference fills every missing fields_spec field with its default, where
// godo answers {} for the company_id fixture above.)
func formatOnchangeWireFields(reg *registry.Registry, model *registry.Model, values map[string]interface{}) {
	if model == nil || values == nil {
		return
	}
	formatWireRecord(reg, model.Fields(), values)
}

// normalizeWireWriteValues accepts the reference's zone-less wire forms on
// input, so a client can write back exactly what it read. Values already typed
// (time.Time from an internal caller) or in another shape are left alone.
func normalizeWireWriteValues(model *registry.Model, values map[string]interface{}) {
	if model == nil || values == nil {
		return
	}
	fields := model.Fields()
	for name, value := range values {
		field, ok := fields[name]
		if !ok {
			continue
		}
		text, ok := value.(string)
		if !ok {
			continue
		}
		if parsed, ok := parseWireString(field.Type(), text); ok {
			values[name] = parsed
		}
	}
}
