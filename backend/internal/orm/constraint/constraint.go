package constraint

import (
	"context"
	"fmt"
	"strings"

	"github.com/odoo-core/platform/internal/db"
)

// Type represents a constraint type
type Type string

const (
	TypeSQL      Type = "sql"
	TypePython   Type = "python"
	TypeUnique   Type = "unique"
	TypeCheck    Type = "check"
	TypeForeign  Type = "foreign"
	TypeRequired Type = "required"
)

// Constraint represents a constraint definition
type Constraint struct {
	Name        string
	Type        Type
	Model       string
	Fields      []string
	SQL         string
	Python      string
	Message     string
	Error       string
	CheckFunc   func(ctx context.Context, dbPool *db.Pool, values map[string]interface{}) error // Custom check function
}

// Validator validates constraints
type Validator struct {
	constraints map[string][]*Constraint // model -> constraints
	dbPool      *db.Pool
}

// NewValidator creates a new constraint validator
func NewValidator(dbPool *db.Pool) *Validator {
	return &Validator{
		constraints: make(map[string][]*Constraint),
		dbPool:      dbPool,
	}
}

// AddConstraint adds a constraint to a model
func (v *Validator) AddConstraint(model string, constraint *Constraint) {
	if v.constraints[model] == nil {
		v.constraints[model] = []*Constraint{}
	}
	constraint.Model = model
	v.constraints[model] = append(v.constraints[model], constraint)
}

// GetConstraints returns constraints for a model
func (v *Validator) GetConstraints(model string) []*Constraint {
	return v.constraints[model]
}

// Validate validates a record against all constraints
func (v *Validator) Validate(ctx context.Context, model string, values map[string]interface{}) error {
	return v.ValidateWithExclude(ctx, model, values, nil)
}

// ValidateWithExclude validates a record against all constraints, excluding a record ID (for updates)
func (v *Validator) ValidateWithExclude(ctx context.Context, model string, values map[string]interface{}, excludeID *int64) error {
	constraints := v.GetConstraints(model)
	
	for _, constraint := range constraints {
		if err := v.validateConstraint(ctx, constraint, values, excludeID); err != nil {
			// Use custom error message if provided
			if constraint.Message != "" {
				return fmt.Errorf("%s", constraint.Message)
			}
			if constraint.Error != "" {
				return fmt.Errorf("%s", constraint.Error)
			}
			return fmt.Errorf("constraint %s failed: %w", constraint.Name, err)
		}
	}
	
	return nil
}

func (v *Validator) validateConstraint(ctx context.Context, constraint *Constraint, values map[string]interface{}, excludeID *int64) error {
	switch constraint.Type {
	case TypeSQL:
		// SQL constraints are validated at database level
		return nil
	case TypePython:
		// Use custom check function if provided
		if constraint.CheckFunc != nil {
			return constraint.CheckFunc(ctx, v.dbPool, values)
		}
		// TODO: Execute Python-style constraint validation expressions
		return nil
	case TypeUnique:
		return v.validateUnique(ctx, constraint, values, excludeID)
	case TypeCheck:
		// Use custom check function if provided
		if constraint.CheckFunc != nil {
			return constraint.CheckFunc(ctx, v.dbPool, values)
		}
		// TODO: Parse and evaluate check expressions
		return nil
	case TypeRequired:
		return v.validateRequired(constraint, values)
	case TypeForeign:
		// Foreign key constraints are validated at database level
		return nil
	default:
		return fmt.Errorf("unknown constraint type: %s", constraint.Type)
	}
}

// validateUnique checks unique constraint
func (v *Validator) validateUnique(ctx context.Context, constraint *Constraint, values map[string]interface{}, excludeID *int64) error {
	if len(constraint.Fields) == 0 {
		return nil
	}

	// Build WHERE clause for unique check
	var conditions []string
	var args []interface{}
	argIndex := 1

	for _, field := range constraint.Fields {
		value, ok := values[field]
		if !ok {
			// Field not in values, skip (might be updating other fields)
			continue
		}
		conditions = append(conditions, fmt.Sprintf(`"%s" = $%d`, field, argIndex))
		args = append(args, value)
		argIndex++
	}

	if len(conditions) == 0 {
		return nil // No fields to check
	}

	// Exclude current record ID if provided (for updates)
	if excludeID != nil {
		conditions = append(conditions, fmt.Sprintf(`id != $%d`, argIndex))
		args = append(args, *excludeID)
		argIndex++
	}

	// Check if record with these values already exists
	table := strings.ReplaceAll(constraint.Model, ".", "_")
	sql := fmt.Sprintf(`SELECT COUNT(*) FROM "%s" WHERE %s`, table, strings.Join(conditions, " AND "))
	
	var count int
	err := v.dbPool.QueryRow(ctx, sql, args...).Scan(&count)
	if err != nil {
		return fmt.Errorf("failed to check unique constraint: %w", err)
	}

	if count > 0 {
		fieldNames := strings.Join(constraint.Fields, ", ")
		if constraint.Message != "" {
			return fmt.Errorf("%s", constraint.Message)
		}
		return fmt.Errorf("unique constraint violation: combination of %s already exists", fieldNames)
	}

	return nil
}

// validateRequired checks required fields
func (v *Validator) validateRequired(constraint *Constraint, values map[string]interface{}) error {
	for _, field := range constraint.Fields {
		value, ok := values[field]
		if !ok || value == nil || value == "" {
			return fmt.Errorf("field %s is required", field)
		}
	}
	return nil
}

// ValidateField validates a single field value
func (v *Validator) ValidateField(ctx context.Context, model string, field string, value interface{}) error {
	constraints := v.GetConstraints(model)
	
	for _, constraint := range constraints {
		// Check if constraint applies to this field
		for _, constraintField := range constraint.Fields {
			if constraintField == field {
				if err := v.validateConstraint(ctx, constraint, map[string]interface{}{field: value}, nil); err != nil {
					return err
				}
			}
		}
	}
	
	return nil
}

