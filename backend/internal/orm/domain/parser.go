package domain

import (
	"fmt"
	"strings"
)

// Domain represents a domain expression
type Domain []interface{}

// Operator represents a domain operator
type Operator string

const (
	OpEqual          Operator = "="
	OpNotEqual       Operator = "!="
	OpGreater        Operator = ">"
	OpLess           Operator = "<"
	OpGreaterEqual   Operator = ">="
	OpLessEqual      Operator = "<="
	OpLike           Operator = "like"
	OpILike          Operator = "ilike"
	OpIn             Operator = "in"
	OpNotIn          Operator = "not in"
	OpChildOf        Operator = "child_of"
	OpParentOf       Operator = "parent_of"
)

// LogicalOp represents a logical operator
type LogicalOp string

const (
	LogicalAnd LogicalOp = "&"
	LogicalOr  LogicalOp = "|"
	LogicalNot LogicalOp = "!"
)

// Condition represents a single domain condition
type Condition struct {
	Field    string
	Operator Operator
	Value    interface{}
}

// Parse parses a domain expression into SQL WHERE clause
func Parse(domain Domain, tableAlias string) (string, []interface{}, error) {
	if len(domain) == 0 {
		return "", nil, nil
	}

	var sqlParts []string
	var args []interface{}
	var err error

	// Process domain recursively
	sqlParts, args, _, err = processDomain(domain, tableAlias, 0)
	if err != nil {
		return "", nil, err
	}

	if len(sqlParts) == 0 {
		return "", nil, nil
	}

	return strings.Join(sqlParts, " "), args, nil
}

func processDomain(domain Domain, tableAlias string, argIndex int) ([]string, []interface{}, int, error) {
	var sqlParts []string
	var args []interface{}
	currentArgIndex := argIndex

	// Handle OR operator at the beginning (e.g., ["|", cond1, cond2, cond3])
	if len(domain) > 0 {
		if op, ok := domain[0].(string); ok && op == "|" {
			// Process all conditions after the OR operator
			var conditions []string
			var allArgs []interface{}
			
			for i := 1; i < len(domain); i++ {
				item := domain[i]
				if cond, ok := item.([]interface{}); ok && len(cond) >= 3 {
					field, _ := cond[0].(string)
					opStr, _ := cond[1].(string)
					value := cond[2]

					op := Operator(opStr)
					condition := Condition{
						Field:    field,
						Operator: op,
						Value:    value,
					}

					sql, condArgs := buildCondition(condition, tableAlias, currentArgIndex)
					conditions = append(conditions, sql)
					allArgs = append(allArgs, condArgs...)
					currentArgIndex += len(condArgs)
				}
			}
			
			if len(conditions) > 0 {
				// Join conditions with OR
				orClause := "(" + strings.Join(conditions, " OR ") + ")"
				sqlParts = append(sqlParts, orClause)
				args = append(args, allArgs...)
			}
			
			return sqlParts, args, currentArgIndex, nil
		}
	}

	// Handle AND operator or default processing
	for i := 0; i < len(domain); i++ {
		item := domain[i]

		switch v := item.(type) {
		case string:
			// Logical operator
			switch v {
			case "&", "|", "!":
				// Handle in next iteration or combine with previous
				if i+1 < len(domain) {
					nextItem := domain[i+1]
					if cond, ok := nextItem.([]interface{}); ok {
						nextParts, nextArgs, newIndex, err := processDomain(cond, tableAlias, currentArgIndex)
						if err != nil {
							return nil, nil, 0, err
						}
						
						if len(sqlParts) > 0 {
							op := "AND"
							if v == "|" {
								op = "OR"
							}
							sqlParts = append(sqlParts, op)
						}
						
						sqlParts = append(sqlParts, "(")
						sqlParts = append(sqlParts, nextParts...)
						sqlParts = append(sqlParts, ")")
						args = append(args, nextArgs...)
						currentArgIndex = newIndex
						i++ // Skip next item as we processed it
					}
				}
			}

		case []interface{}:
			// Condition tuple: (field, operator, value)
			if len(v) >= 3 {
				field, _ := v[0].(string)
				opStr, _ := v[1].(string)
				value := v[2]

				op := Operator(opStr)
				cond := Condition{
					Field:    field,
					Operator: op,
					Value:    value,
				}

				if len(sqlParts) > 0 {
					sqlParts = append(sqlParts, "AND")
				}
				
				sql, condArgs := buildCondition(cond, tableAlias, currentArgIndex)
				sqlParts = append(sqlParts, sql)
				args = append(args, condArgs...)
				currentArgIndex += len(condArgs)
			}
		}
	}

	return sqlParts, args, currentArgIndex, nil
}

