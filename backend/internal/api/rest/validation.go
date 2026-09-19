package rest

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/buya-v/godo/internal/orm/registry"
)

// convertBooleanFields converts integer 0/1 to boolean false/true for boolean fields
func convertBooleanFields(model *registry.Model, values map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{})

	for fieldName, value := range values {
		field, exists := model.Fields()[fieldName]
		if exists && field.Type() == "boolean" {
			// Convert integer 0/1 to boolean
			switch v := value.(type) {
			case int:
				result[fieldName] = (v != 0)
			case int8:
				result[fieldName] = (v != 0)
			case int16:
				result[fieldName] = (v != 0)
			case int32:
				result[fieldName] = (v != 0)
			case int64:
				result[fieldName] = (v != 0)
			case float32:
				result[fieldName] = (v != 0)
			case float64:
				result[fieldName] = (v != 0)
			case bool:
				result[fieldName] = v
			default:
				result[fieldName] = value
			}
		} else {
			result[fieldName] = value
		}
	}

	return result
}

// ValidateRecord validates a record against model fields
func ValidateRecord(model *registry.Model, values map[string]interface{}) error {
	for fieldName, value := range values {
		field, exists := model.Fields()[fieldName]
		if !exists {
			// Allow unknown fields for now (flexibility)
			continue
		}

		// Check required fields
		if field.Required() && (value == nil || value == "") {
			return fmt.Errorf("field %s is required", fieldName)
		}

		// Check readonly fields (should be handled at write time)
		if field.Readonly() {
			// Skip validation for readonly fields
			continue
		}

		// Type validation
		if err := validateFieldType(field, value); err != nil {
			return fmt.Errorf("field %s: %w", fieldName, err)
		}
	}

	return nil
}

// validateFieldType validates a field value against its type
func validateFieldType(field *registry.Field, value interface{}) error {
	if value == nil {
		return nil // Null values are handled by Required check
	}

	// Empty strings should be treated as nil for type validation
	// (required check is done separately)
	if str, ok := value.(string); ok && str == "" {
		return nil // Empty strings are handled by Required check
	}

	switch field.Type() {
	case "integer":
		switch v := value.(type) {
		case int, int32, int64:
			return nil
		case float64:
			// JSON numbers come as float64
			if v == float64(int64(v)) {
				return nil
			}
			return fmt.Errorf("expected integer, got float")
		case string:
			if _, err := strconv.Atoi(v); err != nil {
				return fmt.Errorf("cannot convert string to integer: %s", v)
			}
			return nil
		default:
			return fmt.Errorf("expected integer, got %T", value)
		}

	case "float", "monetary":
		switch value.(type) {
		case float32, float64, int, int32, int64:
			return nil
		case string:
			if _, err := strconv.ParseFloat(value.(string), 64); err != nil {
				return fmt.Errorf("cannot convert string to float: %s", value)
			}
			return nil
		default:
			return fmt.Errorf("expected number, got %T", value)
		}

	case "boolean":
		switch value.(type) {
		case bool:
			return nil
		case string:
			val := strings.ToLower(value.(string))
			if val == "true" || val == "false" || val == "1" || val == "0" {
				return nil
			}
			return fmt.Errorf("cannot convert string to boolean: %s", value)
		default:
			return fmt.Errorf("expected boolean, got %T", value)
		}

	case "char", "text", "html":
		if reflect.TypeOf(value).Kind() == reflect.String {
			return nil
		}
		return fmt.Errorf("expected string, got %T", value)

	case "date", "datetime":
		if reflect.TypeOf(value).Kind() == reflect.String {
			return nil // Date parsing happens at database level
		}
		return fmt.Errorf("expected string (date), got %T", value)

	case "many2one":
		// A many2one holds one record id.
		return validateRelationalID(value)

	case "one2many", "many2many":
		// x2many fields carry Odoo command lists ([[4, id]], [[6, 0, [ids]]],
		// or a flat id list) in create/write payloads, exactly the shape an
		// action context seeds default_pick_ids with and the REST client
		// forwards. The ORM writes these through HandleOne2manyFields /
		// HandleMany2manyFields, which parse the commands, so the container is
		// accepted here; a bare record id stays accepted for callers still
		// sending the legacy single-id form.
		if isX2ManyValue(value) {
			return nil
		}
		return validateRelationalID(value)

	default:
		// Unknown type - allow it
		return nil
	}
}

// validateRelationalID checks the scalar record-id shapes a relational field
// can carry over JSON.
func validateRelationalID(value interface{}) error {
	switch v := value.(type) {
	case int, int32, int64:
		return nil
	case float64:
		if v == float64(int64(v)) {
			return nil
		}
		return fmt.Errorf("expected integer ID, got float")
	case string:
		if _, err := strconv.Atoi(v); err != nil {
			return fmt.Errorf("cannot convert string to integer ID: %s", v)
		}
		return nil
	default:
		return fmt.Errorf("expected integer ID, got %T", value)
	}
}

// isX2ManyValue reports whether value is the list container used for
// one2many/many2many writes. The ORM's command parsers validate the individual
// commands, so this only gates the container type; a non-command list is
// rejected later by those parsers.
func isX2ManyValue(value interface{}) bool {
	if value == nil {
		return false
	}
	switch reflect.ValueOf(value).Kind() {
	case reflect.Slice, reflect.Array:
		return true
	default:
		return false
	}
}
