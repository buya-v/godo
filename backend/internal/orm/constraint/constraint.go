package constraint

import (
	"context"
	"fmt"
	"strings"

	"github.com/buya-v/godo/internal/db"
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
	Name      string
	Type      Type
	Model     string
	Fields    []string
	SQL       string
	Python    string
	Message   string
	Error     string
	CheckFunc func(ctx context.Context, dbPool *db.Pool, values map[string]interface{}) error // Custom check function
	// AllowEmpty makes a required constraint a NOT NULL rule: "" counts as a
	// value. res.partner's check_name in the reference only tests for NULL.
	AllowEmpty bool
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

// WithDB returns a copy of the validator bound to dbPool. Registered
// constraints are shared (and read-only at validation time), so a
// transaction-bound copy keeps enforcing them while its checks query inside
// the caller's transaction instead of on another connection (ORM-010).
func (v *Validator) WithDB(dbPool *db.Pool) *Validator {
	if v == nil {
		return NewValidator(dbPool)
	}
	return &Validator{constraints: v.constraints, dbPool: dbPool}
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
		// Execute Python-style constraint validation expressions
		if constraint.Python != "" {
			return v.evaluatePythonExpression(ctx, constraint.Python, values)
		}
		return nil
	case TypeUnique:
		return v.validateUnique(ctx, constraint, values, excludeID)
	case TypeCheck:
		// Use custom check function if provided
		if constraint.CheckFunc != nil {
			return constraint.CheckFunc(ctx, v.dbPool, values)
		}
		// Parse and evaluate check expressions
		if constraint.SQL != "" {
			return v.evaluateCheckExpression(ctx, constraint.SQL, values)
		}
		return nil
	case TypeRequired:
		return v.validateRequired(constraint, values, excludeID != nil)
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
			// For multi-field unique constraints, all fields must be present
			// to validate. If any field is missing, skip the check.
			if len(constraint.Fields) > 1 {
				return nil
			}
			// Single-field constraint with missing field - skip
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
// validateRequired checks a required constraint. On a write (isWrite) values
// hold only the fields being changed, so an absent field keeps its stored value
// and is not missing; before, any write that did not repeat the field failed.
func (v *Validator) validateRequired(constraint *Constraint, values map[string]interface{}, isWrite bool) error {
	for _, field := range constraint.Fields {
		value, ok := values[field]
		if !ok {
			if isWrite {
				continue
			}
			return fmt.Errorf("field %s is required", field)
		}
		if value == nil || value == false || (value == "" && !constraint.AllowEmpty) {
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

// evaluatePythonExpression evaluates a simple Python-style constraint expression
// Supports basic comparisons: ==, !=, <, >, <=, >=, and, or, not
// Example: "obj.field1 > 0 and obj.field2 == 'value'"
func (v *Validator) evaluatePythonExpression(ctx context.Context, expr string, values map[string]interface{}) error {
	// For now, implement a simple evaluator for common cases
	// Full Python expression parsing would require a more sophisticated solution

	// Remove whitespace
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil
	}

	// Simple field comparison: obj.field == value or obj.field > value
	// This handles common cases like: obj.amount > 0, obj.state == 'draft'

	// Split by 'and' and 'or' operators
	parts := splitExpression(expr)

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		// Check if it's a comparison
		if err := v.evaluateComparison(part, values); err != nil {
			return err
		}
	}

	return nil
}

// evaluateComparison evaluates a single comparison expression
// Supports: obj.field == value, obj.field != value, obj.field > value, etc.
func (v *Validator) evaluateComparison(expr string, values map[string]interface{}) error {
	// Remove 'obj.' prefix if present
	expr = strings.TrimPrefix(expr, "obj.")
	expr = strings.TrimSpace(expr)

	// Try different operators
	operators := []string{"==", "!=", "<=", ">=", "<", ">"}

	for _, op := range operators {
		if strings.Contains(expr, op) {
			parts := strings.Split(expr, op)
			if len(parts) != 2 {
				continue
			}

			field := strings.TrimSpace(parts[0])
			valueStr := strings.TrimSpace(parts[1])

			// Get field value
			fieldValue, exists := values[field]
			if !exists {
				// Field not in values, skip (might be optional)
				continue
			}

			// Parse and compare value
			return v.compareValues(field, fieldValue, op, valueStr)
		}
	}

	// If no operator found, assume it's a boolean expression
	// For now, return nil (could be enhanced)
	return nil
}

// compareValues compares a field value with an expected value
func (v *Validator) compareValues(field string, fieldValue interface{}, operator, expectedStr string) error {
	// Remove quotes from expected value
	expectedStr = strings.Trim(expectedStr, `"'`)

	switch operator {
	case "==":
		expected := parseValue(expectedStr)
		if !valuesEqual(fieldValue, expected) {
			return fmt.Errorf("constraint failed: %s must equal %v, got %v", field, expected, fieldValue)
		}
	case "!=":
		expected := parseValue(expectedStr)
		if valuesEqual(fieldValue, expected) {
			return fmt.Errorf("constraint failed: %s must not equal %v", field, expected)
		}
	case ">":
		if !compareNumeric(fieldValue, expectedStr, func(a, b float64) bool { return a > b }) {
			return fmt.Errorf("constraint failed: %s must be greater than %s", field, expectedStr)
		}
	case "<":
		if !compareNumeric(fieldValue, expectedStr, func(a, b float64) bool { return a < b }) {
			return fmt.Errorf("constraint failed: %s must be less than %s", field, expectedStr)
		}
	case ">=":
		if !compareNumeric(fieldValue, expectedStr, func(a, b float64) bool { return a >= b }) {
			return fmt.Errorf("constraint failed: %s must be greater than or equal to %s", field, expectedStr)
		}
	case "<=":
		if !compareNumeric(fieldValue, expectedStr, func(a, b float64) bool { return a <= b }) {
			return fmt.Errorf("constraint failed: %s must be less than or equal to %s", field, expectedStr)
		}
	}

	return nil
}

// evaluateCheckExpression evaluates a SQL check expression
func (v *Validator) evaluateCheckExpression(ctx context.Context, sqlExpr string, values map[string]interface{}) error {
	if sqlExpr == "" {
		return nil
	}

	// Replace field references with values
	// Simple implementation: replace {field} with actual values
	query := sqlExpr
	var args []interface{}
	argIndex := 1

	for field, value := range values {
		placeholder := fmt.Sprintf("{%s}", field)
		if strings.Contains(query, placeholder) {
			query = strings.ReplaceAll(query, placeholder, fmt.Sprintf("$%d", argIndex))
			args = append(args, value)
			argIndex++
		}
	}

	// Execute as a SELECT query with WHERE clause
	// Example: "SELECT 1 WHERE amount > 0"
	if !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(query)), "SELECT") {
		query = "SELECT 1 WHERE " + query
	}

	var result int
	err := v.dbPool.QueryRow(ctx, query, args...).Scan(&result)
	if err != nil {
		// If query returns no rows, constraint failed
		return fmt.Errorf("check constraint failed")
	}

	return nil
}

// Helper functions

func splitExpression(expr string) []string {
	// Simple split by 'and' and 'or' (case insensitive)
	expr = strings.ToLower(expr)
	parts := []string{}

	// Split by ' and ' and ' or '
	for _, part := range strings.Split(expr, " and ") {
		for _, subPart := range strings.Split(part, " or ") {
			parts = append(parts, strings.TrimSpace(subPart))
		}
	}

	return parts
}

func parseValue(str string) interface{} {
	// Try to parse as number
	if num, err := parseFloat(str); err == nil {
		return num
	}
	// Return as string
	return str
}

func parseFloat(str string) (float64, error) {
	var f float64
	_, err := fmt.Sscanf(str, "%f", &f)
	return f, err
}

func valuesEqual(a, b interface{}) bool {
	// Convert both to comparable types
	return fmt.Sprintf("%v", a) == fmt.Sprintf("%v", b)
}

func compareNumeric(fieldValue interface{}, expectedStr string, cmp func(float64, float64) bool) bool {
	fieldFloat, ok1 := toFloat(fieldValue)
	expectedFloat, err := parseFloat(expectedStr)
	ok2 := (err == nil)

	if !ok1 || !ok2 {
		return false
	}

	return cmp(fieldFloat, expectedFloat)
}

func toFloat(v interface{}) (float64, bool) {
	switch val := v.(type) {
	case float64:
		return val, true
	case float32:
		return float64(val), true
	case int:
		return float64(val), true
	case int64:
		return float64(val), true
	case int32:
		return float64(val), true
	default:
		return 0, false
	}
}
