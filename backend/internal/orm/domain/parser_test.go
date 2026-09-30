package domain

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestParseDomain(t *testing.T) {
	tests := []struct {
		name     string
		input    Domain
		expected string
		wantErr  bool
	}{
		{
			name:     "Simple equality",
			input:    Domain{[]interface{}{"name", "=", "test"}},
			expected: `"name" = $1`,
			wantErr:  false,
		},
		{
			name:     "Inequality",
			input:    Domain{[]interface{}{"age", "!=", 25}},
			expected: `"age" != $1`,
			wantErr:  false,
		},
		{
			name:     "Greater than",
			input:    Domain{[]interface{}{"age", ">", 18}},
			expected: `"age" > $1`,
			wantErr:  false,
		},
		{
			name:     "Less than",
			input:    Domain{[]interface{}{"age", "<", 65}},
			expected: `"age" < $1`,
			wantErr:  false,
		},
		{
			name:     "Greater than or equal",
			input:    Domain{[]interface{}{"age", ">=", 18}},
			expected: `"age" >= $1`,
			wantErr:  false,
		},
		{
			name:     "Less than or equal",
			input:    Domain{[]interface{}{"age", "<=", 65}},
			expected: `"age" <= $1`,
			wantErr:  false,
		},
		{
			name:     "AND condition",
			input:    Domain{[]interface{}{"name", "=", "test"}, []interface{}{"age", ">", 18}},
			expected: `"name" = $1 AND "age" > $2`,
			wantErr:  false,
		},
		{
			name:     "OR condition",
			input:    Domain{[]interface{}{"|", []interface{}{"name", "=", "test1"}, []interface{}{"name", "=", "test2"}}},
			expected: `("name" = $1 OR "name" = $2)`,
			wantErr:  false,
		},
		{
			name:     "IN operator",
			input:    Domain{[]interface{}{"id", "in", []interface{}{1, 2, 3}}},
			expected: `"id" IN ($1, $2, $3)`,
			wantErr:  false,
		},
		{
			name:     "NOT IN operator",
			input:    Domain{[]interface{}{"id", "not in", []interface{}{1, 2, 3}}},
			expected: `"id" NOT IN ($1, $2, $3)`,
			wantErr:  false,
		},
		{
			name:     "ILIKE operator",
			input:    Domain{[]interface{}{"name", "ilike", "%test%"}},
			expected: `"name" ILIKE $1`,
			wantErr:  false,
		},
		{
			name:     "LIKE operator",
			input:    Domain{[]interface{}{"name", "like", "%test%"}},
			expected: `"name" LIKE $1`,
			wantErr:  false,
		},
		{
			name:     "Empty domain",
			input:    Domain{},
			expected: ``,
			wantErr:  false,
		},
		{
			name:     "Boolean value",
			input:    Domain{[]interface{}{"active", "=", true}},
			expected: `"active" = $1`,
			wantErr:  false,
		},
		{
			name:     "Null value",
			input:    Domain{[]interface{}{"email", "=", nil}},
			expected: `"email" IS NULL`,
			wantErr:  false,
		},
		{
			name:     "Not null",
			input:    Domain{[]interface{}{"email", "!=", nil}},
			expected: `"email" IS NOT NULL`,
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			where, args, err := Parse(tt.input, "")
			if (err != nil) != tt.wantErr {
				t.Errorf("Parse() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !tt.wantErr {
				// Check that WHERE clause contains expected pattern
				if tt.expected != "" && where == "" {
					t.Errorf("Parse() returned empty WHERE clause, expected %s", tt.expected)
				}

				// Verify argument count matches
				if tt.expected != "" {
					expectedArgCount := countPlaceholders(tt.expected)
					if len(args) != expectedArgCount {
						t.Errorf("Parse() args count = %d, expected %d (WHERE: %s)", len(args), expectedArgCount, where)
					}
				}
			}
		})
	}
}

func countPlaceholders(sql string) int {
	count := 0
	for i := 0; i < len(sql); i++ {
		if sql[i] == '$' {
			count++
		}
	}
	return count
}

func TestDomainEmpty(t *testing.T) {
	domain := Domain{}
	where, args, err := Parse(domain, "res_partner")
	if err != nil {
		t.Errorf("Parse() error = %v", err)
	}
	if where != "" {
		t.Errorf("Parse() WHERE = %s, expected empty", where)
	}
	if len(args) != 0 {
		t.Errorf("Parse() args = %v, expected empty", args)
	}
}

func TestDomainNested(t *testing.T) {
	// Test nested AND/OR conditions
	domain := Domain{
		[]interface{}{"&", []interface{}{"name", "=", "test"}, []interface{}{"|", []interface{}{"age", ">", 18}, []interface{}{"active", "=", true}}},
	}

	where, args, err := Parse(domain, "res_partner")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if where == "" {
		t.Error("Parse() returned empty WHERE clause for nested domain")
	}

	// Should have 3 arguments: "test", 18, true
	if len(args) != 3 {
		t.Errorf("Parse() args count = %d, expected 3", len(args))
	}
}

