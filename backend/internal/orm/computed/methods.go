package computed

import (
	"context"
	"fmt"
	"sync"
)

// ComputeFunc is a function that computes a field value for a record
type ComputeFunc func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error)

// PrepareFunc runs once per Read, before the per-record ComputeFunc for a
// field. It receives every record in the read and may return a derived context
// carrying read-wide data -- a batched relational lookup for example -- so a
// compute whose backing data is naturally list-shaped pays one query for the
// whole read instead of one per record. The ComputeFunc reads that data from
// the context it is handed. A nil context or an error means the per-record
// compute still runs with the caller's context.
type PrepareFunc func(ctx context.Context, records []map[string]interface{}) (context.Context, error)

// InverseFunc handles a direct write to a writable computed field, Odoo's
// `inverse` method. It receives the record id and the explicitly written
// values; returning an error aborts the write. account.move.delivery_date
// declares a no-op inverse, which records that the explicit value is
// authoritative and must survive the next recompute.
type InverseFunc func(ctx context.Context, recordID int64, record map[string]interface{}) error

// MethodRegistry stores compute methods for fields
type MethodRegistry struct {
	methods  map[string]ComputeFunc // "model.field" -> compute function
	prepares map[string]PrepareFunc // "model.field" -> read-wide preparation
	inverses map[string]InverseFunc // "model.field" -> inverse method
	mu       sync.RWMutex
}

var globalMethodRegistry *MethodRegistry
var methodOnce sync.Once

// GetMethodRegistry returns the global method registry
func GetMethodRegistry() *MethodRegistry {
	methodOnce.Do(func() {
		globalMethodRegistry = &MethodRegistry{
			methods:  make(map[string]ComputeFunc),
			prepares: make(map[string]PrepareFunc),
			inverses: make(map[string]InverseFunc),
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

// RegisterInverse registers the inverse method for a writable computed field.
func (mr *MethodRegistry) RegisterInverse(model, field string, fn InverseFunc) {
	mr.mu.Lock()
	defer mr.mu.Unlock()
	key := fmt.Sprintf("%s.%s", model, field)
	mr.inverses[key] = fn
}

// GetInverse retrieves the inverse method for a model field, if any.
func (mr *MethodRegistry) GetInverse(model, field string) (InverseFunc, bool) {
	mr.mu.RLock()
	defer mr.mu.RUnlock()
	key := fmt.Sprintf("%s.%s", model, field)
	fn, ok := mr.inverses[key]
	return fn, ok
}

// RegisterPrepare registers the read-wide preparation for a model field. It is
// separate from Register so a field can keep its per-record ComputeFunc as the
// fallback (onchange, recompute) while a Read batches the shared lookup.
func (mr *MethodRegistry) RegisterPrepare(model, field string, fn PrepareFunc) {
	mr.mu.Lock()
	defer mr.mu.Unlock()
	key := fmt.Sprintf("%s.%s", model, field)
	mr.prepares[key] = fn
}

// GetPrepare retrieves the preparation function for a model field, if any.
func (mr *MethodRegistry) GetPrepare(model, field string) (PrepareFunc, bool) {
	mr.mu.RLock()
	defer mr.mu.RUnlock()
	key := fmt.Sprintf("%s.%s", model, field)
	fn, ok := mr.prepares[key]
	return fn, ok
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
