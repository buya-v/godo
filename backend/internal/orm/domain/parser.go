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
	OpEqual        Operator = "="
	OpUnsetEqual   Operator = "=?"
	OpNotEqual     Operator = "!="
	OpGreater      Operator = ">"
	OpLess         Operator = "<"
	OpGreaterEqual Operator = ">="
	OpLessEqual    Operator = "<="
	OpLike         Operator = "like"
	OpILike        Operator = "ilike"
	OpNotLike      Operator = "not like"
	OpNotILike     Operator = "not ilike"
	OpEqualLike    Operator = "=like"
	OpEqualILike   Operator = "=ilike"
	OpIn           Operator = "in"
	OpNotIn        Operator = "not in"
	OpChildOf      Operator = "child_of"
	OpParentOf     Operator = "parent_of"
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

// FieldTypeFunc reports the ORM type of a field by name. It returns false when
// the field is not known to the caller, in which case the parser leaves the
// column uncast. Operations build one from the model's registry entries.
type FieldTypeFunc func(field string) (string, bool)

// isTextField reports whether an ORM field type stores character data, the set
// Odoo leaves uncast for LIKE-style operators (models.py _condition_to_sql).
func isTextField(fieldType string) bool {
	switch fieldType {
	case "char", "text", "html":
		return true
	default:
		return false
	}
}

// Parse parses a domain expression into SQL WHERE clause
func Parse(domain Domain, tableAlias string) (string, []interface{}, error) {
	return ParseWithFields(domain, tableAlias, nil)
}

// ParseWithFields parses a domain like Parse, using fieldType to reproduce
// Odoo's text cast for LIKE-style operators on non-text columns. A nil fieldType
// keeps the previous, uncast SQL.
func ParseWithFields(domain Domain, tableAlias string, fieldType FieldTypeFunc) (string, []interface{}, error) {
	if len(domain) == 0 {
		return "", nil, nil
	}

	var sqlParts []string
	var args []interface{}
	var err error

	// Process domain recursively
	sqlParts, args, _, err = processDomain(domain, tableAlias, 0, fieldType)
	if err != nil {
		return "", nil, err
	}

	if len(sqlParts) == 0 {
		return "", nil, nil
	}

	return strings.Join(sqlParts, " "), args, nil
}

// Operand normalizes a domain into a single parser-compatible operand whose
// dynamic type is always []interface{}.
//
// The parser inspects logical-group operands with .([]interface{}) type
// assertions, which silently fail for the named Domain type and for plain
// operator strings, so callers that embed one domain expression inside another
// must route it through Operand to keep it from being skipped. A domain reaches
// this helper in one of three shapes:
//   - prefix form, e.g. ["&", opA, opB] or ["|", leafA, leafB], which is
//     already a complete expression and is passed through as a nested group;
//   - a single leaf or group wrapped in a one-element list, which is unwrapped;
//   - several leaves implicitly ANDed, which become an explicit "&" group.
func Operand(d Domain) []interface{} {
	if len(d) == 0 {
		return []interface{}{}
	}
	if op, ok := d[0].(string); ok && (op == "&" || op == "|" || op == "!") {
		// Already a complete prefix expression.
		return []interface{}(d)
	}

	if len(d) == 1 {
		switch v := d[0].(type) {
		case Domain:
			return []interface{}(v)
		case []interface{}:
			return v
		}
	}

	operand := make([]interface{}, 0, len(d)+1)
	operand = append(operand, "&")
	for _, item := range d {
		if nested, ok := item.(Domain); ok {
			operand = append(operand, []interface{}(nested))
			continue
		}
		operand = append(operand, item)
	}
	return operand
}