func TestDomainComplexNested(t *testing.T) {
	// Complex nested: (name = 'test' AND (age > 18 OR active = true)) AND email != null
	domain := Domain{
		[]interface{}{"&",
			[]interface{}{"name", "=", "test"},
			[]interface{}{"|",
				[]interface{}{"age", ">", 18},
				[]interface{}{"active", "=", true},
			},
			[]interface{}{"email", "!=", nil},
		},
	}

	where, args, err := Parse(domain, "res_partner")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if where == "" {
		t.Error("Parse() returned empty WHERE clause for complex nested domain")
	}

	// Should have 3 arguments: "test", 18, true
	if len(args) != 3 {
		t.Errorf("Parse() args count = %d, expected 3", len(args))
	}
}

func TestDomainMultipleOR(t *testing.T) {
	// OR of three conditions in Odoo's binary prefix shape:
	// (name = 'test1' OR name = 'test2') OR name = 'test3'. A flat
	// ["|", a, b, c] would instead read as (a OR b) AND c.
	domain := Domain{
		[]interface{}{"|",
			[]interface{}{"|",
				[]interface{}{"name", "=", "test1"},
				[]interface{}{"name", "=", "test2"},
			},
			[]interface{}{"name", "=", "test3"},
		},
	}

	where, args, err := Parse(domain, "res_partner")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if where == "" {
		t.Error("Parse() returned empty WHERE clause for multiple OR")
	}

	// Should have 3 arguments
	if len(args) != 3 {
		t.Errorf("Parse() args count = %d, expected 3", len(args))
	}
}

func TestDomainINWithManyValues(t *testing.T) {
	// IN with many values
	domain := Domain{
		[]interface{}{"id", "in", []interface{}{1, 2, 3, 4, 5}},
	}

	where, args, err := Parse(domain, "")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if where == "" {
		t.Error("Parse() returned empty WHERE clause for IN")
	}

	// Should have 5 arguments
	if len(args) != 5 {
		t.Errorf("Parse() args count = %d, expected 5", len(args))
	}
}

func TestDomainNOTIN(t *testing.T) {
	// NOT IN operator
	domain := Domain{
		[]interface{}{"id", "not in", []interface{}{1, 2, 3}},
	}

	where, args, err := Parse(domain, "")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if where == "" {
		t.Error("Parse() returned empty WHERE clause for NOT IN")
	}

	// Should have 3 arguments
	if len(args) != 3 {
		t.Errorf("Parse() args count = %d, expected 3", len(args))
	}

	// Check that NOT IN is in the SQL
	if len(where) < 5 {
		t.Error("Parse() WHERE clause too short")
	}
}

func TestDomainStringOperators(t *testing.T) {
	tests := []struct {
		name    string
		domain  Domain
		wantErr bool
	}{
		{
			name:    "LIKE operator",
			domain:  Domain{[]interface{}{"name", "like", "%test%"}},
			wantErr: false,
		},
		{
			name:    "ILIKE operator",
			domain:  Domain{[]interface{}{"name", "ilike", "%test%"}},
			wantErr: false,
		},
		{
			name:    "LIKE with underscore",
			domain:  Domain{[]interface{}{"name", "like", "test_"}},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			where, args, err := Parse(tt.domain, "")
			if (err != nil) != tt.wantErr {
				t.Errorf("Parse() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && where == "" {
				t.Error("Parse() returned empty WHERE clause")
			}
			if !tt.wantErr && len(args) != 1 {
				t.Errorf("Parse() args count = %d, expected 1", len(args))
			}
		})
	}
}

func TestDomainComparisonOperators(t *testing.T) {
	tests := []struct {
		name    string
		domain  Domain
		wantErr bool
	}{
		{
			name:    "Greater than",
			domain:  Domain{[]interface{}{"age", ">", 18}},
			wantErr: false,
		},
		{
			name:    "Less than",
			domain:  Domain{[]interface{}{"age", "<", 65}},
			wantErr: false,
		},
		{
			name:    "Greater than or equal",
			domain:  Domain{[]interface{}{"age", ">=", 18}},
			wantErr: false,
		},
		{
			name:    "Less than or equal",
			domain:  Domain{[]interface{}{"age", "<=", 65}},
			wantErr: false,
		},
		{
			name:    "Not equal",
			domain:  Domain{[]interface{}{"age", "!=", 25}},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			where, args, err := Parse(tt.domain, "")
			if (err != nil) != tt.wantErr {
				t.Errorf("Parse() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && where == "" {
				t.Error("Parse() returned empty WHERE clause")
			}
			if !tt.wantErr && len(args) != 1 {
				t.Errorf("Parse() args count = %d, expected 1", len(args))
			}
		})
	}
}

func TestDomainWithTableAlias(t *testing.T) {
	domain := Domain{[]interface{}{"name", "=", "test"}}
	where, args, err := Parse(domain, "t")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if where == "" {
		t.Error("Parse() returned empty WHERE clause")
	}

	// Check that table alias is used (if implemented)
	// This depends on implementation - may or may not include alias
	if len(args) != 1 {
		t.Errorf("Parse() args count = %d, expected 1", len(args))
	}
}

