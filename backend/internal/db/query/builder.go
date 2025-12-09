package query

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/rs/zerolog/log"
)

// Builder is a SQL query builder
type Builder struct {
	table      string
	selectCols []string
	where      []string
	whereArgs  []interface{}
	joins      []string
	orderBy    []string
	groupBy    []string
	having     []string
	limitVal   *int
	offsetVal  *int
	args       []interface{}
	argCount   int
}

// NewBuilder creates a new query builder
func NewBuilder(table string) *Builder {
	return &Builder{
		table:      table,
		selectCols: []string{},
		where:      []string{},
		whereArgs:  []interface{}{},
		joins:      []string{},
		orderBy:    []string{},
		groupBy:    []string{},
		having:     []string{},
		args:       []interface{}{},
		argCount:   0,
	}
}

// Select adds columns to SELECT clause
func (b *Builder) Select(cols ...string) *Builder {
	b.selectCols = append(b.selectCols, cols...)
	return b
}

// Where adds a WHERE condition
func (b *Builder) Where(condition string, args ...interface{}) *Builder {
	b.where = append(b.where, condition)
	b.whereArgs = append(b.whereArgs, args...)
	return b
}

// Join adds a JOIN clause
func (b *Builder) Join(table, on string) *Builder {
	b.joins = append(b.joins, fmt.Sprintf("JOIN %s ON %s", table, on))
	return b
}

// LeftJoin adds a LEFT JOIN clause
func (b *Builder) LeftJoin(table, on string) *Builder {
	b.joins = append(b.joins, fmt.Sprintf("LEFT JOIN %s ON %s", table, on))
	return b
}

// OrderBy adds an ORDER BY clause
func (b *Builder) OrderBy(col string, direction string) *Builder {
	if direction == "" {
		direction = "ASC"
	}
	b.orderBy = append(b.orderBy, fmt.Sprintf("%s %s", col, strings.ToUpper(direction)))
	return b
}

// GroupBy adds a GROUP BY clause
func (b *Builder) GroupBy(cols ...string) *Builder {
	b.groupBy = append(b.groupBy, cols...)
	return b
}

// Having adds a HAVING clause
func (b *Builder) Having(condition string, args ...interface{}) *Builder {
	b.having = append(b.having, condition)
	b.whereArgs = append(b.whereArgs, args...)
	return b
}

// Limit sets the LIMIT clause
func (b *Builder) Limit(limit int) *Builder {
	b.limitVal = &limit
	return b
}

// Offset sets the OFFSET clause
func (b *Builder) Offset(offset int) *Builder {
	b.offsetVal = &offset
	return b
}

// BuildSelect builds a SELECT query
func (b *Builder) BuildSelect() (string, []interface{}) {
	var parts []string

	// SELECT
	if len(b.selectCols) == 0 {
		parts = append(parts, fmt.Sprintf("SELECT * FROM %s", b.table))
	} else {
		parts = append(parts, fmt.Sprintf("SELECT %s FROM %s", strings.Join(b.selectCols, ", "), b.table))
	}

	// JOINs
	if len(b.joins) > 0 {
		parts = append(parts, strings.Join(b.joins, " "))
	}

	// WHERE
	if len(b.where) > 0 {
		parts = append(parts, fmt.Sprintf("WHERE %s", strings.Join(b.where, " AND ")))
	}

	// GROUP BY
	if len(b.groupBy) > 0 {
		parts = append(parts, fmt.Sprintf("GROUP BY %s", strings.Join(b.groupBy, ", ")))
	}

	// HAVING
	if len(b.having) > 0 {
		parts = append(parts, fmt.Sprintf("HAVING %s", strings.Join(b.having, " AND ")))
	}

	// ORDER BY
	if len(b.orderBy) > 0 {
		parts = append(parts, fmt.Sprintf("ORDER BY %s", strings.Join(b.orderBy, ", ")))
	}

	// LIMIT
	if b.limitVal != nil {
		parts = append(parts, fmt.Sprintf("LIMIT %d", *b.limitVal))
	}

	// OFFSET
	if b.offsetVal != nil {
		parts = append(parts, fmt.Sprintf("OFFSET %d", *b.offsetVal))
	}

	return strings.Join(parts, " "), b.whereArgs
}

// BuildInsert builds an INSERT query
func (b *Builder) BuildInsert(data map[string]interface{}) (string, []interface{}) {
	var cols []string
	var placeholders []string
	var args []interface{}

	for col, val := range data {
		cols = append(cols, col)
		placeholders = append(placeholders, fmt.Sprintf("$%d", len(args)+1))
		args = append(args, val)
	}

	sql := fmt.Sprintf(
		"INSERT INTO %s (%s) VALUES (%s)",
		b.table,
		strings.Join(cols, ", "),
		strings.Join(placeholders, ", "),
	)

	return sql, args
}

