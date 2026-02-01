package registry

import (
	"context"
	"fmt"
	"sync"
)

// ModelMethod is a function that can be called on a model
// ids: the IDs of the records to call the method on (equivalent to 'self' in Odoo)
// args: positional arguments
// kwargs: keyword arguments
type ModelMethod func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error)

// MethodRegistry stores methods for models
type MethodRegistry struct {
	methods map[string]ModelMethod // "model.method" -> function
	mu      sync.RWMutex
}

var globalMethodRegistry *MethodRegistry
var methodOnce sync.Once

// GetMethodRegistry returns the global method registry for model methods
func GetMethodRegistry() *MethodRegistry {
	methodOnce.Do(func() {
		globalMethodRegistry = &MethodRegistry{
			methods: make(map[string]ModelMethod),
		}
	})
	return globalMethodRegistry
}

// Register registers a method for a model
func (mr *MethodRegistry) Register(model, method string, fn ModelMethod) {
	mr.mu.Lock()
	defer mr.mu.Unlock()
	key := fmt.Sprintf("%s.%s", model, method)
	mr.methods[key] = fn
}

// Get retrieves a method for a model
func (mr *MethodRegistry) Get(model, method string) (ModelMethod, bool) {
	mr.mu.RLock()
	defer mr.mu.RUnlock()
	key := fmt.Sprintf("%s.%s", model, method)
	fn, ok := mr.methods[key]
	return fn, ok
}

// Has checks if a method exists
func (mr *MethodRegistry) Has(model, method string) bool {
	mr.mu.RLock()
	defer mr.mu.RUnlock()
	key := fmt.Sprintf("%s.%s", model, method)
	_, ok := mr.methods[key]
	return ok
}