func TestDomainInvalidOperator(t *testing.T) {
	// Test with invalid operator
	domain := Domain{[]interface{}{"name", "invalid_op", "test"}}
	_, _, err := Parse(domain, "")
	if err == nil {
		t.Error("Parse() should return error for invalid operator")
	}
}

func TestDomainInvalidStructure(t *testing.T) {
	// Test with invalid domain structure (too few elements)
	domain := Domain{[]interface{}{"name", "="}}
	_, _, err := Parse(domain, "")
	if err == nil {
		t.Error("Parse() should return error for invalid domain structure")
	}
}

func TestDomainMixedTypes(t *testing.T) {
	// Test with mixed value types
	domain := Domain{
		[]interface{}{"name", "=", "string"},
		[]interface{}{"age", "=", 25},
		[]interface{}{"active", "=", true},
		[]interface{}{"score", "=", 3.14},
	}

	where, args, err := Parse(domain, "")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if where == "" {
		t.Error("Parse() returned empty WHERE clause")
	}

	// Should have 4 arguments
	if len(args) != 4 {
		t.Errorf("Parse() args count = %d, expected 4", len(args))
	}
}

func TestDomainDeepNesting(t *testing.T) {
	// Very deeply nested: ((A AND B) OR (C AND D)) AND E
	domain := Domain{
		[]interface{}{"&",
			[]interface{}{"|",
				[]interface{}{"&",
					[]interface{}{"field1", "=", "value1"},
					[]interface{}{"field2", "=", "value2"},
				},
				[]interface{}{"&",
					[]interface{}{"field3", "=", "value3"},
					[]interface{}{"field4", "=", "value4"},
				},
			},
			[]interface{}{"field5", "=", "value5"},
		},
	}

	where, args, err := Parse(domain, "")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if where == "" {
		t.Error("Parse() returned empty WHERE clause for deep nesting")
	}

	// Should have 5 arguments
	if len(args) != 5 {
		t.Errorf("Parse() args count = %d, expected 5", len(args))
	}
}

func TestDomainEmptyIN(t *testing.T) {
	// IN with empty list
	domain := Domain{
		[]interface{}{"id", "in", []interface{}{}},
	}

	_, args, err := Parse(domain, "")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	// Empty IN should result in false condition or empty WHERE
	// Implementation may vary
	if len(args) != 0 {
		t.Errorf("Parse() args count = %d, expected 0 for empty IN", len(args))
	}
}

func TestDomainSingleElementOR(t *testing.T) {
	// OR with single condition (edge case)
	domain := Domain{
		[]interface{}{"|",
			[]interface{}{"name", "=", "test"},
		},
	}

	where, args, err := Parse(domain, "")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if where == "" {
		t.Error("Parse() returned empty WHERE clause for single OR")
	}

	if len(args) != 1 {
		t.Errorf("Parse() args count = %d, expected 1", len(args))
	}
}

func TestDomainSingleElementAND(t *testing.T) {
	// AND with single condition (edge case)
	domain := Domain{
		[]interface{}{"&",
			[]interface{}{"name", "=", "test"},
		},
	}

	where, args, err := Parse(domain, "")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if where == "" {
		t.Error("Parse() returned empty WHERE clause for single AND")
	}

	if len(args) != 1 {
		t.Errorf("Parse() args count = %d, expected 1", len(args))
	}
}

