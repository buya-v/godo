package types

import (
	"github.com/odoo-core/platform/internal/orm/field"
)

// Integer creates a new integer field
func Integer(name string) *field.Field {
	return field.New(name, field.TypeInteger)
}

// Float creates a new float field
func Float(name string) *field.Field {
	return field.New(name, field.TypeFloat)
}

// Monetary creates a new monetary field
func Monetary(name string) *field.Field {
	return field.New(name, field.TypeMonetary)
}

