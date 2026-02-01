package operations

import (
	"context"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
)

// ErrModelNotFound is returned when a model is not found in registry
type ErrModelNotFound struct {
	Model string
}

func (e ErrModelNotFound) Error() string {
	return fmt.Sprintf("model %s not found", e.Model)
}

// ErrMethodNotFound is returned when a method is not found on a model
type ErrMethodNotFound struct {
	Model  string
	Method string
}

func (e ErrMethodNotFound) Error() string {
	return fmt.Sprintf("method %s not found on model %s", e.Method, e.Model)
}

// Call calls a model method
func Call(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, model string, method string, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
	// Check if model exists
	if !reg.Exists(model) {
		return nil, ErrModelNotFound{Model: model}
	}

	// Get method from registry
	methodRegistry := registry.GetMethodRegistry()
	fn, ok := methodRegistry.Get(model, method)
	if !ok {
		return nil, ErrMethodNotFound{Model: model, Method: method}
	}

	// TODO: Add security checks here (check if user has permission to call this method)
	// For now, we assume if they have write permission on the model, they can call methods
	// but Odoo has more granular control.

	// Execute method
	return fn(ctx, ids, args, kwargs)
}