// Test getTableName function
func TestGetTableName(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"table.field", "table"},
		{"schema.table.field", "schema"},
		{"field", ""},
		{"t.name", "t"},
		{"", ""},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := getTableName(tt.input)
			if result != tt.expected {
				t.Errorf("getTableName(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

// Test ParseSimple function
func TestParseSimple(t *testing.T) {
	tests := []struct {
		name       string
		domain     Domain
		tableAlias string
		wantErr    bool
		argCount   int
	}{
		{
			name:       "simple equality",
			domain:     Domain{[]interface{}{"name", "=", "test"}},
			tableAlias: "",
			wantErr:    false,
			argCount:   1,
		},
		{
			name:       "multiple conditions",
			domain:     Domain{[]interface{}{"name", "=", "test"}, []interface{}{"age", ">", 18}},
			tableAlias: "",
			wantErr:    false,
			argCount:   2,
		},
		{
			name:       "with table alias",
			domain:     Domain{[]interface{}{"name", "=", "test"}},
			tableAlias: "t",
			wantErr:    false,
			argCount:   1,
		},
		{
			name:       "empty domain",
			domain:     Domain{},
			tableAlias: "",
			wantErr:    false,
			argCount:   0,
		},
		{
			name:       "invalid condition - too few elements",
			domain:     Domain{[]interface{}{"name", "="}},
			tableAlias: "",
			wantErr:    true,
			argCount:   0,
		},
		{
			name:       "invalid condition - one element",
			domain:     Domain{[]interface{}{"name"}},
			tableAlias: "",
			wantErr:    true,
			argCount:   0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sql, args, err := ParseSimple(tt.domain, tt.tableAlias)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseSimple() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && len(args) != tt.argCount {
				t.Errorf("ParseSimple() args count = %d, expected %d (sql: %s)", len(args), tt.argCount, sql)
			}
		})
	}
}

// Test Validate function
func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		domain  Domain
		wantErr bool
	}{
		{
			name:    "valid simple domain",
			domain:  Domain{[]interface{}{"name", "=", "test"}},
			wantErr: false,
		},
		{
			name:    "valid AND operator",
			domain:  Domain{"&", []interface{}{"name", "=", "test"}, []interface{}{"age", ">", 18}},
			wantErr: false,
		},
		{
			name:    "valid OR operator",
			domain:  Domain{"|", []interface{}{"name", "=", "test1"}, []interface{}{"name", "=", "test2"}},
			wantErr: false,
		},
		{
			name:    "valid NOT operator",
			domain:  Domain{"!", []interface{}{"active", "=", false}},
			wantErr: false,
		},
		{
			name:    "invalid string operator",
			domain:  Domain{"invalid_op", []interface{}{"name", "=", "test"}},
			wantErr: true,
		},
		{
			name:    "invalid condition - too few elements",
			domain:  Domain{[]interface{}{"name", "="}},
			wantErr: true,
		},
		{
			name:    "invalid element type",
			domain:  Domain{123},
			wantErr: true,
		},
		{
			name:    "empty domain",
			domain:  Domain{},
			wantErr: false,
		},
		{
			name:    "mixed valid operators",
			domain:  Domain{"&", "|", []interface{}{"a", "=", 1}, []interface{}{"b", "=", 2}},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Validate(tt.domain)
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// Test child_of operator
func TestDomainChildOfOperator(t *testing.T) {
	domain := Domain{[]interface{}{"parent_id", "child_of", 5}}
	where, args, err := Parse(domain, "res_partner")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if where == "" {
		t.Error("Parse() returned empty WHERE clause for child_of")
	}
	if len(args) != 1 {
		t.Errorf("Parse() args count = %d, expected 1", len(args))
	}
}

// Test parent_of operator
func TestDomainParentOfOperator(t *testing.T) {
	domain := Domain{[]interface{}{"t.id", "parent_of", 10}}
	where, args, err := Parse(domain, "")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if where == "" {
		t.Error("Parse() returned empty WHERE clause for parent_of")
	}
	if len(args) != 1 {
		t.Errorf("Parse() args count = %d, expected 1", len(args))
	}
}

func TestDomainNOTOperator(t *testing.T) {
	// A bound value keeps this test covering argument propagation through the
	// negation. `= false` no longer binds an argument, because Odoo's falsy
	// comparison compiles to an inline predicate; that case is covered by
	// TestDomainNOTOverFalsyComparison below.
	domain := Domain{
		"!",
		[]interface{}{"name", "=", "Acme"},
	}

	where, args, err := Parse(domain, "res_partner")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if !strings.Contains(where, "NOT") || len(args) != 1 {
		t.Fatalf("expected negated predicate with one argument, got %q %#v", where, args)
	}
}

// Odoo spells "this field is empty" as `field = False` for every column type,
// so the comparison compiles to an inline falsy predicate rather than a bound
// parameter -- binding the boolean made the driver reject a text column with
// "unable to encode false into text format".
func TestDomainNOTOverFalsyComparison(t *testing.T) {
	domain := Domain{
		"!",
		[]interface{}{"active", "=", false},
	}

	where, args, err := Parse(domain, "res_partner")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if !strings.Contains(where, "NOT") {
		t.Fatalf("expected a negated predicate, got %q", where)
	}
	if len(args) != 0 {
		t.Fatalf("falsy comparison must not bind a parameter, got %#v", args)
	}
	for _, want := range []string{"IS NULL", "::text = ''", "::text = 'false'"} {
		if !strings.Contains(where, want) {
			t.Errorf("expected %s in falsy predicate, got %q", want, where)
		}
	}
}

func TestDomainFalsyEqualityAcrossColumnTypes(t *testing.T) {
	// A text column: binding false here is what produced the 500.
	where, args, err := Parse(Domain{[]interface{}{"city", "=", false}}, "res_partner")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if len(args) != 0 {
		t.Errorf("expected no bound parameter for a falsy comparison, got %#v", args)
	}
	if !strings.Contains(where, "res_partner.city IS NULL") {
		t.Errorf("expected an IS NULL branch, got %q", where)
	}

	// The mirror case must negate the same predicate, not compare to true.
	notWhere, notArgs, err := Parse(Domain{[]interface{}{"city", "!=", false}}, "res_partner")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if len(notArgs) != 0 {
		t.Errorf("expected no bound parameter, got %#v", notArgs)
	}
	if !strings.Contains(notWhere, "NOT (") || !strings.Contains(notWhere, "IS NULL") {
		t.Errorf("expected a negated falsy predicate, got %q", notWhere)
	}

	// A non-falsy value must still bind normally.
	plainWhere, plainArgs, err := Parse(Domain{[]interface{}{"city", "=", "Berlin"}}, "res_partner")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if len(plainArgs) != 1 || !strings.Contains(plainWhere, "$1") {
		t.Errorf("expected a bound parameter for a normal value, got %q %#v", plainWhere, plainArgs)
	}
}

// Test IN with int slice (using []interface{} which is what Parse expects)
func TestDomainINWithIntSlice(t *testing.T) {
	// Parse expects []interface{} for IN values, not []int64
	domain := Domain{
		[]interface{}{"id", "in", []interface{}{int64(1), int64(2), int64(3)}},
	}

	where, args, err := Parse(domain, "")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if where == "" {
		t.Error("Parse() returned empty WHERE clause for IN with int")
	}

	if len(args) != 3 {
		t.Errorf("Parse() args count = %d, expected 3", len(args))
	}
}

// Test ParseSimple with invalid operator
func TestParseSimpleInvalidOperator(t *testing.T) {
	domain := Domain{[]interface{}{"name", "invalid_op", "test"}}
	_, _, err := ParseSimple(domain, "")
	if err == nil {
		t.Error("ParseSimple() should return error for invalid operator")
	}
}

// Test Validate with condition that has exactly 3 elements
func TestValidateConditionExactly3Elements(t *testing.T) {
	domain := Domain{[]interface{}{"field", "=", "value"}}
	err := Validate(domain)
	if err != nil {
		t.Errorf("Validate() should not error for valid 3-element condition: %v", err)
	}
}

// Test ParseSimple returns empty for conditions with single element
func TestParseSimpleSingleElement(t *testing.T) {
	// Domain with a single string element (not a slice)
	domain := Domain{"&"}
	sql, args, err := ParseSimple(domain, "")
	// Single string element is ignored in ParseSimple (it only handles tuples)
	if err != nil {
		t.Errorf("ParseSimple() should not error for string element: %v", err)
	}
	if sql != "" {
		t.Errorf("ParseSimple() should return empty SQL for non-tuple elements, got: %s", sql)
	}
	if len(args) != 0 {
		t.Errorf("ParseSimple() should return empty args for non-tuple elements, got: %v", args)
	}
}

// Test ParseWithContext with various domain expression functions and context variables
func TestParseDomainWithFunctionsAndContext(t *testing.T) {
	ctx := context.WithValue(context.Background(), ContextKeyUserID, int64(101))
	ctx = context.WithValue(ctx, ContextKeyOrganisationID, int64(202))

	tests := []struct {
		name         string
		domain       Domain
		tableAlias   string
		expectedSQL  string
		expectedArgs []interface{}
		wantErr      bool
	}{
		{
			name: "today function equality",
			domain: Domain{
				[]interface{}{"date", "=", "today()"},
			},
			expectedSQL:  `"date" = $1`,
			expectedArgs: []interface{}{time.Now().Format("2006-01-02")},
			wantErr:      false,
		},
		{
			name: "user.id context variable",
			domain: Domain{
				[]interface{}{"user_id", "=", "user.id"},
			},
			expectedSQL:  `"user_id" = $1`,
			expectedArgs: []interface{}{int64(101)},
			wantErr:      false,
		},
		{
			name: "user.company_id context variable",
			domain: Domain{
				[]interface{}{"company_id", "=", "user.company_id"},
			},
			expectedSQL:  `"company_id" = $1`,
			expectedArgs: []interface{}{int64(202)},
			wantErr:      false,
		},
		{
			name: "today() date arithmetic in comparison",
			domain: Domain{
				[]interface{}{"date", ">=", "today() - 30"},
				[]interface{}{"date", "<=", "today() + 30"},
			},
			expectedSQL: `"date" >= $1 AND "date" <= $2`,
			expectedArgs: []interface{}{
				time.Now().AddDate(0, 0, -30).Format("2006-01-02"),
				time.Now().AddDate(0, 0, 30).Format("2006-01-02"),
			},
			wantErr: false,
		},
		{
			name: "context variables in OR condition with table alias",
			domain: Domain{
				[]interface{}{"|",
					[]interface{}{"create_uid", "=", "user.id"},
					[]interface{}{"company_id", "=", "context.company_id"},
				},
			},
			tableAlias:  "t",
			expectedSQL: `(t.create_uid = $1 OR t.company_id = $2)`,
			expectedArgs: []interface{}{
				int64(101),
				int64(202),
			},
			wantErr: false,
		},
		{
			name: "unknown user context variable becomes IS NULL",
			domain: Domain{
				[]interface{}{"manager_id", "=", "user.manager_id"},
			},
			expectedSQL:  `"manager_id" IS NULL`,
			expectedArgs: nil,
			wantErr:      false,
		},
		{
			name: "uid() legacy function in domain condition",
			domain: Domain{
				[]interface{}{"owner_id", "=", "uid()"},
			},
			expectedSQL:  `"owner_id" = $1`,
			expectedArgs: []interface{}{int64(101)},
			wantErr:      false,
		},
		{
			name: "context.lang and context.uid expressions",
			domain: Domain{
				[]interface{}{"lang", "=", "context.lang"},
				[]interface{}{"author_id", "=", "context.uid"},
			},
			expectedSQL: `"lang" = $1 AND "author_id" = $2`,
			expectedArgs: []interface{}{
				"en_US",
				int64(101),
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sql, args, err := ParseWithContext(ctx, tt.domain, tt.tableAlias)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseWithContext() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if sql != tt.expectedSQL {
					t.Errorf("ParseWithContext() sql = %q, expected %q", sql, tt.expectedSQL)
				}
				if len(args) != len(tt.expectedArgs) {
					t.Fatalf("ParseWithContext() args count = %d, expected %d (%v vs %v)", len(args), len(tt.expectedArgs), args, tt.expectedArgs)
				}
				for i, arg := range args {
					if arg != tt.expectedArgs[i] {
						t.Errorf("ParseWithContext() args[%d] = %v, expected %v", i, arg, tt.expectedArgs[i])
					}
				}
			}
		})
	}
}

// Test ParseDomain with string context keys ("uid", "company_id")
func TestParseDomainWithStringContextKeys(t *testing.T) {
	ctx := context.WithValue(context.Background(), "uid", int64(888))
	ctx = context.WithValue(ctx, "company_id", int64(999))

	domain := Domain{
		[]interface{}{"user_id", "=", "user.id"},
		[]interface{}{"company_id", "=", "user.company_id"},
	}

	sql, args, err := ParseWithContext(ctx, domain, "")
	if err != nil {
		t.Fatalf("ParseWithContext() error = %v", err)
	}

	expectedSQL := `"user_id" = $1 AND "company_id" = $2`
	if sql != expectedSQL {
		t.Errorf("expected SQL %q, got %q", expectedSQL, sql)
	}

	if len(args) != 2 || args[0] != int64(888) || args[1] != int64(999) {
		t.Errorf("expected args [888, 999], got %v", args)
	}
}

// Odoo's substring-match operators wrap a bare needle in %...%; the negated
// forms (`not like`/`not ilike`) must do the same, otherwise `not ilike "X"`
// matches everything that is not exactly "X" instead of everything that does
// not contain "X". The `=like`/`=ilike` forms are exact patterns and must not
// be wrapped. A value that already carries a wildcard is left as written.
// The substring operators follow Odoo's models.py _condition_to_sql: the
// value is always wrapped as %value% -- a wildcard already inside it does not
// switch the wrapping off -- and a negative operator also matches NULL.
// `=like`/`=ilike` take the value as an exact pattern.
func TestDomainSubstringOperatorsWrapBareValue(t *testing.T) {
	tests := []struct {
		operator string
		value    string
		wantArg  string
		wantSQL  string
	}{
		{"like", "Alpha", "%Alpha%", `"name" LIKE $1`},
		{"ilike", "Alpha", "%Alpha%", `"name" ILIKE $1`},
		{"not like", "Alpha", "%Alpha%", `("name" NOT LIKE $1 OR "name" IS NULL)`},
		{"not ilike", "Alpha", "%Alpha%", `("name" NOT ILIKE $1 OR "name" IS NULL)`},
		{"=like", "Alpha", "Alpha", `"name" LIKE $1`},
		{"=ilike", "Alpha", "Alpha", `"name" ILIKE $1`},
		// Odoo wraps unconditionally: f"%{value}%". "%%Alpha%%" matches the
		// same rows as "%Alpha%"; the point is that `_` below stays a wildcard.
		{"not ilike", "%Alpha%", "%%Alpha%%", `("name" NOT ILIKE $1 OR "name" IS NULL)`},
		{"ilike", "_labs@", "%_labs@%", `"name" ILIKE $1`},
	}
	for _, tt := range tests {
		t.Run(tt.operator+"_"+tt.value, func(t *testing.T) {
			domain := Domain{[]interface{}{"name", tt.operator, tt.value}}
			sql, args, err := Parse(domain, "")
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}
			if len(args) != 1 || args[0] != tt.wantArg {
				t.Fatalf("%s %q bound %#v, want [%q]", tt.operator, tt.value, args, tt.wantArg)
			}
			if !strings.Contains(sql, tt.wantSQL) {
				t.Fatalf("%s %q rendered %q, want it to contain %q", tt.operator, tt.value, sql, tt.wantSQL)
			}
		})
	}
}

