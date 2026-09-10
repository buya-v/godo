package query

import (
	"reflect"
	"strings"
	"testing"
)

func TestNewBuilder(t *testing.T) {
	b := NewBuilder("users")

	if b == nil {
		t.Fatal("expected non-nil builder")
	}
	if b.table != "users" {
		t.Errorf("expected table 'users', got %s", b.table)
	}
	if len(b.selectCols) != 0 {
		t.Error("expected empty select cols")
	}
	if len(b.where) != 0 {
		t.Error("expected empty where")
	}
}

func TestBuilder_Select(t *testing.T) {
	b := NewBuilder("users").Select("id", "name", "email")

	if len(b.selectCols) != 3 {
		t.Errorf("expected 3 columns, got %d", len(b.selectCols))
	}
	if b.selectCols[0] != "id" || b.selectCols[1] != "name" || b.selectCols[2] != "email" {
		t.Errorf("unexpected columns: %v", b.selectCols)
	}
}

func TestBuilder_Select_Chained(t *testing.T) {
	b := NewBuilder("users").Select("id").Select("name").Select("email")

	if len(b.selectCols) != 3 {
		t.Errorf("expected 3 columns, got %d", len(b.selectCols))
	}
}

func TestBuilder_Where(t *testing.T) {
	b := NewBuilder("users").Where("id = $1", 42)

	if len(b.where) != 1 {
		t.Errorf("expected 1 where condition, got %d", len(b.where))
	}
	if b.where[0] != "id = $1" {
		t.Errorf("expected 'id = $1', got %s", b.where[0])
	}
	if len(b.whereArgs) != 1 {
		t.Errorf("expected 1 where arg, got %d", len(b.whereArgs))
	}
	if b.whereArgs[0] != 42 {
		t.Errorf("expected arg 42, got %v", b.whereArgs[0])
	}
}

func TestBuilder_Where_Multiple(t *testing.T) {
	b := NewBuilder("users").
		Where("id = $1", 42).
		Where("active = $2", true)

	if len(b.where) != 2 {
		t.Errorf("expected 2 where conditions, got %d", len(b.where))
	}
	if len(b.whereArgs) != 2 {
		t.Errorf("expected 2 where args, got %d", len(b.whereArgs))
	}
}

func TestBuilder_Join(t *testing.T) {
	b := NewBuilder("users").Join("profiles", "users.id = profiles.user_id")

	if len(b.joins) != 1 {
		t.Errorf("expected 1 join, got %d", len(b.joins))
	}
	if b.joins[0] != "JOIN profiles ON users.id = profiles.user_id" {
		t.Errorf("unexpected join: %s", b.joins[0])
	}
}

func TestBuilder_LeftJoin(t *testing.T) {
	b := NewBuilder("users").LeftJoin("profiles", "users.id = profiles.user_id")

	if len(b.joins) != 1 {
		t.Errorf("expected 1 join, got %d", len(b.joins))
	}
	if b.joins[0] != "LEFT JOIN profiles ON users.id = profiles.user_id" {
		t.Errorf("unexpected join: %s", b.joins[0])
	}
}

func TestBuilder_OrderBy(t *testing.T) {
	tests := []struct {
		name      string
		col       string
		direction string
		expected  string
	}{
		{"asc", "name", "ASC", "name ASC"},
		{"desc", "create_date", "DESC", "create_date DESC"},
		{"lowercase", "id", "desc", "id DESC"},
		{"empty direction", "id", "", "id ASC"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := NewBuilder("users").OrderBy(tt.col, tt.direction)
			if len(b.orderBy) != 1 {
				t.Errorf("expected 1 order by, got %d", len(b.orderBy))
			}
			if b.orderBy[0] != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, b.orderBy[0])
			}
		})
	}
}

func TestBuilder_GroupBy(t *testing.T) {
	b := NewBuilder("orders").GroupBy("customer_id", "status")

	if len(b.groupBy) != 2 {
		t.Errorf("expected 2 group by columns, got %d", len(b.groupBy))
	}
}

