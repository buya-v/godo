package computed

import (
	"fmt"

	"github.com/buya-v/godo/internal/orm/registry"
)

// RegisterComputedField registers a computed field and its dependencies
func RegisterComputedField(model *registry.Model, fieldName string, computeMethod string, depends []string, computeFunc ComputeFunc) error {
	// Ensure field exists on model
	if _, ok := model.Fields()[fieldName]; !ok {
		return fmt.Errorf("field %s not found in model %s", fieldName, model.Name())
	}

	// Register compute method
	methodRegistry := GetMethodRegistry()
	methodRegistry.Register(model.Name(), fieldName, computeFunc)

	// Register dependencies in graph
	// Use model.field format for consistency with method registry
	graph := GetGraph()
	fullFieldName := fmt.Sprintf("%s.%s", model.Name(), fieldName)
	graph.AddDependency(fullFieldName, depends)

	return nil
}

// RegisterPrepare attaches a read-wide preparation function to a computed
// field. Read runs it once for all records and hands the context it returns to
// the field's per-record compute function, letting a compute batch the query
// its values come from.
func RegisterPrepare(model *registry.Model, fieldName string, fn PrepareFunc) {
	GetMethodRegistry().RegisterPrepare(model.Name(), fieldName, fn)
}

// RegisterInverseField registers the inverse method for a writable computed
// field. The field must already declare its inverse name with SetInverse; the
// write path only calls a registered inverse when the field declares one.
func RegisterInverseField(model *registry.Model, fieldName string, fn InverseFunc) error {
	if _, ok := model.Fields()[fieldName]; !ok {
		return fmt.Errorf("field %s not found in model %s", fieldName, model.Name())
	}
	GetMethodRegistry().RegisterInverse(model.Name(), fieldName, fn)
	return nil
}

// GetComputedFields returns all computed fields for a model
func GetComputedFields(model *registry.Model) []string {
	var computed []string
	for name, field := range model.Fields() {
		if field.Compute() != "" {
			computed = append(computed, name)
		}
	}
	return computed
}

// IsComputed checks if a field is computed
func IsComputed(model *registry.Model, fieldName string) bool {
	field, ok := model.Fields()[fieldName]
	if !ok {
		return false
	}
	return field.Compute() != ""
}

// IsStoredComputed checks if a computed field is stored
func IsStoredComputed(model *registry.Model, fieldName string) bool {
	field, ok := model.Fields()[fieldName]
	if !ok {
		return false
	}
	return field.Compute() != "" && field.Store()
}