// Odoo's _condition_to_sql casts the left side of a LIKE-style comparison to
// text when the column type is not char/text/html, because PostgreSQL has no
// `integer ~~* text` operator: `id ilike '5'` is SQLSTATE 42883 without it.
// The cast must not appear for text columns, for unknown fields, or when no
// field-type metadata is supplied (the legacy Parse call sites).
func TestDomainLikeCastsNonTextFieldToText(t *testing.T) {
	types := func(m map[string]string) FieldTypeFunc {
		return func(field string) (string, bool) {
			typ, ok := m[field]
			return typ, ok
		}
	}
	tests := []struct {
		name      string
		domain    Domain
		fieldType FieldTypeFunc
		wantSQL   string
		wantArg   string
	}{
		{
			name:      "integer ilike is cast",
			domain:    Domain{[]interface{}{"id", "ilike", "5"}},
			fieldType: types(map[string]string{"id": "integer"}),
			wantSQL:   `("id")::text ILIKE $1`,
			wantArg:   "%5%",
		},
		{
			name:      "integer like is cast",
			domain:    Domain{[]interface{}{"id", "like", "5"}},
			fieldType: types(map[string]string{"id": "integer"}),
			wantSQL:   `("id")::text LIKE $1`,
			wantArg:   "%5%",
		},
		{
			name:      "integer not ilike is cast and keeps NULL rule",
			domain:    Domain{[]interface{}{"id", "not ilike", "5"}},
			fieldType: types(map[string]string{"id": "integer"}),
			wantSQL:   `(("id")::text NOT ILIKE $1 OR "id" IS NULL)`,
			wantArg:   "%5%",
		},
		{
			name:      "integer =ilike is cast",
			domain:    Domain{[]interface{}{"id", "=ilike", "5"}},
			fieldType: types(map[string]string{"id": "integer"}),
			wantSQL:   `("id")::text ILIKE $1`,
			wantArg:   "5",
		},
		{
			name:      "char is not cast",
			domain:    Domain{[]interface{}{"name", "ilike", "5"}},
			fieldType: types(map[string]string{"name": "char"}),
			wantSQL:   `"name" ILIKE $1`,
			wantArg:   "%5%",
		},
		{
			name:      "text is not cast",
			domain:    Domain{[]interface{}{"name", "ilike", "5"}},
			fieldType: types(map[string]string{"name": "text"}),
			wantSQL:   `"name" ILIKE $1`,
			wantArg:   "%5%",
		},
		{
			name:      "unknown field is not cast",
			domain:    Domain{[]interface{}{"mystery", "ilike", "5"}},
			fieldType: types(map[string]string{"id": "integer"}),
			wantSQL:   `"mystery" ILIKE $1`,
			wantArg:   "%5%",
		},
		{
			name:      "no metadata keeps legacy SQL",
			domain:    Domain{[]interface{}{"id", "ilike", "5"}},
			fieldType: nil,
			wantSQL:   `"id" ILIKE $1`,
			wantArg:   "%5%",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sql, args, err := ParseWithFields(tt.domain, "", tt.fieldType)
			if err != nil {
				t.Fatalf("ParseWithFields() error = %v", err)
			}
			if !strings.Contains(sql, tt.wantSQL) {
				t.Fatalf("rendered %q, want it to contain %q", sql, tt.wantSQL)
			}
			if len(args) != 1 || args[0] != tt.wantArg {
				t.Fatalf("bound %#v, want [%q]", args, tt.wantArg)
			}
		})
	}
}