func processDomain(domain Domain, tableAlias string, argIndex int, fieldType FieldTypeFunc) ([]string, []interface{}, int, error) {
	var sqlParts []string
	var args []interface{}
	currentArgIndex := argIndex

	// Odoo's domains are a flat sequence of prefix expressions that are ANDed
	// together. "&" and "|" consume exactly two operands and "!" exactly one,
	// so any expression left over after a complete one is a further term of
	// this implicit AND -- which is why ["|", a, b, c] means (a OR b) AND c
	// and not a OR b OR c.
	for i := 0; i < len(domain); {
		sql, exprArgs, next, nextArgIndex, err := processExpression(domain, i, tableAlias, currentArgIndex, fieldType)
		if err != nil {
			return nil, nil, 0, err
		}
		currentArgIndex = nextArgIndex
		i = next
		if sql == "" {
			continue
		}
		if len(sqlParts) > 0 {
			sqlParts = append(sqlParts, "AND")
		}
		sqlParts = append(sqlParts, sql)
		args = append(args, exprArgs...)
	}

	return sqlParts, args, currentArgIndex, nil
}

// processExpression compiles one prefix expression starting at tokens[i],
// returning its predicate, its bound arguments, the index just past it and the
// next argument index. The expression is either a bare operator followed by
// its operands or a list operand. A missing operand yields an empty predicate
// instead of an error so a truncated domain degrades rather than failing.
func processExpression(tokens []interface{}, i int, tableAlias string, argIndex int, fieldType FieldTypeFunc) (string, []interface{}, int, int, error) {
	if i >= len(tokens) {
		return "", nil, i, argIndex, nil
	}

	if operator, ok := logicalOperatorToken(tokens[i]); ok {
		if operator == "!" {
			operand, operandArgs, next, nextArgIndex, err := processExpression(tokens, i+1, tableAlias, argIndex, fieldType)
			if err != nil {
				return "", nil, 0, 0, err
			}
			if operand == "" {
				return "", operandArgs, next, nextArgIndex, nil
			}
			return "(NOT (" + operand + "))", operandArgs, next, nextArgIndex, nil
		}

		left, leftArgs, afterLeft, indexAfterLeft, err := processExpression(tokens, i+1, tableAlias, argIndex, fieldType)
		if err != nil {
			return "", nil, 0, 0, err
		}
		right, rightArgs, afterRight, indexAfterRight, err := processExpression(tokens, afterLeft, tableAlias, indexAfterLeft, fieldType)
		if err != nil {
			return "", nil, 0, 0, err
		}
		if left == "" {
			return right, rightArgs, afterRight, indexAfterRight, nil
		}
		if right == "" {
			return left, leftArgs, afterRight, indexAfterRight, nil
		}
		joiner := " AND "
		if operator == "|" {
			joiner = " OR "
		}
		return "(" + left + joiner + right + ")", append(leftArgs, rightArgs...), afterRight, indexAfterRight, nil
	}

	if list, ok := asOperandList(tokens[i]); ok {
		return processOperandList(list, tableAlias, argIndex, i, fieldType)
	}

	// A bare token that is not a logical operator carries no predicate of its
	// own; skip it rather than mistaking it for an operand.
	return "", nil, i + 1, argIndex, nil
}

// processOperandList compiles one list operand: a nested prefix group, a
// sequence of expressions joined by AND, or a single leaf.
func processOperandList(list []interface{}, tableAlias string, argIndex, pos int, fieldType FieldTypeFunc) (string, []interface{}, int, int, error) {
	if len(list) == 0 {
		return "", nil, pos + 1, argIndex, nil
	}

	// A nested list is one sub-expression: godo callers pass a whole domain
	// that way (Odoo rejects a nested group as an invalid leaf). It is itself
	// a flat sequence of prefix expressions joined by AND.
	if _, isOp := logicalOperatorToken(list[0]); isOp {
		return processNestedDomain(list, tableAlias, argIndex, pos, fieldType)
	}
	if _, isList := asOperandList(list[0]); isList {
		return processNestedDomain(list, tableAlias, argIndex, pos, fieldType)
	}

	if len(list) < 3 {
		return "", nil, 0, 0, fmt.Errorf("invalid domain condition: expected 3 elements, got %d", len(list))
	}

	field, _ := list[0].(string)
	operator, _ := list[1].(string)
	condition := Condition{Field: field, Operator: Operator(operator), Value: list[2]}
	sql, conditionArgs, err := buildCondition(condition, tableAlias, argIndex, fieldType)
	if err != nil {
		return "", nil, 0, 0, err
	}
	return sql, conditionArgs, pos + 1, argIndex + len(conditionArgs), nil
}