func buildCondition(cond Condition, tableAlias string, argIndex int) (string, []interface{}) {
	field := cond.Field
	if tableAlias != "" {
		field = fmt.Sprintf("%s.%s", tableAlias, field)
	} else {
		field = fmt.Sprintf(`"%s"`, field)
	}

	var sql string
	var args []interface{}

	switch cond.Operator {
	case OpEqual:
		if cond.Value == nil {
			sql = fmt.Sprintf("%s IS NULL", field)
		} else {
			sql = fmt.Sprintf("%s = $%d", field, argIndex+1)
			args = append(args, cond.Value)
		}

	case OpNotEqual:
		if cond.Value == nil {
			sql = fmt.Sprintf("%s IS NOT NULL", field)
		} else {
			sql = fmt.Sprintf("%s != $%d", field, argIndex+1)
			args = append(args, cond.Value)
		}

	case OpGreater:
		sql = fmt.Sprintf("%s > $%d", field, argIndex+1)
		args = append(args, cond.Value)

	case OpLess:
		sql = fmt.Sprintf("%s < $%d", field, argIndex+1)
		args = append(args, cond.Value)

	case OpGreaterEqual:
		sql = fmt.Sprintf("%s >= $%d", field, argIndex+1)
		args = append(args, cond.Value)

	case OpLessEqual:
		sql = fmt.Sprintf("%s <= $%d", field, argIndex+1)
		args = append(args, cond.Value)

	case OpLike:
		sql = fmt.Sprintf("%s LIKE $%d", field, argIndex+1)
		args = append(args, cond.Value)

	case OpILike:
		sql = fmt.Sprintf("%s ILIKE $%d", field, argIndex+1)
		args = append(args, cond.Value)

	case OpIn:
		if values, ok := cond.Value.([]interface{}); ok && len(values) > 0 {
			placeholders := make([]string, len(values))
			for i, val := range values {
				placeholders[i] = fmt.Sprintf("$%d", argIndex+i+1)
				args = append(args, val)
			}
			sql = fmt.Sprintf("%s IN (%s)", field, strings.Join(placeholders, ", "))
		} else {
			sql = "FALSE" // Empty IN clause
		}

	case OpNotIn:
		if values, ok := cond.Value.([]interface{}); ok && len(values) > 0 {
			placeholders := make([]string, len(values))
			for i, val := range values {
				placeholders[i] = fmt.Sprintf("$%d", argIndex+i+1)
				args = append(args, val)
			}
			sql = fmt.Sprintf("%s NOT IN (%s)", field, strings.Join(placeholders, ", "))
		} else {
			sql = "TRUE" // Empty NOT IN clause
		}

	case OpChildOf:
		// Recursive query for hierarchical data
		sql = fmt.Sprintf("%s IN (SELECT id FROM %s WHERE id = $%d OR parent_id = $%d)", 
			field, getTableName(field), argIndex+1, argIndex+1)
		args = append(args, cond.Value)

	case OpParentOf:
		// Recursive query for hierarchical data
		sql = fmt.Sprintf("$%d IN (SELECT id FROM %s WHERE id = %s OR parent_id = %s)",
			argIndex+1, getTableName(field), field, field)
		args = append(args, cond.Value)

	default:
		// Default to equality
		sql = fmt.Sprintf("%s = $%d", field, argIndex+1)
		args = append(args, cond.Value)
	}

	return sql, args
}

func getTableName(field string) string {
	// Extract table name from field if it contains a dot
	if strings.Contains(field, ".") {
		parts := strings.Split(field, ".")
		return parts[0]
	}
	return "" // Will need to be provided by caller
}

// ParseSimple parses a simple domain (no logical operators)
func ParseSimple(domain Domain, tableAlias string) (string, []interface{}, error) {
	var conditions []string
	var args []interface{}
	argIndex := 0

	for _, item := range domain {
		if cond, ok := item.([]interface{}); ok && len(cond) >= 3 {
			field, _ := cond[0].(string)
			opStr, _ := cond[1].(string)
			value := cond[2]

			op := Operator(opStr)
			condition := Condition{
				Field:    field,
				Operator: op,
				Value:    value,
			}

			sql, condArgs := buildCondition(condition, tableAlias, argIndex)
			conditions = append(conditions, sql)
			args = append(args, condArgs...)
			argIndex += len(condArgs)
		}
	}

	if len(conditions) == 0 {
		return "", nil, nil
	}

	return strings.Join(conditions, " AND "), args, nil
}

// Validate validates a domain expression
func Validate(domain Domain) error {
	for i, item := range domain {
		switch v := item.(type) {
		case string:
			if v != "&" && v != "|" && v != "!" {
				return fmt.Errorf("invalid logical operator at index %d: %s", i, v)
			}
		case []interface{}:
			if len(v) < 3 {
				return fmt.Errorf("invalid condition tuple at index %d: expected 3 elements, got %d", i, len(v))
			}
		default:
			return fmt.Errorf("invalid domain element at index %d: %T", i, v)
		}
	}
	return nil
}