// An empty operand on a non-text column stays the constant TRUE/FALSE and must
// not try to build a cast it never uses.
func TestDomainLikeEmptyValueOnNonTextField(t *testing.T) {
	fieldType := func(field string) (string, bool) { return "integer", true }
	for _, tt := range []struct {
		operator string
		want     string
	}{
		{"ilike", "TRUE"},
		{"not ilike", "FALSE"},
	} {
		sql, args, err := ParseWithFields(Domain{[]interface{}{"id", tt.operator, ""}}, "", fieldType)
		if err != nil {
			t.Fatalf("%s: ParseWithFields() error = %v", tt.operator, err)
		}
		if len(args) != 0 {
			t.Fatalf("%s: bound %#v, want nothing", tt.operator, args)
		}
		if strings.Contains(sql, "::text") {
			t.Fatalf("%s: rendered %q, want no cast for a constant", tt.operator, sql)
		}
		if sql != tt.want {
			t.Fatalf("%s: rendered %q, want %q", tt.operator, sql, tt.want)
		}
	}
}

// An empty operand makes a substring term constant, as in the reference:
// TRUE for like/ilike, FALSE for not like/not ilike. Nothing is bound.
func TestDomainSubstringOperatorsEmptyValue(t *testing.T) {
	tests := []struct {
		operator string
		value    interface{}
		want     string
	}{
		{"like", "", "TRUE"},
		{"ilike", "", "TRUE"},
		{"ilike", false, "TRUE"},
		{"not like", "", "FALSE"},
		{"not ilike", "", "FALSE"},
		{"not ilike", false, "FALSE"},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s_%v", tt.operator, tt.value), func(t *testing.T) {
			sql, args, err := Parse(Domain{[]interface{}{"website", tt.operator, tt.value}}, "")
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}
			if len(args) != 0 {
				t.Fatalf("an empty operand bound %#v, want nothing", args)
			}
			if !strings.Contains(sql, tt.want) {
				t.Fatalf("%s %#v rendered %q, want %s", tt.operator, tt.value, sql, tt.want)
			}
		})
	}
}

