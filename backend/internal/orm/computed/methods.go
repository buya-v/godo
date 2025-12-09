package computed

import (
	"context"
	"fmt"
	"sync"
)

// ComputeFunc is a function that computes a field value for a record
type ComputeFunc func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error)

// MethodRegistry stores compute methods for fields
type MethodRegistry struct {
	methods map[string]ComputeFunc // "model.field" -> compute function
	mu      sync.RWMutex
}

var globalMethodRegistry *MethodRegistry
var methodOnce sync.Once

// GetMethodRegistry returns the global method registry
func GetMethodRegistry() *MethodRegistry {
	methodOnce.Do(func() {
		globalMethodRegistry = &MethodRegistry{
			methods: make(map[string]ComputeFunc),
		}
	})
	return globalMethodRegistry
}

// Register registers a compute method for a model field
func (mr *MethodRegistry) Register(model, field string, fn ComputeFunc) {
	mr.mu.Lock()
	defer mr.mu.Unlock()
	key := fmt.Sprintf("%s.%s", model, field)
	mr.methods[key] = fn
}

// Get retrieves a compute method for a model field
func (mr *MethodRegistry) Get(model, field string) (ComputeFunc, bool) {
	mr.mu.RLock()
	defer mr.mu.RUnlock()
	key := fmt.Sprintf("%s.%s", model, field)
	fn, ok := mr.methods[key]
	return fn, ok
}

// Has checks if a compute method exists
func (mr *MethodRegistry) Has(model, field string) bool {
	mr.mu.RLock()
	defer mr.mu.RUnlock()
	key := fmt.Sprintf("%s.%s", model, field)
	_, ok := mr.methods[key]
	return ok
}

