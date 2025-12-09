package computed

import (
	"fmt"

	"github.com/odoo-core/platform/internal/orm/registry"
)

// RegisterComputedField registers a computed field and its dependencies
func RegisterComputedField(model *registry.Model, fieldName string, computeMethod string, depends []string, computeFunc ComputeFunc) error {
	// Get field from model
	field, ok := model.Fields[fieldName]
	if !ok {
		return fmt.Errorf("field %s not found in model %s", fieldName, model.Name)
	}

	// Update field metadata
	field.Compute = computeMethod
	field.Depends = depends

	// Register compute method
	methodRegistry := GetMethodRegistry()
	methodRegistry.Register(model.Name, fieldName, computeFunc)

	// Register dependencies in graph
	// Use model.field format for consistency with method registry
	graph := GetGraph()
	fullFieldName := fmt.Sprintf("%s.%s", model.Name, fieldName)
	graph.AddDependency(fullFieldName, depends)

	return nil
}

// GetComputedFields returns all computed fields for a model
func GetComputedFields(model *registry.Model) []string {
	var computed []string
	for name, field := range model.Fields {
		if field.Compute != "" {
			computed = append(computed, name)
		}
	}
	return computed
}

// IsComputed checks if a field is computed
func IsComputed(model *registry.Model, fieldName string) bool {
	field, ok := model.Fields[fieldName]
	if !ok {
		return false
	}
	return field.Compute != ""
}

// IsStoredComputed checks if a computed field is stored
func IsStoredComputed(model *registry.Model, fieldName string) bool {
	field, ok := model.Fields[fieldName]
	if !ok {
		return false
	}
	return field.Compute != "" && field.Store
}