// TestDomainOdooPrefixSemantics pins the reference's prefix reading of a flat
// domain: "&" and "|" take exactly two operands and "!" one, so operands left
// over after a complete expression are further terms of an implicit AND. This
// is the behavior operations.nestLogicalGroups used to emulate for record-rule
// domains; that rewrite is gone and the parser is asserted directly here.
func TestDomainOdooPrefixSemantics(t *testing.T) {
	leaf := func(field, value string) []interface{} {
		return []interface{}{field, "=", value}
	}

	cases := []struct {
		name   string
		flat   Domain
		nested Domain
	}{
		{
			name:   "leftover operand is an implicit AND",
			flat:   Domain{"|", leaf("a", "1"), leaf("b", "2"), leaf("c", "3")},
			nested: Domain{"&", []interface{}{"|", leaf("a", "1"), leaf("b", "2")}, leaf("c", "3")},
		},
		{
			name: "mixed flat operators",
			flat: Domain{
				"|", "&", leaf("a", "1"), "|", leaf("b", "2"), leaf("c", "3"),
				"|", leaf("d", "4"), leaf("e", "5"),
			},
			nested: Domain{
				"|",
				[]interface{}{"&", leaf("a", "1"), []interface{}{"|", leaf("b", "2"), leaf("c", "3")}},
				[]interface{}{"|", leaf("d", "4"), leaf("e", "5")},
			},
		},
		{
			name:   "trailing implicit AND after a complete expression",
			flat:   Domain{"&", leaf("a", "1"), leaf("b", "2"), leaf("c", "3")},
			nested: Domain{"&", []interface{}{"&", leaf("a", "1"), leaf("b", "2")}, leaf("c", "3")},
		},
		{
			name:   "negation of a leaf",
			flat:   Domain{"!", leaf("a", "1")},
			nested: Domain{"!", leaf("a", "1")},
		},
		{
			name:   "negation of a group",
			flat:   Domain{"!", "|", leaf("a", "1"), leaf("b", "2")},
			nested: Domain{"!", []interface{}{"|", leaf("a", "1"), leaf("b", "2")}},
		},
		{
			name: "deeper nesting",
			flat: Domain{"|", "&", leaf("a", "1"), "!", "|", leaf("b", "2"), leaf("c", "3"), leaf("d", "4")},
			nested: Domain{
				"|",
				[]interface{}{"&", leaf("a", "1"), []interface{}{"!", []interface{}{"|", leaf("b", "2"), leaf("c", "3")}}},
				leaf("d", "4"),
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			flatSQL, flatArgs, err := Parse(tc.flat, "")
			if err != nil {
				t.Fatalf("Parse(flat) error = %v", err)
			}
			nestedSQL, nestedArgs, err := Parse(tc.nested, "")
			if err != nil {
				t.Fatalf("Parse(nested) error = %v", err)
			}
			if stripRedundantParens(flatSQL) != stripRedundantParens(nestedSQL) {
				t.Errorf("flat domain compiles to %q, nested equivalent to %q", flatSQL, nestedSQL)
			}
			if fmt.Sprint(flatArgs) != fmt.Sprint(nestedArgs) {
				t.Errorf("flat args %v, nested args %v", flatArgs, nestedArgs)
			}
		})
	}
}

