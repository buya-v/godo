package registry

import (
	"context"
	"fmt"
	"sort"
	"sync"
)

// OnchangeHandler computes transient field updates for an Odoo-style onchange
// call. Handlers receive current values, changed fields, and request context.
type OnchangeHandler func(context.Context, map[string]interface{}, []string, map[string]interface{}) (map[string]interface{}, map[string]interface{}, interface{}, error)

// NameCreateHandler builds the create values for an Odoo-style name_create.
// Odoo's generic name_create writes only the record's display-name field, so
// most models leave this nil; res.partner overrides it to parse
// "Name <email@example.com>" into both name and email.
type NameCreateHandler func(name string) map[string]interface{}

// CopyDataHandler adjusts the values a copy will insert, mirroring an Odoo
// model's copy_data() override. values holds the fields read from the source
// record and defaults holds the caller's overrides; the handler runs before
// the defaults are merged, so it can rename a unique field (res.users.login)
// without overriding an explicit default.
type CopyDataHandler func(values, defaults map[string]interface{})

// Registry holds all registered models
type Registry struct {
	models map[string]*Model
	mu     sync.RWMutex

	// sqlConstraintMessages maps a PostgreSQL constraint name (for example
	// "res_users_login_key") to the user-facing message Odoo's registry stores
	// in _sql_constraints. It mirrors registry._sql_constraints, which the
	// reference consults to translate a unique or check violation it did not
	// catch in Python.
	sqlConstraintMessages map[string]string
}

// Model represents a model definition
type Model struct {
	name        string
	table       string
	fields      map[string]*Field
	description string
	state       string
	transient   bool // Transient models are temporary (wizards, etc.)
	abstract    bool // Abstract models share fields only and have no table.
	onchange    OnchangeHandler
	nameCreate  NameCreateHandler
	copyData    CopyDataHandler

	// inherits records Odoo delegation inheritance (`_inherits`): each entry
	// maps a parent model to the many2one delegate field that links a child
	// record to its parent record.
	inherits map[string]string
	// delegated maps a field name to the parent model whose record stores the
	// field's value when delegation inheritance is used.
	delegated map[string]string
	// bases records Odoo class-inheritance parents (`_inherit` with a distinct
	// `_name`). It is used to reconstruct the model graph and to reject
	// inheritance cycles.
	bases []string
	// nameSearchFields names the stored fields a search on the non-stored
	// display_name is translated into. Odoo reads the model's
	// `_rec_names_search` (res.partner: complete_name, email, ref, vat,
	// company_registry) plus the stored name components; godo has no stored
	// complete_name, so the mapping lists the columns whose values make up the
	// computed display_name. It is empty for models that keep the compute
	// sweep fallback.
	nameSearchFields []string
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
	// relationField names the many2one on the far side of a one2many. Odoo
	// calls it inverse_name. Without it the inverse is guessed from the field
	// name, which only holds when the child column is named after the parent
	// field -- sale_order_line stores order_id, not line_id.
	relationField string
	// relationTable, column1 and column2 name a many2many field's junction
	// table and its two columns, as Odoo's relation/column1/column2 do:
	// column1 references this model's record and column2 the related one.
	relationTable string
	column1       string
	column2       string
	// arrayStored marks a many2many field that godo stores in a PostgreSQL
	// array column instead of a junction table (ir.ui.menu.groups_id). Such a
	// field is read as a plain column and must not be treated as a junction.
	arrayStored bool
	// ondelete records Odoo's many2one `ondelete` option. A one2many command
	// that removes a child deletes it when the inverse many2one is declared
	// ondelete='cascade' (sale.order.line.order_id) and otherwise clears the
	// inverse, Odoo's default 'set null'. It is a string because the command
	// handler keeps only the cascade case distinct.
	ondelete string
	index    string
	help     string
	compute  string
	// inverse names the method Odoo calls when a writable computed field is
	// set directly (account.move.delivery_date's `_inverse_delivery_date`).
	// Its presence marks the field as one an explicit write may set, so the
	// write path must not replace that value with the next compute.
	inverse          string
	depends          []string
	translate        bool
	companyDependent bool
	selection        []SelectionOption
	// copy records Odoo's `copy` field option. It defaults to true, so a
	// field is copied unless explicitly opted out with SetCopy(false) -- the
	// reference marks res.users.password copy=False so a copied user cannot
	// inherit the source's credential.
	copy bool
}