// BuildUpdate builds an UPDATE query
func (b *Builder) BuildUpdate(data map[string]interface{}) (string, []interface{}) {
	var sets []string
	var args []interface{}

	// Build SET clause with placeholders starting from $1
	// Use sorted keys to ensure deterministic order (for debugging)
	keys := make([]string, 0, len(data))
	for col := range data {
		keys = append(keys, col)
	}
	// Sort keys for deterministic iteration
	for i := 0; i < len(keys)-1; i++ {
		for j := i + 1; j < len(keys); j++ {
			if keys[i] > keys[j] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	
	for _, col := range keys {
		val := data[col]
		// Convert value types for PostgreSQL compatibility
		convertedVal := convertValueForPostgres(val)
		sets = append(sets, fmt.Sprintf("%s = $%d", col, len(args)+1))
		args = append(args, convertedVal)
	}

	var parts []string
	parts = append(parts, fmt.Sprintf("UPDATE %s SET %s", b.table, strings.Join(sets, ", ")))

	// Build WHERE clause with placeholders continuing from SET clause
	if len(b.where) > 0 {
		// Renumber WHERE placeholders to continue from SET clause
		offset := len(args)
		whereClause := b.buildWhereWithOffset(offset)
		parts = append(parts, fmt.Sprintf("WHERE %s", whereClause))
		// Append WHERE args after SET args
		args = append(args, b.whereArgs...)
		
		// Always log for debugging
		if len(b.whereArgs) > 0 {
			finalSQL := strings.Join(parts, " ")
			placeholderCount := strings.Count(finalSQL, "$")
			log.Info().
				Int("set_args_count", offset).
				Int("where_args_count", len(b.whereArgs)).
				Int("total_args_count", len(args)).
				Int("placeholder_count_in_sql", placeholderCount).
				Strs("where_conditions", b.where).
				Str("where_clause_renumbered", whereClause).
				Str("final_sql", finalSQL).
				Msg("BuildUpdate: Placeholder renumbering - DETAILED")
		}
	}

	return strings.Join(parts, " "), args
}

// convertValueForPostgres converts values to PostgreSQL-compatible types
func convertValueForPostgres(val interface{}) interface{} {
	if val == nil {
		return nil
	}

	// Handle slices/arrays - convert to PostgreSQL array format string
	switch v := val.(type) {
	case []int:
		if len(v) == 0 {
			return nil
		}
		// Convert to PostgreSQL array format: {1,2,3}
		arrStr := "{"
		for i, item := range v {
			if i > 0 {
				arrStr += ","
			}
			arrStr += fmt.Sprintf("%d", item)
		}
		arrStr += "}"
		return arrStr
	case []int64:
		if len(v) == 0 {
			return nil
		}
		arrStr := "{"
		for i, item := range v {
			if i > 0 {
				arrStr += ","
			}
			arrStr += fmt.Sprintf("%d", item)
		}
		arrStr += "}"
		return arrStr
	case []interface{}:
		if len(v) == 0 {
			return nil
		}
		// Try to convert to int array if all elements are numbers
		intArr := make([]int, 0, len(v))
		allInts := true
		for _, item := range v {
			switch num := item.(type) {
			case int:
				intArr = append(intArr, num)
			case int64:
				intArr = append(intArr, int(num))
			case float64:
				intArr = append(intArr, int(num))
			default:
				allInts = false
				break
			}
		}
		if allInts && len(intArr) > 0 {
			arrStr := "{"
			for i, item := range intArr {
				if i > 0 {
					arrStr += ","
				}
				arrStr += fmt.Sprintf("%d", item)
			}
			arrStr += "}"
			return arrStr
		}
		// For other types, return as is (will be handled by PostgreSQL)
		return v
	}

	// Handle boolean conversion: convert int 0/1 to bool false/true
	// This handles cases where frontend sends 0/1 instead of true/false
	switch v := val.(type) {
	case int:
		// Check if this might be a boolean (0 or 1)
		// We'll convert it, but this is a heuristic - ideally we'd know the column type
		if v == 0 || v == 1 {
			// For now, we'll let PostgreSQL handle it, but convert common boolean patterns
			return v
		}
		return v
	case int8:
		return int(v)
	case int16:
		return int(v)
	case int32:
		return int(v)
	case int64:
		return v
	case float32:
		return float64(v)
	case float64:
		return v
	case bool:
		return v
	case string:
		// If string is already in PostgreSQL array format, return as is
		if len(v) > 0 && v[0] == '{' && v[len(v)-1] == '}' {
			return v
		}
		return v
	default:
		return v
	}
}

// buildWhereWithOffset renumbers placeholders in WHERE clause
func (b *Builder) buildWhereWithOffset(offset int) string {
	if len(b.where) == 0 {
		return ""
	}
	
	// Regex to match PostgreSQL placeholders like $1, $2, etc.
	placeholderRegex := regexp.MustCompile(`\$(\d+)`)
	
	// Rebuild WHERE conditions with renumbered placeholders
	result := make([]string, len(b.where))
	for i, condition := range b.where {
		// Use regex to find and replace all placeholders
		updated := placeholderRegex.ReplaceAllStringFunc(condition, func(match string) string {
			// Extract the number from $N
			numStr := match[1:] // Remove the $
			num, err := strconv.Atoi(numStr)
			if err != nil {
				return match // Return original if parsing fails
			}
			// Return renumbered placeholder
			return fmt.Sprintf("$%d", num+offset)
		})
		result[i] = updated
	}
	return strings.Join(result, " AND ")
}

// BuildDelete builds a DELETE query
func (b *Builder) BuildDelete() (string, []interface{}) {
	var parts []string
	parts = append(parts, fmt.Sprintf("DELETE FROM %s", b.table))

	if len(b.where) > 0 {
		parts = append(parts, fmt.Sprintf("WHERE %s", strings.Join(b.where, " AND ")))
	}

	return strings.Join(parts, " "), b.whereArgs
}

