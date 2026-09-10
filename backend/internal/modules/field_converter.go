package modules

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/buya-v/godo/internal/orm/registry"
)

// FieldConverter converts and validates field values based on model field definitions
type FieldConverter struct {
	registry *registry.Registry
}

// NewFieldConverter creates a new field converter
func NewFieldConverter(reg *registry.Registry) *FieldConverter {
	return &FieldConverter{
		registry: reg,
	}
}

// ConvertFieldValue converts a field value to the appropriate type based on field definition
func (fc *FieldConverter) ConvertFieldValue(value interface{}, fieldType string) (interface{}, error) {
	if value == nil {
		return nil, nil
	}

	valueStr := fmt.Sprintf("%v", value)
	valueStr = strings.TrimSpace(valueStr)

	if valueStr == "" {
		return nil, nil
	}

	switch fieldType {
	case "char", "text", "html":
		return valueStr, nil

	case "integer":
		intVal, err := strconv.ParseInt(valueStr, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid integer value: %s", valueStr)
		}
		return intVal, nil

	case "float", "monetary":
		floatVal, err := strconv.ParseFloat(valueStr, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid float value: %s", valueStr)
		}
		return floatVal, nil

	case "boolean":
		if valueStr == "True" || valueStr == "true" || valueStr == "1" || valueStr == "t" {
			return true, nil
		}
		if valueStr == "False" || valueStr == "false" || valueStr == "0" || valueStr == "f" {
			return false, nil
		}
		return nil, fmt.Errorf("invalid boolean value: %s (expected True/false/1/0)", valueStr)

	case "date":
		// Parse date format: YYYY-MM-DD
		dateVal, err := time.Parse("2006-01-02", valueStr)
		if err != nil {
			return nil, fmt.Errorf("invalid date format: %s (expected YYYY-MM-DD)", valueStr)
		}
		return dateVal.Format("2006-01-02"), nil

	case "datetime":
		// Parse datetime formats: YYYY-MM-DD HH:MM:SS or ISO 8601
		formats := []string{
			"2006-01-02 15:04:05",
			"2006-01-02T15:04:05Z",
			"2006-01-02T15:04:05",
			time.RFC3339,
		}
		for _, format := range formats {
			if dateVal, err := time.Parse(format, valueStr); err == nil {
				return dateVal.Format("2006-01-02 15:04:05"), nil
			}
		}
		return nil, fmt.Errorf("invalid datetime format: %s", valueStr)

	case "many2one", "one2many", "many2many":
		// These will be resolved separately via relationship resolution
		return valueStr, nil

	case "selection":
		// Selection values are validated against field options
		return valueStr, nil

	case "binary":
		// Binary data should be base64 encoded
		return valueStr, nil

	case "json":
		// JSON fields are stored as strings (will be validated as JSON later)
		return valueStr, nil

	default:
		// Unknown type, return as string
		return valueStr, nil
	}
}

// ValidateAndConvertFields validates and converts all fields for a record
func (fc *FieldConverter) ValidateAndConvertFields(ctx context.Context, modelName string, fields map[string]interface{}) (map[string]interface{}, error) {
	// Get model from registry
	model, ok := fc.registry.Get(modelName)
	if !ok {
		return nil, fmt.Errorf("model %s not found in registry", modelName)
	}

	convertedFields := make(map[string]interface{})
	modelFields := model.Fields()

	// Validate and convert each field
	for fieldName, value := range fields {
		// Skip system fields that don't need validation
		if fieldName == "id" || fieldName == "create_date" || fieldName == "write_date" {
			convertedFields[fieldName] = value
			continue
		}

		// Get field definition
		field, ok := modelFields[fieldName]
		if !ok {
			// Field not in model definition - might be a computed or related field
			// Allow it but don't validate type
			convertedFields[fieldName] = value
			continue
		}

		// Check if field is required
		if field.Required() && (value == nil || value == "" || value == false) {
			return nil, fmt.Errorf("required field %s is missing or empty", fieldName)
		}

		// Convert value based on field type
		convertedValue, err := fc.ConvertFieldValue(value, field.Type())
		if err != nil {
			return nil, fmt.Errorf("field %s: %w", fieldName, err)
		}

		// Additional validation based on field type
		if err := fc.validateFieldConstraints(fieldName, convertedValue, field); err != nil {
			return nil, err
		}

		convertedFields[fieldName] = convertedValue
	}

	return convertedFields, nil
}

// validateFieldConstraints validates field-specific constraints
func (fc *FieldConverter) validateFieldConstraints(fieldName string, value interface{}, field *registry.Field) error {
	if value == nil {
		return nil // Null values are handled by required check
	}

	// Validate string length for char fields
	if field.Type() == "char" {
		if str, ok := value.(string); ok {
			// Default char field max length is 255 (PostgreSQL VARCHAR default)
			// This could be enhanced to read from field definition
			if len(str) > 255 {
				return fmt.Errorf("field %s exceeds maximum length of 255 characters", fieldName)
			}
		}
	}

	// Validate selection values
	// Note: Selection options would need to be stored in field definition
	// For now, we just accept any string value

	return nil
}
