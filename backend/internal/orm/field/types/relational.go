package types

import (
	"github.com/buya-v/godo/internal/orm/field"
)

// Many2one creates a new many2one field
func Many2one(name string, relation string) *field.Field {
	return field.New(name, field.TypeMany2one).WithRelation(relation)
}

// One2many creates a new one2many field
func One2many(name string, relation string, inverseField string) *field.Field {
	return field.New(name, field.TypeOne2many).WithRelation(relation).WithInverseField(inverseField)
}

// Many2many creates a new many2many field
func Many2many(name string, relation string) *field.Field {
	return field.New(name, field.TypeMany2many).WithRelation(relation)
}

// Related creates a new related field pointing to a relation path (e.g. "partner_id.name")
func Related(name string, relation string) *field.Field {
	return field.New(name, field.TypeRelated).WithRelation(relation)
}