// SelectionOption is one legal value of a selection field, paired with the
// label a client shows for it. Odoo returns these from fields_get as
// [value, label] pairs so a client can render a dropdown and validate input.
type SelectionOption struct {
	Value string
	Label string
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
		copy:        true,
		ondelete:    "set null",
	}
}

// Getter methods for Model
func (m *Model) Name() string              { return m.name }
func (m *Model) Table() string             { return m.table }
func (m *Model) Fields() map[string]*Field { return m.fields }
func (m *Model) Description() string       { return m.description }
func (m *Model) State() string             { return m.state }
func (m *Model) Transient() bool           { return m.transient }
func (m *Model) Abstract() bool            { return m.abstract }

// Inherits returns a copy of the delegation-inheritance map (parent model ->
// delegate field). It is empty for models that do not use `_inherits`.
func (m *Model) Inherits() map[string]string {
	result := make(map[string]string, len(m.inherits))
	for parent, delegate := range m.inherits {
		result[parent] = delegate
	}
	return result
}

// DelegatedFields returns a copy of the delegated-field map (field name ->
// parent model). It is empty for models that do not use `_inherits`.
func (m *Model) DelegatedFields() map[string]string {
	result := make(map[string]string, len(m.delegated))
	for field, parent := range m.delegated {
		result[field] = parent
	}
	return result
}

// DelegatedParent reports the parent model that stores a delegated field. The
// boolean result is false when the field is local to this model.
func (m *Model) DelegatedParent(fieldName string) (string, bool) {
	parent, ok := m.delegated[fieldName]
	return parent, ok
}

// Bases returns a copy of the class-inheritance parent models (`_inherit` with
// a distinct `_name`). It is empty for models that do not use class inheritance.
func (m *Model) Bases() []string {
	result := make([]string, len(m.bases))
	copy(result, m.bases)
	return result
}

// SetOnchange registers the model's transient onchange hook.
func (m *Model) SetOnchange(handler OnchangeHandler) *Model {
	m.onchange = handler
	return m
}

// Onchange returns the configured transient onchange hook, if any.
func (m *Model) Onchange() OnchangeHandler { return m.onchange }

// SetNameCreate registers the model's name_create override. Odoo calls it with
// only the display-name field to write by default, so a nil handler keeps that
// generic behaviour.
func (m *Model) SetNameCreate(handler NameCreateHandler) *Model {
	m.nameCreate = handler
	return m
}

// NameCreate returns the configured name_create override, if any.
func (m *Model) NameCreate() NameCreateHandler { return m.nameCreate }

// SetCopyData registers the model's copy_data override, Odoo's hook for
// adjusting copied values (res.users renames the copy's login and name).
func (m *Model) SetCopyData(handler CopyDataHandler) *Model {
	m.copyData = handler
	return m
}

// CopyData returns the configured copy_data override, if any.
func (m *Model) CopyData() CopyDataHandler { return m.copyData }

// SetNameSearchFields declares the stored columns a display_name search is
// translated into. The values are field names (a dotted name traverses a
// many2one, e.g. res.partner's "parent_id.name"); the rewrite resolves dotted
// names through the normal traversal path. A model that declares none keeps
// the compute-sweep fallback for display_name.
func (m *Model) SetNameSearchFields(fields ...string) *Model {
	m.nameSearchFields = append([]string(nil), fields...)
	return m
}

// NameSearchFields returns the declared display_name search columns, or nil
// when the model has no mapping.
func (m *Model) NameSearchFields() []string { return m.nameSearchFields }

// SetTransient marks the model as transient (temporary, for wizards)
func (m *Model) SetTransient() *Model {
	m.transient = true
	return m
}