func TestBuilder_Having(t *testing.T) {
	b := NewBuilder("orders").
		GroupBy("customer_id").
		Having("COUNT(*) > $1", 5)

	if len(b.having) != 1 {
		t.Errorf("expected 1 having condition, got %d", len(b.having))
	}
	if b.having[0] != "COUNT(*) > $1" {
		t.Errorf("unexpected having: %s", b.having[0])
	}
}

func TestBuilder_Limit(t *testing.T) {
	b := NewBuilder("users").Limit(10)

	if b.limitVal == nil {
		t.Fatal("expected limit to be set")
	}
	if *b.limitVal != 10 {
		t.Errorf("expected limit 10, got %d", *b.limitVal)
	}
}

func TestBuilder_Offset(t *testing.T) {
	b := NewBuilder("users").Offset(20)

	if b.offsetVal == nil {
		t.Fatal("expected offset to be set")
	}
	if *b.offsetVal != 20 {
		t.Errorf("expected offset 20, got %d", *b.offsetVal)
	}
}

func TestBuilder_BuildSelect_Simple(t *testing.T) {
	b := NewBuilder("users")
	sql, args := b.BuildSelect()

	if sql != "SELECT * FROM users" {
		t.Errorf("unexpected SQL: %s", sql)
	}
	if len(args) != 0 {
		t.Errorf("expected no args, got %d", len(args))
	}
}

func TestBuilder_BuildSelect_WithColumns(t *testing.T) {
	b := NewBuilder("users").Select("id", "name", "email")
	sql, _ := b.BuildSelect()

	if sql != "SELECT id, name, email FROM users" {
		t.Errorf("unexpected SQL: %s", sql)
	}
}

func TestBuilder_BuildSelect_WithWhere(t *testing.T) {
	b := NewBuilder("users").
		Select("id", "name").
		Where("id = $1", 42)
	sql, args := b.BuildSelect()

	if sql != "SELECT id, name FROM users WHERE id = $1" {
		t.Errorf("unexpected SQL: %s", sql)
	}
	if len(args) != 1 || args[0] != 42 {
		t.Errorf("unexpected args: %v", args)
	}
}

func TestBuilder_BuildSelect_WithMultipleWhere(t *testing.T) {
	b := NewBuilder("users").
		Where("id = $1", 42).
		Where("active = $2", true)
	sql, args := b.BuildSelect()

	if !strings.Contains(sql, "WHERE id = $1 AND active = $2") {
		t.Errorf("unexpected SQL: %s", sql)
	}
	if len(args) != 2 {
		t.Errorf("expected 2 args, got %d", len(args))
	}
}

func TestBuilder_BuildSelect_WithJoins(t *testing.T) {
	b := NewBuilder("users").
		Select("users.id", "profiles.bio").
		Join("profiles", "users.id = profiles.user_id")
	sql, _ := b.BuildSelect()

	if !strings.Contains(sql, "JOIN profiles ON users.id = profiles.user_id") {
		t.Errorf("unexpected SQL: %s", sql)
	}
}

func TestBuilder_BuildSelect_WithGroupBy(t *testing.T) {
	b := NewBuilder("orders").
		Select("customer_id", "COUNT(*) as count").
		GroupBy("customer_id")
	sql, _ := b.BuildSelect()

	if !strings.Contains(sql, "GROUP BY customer_id") {
		t.Errorf("unexpected SQL: %s", sql)
	}
}

func TestBuilder_BuildSelect_WithHaving(t *testing.T) {
	b := NewBuilder("orders").
		GroupBy("customer_id").
		Having("COUNT(*) > $1", 5)
	sql, args := b.BuildSelect()

	if !strings.Contains(sql, "HAVING COUNT(*) > $1") {
		t.Errorf("unexpected SQL: %s", sql)
	}
	if len(args) != 1 || args[0] != 5 {
		t.Errorf("unexpected args: %v", args)
	}
}

