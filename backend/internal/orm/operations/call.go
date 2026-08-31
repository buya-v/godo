package operations

import (
	"context"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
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

	// Add security checks
	securityService, hasSecurity := security.FromContext(ctx)
	if hasSecurity && !security.IsSuperuser(ctx) {
		userID, _ := security.GetUserID(ctx)
		// For method calls, we generally require Write permission on the model
		// as most methods mutate state. In a fully granular system, each method
		// might have its own permission definition.
		hasAccess, err := securityService.CheckAccess(ctx, model, security.PermWrite, userID)
		if err != nil {
			return nil, err
		}
		if !hasAccess {
			return nil, fmt.Errorf("access denied: user does not have permission to execute methods on model %s", model)
		}
	}

	// Execute method
	return fn(ctx, ids, args, kwargs)
}