// processNestedDomain compiles a nested list as a complete domain and returns
// it as one operand of the enclosing expression.
func processNestedDomain(list []interface{}, tableAlias string, argIndex, pos int, fieldType FieldTypeFunc) (string, []interface{}, int, int, error) {
	parts, args, nextArgIndex, err := processDomain(Domain(list), tableAlias, argIndex, fieldType)
	if err != nil {
		return "", nil, 0, 0, err
	}
	if len(parts) == 0 {
		return "", nil, pos + 1, nextArgIndex, nil
	}
	if len(parts) == 1 {
		return parts[0], args, pos + 1, nextArgIndex, nil
	}
	return "(" + strings.Join(parts, " ") + ")", args, pos + 1, nextArgIndex, nil
}

// asOperandList returns the []interface{} behind a list-shaped operand. The
// named Domain type is accepted too because callers sometimes embed it without
// going through Operand.
func asOperandList(value interface{}) ([]interface{}, bool) {
	switch typed := value.(type) {
	case []interface{}:
		return typed, true
	case Domain:
		return []interface{}(typed), true
	default:
		return nil, false
	}
}

// logicalOperatorToken reports whether a value is a bare logical operator.
func logicalOperatorToken(value interface{}) (string, bool) {
	token, ok := value.(string)
	if !ok {
		return "", false
	}
	switch token {
	case "&", "|", "!":
		return token, true
	default:
		return "", false
	}
}

// isFalseLiteral reports whether a domain value is the boolean false that Odoo
// uses to mean "empty", as opposed to a zero-valued string or number.
func isFalseLiteral(value interface{}) bool {
	boolean, isBool := value.(bool)
	return isBool && !boolean
}

// falsyPredicate renders Odoo's notion of an empty field without binding a
// typed parameter: NULL, the empty string, or boolean false. Comparing the
// column's text rendering keeps one expression correct across boolean, text and
// numeric columns.
func falsyPredicate(field string) string {
	return fmt.Sprintf("(%s IS NULL OR %s::text = '' OR %s::text = 'false')", field, field, field)
}

// inlineInListLimit is the point past which an integer IN list is passed as a
// single array parameter rather than one placeholder per element. Small lists
// keep the inline form so existing behaviour and query plans are unchanged.
const inlineInListLimit = 100

// toInt64Slice reports whether every value is an integer, returning them as the
// slice a driver encodes into a PostgreSQL int array.
func toInt64Slice(values []interface{}) ([]int64, bool) {
	out := make([]int64, 0, len(values))
	for _, value := range values {
		switch typed := value.(type) {
		case int64:
			out = append(out, typed)
		case int32:
			out = append(out, int64(typed))
		case int:
			out = append(out, int64(typed))
		default:
			return nil, false
		}
	}
	return out, true
}

// Odoo's substring-match operators (`like`, `ilike`, `not like`, `not ilike`)
// follow three rules from models.py _condition_to_sql, all checked against the
// pinned reference by the differential suite:
//
//   - the value is always wrapped as %value%. A `%` or `_` inside it stays a
//     wildcard; it does not switch the wrapping off (godo used to skip the
//     wrapping for such values, so `ilike "_labs@"` matched only a whole
//     five-character-plus string);
//   - an empty value makes the term TRUE for like/ilike and FALSE for
//     not like/not ilike;
//   - a negative operator with a non-empty value also matches NULL, as
//     `(field NOT ILIKE ... OR field IS NULL)`. Without it `website not ilike
//     "x"` dropped every record that has no website.
//
// `=like`/`=ilike` are different operators and take the value as an exact
// pattern; they do not go through here.
func wildcardPattern(value interface{}) string {
	return "%" + fmt.Sprintf("%v", value) + "%"
}

// likeValueIsEmpty reports Odoo's `not value` for a substring-match operand.
func likeValueIsEmpty(value interface{}) bool {
	switch v := value.(type) {
	case nil:
		return true
	case bool:
		return !v
	case string:
		return v == ""
	}
	return false
}

