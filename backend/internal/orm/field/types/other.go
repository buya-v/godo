package types

import (
	"github.com/buya-v/godo/internal/orm/field"
)

// Boolean creates a new boolean field
func Boolean(name string) *field.Field {
	return field.New(name, field.TypeBoolean)
}

// Date creates a new date field
func Date(name string) *field.Field {
	return field.New(name, field.TypeDate)
}

// DateTime creates a new datetime field
func DateTime(name string) *field.Field {
	return field.New(name, field.TypeDateTime)
}

// Binary creates a new binary field
func Binary(name string) *field.Field {
	return field.New(name, field.TypeBinary)
}

// Selection creates a new selection field
func Selection(name string, options []field.SelectionItem) *field.Field {
	return field.New(name, field.TypeSelection).WithSelection(options)
}

// JSON creates a new JSON field
func JSON(name string) *field.Field {
	return field.New(name, field.TypeJSON)
}

// Transient creates a new transient field (not stored in database)
func Transient(name string) *field.Field {
	return field.New(name, field.TypeTransient).NotStored()
}

