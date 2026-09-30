package field

import "fmt"

// Type represents a field type
type Type string

const (
	TypeChar      Type = "char"
	TypeText      Type = "text"
	TypeInteger   Type = "integer"
	TypeFloat     Type = "float"
	TypeBoolean   Type = "boolean"
	TypeDate      Type = "date"
	TypeDateTime  Type = "datetime"
	TypeBinary    Type = "binary"
	TypeSelection Type = "selection"
	TypeMany2one  Type = "many2one"
	TypeOne2many  Type = "one2many"
	TypeMany2many Type = "many2many"
	TypeHTML      Type = "html"
	TypeJSON      Type = "json"
	TypeMonetary  Type = "monetary"
	TypeRelated   Type = "related"
	TypeFunction  Type = "function"
	TypeReference Type = "reference" // Dynamic reference to any model
	TypeTransient Type = "transient"
)

// Field represents a field definition
type Field struct {
	Name                  string
	Type                  Type
	Description           string
	Required              bool
	Readonly              bool
	Store                 bool
	Index                 string
	Default               interface{}
	Help                  string
	Relation              string
	Selection             []SelectionItem
	Compute               string
	Inverse               string
	Depends               []string
	Translate             bool
	OrganisationDependent bool
	Context               map[string]interface{}
}

// SelectionItem represents a selection option
type SelectionItem struct {
	Value string
	Label string
}

// New creates a new field
func New(name string, fieldType Type) *Field {
	return &Field{
		Name:     name,
		Type:     fieldType,
		Required: false,
		Readonly: false,
		Store:    true,
		Context:  make(map[string]interface{}),
		Depends:  []string{},
	}
}

// WithDescription sets the field description
func (f *Field) WithDescription(desc string) *Field {
	f.Description = desc
	return f
}

// SetRequired sets the field as required
func (f *Field) SetRequired() *Field {
	f.Required = true
	return f
}

// SetReadonly sets the field as readonly
func (f *Field) SetReadonly() *Field {
	f.Readonly = true
	return f
}

// NotStored sets the field as not stored
func (f *Field) NotStored() *Field {
	f.Store = false
	return f
}

// WithDefault sets the default value
func (f *Field) WithDefault(val interface{}) *Field {
	f.Default = val
	return f
}

// WithIndex sets the index type
func (f *Field) WithIndex(indexType string) *Field {
	f.Index = indexType
	return f
}

// WithHelp sets the help text
func (f *Field) WithHelp(help string) *Field {
	f.Help = help
	return f
}

// WithRelation sets the relation for relational fields
func (f *Field) WithRelation(relation string) *Field {
	f.Relation = relation
	return f
}

// WithInverse sets the inverse field name for relational fields
func (f *Field) WithInverse(inverse string) *Field {
	f.Inverse = inverse
	return f
}

// WithInverseField sets the inverse field name for relational fields
func (f *Field) WithInverseField(inverseField string) *Field {
	f.Inverse = inverseField
	return f
}

// WithSelection sets the selection options
func (f *Field) WithSelection(selection []SelectionItem) *Field {
	f.Selection = selection
	return f
}

// Computed sets the field as computed
func (f *Field) Computed(compute string, depends ...string) *Field {
	f.Compute = compute
	f.Depends = depends
	f.Store = false
	return f
}

// StoredComputed sets the field as stored computed
func (f *Field) StoredComputed(compute string, depends ...string) *Field {
	f.Compute = compute
	f.Depends = depends
	f.Store = true
	return f
}

// Translated sets the field as translatable
func (f *Field) Translated() *Field {
	f.Translate = true
	return f
}

// SetCompanyDependent sets the field as company-dependent
func (f *Field) SetOrganisationDependent() *Field {
	f.OrganisationDependent = true
	return f
}

// Related sets the field as related to another field via a relation path
func (f *Field) Related(relationPath string) *Field {
	f.Type = TypeRelated
	f.Relation = relationPath
	f.Store = false
	return f
}

// StoredRelated sets the field as a stored related field
func (f *Field) StoredRelated(relationPath string) *Field {
	f.Type = TypeRelated
	f.Relation = relationPath
	f.Store = true
	return f
}

// SetTransient sets the field as transient (not stored in database)
func (f *Field) SetTransient() *Field {
	f.Type = TypeTransient
	f.Store = false
	return f
}

// Validate validates the field definition
func (f *Field) Validate() error {
	if f.Name == "" {
		return fmt.Errorf("field name cannot be empty")
	}

	if f.Type == "" {
		return fmt.Errorf("field type cannot be empty")
	}

	// Validate relational fields
	if f.Type == TypeMany2one || f.Type == TypeOne2many || f.Type == TypeMany2many || f.Type == TypeRelated {
		if f.Relation == "" {
			return fmt.Errorf("relational field %s must have a relation", f.Name)
		}
	}

	// Validate selection field
	if f.Type == TypeSelection {
		if len(f.Selection) == 0 {
			return fmt.Errorf("selection field %s must have selection options", f.Name)
		}
	}

	// Validate computed field
	if f.Compute != "" {
		if len(f.Depends) == 0 {
			return fmt.Errorf("computed field %s must have dependencies", f.Name)
		}
	}

	return nil
}

// GetSQLType returns the SQL type for the field
func (f *Field) GetSQLType() string {
	// Company-dependent fields store a per-company map in a single JSONB column.
	if f.OrganisationDependent {
		return "JSONB"
	}
	switch f.Type {
	case TypeChar:
		return "VARCHAR(255)"
	case TypeText:
		return "TEXT"
	case TypeInteger:
		return "INTEGER"
	case TypeFloat:
		return "NUMERIC"
	case TypeBoolean:
		return "BOOLEAN"
	case TypeDate:
		return "DATE"
	case TypeDateTime:
		return "TIMESTAMP"
	case TypeBinary:
		return "BYTEA"
	case TypeSelection:
		return "VARCHAR(255)"
	case TypeMany2one:
		return "INTEGER"
	case TypeHTML:
		return "TEXT"
	case TypeJSON:
		return "JSONB"
	case TypeMonetary:
		return "NUMERIC"
	case TypeReference:
		// Reference fields store "model,id" format as VARCHAR
		return "VARCHAR(255)"
	case TypeRelated:
		return "VARCHAR(255)"
	case TypeTransient:
		return "TEXT"
	default:
		return "TEXT"
	}
}

// ParseReference parses a reference field value ("model,id") into model and id
func ParseReference(value string) (model string, id int64, err error) {
	if value == "" {
		return "", 0, nil
	}

	// Find the last comma (in case model name contains comma)
	lastComma := -1
	for i := len(value) - 1; i >= 0; i-- {
		if value[i] == ',' {
			lastComma = i
			break
		}
	}

	if lastComma < 0 {
		return "", 0, fmt.Errorf("invalid reference format: %s", value)
	}

	model = value[:lastComma]
	var parsedID int64
	_, err = fmt.Sscanf(value[lastComma+1:], "%d", &parsedID)
	if err != nil {
		return "", 0, fmt.Errorf("invalid reference ID: %s", value[lastComma+1:])
	}

	return model, parsedID, nil
}

// FormatReference formats a model and id into a reference value
func FormatReference(model string, id int64) string {
	return fmt.Sprintf("%s,%d", model, id)
}
