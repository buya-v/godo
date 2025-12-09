package types

import (
	"github.com/odoo-core/platform/internal/orm/field"
)

// Char creates a new char field
func Char(name string) *field.Field {
	return field.New(name, field.TypeChar)
}

// Text creates a new text field
func Text(name string) *field.Field {
	return field.New(name, field.TypeText)
}

// HTML creates a new HTML field
func HTML(name string) *field.Field {
	return field.New(name, field.TypeHTML)
}