// SetAbstract marks the model as abstract (field-sharing only, no table).
func (m *Model) SetAbstract() *Model {
	m.abstract = true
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

// NewAbstractModel creates an abstract model that shares fields with inheriting
// models but has no database table and is never persisted directly. It is the
// registry equivalent of an Odoo abstract model/mixin (`_name` unset,
// `_abstract = True`, `_auto = False`).
func NewAbstractModel(name, description string, fields map[string]*Field) *Model {
	return &Model{
		name:        name,
		fields:      fields,
		description: description,
		abstract:    true,
	}
}

// Getter methods for Field
func (f *Field) Name() string        { return f.name }
func (f *Field) Type() string        { return f.typ }
func (f *Field) Description() string { return f.description }
func (f *Field) Required() bool      { return f.required }
func (f *Field) Readonly() bool      { return f.readonly }
func (f *Field) Store() bool         { return f.store }
func (f *Field) Relation() string    { return f.relation }
func (f *Field) Index() string       { return f.index }
func (f *Field) Help() string        { return f.help }
func (f *Field) Compute() string     { return f.compute }
func (f *Field) Inverse() string     { return f.inverse }
func (f *Field) Depends() []string   { return f.depends }
func (f *Field) Translate() bool     { return f.translate }

// SetInverse names the method that handles a direct write to this computed
// field, Odoo's `inverse` field option. account.move.delivery_date declares
// _inverse_delivery_date so an explicit delivery_date is authoritative.
func (f *Field) SetInverse(name string) *Field {
	f.inverse = name
	return f
}

// SetTranslate sets the field as translatable
func (f *Field) SetTranslate(translate bool) *Field {
	f.translate = translate
	return f
}

// Copy reports whether a copy carries this field's value, Odoo's `copy`
// field option. It is true unless the field was opted out with SetCopy(false).
func (f *Field) Copy() bool { return f.copy }

// SetCopy marks whether a copy carries this field's value. The reference sets
// res.users.password copy=False so a copied user gets no credential.
func (f *Field) SetCopy(copy bool) *Field {
	f.copy = copy
	return f
}

// CompanyDependent reports whether the field stores a per-company value in a
// JSONB map keyed by company ID (Odoo's `company_dependent=True`).
func (f *Field) OrganisationDependent() bool { return f.companyDependent }

// Selection returns the legal values of a selection field, or nil when none
// have been declared. A selection field with no declared options is not
// validated -- that is how every selection field behaved before options were
// modelled, so undeclared fields keep their previous behaviour.
func (f *Field) Selection() []SelectionOption { return f.selection }

// RelationField returns the explicitly declared inverse field name for a
// one2many, or "" when the inverse should be inferred from the field name.
func (f *Field) RelationField() string { return f.relationField }

// SetRelationField declares which many2one on the related model points back at
// this record, for a one2many whose inverse is not named after this field.
func (f *Field) SetRelationField(name string) *Field {
	f.relationField = name
	return f
}

// RelationTable returns a many2many field's declared junction table and its
// columns (this model's, then the related model's), or three empty strings
// when none was declared. An undeclared many2many is a registration error;
// there is no inferred fallback.
func (f *Field) RelationTable() (table, column1, column2 string) {
	return f.relationTable, f.column1, f.column2
}

// SetRelationTable declares the junction table of a many2many field whose
// table or columns do not follow godo's generated naming. column1 references
// this model's record and column2 the related record.
func (f *Field) SetRelationTable(table, column1, column2 string) *Field {
	f.relationTable, f.column1, f.column2 = table, column1, column2
	return f
}

// ArrayStored reports whether a many2many field is stored in a PostgreSQL
// array column rather than a junction table.
func (f *Field) ArrayStored() bool { return f.arrayStored }

// SetArrayStored marks a many2many field as stored in a PostgreSQL array
// column (ir.ui.menu.groups_id). Such a field is read as a plain column, so it
// is exempt from the declared-junction requirement.
func (f *Field) SetArrayStored() *Field {
	f.arrayStored = true
	return f
}

// OnDelete returns the many2one field's Odoo ondelete policy. The zero value
// resolves to Odoo's default, "set null".
func (f *Field) OnDelete() string {
	if f.ondelete == "" {
		return "set null"
	}
	return f.ondelete
}

// SetOnDelete records Odoo's many2one ondelete option. Only "cascade" changes
// the one2many command handler's behavior; every other policy clears the
// inverse link instead of deleting the child.
func (f *Field) SetOnDelete(policy string) *Field {
	f.ondelete = policy
	return f
}

// SetSelection declares the legal values of a selection field. Pairs are
// given as value, label, value, label, ...
func (f *Field) SetSelection(pairs ...string) *Field {
	if len(pairs)%2 != 0 {
		return f
	}
	options := make([]SelectionOption, 0, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		options = append(options, SelectionOption{Value: pairs[i], Label: pairs[i+1]})
	}
	f.selection = options
	return f
}

// IsValidSelectionValue reports whether a value is legal for this field. A
// field with no declared options accepts anything, and an empty value is always
// allowed so a record can leave the field unset.
func (f *Field) IsValidSelectionValue(value string) bool {
	if len(f.selection) == 0 || value == "" {
		return true
	}
	for _, option := range f.selection {
		if option.Value == value {
			return true
		}
	}
	return false
}

// SetCompanyDependent marks the field as company-dependent.
func (f *Field) SetOrganisationDependent() *Field {
	f.companyDependent = true
	return f
}

var globalRegistry *Registry
var once sync.Once

// GetRegistry returns the global model registry
func GetRegistry() *Registry {
	once.Do(func() {
		globalRegistry = &Registry{
			models:                make(map[string]*Model),
			sqlConstraintMessages: make(map[string]string),
		}
	})
	return globalRegistry
}

// NewRegistry creates a new isolated registry instance.
// This is primarily used for testing to ensure test isolation.
func NewRegistry() *Registry {
	return &Registry{
		models:                make(map[string]*Model),
		sqlConstraintMessages: make(map[string]string),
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

// Extend adds or replaces fields on an existing model, providing the
// registry-side equivalent of Odoo's _inherit extension.
func (r *Registry) Extend(name string, fields map[string]*Field) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	model, ok := r.models[name]
	if !ok {
		return fmt.Errorf("model %s not found", name)
	}
	if model.fields == nil {
		model.fields = make(map[string]*Field)
	}
	for fieldName, field := range fields {
		if field == nil {
			return fmt.Errorf("field %s cannot be nil", fieldName)
		}
		if existing, exists := model.fields[fieldName]; exists {
			// Odoo extensions may refine metadata, but changing the storage
			// type or relation would invalidate existing data and joins.
			if existing.typ != field.typ {
				return fmt.Errorf("field %s type conflict: existing %s, extension %s", fieldName, existing.typ, field.typ)
			}
			if existing.relation != field.relation {
				return fmt.Errorf("field %s relation conflict: existing %s, extension %s", fieldName, existing.relation, field.relation)
			}
		}
		model.fields[fieldName] = field
	}
	return nil
}

// Inherit creates and registers a new model that inherits (copies) every field
// from the listed parent models, then merges the supplied fields. It is the
// registry-side equivalent of Odoo's class inheritance: `_inherit = [...]` with
// a distinct `_name`. Parent models must already be registered. A supplied field
// that also exists on a parent overrides it; an override that changes a parent
// field's storage type or relation is rejected, mirroring Extend. Inherited
// field definitions are shared with parents, matching Odoo's shared registry.
func (r *Registry) Inherit(name, table, description, state string, parents []string, fields map[string]*Field) (*Model, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if name == "" {
		return nil, fmt.Errorf("model name cannot be empty")
	}
	if _, exists := r.models[name]; exists {
		return nil, fmt.Errorf("model %s already registered", name)
	}

	inherited := make(map[string]*Field)
	for _, parent := range parents {
		parentModel, ok := r.models[parent]
		if !ok {
			return nil, fmt.Errorf("parent model %s not found", parent)
		}
		for fieldName, field := range parentModel.fields {
			existing, exists := inherited[fieldName]
			if !exists {
				inherited[fieldName] = field
				continue
			}
			if existing.typ != field.typ {
				return nil, fmt.Errorf("field %s type conflict between parents: %s vs %s", fieldName, existing.typ, field.typ)
			}
			if existing.relation != field.relation {
				return nil, fmt.Errorf("field %s relation conflict between parents: %s vs %s", fieldName, existing.relation, field.relation)
			}
		}
	}

	for fieldName, field := range fields {
		if field == nil {
			return nil, fmt.Errorf("field %s cannot be nil", fieldName)
		}
		if existing, exists := inherited[fieldName]; exists {
			if existing.typ != field.typ {
				return nil, fmt.Errorf("field %s type conflict: inherited %s, override %s", fieldName, existing.typ, field.typ)
			}
			if existing.relation != field.relation {
				return nil, fmt.Errorf("field %s relation conflict: inherited %s, override %s", fieldName, existing.relation, field.relation)
			}
		}
		inherited[fieldName] = field
	}

	model := &Model{
		name:        name,
		table:       table,
		fields:      inherited,
		description: description,
		state:       state,
		bases:       append([]string(nil), parents...),
	}
	r.models[name] = model
	return model, nil
}

// Delegates implements Odoo delegation inheritance (`_inherits`). Each entry in
// parents maps a parent model to the many2one delegate field that links a child
// record to its parent record (for example, res.users delegates to res.partner
// through partner_id). Parent fields are copied onto the child as delegated
// fields whose storage lives on the parent record; the model keeps metadata so
// read/write paths can proxy the field to the parent. The delegate field is
// auto-created when not supplied and must be a many2one pointing at its parent.
func (r *Registry) Delegates(name, table, description, state string, parents map[string]string, fields map[string]*Field) (*Model, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if name == "" {
		return nil, fmt.Errorf("model name cannot be empty")
	}
	if _, exists := r.models[name]; exists {
		return nil, fmt.Errorf("model %s already registered", name)
	}
	if len(parents) == 0 {
		return nil, fmt.Errorf("model %s must declare at least one delegated parent", name)
	}

	local := make(map[string]*Field, len(fields))
	for fieldName, field := range fields {
		if field == nil {
			return nil, fmt.Errorf("field %s cannot be nil", fieldName)
		}
		local[fieldName] = field
	}

	inherits := make(map[string]string, len(parents))
	delegated := make(map[string]string)
	merged := make(map[string]*Field)

	for parent, delegateField := range parents {
		if delegateField == "" {
			return nil, fmt.Errorf("delegate field for parent %s cannot be empty", parent)
		}
		parentModel, ok := r.models[parent]
		if !ok {
			return nil, fmt.Errorf("parent model %s not found", parent)
		}

		if supplied, exists := local[delegateField]; exists {
			if supplied.typ != "many2one" {
				return nil, fmt.Errorf("delegate field %s must be many2one, got %s", delegateField, supplied.typ)
			}
			if supplied.relation != parent {
				return nil, fmt.Errorf("delegate field %s must point at %s, got %s", delegateField, parent, supplied.relation)
			}
		} else {
			local[delegateField] = NewField(delegateField, "many2one", parent, true, false, true, parent, "", "", "", nil)
		}
		inherits[parent] = delegateField

		for fieldName, field := range parentModel.fields {
			if fieldName == delegateField {
				return nil, fmt.Errorf("delegate field %s collides with a field on parent %s", delegateField, parent)
			}
			if existing, exists := merged[fieldName]; exists {
				if existing.typ != field.typ {
					return nil, fmt.Errorf("field %s type conflict between parents: %s vs %s", fieldName, existing.typ, field.typ)
				}
				if existing.relation != field.relation {
					return nil, fmt.Errorf("field %s relation conflict between parents: %s vs %s", fieldName, existing.relation, field.relation)
				}
				continue
			}
			merged[fieldName] = field
			delegated[fieldName] = parent
		}
	}

	for fieldName, field := range local {
		if existing, exists := merged[fieldName]; exists {
			if existing.typ != field.typ {
				return nil, fmt.Errorf("field %s type conflict: delegated %s, local %s", fieldName, existing.typ, field.typ)
			}
			if existing.relation != field.relation {
				return nil, fmt.Errorf("field %s relation conflict: delegated %s, local %s", fieldName, existing.relation, field.relation)
			}
			// A local definition overrides the delegated one, so the field is
			// no longer proxied to a parent.
			delete(delegated, fieldName)
		}
		merged[fieldName] = field
	}

	model := &Model{
		name:        name,
		table:       table,
		fields:      merged,
		description: description,
		state:       state,
		inherits:    inherits,
		delegated:   delegated,
	}
	r.models[name] = model
	return model, nil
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

// ModelByTable returns the concrete model stored in a PostgreSQL table. Odoo's
// exception converters resolve the failing table back to a model the same way
// (env[table_name]); an unknown or abstract table returns false.
func (r *Registry) ModelByTable(table string) (*Model, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, model := range r.models {
		if model.table == table {
			return model, true
		}
	}
	return nil, false
}

// RegisterSQLConstraintMessage records the user-facing message for a PostgreSQL
// constraint, keyed by its full name (table + "_" + key, for example
// "res_partner_check_name"). It mirrors the entries Odoo keeps in
// registry._sql_constraints.
func (r *Registry) RegisterSQLConstraintMessage(pgName, message string) {
	if pgName == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sqlConstraintMessages == nil {
		r.sqlConstraintMessages = make(map[string]string)
	}
	r.sqlConstraintMessages[pgName] = message
}

// SQLConstraintMessage returns the message registered for a PostgreSQL
// constraint name, or "" when none is known.
func (r *Registry) SQLConstraintMessage(pgName string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.sqlConstraintMessages[pgName]
}

// List returns the names of registered concrete (non-abstract) models. Abstract
// models exist only to share fields with inheriting models and must not be
// persisted or bootstrapped, mirroring Odoo's `_auto = False` models.
func (r *Registry) List() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	names := make([]string, 0, len(r.models))
	for name, model := range r.models {
		if model.abstract {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// ListAll returns the names of every registered model, including abstract ones.
func (r *Registry) ListAll() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	names := make([]string, 0, len(r.models))
	for name := range r.models {
		names = append(names, name)
	}
	sort.Strings(names)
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