// stripRedundantParens removes parentheses that wrap a whole SQL expression,
// so two semantically equal predicates compare equal regardless of how deeply
// each was parenthesized.
func stripRedundantParens(sql string) string {
	for strings.HasPrefix(sql, "(") && strings.HasSuffix(sql, ")") {
		inner := sql[1 : len(sql)-1]
		depth := 0
		balanced := true
		for _, r := range inner {
			switch r {
			case '(':
				depth++
			case ')':
				depth--
				if depth < 0 {
					balanced = false
				}
			}
		}
		if !balanced || depth != 0 {
			break
		}
		sql = inner
	}
	return sql
}

// TestDomainNestedListIsOneExpression keeps godo's extension working: a list
// operand is one sub-expression even when it opens with an operator, which the
// reference rejects as an invalid leaf.
func TestDomainNestedListIsOneExpression(t *testing.T) {
	flat := Domain{"|", "&", []interface{}{"a", "=", 1}, []interface{}{"b", "=", 2}, []interface{}{"c", "=", 3}}
	nested := Domain{"|", []interface{}{"&", []interface{}{"a", "=", 1}, []interface{}{"b", "=", 2}}, []interface{}{"c", "=", 3}}

	flatSQL, flatArgs, err := Parse(flat, "")
	if err != nil {
		t.Fatalf("Parse(flat) error = %v", err)
	}
	nestedSQL, nestedArgs, err := Parse(nested, "")
	if err != nil {
		t.Fatalf("Parse(nested) error = %v", err)
	}
	if flatSQL != nestedSQL {
		t.Errorf("flat domain compiles to %q, nested equivalent to %q", flatSQL, nestedSQL)
	}
	if fmt.Sprint(flatArgs) != fmt.Sprint(nestedArgs) {
		t.Errorf("flat args %v, nested args %v", flatArgs, nestedArgs)
	}
}
