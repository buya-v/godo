package registry

import (
	"fmt"
	"sort"
	"strings"
)

// Definition is the complete, resolved description of a registered model. It is
// the unit of exchange for a deterministic registry rebuild: the model graph can
// be reconstructed from definitions without re-running module init functions in
// Go's unspecified initialization order.
type Definition struct {
	Name        string
	Table       string
	Description string
	State       string
	Transient   bool
	Abstract    bool
	Fields      map[string]*Field
	Inherits    map[string]string
	Delegated   map[string]string
	Bases       []string
}

// Definition returns a resolved snapshot of the model definition. The returned
// maps are copies so callers cannot mutate the model's internal state.
func (m *Model) Definition() Definition {
	fields := make(map[string]*Field, len(m.fields))
	for name, field := range m.fields {
		fields[name] = field
	}
	inherits := make(map[string]string, len(m.inherits))
	for parent, delegate := range m.inherits {
		inherits[parent] = delegate
	}
	delegated := make(map[string]string, len(m.delegated))
	for field, parent := range m.delegated {
		delegated[field] = parent
	}
	bases := make([]string, len(m.bases))
	copy(bases, m.bases)
	return Definition{
		Name:        m.name,
		Table:       m.table,
		Description: m.description,
		State:       m.state,
		Transient:   m.transient,
		Abstract:    m.abstract,
		Fields:      fields,
		Inherits:    inherits,
		Delegated:   delegated,
		Bases:       bases,
	}
}

// Snapshot returns every registered model as a deterministically ordered list of
// definitions (sorted by model name).
func (r *Registry) Snapshot() []Definition {
	r.mu.RLock()
	defer r.mu.RUnlock()

	defs := make([]Definition, 0, len(r.models))
	for _, model := range r.models {
		defs = append(defs, model.Definition())
	}
	sort.Slice(defs, func(i, j int) bool { return defs[i].Name < defs[j].Name })
	return defs
}

// Validate checks the current registry for structural soundness without mutating
// it. It reports the same conflicting-field, invalid-relation, and inheritance
// cycle errors that Rebuild rejects, so callers can detect an invalid model graph
// before committing to a lifecycle operation.
func (r *Registry) Validate() error {
	return validateDefinitions(r.Snapshot())
}

// Rebuild reconstructs the registry deterministically from the supplied
// definitions. It replaces the entire model set, so callers pass a snapshot they
// want the registry to become (typically Snapshot() after a module lifecycle
// operation). Validation rejects empty or duplicate names, conflicting fields,
// invalid relations, class-inheritance and delegation edges that reference
// unknown parents, and inheritance cycles.
func (r *Registry) Rebuild(defs []Definition) error {
	if err := validateDefinitions(defs); err != nil {
		return err
	}

	ordered := make([]Definition, len(defs))
	copy(ordered, defs)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Name < ordered[j].Name })

	r.mu.Lock()
	defer r.mu.Unlock()
	r.models = make(map[string]*Model, len(ordered))
	for _, def := range ordered {
		r.models[def.Name] = modelFromDefinition(def)
	}
	return nil
}