// likeLeftOperand renders the left side of a LIKE-style comparison. Odoo's
// _condition_to_sql casts the column to text when the field type is not
// char/text/html because PostgreSQL has no ~~ operator between text and an
// integer; without it `id ilike '5'` fails with SQLSTATE 42883. A nil or
// unknown field type keeps the column uncast, which preserves the SQL callers
// that have no registry metadata.
func likeLeftOperand(field, fieldName string, fieldType FieldTypeFunc) string {
	if fieldType == nil {
		return field
	}
	typ, known := fieldType(fieldName)
	if !known || isTextField(typ) {
		return field
	}
	return fmt.Sprintf("(%s)::text", field)
}

// buildLikeCondition renders like/ilike/not like/not ilike per the rules above.
func buildLikeCondition(left, field, sqlOperator string, negative bool, value interface{}, argIndex int) (string, []interface{}) {
	if likeValueIsEmpty(value) {
		if negative {
			return "FALSE", nil
		}
		return "TRUE", nil
	}
	condition := fmt.Sprintf("%s %s $%d", left, sqlOperator, argIndex+1)
	if negative {
		condition = fmt.Sprintf("(%s OR %s IS NULL)", condition, field)
	}
	return condition, []interface{}{wildcardPattern(value)}
}

func buildCondition(cond Condition, tableAlias string, argIndex int, fieldType FieldTypeFunc) (string, []interface{}, error) {
	field := cond.Field
	if tableAlias != "" {
		field = fmt.Sprintf("%s.%s", tableAlias, field)
	} else {
		field = fmt.Sprintf(`"%s"`, field)
	}

	var sql string
	var args []interface{}

	// Odoo casts a non-text column before a substring match; compute the left
	// operand once so every LIKE-style operator shares the rule.
	likeLeft := likeLeftOperand(field, cond.Field, fieldType)

	switch cond.Operator {
	case OpEqual:
		if cond.Value == nil {
			sql = fmt.Sprintf("%s IS NULL", field)
		} else if isFalseLiteral(cond.Value) {
			// Odoo spells "this field is empty" as `field = False`, for every
			// column type. Binding the boolean directly works for a boolean
			// column but makes the driver fail on a text one ("unable to encode
			// false into text format"), so the comparison is made on the text
			// rendering, which is well defined for both.
			sql = falsyPredicate(field)
		} else {
			sql = fmt.Sprintf("%s = $%d", field, argIndex+1)
			args = append(args, cond.Value)
		}

	case OpUnsetEqual:
		// Odoo's =? is a conditional equality: falsey values impose no
		// restriction, while non-falsey values behave like '='.
		if isFalseyDomainValue(cond.Value) {
			sql = "TRUE"
		} else {
			sql = fmt.Sprintf("%s = $%d", field, argIndex+1)
			args = append(args, cond.Value)
		}

	case OpNotEqual:
		if cond.Value == nil {
			sql = fmt.Sprintf("%s IS NOT NULL", field)
		} else if isFalseLiteral(cond.Value) {
			// The mirror of the `= False` case: everything that is not empty.
			sql = fmt.Sprintf("NOT (%s)", falsyPredicate(field))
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
		var likeArgs []interface{}
		sql, likeArgs = buildLikeCondition(likeLeft, field, "LIKE", false, cond.Value, argIndex)
		args = append(args, likeArgs...)

	case OpEqualLike:
		sql = fmt.Sprintf("%s LIKE $%d", likeLeft, argIndex+1)
		args = append(args, cond.Value)

	case OpILike:
		var likeArgs []interface{}
		sql, likeArgs = buildLikeCondition(likeLeft, field, "ILIKE", false, cond.Value, argIndex)
		args = append(args, likeArgs...)

	case OpEqualILike:
		sql = fmt.Sprintf("%s ILIKE $%d", likeLeft, argIndex+1)
		args = append(args, cond.Value)

	case OpNotLike:
		var likeArgs []interface{}
		sql, likeArgs = buildLikeCondition(likeLeft, field, "NOT LIKE", true, cond.Value, argIndex)
		args = append(args, likeArgs...)

	case OpNotILike:
		var likeArgs []interface{}
		sql, likeArgs = buildLikeCondition(likeLeft, field, "NOT ILIKE", true, cond.Value, argIndex)
		args = append(args, likeArgs...)

	case OpIn:
		if values, ok := toInterfaceSlice(cond.Value); ok && len(values) > 0 {
			// A long id list -- which relational traversal produces, since it
			// resolves the related records first -- would bind one parameter
			// per element and hit the driver's 65535-parameter ceiling. An
			// integer list is passed as a single array parameter instead;
			// `= ANY($1)` is equivalent to `IN (...)` in PostgreSQL.
			if integers, allInts := toInt64Slice(values); allInts && len(values) > inlineInListLimit {
				sql = fmt.Sprintf("%s = ANY($%d)", field, argIndex+1)
				args = append(args, integers)
				break
			}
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
		if values, ok := toInterfaceSlice(cond.Value); ok && len(values) > 0 {
			// Same parameter-ceiling reasoning as OpIn above.
			if integers, allInts := toInt64Slice(values); allInts && len(values) > inlineInListLimit {
				sql = fmt.Sprintf("NOT (%s = ANY($%d))", field, argIndex+1)
				args = append(args, integers)
				break
			}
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
		// Odoo's child_of includes all descendants, not only direct children.
		table := getTableName(field)
		if table == "" {
			return "", nil, fmt.Errorf("child_of requires a qualified model table")
		}
		sql = fmt.Sprintf("%s IN (WITH RECURSIVE descendants AS (SELECT id FROM %s WHERE id = $%d UNION ALL SELECT child.id FROM %s child JOIN descendants parent ON child.parent_id = parent.id) SELECT id FROM descendants)", field, table, argIndex+1, table)
		args = append(args, cond.Value)

	case OpParentOf:
		table := getTableName(field)
		if table == "" {
			return "", nil, fmt.Errorf("parent_of requires a qualified model table")
		}
		sql = fmt.Sprintf("%s IN (WITH RECURSIVE ancestors AS (SELECT id, parent_id FROM %s WHERE id = $%d UNION ALL SELECT parent.id, parent.parent_id FROM %s parent JOIN ancestors child ON child.parent_id = parent.id) SELECT id FROM ancestors)", field, table, argIndex+1, table)
		args = append(args, cond.Value)

	default:
		return "", nil, fmt.Errorf("invalid operator: %s", cond.Operator)
	}

	return sql, args, nil
}

func isFalseyDomainValue(value interface{}) bool {
	if value == nil {
		return true
	}
	switch v := value.(type) {
	case bool:
		return !v
	case string:
		return v == ""
	case int:
		return v == 0
	case int64:
		return v == 0
	case float64:
		return v == 0
	}
	return false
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
	return ParseSimpleWithFields(domain, tableAlias, nil)
}

// ParseSimpleWithFields parses a simple domain with LIKE-style type awareness.
func ParseSimpleWithFields(domain Domain, tableAlias string, fieldType FieldTypeFunc) (string, []interface{}, error) {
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

			sql, condArgs, err := buildCondition(condition, tableAlias, argIndex, fieldType)
			if err != nil {
				return "", nil, err
			}
			conditions = append(conditions, sql)
			args = append(args, condArgs...)
			argIndex += len(condArgs)
		} else if cond, ok := item.([]interface{}); ok && len(cond) > 0 && len(cond) < 3 {
			return "", nil, fmt.Errorf("invalid domain condition: expected 3 elements, got %d", len(cond))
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

// toInterfaceSlice converts various slice types to []interface{}
func toInterfaceSlice(val interface{}) ([]interface{}, bool) {
	if val == nil {
		return nil, false
	}
	switch v := val.(type) {
	case []interface{}:
		return v, true
	case []int64:
		res := make([]interface{}, len(v))
		for i, x := range v {
			res[i] = x
		}
		return res, true
	case []int:
		res := make([]interface{}, len(v))
		for i, x := range v {
			res[i] = x
		}
		return res, true
	case []string:
		res := make([]interface{}, len(v))
		for i, x := range v {
			res[i] = x
		}
		return res, true
	case []float64:
		res := make([]interface{}, len(v))
		for i, x := range v {
			res[i] = x
		}
		return res, true
	default:
		return nil, false
	}
}
