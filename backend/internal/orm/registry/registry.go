package registry

import (
	"fmt"
	"sync"
)

// Registry holds all registered models
type Registry struct {
	models map[string]*Model
	mu     sync.RWMutex
}

// Model represents a model definition
type Model struct {
	Name        string
	Table       string
	Fields      map[string]*Field
	Description string
	State       string
}

// Field represents a field definition
type Field struct {
	Name        string
	Type        string
	Description string
	Required    bool
	Readonly    bool
	Store       bool
	Relation    string
	Index       string
	Help        string
	Compute     string   // Compute method name
	Depends     []string // Dependencies for computed fields
}

var globalRegistry *Registry
var once sync.Once

// GetRegistry returns the global model registry
func GetRegistry() *Registry {
	once.Do(func() {
		globalRegistry = &Registry{
			models: make(map[string]*Model),
		}
	})
	return globalRegistry
}

// Register registers a model in the registry
func (r *Registry) Register(model *Model) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if model.Name == "" {
		return fmt.Errorf("model name cannot be empty")
	}

	if _, exists := r.models[model.Name]; exists {
		return fmt.Errorf("model %s already registered", model.Name)
	}

	r.models[model.Name] = model
	return nil
}

// Get retrieves a model by name
func (r *Registry) Get(name string) (*Model, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	model, exists := r.models[name]
	if !exists {
		return nil, fmt.Errorf("model %s not found", name)
	}

	return model, nil
}

// MustGet retrieves a model by name, panics if not found
func (r *Registry) MustGet(name string) *Model {
	model, err := r.Get(name)
	if err != nil {
		panic(err)
	}
	return model
}

// Exists checks if a model exists
func (r *Registry) Exists(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	_, exists := r.models[name]
	return exists
}

// List returns all registered model names
func (r *Registry) List() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	names := make([]string, 0, len(r.models))
	for name := range r.models {
		names = append(names, name)
	}
	return names
}

// Count returns the number of registered models
func (r *Registry) Count() int {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return len(r.models)
}

// Clear clears all registered models (mainly for testing)
func (r *Registry) Clear() {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.models = make(map[string]*Model)
}