// validateDefinitions checks a definition set for structural soundness before it
// is used to rebuild the registry.
func validateDefinitions(defs []Definition) error {
	byName := make(map[string]Definition, len(defs))
	for _, def := range defs {
		if def.Name == "" {
			return fmt.Errorf("model name cannot be empty")
		}
		if _, exists := byName[def.Name]; exists {
			return fmt.Errorf("duplicate model definition %s", def.Name)
		}
		byName[def.Name] = def
	}

	// Class-inheritance (`_inherit`) and delegation (`_inherits`) edges must
	// reference known parents. Both edge kinds participate in cycle detection
	// because they both make the child model depend on the parent model.
	parents := make(map[string][]string, len(defs))
	for _, def := range defs {
		names := make([]string, 0, len(def.Bases)+len(def.Inherits))
		seen := make(map[string]bool, len(def.Bases)+len(def.Inherits))
		addParent := func(parent string) {
			if seen[parent] {
				return
			}
			seen[parent] = true
			names = append(names, parent)
		}
		for _, parent := range def.Bases {
			if _, ok := byName[parent]; !ok {
				return fmt.Errorf("model %s inherits from unknown parent %s", def.Name, parent)
			}
			addParent(parent)
		}
		for parent := range def.Inherits {
			if _, ok := byName[parent]; !ok {
				return fmt.Errorf("model %s delegates to unknown parent %s", def.Name, parent)
			}
			addParent(parent)
		}
		sort.Strings(names)
		parents[def.Name] = names
	}

	// Detect inheritance cycles (class `_inherit` and `_inherits` delegation)
	// with a three-color DFS.
	const (
		white = iota
		gray
		black
	)
	color := make(map[string]int, len(defs))
	var stack []string
	var visit func(string) error
	visit = func(name string) error {
		switch color[name] {
		case gray:
			start := 0
			for i, n := range stack {
				if n == name {
					start = i
					break
				}
			}
			cycle := append(append([]string{}, stack[start:]...), name)
			return fmt.Errorf("model inheritance cycle: %v", cycle)
		case black:
			return nil
		}
		color[name] = gray
		stack = append(stack, name)
		for _, parent := range parents[name] {
			if err := visit(parent); err != nil {
				return err
			}
		}
		stack = stack[:len(stack)-1]
		color[name] = black
		return nil
	}

	names := make([]string, 0, len(defs))
	for name := range byName {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if err := visit(name); err != nil {
			return err
		}
	}

	// Relational fields (many2one, one2many, many2many) must reference a known
	// model. A dangling target is a registration bug (for example a typo or a
	// model shipped by a module that is not installed), so it is rejected here
	// rather than surfaced later as an opaque join or lookup failure. Field
	// names are iterated in sorted order so the first reported error is
	// deterministic.
	for _, def := range defs {
		fieldNames := make([]string, 0, len(def.Fields))
		for name := range def.Fields {
			fieldNames = append(fieldNames, name)
		}
		sort.Strings(fieldNames)
		for _, fieldName := range fieldNames {
			field := def.Fields[fieldName]
			if field == nil {
				continue
			}
			// A field's identity is its map key. A Field whose internal name
			// disagrees is a conflicting definition that could never be looked
			// up consistently.
			if field.Name() != fieldName {
				return fmt.Errorf("model %s field %s has conflicting name %s", def.Name, fieldName, field.Name())
			}
			// one2many and many2many fields are inherently relational and must
			// name their target model. An empty relation would otherwise be
			// treated as a non-relational field and surface later as an opaque
			// join or lookup failure. many2one is exempt: it may be used as a
			// polymorphic reference with an empty relation.
			if requiresComodel(field.typ) && field.relation == "" {
				return fmt.Errorf("model %s field %s of type %s has no relation", def.Name, fieldName, field.typ)
			}
			target := relationTarget(field.typ, field.relation)
			if target == "" {
				continue
			}
			if _, ok := byName[target]; !ok {
				return fmt.Errorf("model %s field %s references unknown model %s", def.Name, fieldName, target)
			}
			// A many2many field is backed either by a declared junction table
			// or, rarely, by a PostgreSQL array column. Before declarations
			// existed the junction was inferred as <model>_<relation>_<field>_rel
			// with guessed columns, which matched some tables and silently
			// dropped links for others. That inference is gone, so a field with
			// neither declaration is a registration error rather than a guess.
			if field.typ == "many2many" && !field.arrayStored {
				table, column1, column2 := field.RelationTable()
				if table == "" || column1 == "" || column2 == "" {
					return fmt.Errorf("model %s field %s is a many2many without a declared junction table", def.Name, fieldName)
				}
			}
		}
	}

	// A model must not override a field it inherits (via class inheritance
	// `_inherit` or delegation `_inherits`) with a different storage type or
	// relation. Registration-time paths already enforce this, but a Rebuild
	// reconstructs the registry from definitions, so the same conflict is
	// revalidated here instead of being silently accepted. Bases are compared
	// in declared order and delegation parents in sorted order so the first
	// reported conflict is deterministic.
	for _, def := range defs {
		for _, base := range def.Bases {
			if err := validateFieldOverrides(def.Name, def.Fields, byName[base].Fields); err != nil {
				return err
			}
		}
		inheritsParents := make([]string, 0, len(def.Inherits))
		for parent := range def.Inherits {
			inheritsParents = append(inheritsParents, parent)
		}
		sort.Strings(inheritsParents)
		for _, parent := range inheritsParents {
			if err := validateFieldOverrides(def.Name, def.Fields, byName[parent].Fields); err != nil {
				return err
			}
		}
	}

	return nil
}

// validateFieldOverrides returns an error when a child model's fields disagree
// with the same-named field on one of its inheritance parents on storage type
// or relation. Field names are iterated in sorted order so the reported error
// is deterministic. nil fields are skipped.
func validateFieldOverrides(childName string, child, parent map[string]*Field) error {
	fieldNames := make([]string, 0, len(child))
	for name := range child {
		fieldNames = append(fieldNames, name)
	}
	sort.Strings(fieldNames)
	for _, name := range fieldNames {
		childField := child[name]
		parentField, exists := parent[name]
		if !exists || childField == nil || parentField == nil {
			continue
		}
		if childField.typ != parentField.typ {
			return fmt.Errorf("model %s field %s type conflict with inherited field: %s vs %s", childName, name, childField.typ, parentField.typ)
		}
		if childField.relation != parentField.relation {
			return fmt.Errorf("model %s field %s relation conflict with inherited field: %s vs %s", childName, name, childField.relation, parentField.relation)
		}
	}
	return nil
}

// requiresComodel reports whether a field type always requires a target model.
// one2many and many2many are inherently relational, while many2one may be used
// as a polymorphic reference with an empty relation.
func requiresComodel(typ string) bool {
	switch typ {
	case "one2many", "many2many":
		return true
	default:
		return false
	}
}

// relationTarget returns the target model for a relational field, or an empty
// string when the field is not relational or has no resolvable target. Odoo
// stores one2many relations as "comodel,inverse_field", so the comodel is the
// substring before the first comma.
func relationTarget(typ, relation string) string {
	switch typ {
	case "many2one", "many2many":
		return relation
	case "one2many":
		if idx := strings.IndexByte(relation, ','); idx >= 0 {
			return relation[:idx]
		}
		return relation
	default:
		return ""
	}
}

func modelFromDefinition(def Definition) *Model {
	fields := make(map[string]*Field, len(def.Fields))
	for name, field := range def.Fields {
		fields[name] = field
	}
	inherits := make(map[string]string, len(def.Inherits))
	for parent, delegate := range def.Inherits {
		inherits[parent] = delegate
	}
	delegated := make(map[string]string, len(def.Delegated))
	for field, parent := range def.Delegated {
		delegated[field] = parent
	}
	bases := make([]string, len(def.Bases))
	copy(bases, def.Bases)
	return &Model{
		name:        def.Name,
		table:       def.Table,
		fields:      fields,
		description: def.Description,
		state:       def.State,
		transient:   def.Transient,
		abstract:    def.Abstract,
		inherits:    inherits,
		delegated:   delegated,
		bases:       bases,
	}
}