func TestBuilder_BuildSelect_WithOrderBy(t *testing.T) {
	b := NewBuilder("users").
		OrderBy("name", "ASC").
		OrderBy("create_date", "DESC")
	sql, _ := b.BuildSelect()

	if !strings.Contains(sql, "ORDER BY name ASC, create_date DESC") {
		t.Errorf("unexpected SQL: %s", sql)
	}
}

func TestBuilder_BuildSelect_WithLimitOffset(t *testing.T) {
	b := NewBuilder("users").Limit(10).Offset(20)
	sql, _ := b.BuildSelect()

	if !strings.Contains(sql, "LIMIT 10") {
		t.Errorf("expected LIMIT in SQL: %s", sql)
	}
	if !strings.Contains(sql, "OFFSET 20") {
		t.Errorf("expected OFFSET in SQL: %s", sql)
	}
}

func TestBuilder_BuildSelect_Complex(t *testing.T) {
	b := NewBuilder("orders").
		Select("customer_id", "SUM(total) as revenue").
		Join("customers", "orders.customer_id = customers.id").
		Where("orders.status = $1", "completed").
		GroupBy("customer_id").
		Having("SUM(total) > $2", 1000).
		OrderBy("revenue", "DESC").
		Limit(10)

	sql, args := b.BuildSelect()

	// Verify all parts are present
	if !strings.Contains(sql, "SELECT customer_id, SUM(total) as revenue") {
		t.Errorf("missing SELECT: %s", sql)
	}
	if !strings.Contains(sql, "JOIN customers") {
		t.Errorf("missing JOIN: %s", sql)
	}
	if !strings.Contains(sql, "WHERE orders.status = $1") {
		t.Errorf("missing WHERE: %s", sql)
	}
	if !strings.Contains(sql, "GROUP BY customer_id") {
		t.Errorf("missing GROUP BY: %s", sql)
	}
	if !strings.Contains(sql, "HAVING SUM(total) > $2") {
		t.Errorf("missing HAVING: %s", sql)
	}
	if !strings.Contains(sql, "ORDER BY revenue DESC") {
		t.Errorf("missing ORDER BY: %s", sql)
	}
	if !strings.Contains(sql, "LIMIT 10") {
		t.Errorf("missing LIMIT: %s", sql)
	}
	if len(args) != 2 {
		t.Errorf("expected 2 args, got %d", len(args))
	}
}

func TestBuilder_BuildInsert(t *testing.T) {
	b := NewBuilder("users")
	data := map[string]interface{}{
		"name":  "John",
		"email": "john@example.com",
	}
	sql, args := b.BuildInsert(data)

	if !strings.HasPrefix(sql, "INSERT INTO users") {
		t.Errorf("unexpected SQL start: %s", sql)
	}
	if !strings.Contains(sql, "VALUES") {
		t.Errorf("missing VALUES: %s", sql)
	}
	if len(args) != 2 {
		t.Errorf("expected 2 args, got %d", len(args))
	}
}

func TestBuilder_BuildUpdate(t *testing.T) {
	b := NewBuilder("users").Where("id = $1", 42)
	data := map[string]interface{}{
		"name": "Jane",
	}
	sql, args := b.BuildUpdate(data)

	if !strings.HasPrefix(sql, "UPDATE users SET") {
		t.Errorf("unexpected SQL start: %s", sql)
	}
	// Should have SET arg + WHERE arg
	if len(args) < 2 {
		t.Errorf("expected at least 2 args, got %d: %v", len(args), args)
	}
}

func TestBuilder_BuildDelete(t *testing.T) {
	b := NewBuilder("users").Where("id = $1", 42)
	sql, args := b.BuildDelete()

	if sql != "DELETE FROM users WHERE id = $1" {
		t.Errorf("unexpected SQL: %s", sql)
	}
	if len(args) != 1 || args[0] != 42 {
		t.Errorf("unexpected args: %v", args)
	}
}

