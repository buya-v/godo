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
	name        string
	table       string
	fields      map[string]*Field
	description string
	state       string
	transient   bool // Transient models are temporary (wizards, etc.)
}

// Field represents a field definition
type Field struct {
	name        string
	typ         string
	description string
	required    bool
	readonly    bool
	store       bool
	relation    string
	index       string
	help        string
	compute     string
	depends     []string
	translate   bool
}

// NewModel creates a new Model instance.
// This is the public constructor for creating model definitions.
func NewModel(name, table, description, state string, fields map[string]*Field) *Model {
	return &Model{
		name:        name,
		table:       table,
		fields:      fields,
		description: description,
		state:       state,
	}
}

// NewField creates a new Field instance.
// This is the public constructor for creating field definitions.
func NewField(name, typ, description string, required, readonly, store bool, relation, index, help, compute string, depends []string) *Field {
	return &Field{
		name:        name,
		typ:         typ,
		description: description,
		required:    required,
		readonly:    readonly,
		store:       store,
		relation:    relation,
		index:       index,
		help:        help,
		compute:     compute,
		depends:     depends,
		translate:   false,
	}
}

// Getter methods for Model
func (m *Model) Name() string { return m.name }
func (m *Model) Table() string { return m.table }
func (m *Model) Fields() map[string]*Field { return m.fields }
func (m *Model) Description() string { return m.description }
func (m *Model) State() string { return m.state }
func (m *Model) Transient() bool { return m.transient }

// SetTransient marks the model as transient (temporary, for wizards)
func (m *Model) SetTransient() *Model {
	m.transient = true
	return m
}

// NewTransientModel creates a new transient model (for wizards, temporary data)
func NewTransientModel(name, table, description string, fields map[string]*Field) *Model {
	return &Model{
		name:        name,
		table:       table,
		fields:      fields,
		description: description,
		state:       "",
		transient:   true,
	}
}

// Getter methods for Field
func (f *Field) Name() string { return f.name }
func (f *Field) Type() string { return f.typ }
func (f *Field) Description() string { return f.description }
func (f *Field) Required() bool { return f.required }
func (f *Field) Readonly() bool { return f.readonly }
func (f *Field) Store() bool { return f.store }
func (f *Field) Relation() string { return f.relation }
func (f *Field) Index() string { return f.index }
func (f *Field) Help() string { return f.help }
func (f *Field) Compute() string { return f.compute }
func (f *Field) Depends() []string { return f.depends }
func (f *Field) Translate() bool { return f.translate }

// SetTranslate sets the field as translatable
func (f *Field) SetTranslate(translate bool) *Field {
	f.translate = translate
	return f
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

// NewRegistry creates a new isolated registry instance.
// This is primarily used for testing to ensure test isolation.
func NewRegistry() *Registry {
	return &Registry{
		models: make(map[string]*Model),
	}
}

// Register registers a model in the registry
func (r *Registry) Register(model *Model) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if model.name == "" {
		return fmt.Errorf("model name cannot be empty")
	}

	if _, exists := r.models[model.name]; exists {
		return fmt.Errorf("model %s already registered", model.name)
	}

	r.models[model.name] = model
	return nil
}

// Get retrieves a model by name
func (r *Registry) Get(name string) (*Model, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	model, exists := r.models[name]
	return model, exists
}

// MustGet retrieves a model by name, panics if not found
func (r *Registry) MustGet(name string) *Model {
	model, ok := r.Get(name)
	if !ok {
		panic(fmt.Errorf("model %s not found", name))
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

