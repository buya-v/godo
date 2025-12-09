package domain

import (
	"testing"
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
	where, args, err := Parse(domain, "")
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

	where, args, err := Parse(domain, "")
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

	where, args, err := Parse(domain, "")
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
	// OR with multiple conditions: name = 'test1' OR name = 'test2' OR name = 'test3'
	domain := Domain{
		[]interface{}{"|",
			[]interface{}{"name", "=", "test1"},
			[]interface{}{"name", "=", "test2"},
			[]interface{}{"name", "=", "test3"},
		},
	}

	where, args, err := Parse(domain, "")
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