func TestBuilder_BuildDelete_NoWhere(t *testing.T) {
	b := NewBuilder("users")
	sql, args := b.BuildDelete()

	if sql != "DELETE FROM users" {
		t.Errorf("unexpected SQL: %s", sql)
	}
	if len(args) != 0 {
		t.Errorf("expected no args, got %d", len(args))
	}
}

func TestConvertValueForPostgres(t *testing.T) {
	tests := []struct {
		name     string
		input    interface{}
		expected interface{}
	}{
		{"nil", nil, nil},
		{"string", "hello", "hello"},
		{"int", 42, 42},
		{"int64", int64(42), int64(42)},
		{"float64", 3.14, 3.14},
		{"bool true", true, true},
		{"bool false", false, false},
		{"int8", int8(10), int(10)},
		{"int16", int16(100), int(100)},
		{"int32", int32(1000), int(1000)},
		// float32 has precision issues, test separately
		// {"float32", float32(3.14), float64(3.14)},
		{"postgres array string", "{1,2,3}", "{1,2,3}"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := convertValueForPostgres(tt.input)
			if !reflect.DeepEqual(result, tt.expected) {
				t.Errorf("expected %v (%T), got %v (%T)", tt.expected, tt.expected, result, result)
			}
		})
	}
}

func TestConvertValueForPostgres_IntSlice(t *testing.T) {
	result := convertValueForPostgres([]int{1, 2, 3})
	expected := "{1,2,3}"
	if result != expected {
		t.Errorf("expected %s, got %v", expected, result)
	}
}

func TestConvertValueForPostgres_Int64Slice(t *testing.T) {
	result := convertValueForPostgres([]int64{10, 20, 30})
	expected := "{10,20,30}"
	if result != expected {
		t.Errorf("expected %s, got %v", expected, result)
	}
}

func TestConvertValueForPostgres_EmptySlice(t *testing.T) {
	result := convertValueForPostgres([]int{})
	if result != nil {
		t.Errorf("expected nil for empty slice, got %v", result)
	}
}

func TestConvertValueForPostgres_InterfaceSlice(t *testing.T) {
	result := convertValueForPostgres([]interface{}{1, 2, 3})
	expected := "{1,2,3}"
	if result != expected {
		t.Errorf("expected %s, got %v", expected, result)
	}
}

func TestConvertValueForPostgres_InterfaceSliceFloat(t *testing.T) {
	result := convertValueForPostgres([]interface{}{1.0, 2.0, 3.0})
	expected := "{1,2,3}"
	if result != expected {
		t.Errorf("expected %s, got %v", expected, result)
	}
}

func TestBuilder_Chaining(t *testing.T) {
	// Verify all methods return *Builder for chaining
	b := NewBuilder("users").
		Select("id", "name").
		Where("id = $1", 1).
		Join("profiles", "users.id = profiles.user_id").
		LeftJoin("settings", "users.id = settings.user_id").
		OrderBy("name", "ASC").
		GroupBy("name").
		Having("COUNT(*) > $2", 1).
		Limit(10).
		Offset(0)

	if b == nil {
		t.Error("chaining should return non-nil builder")
	}
}

func TestBuilder_buildWhereWithOffset(t *testing.T) {
	b := NewBuilder("users").
		Where("id = $1", 1).
		Where("active = $2", true)

	result := b.buildWhereWithOffset(5)

	// Placeholders should be renumbered: $1 -> $6, $2 -> $7
	if !strings.Contains(result, "$6") {
		t.Errorf("expected $6 in result: %s", result)
	}
	if !strings.Contains(result, "$7") {
		t.Errorf("expected $7 in result: %s", result)
	}
}

func TestBuilder_buildWhereWithOffset_Empty(t *testing.T) {
	b := NewBuilder("users")
	result := b.buildWhereWithOffset(5)

	if result != "" {
		t.Errorf("expected empty string, got %s", result)
	}
}

func TestConvertValueForPostgres_Float32(t *testing.T) {
	result := convertValueForPostgres(float32(3.5))
	// Just check it's converted to float64
	if _, ok := result.(float64); !ok {
		t.Errorf("expected float64, got %T", result)
	}
}
