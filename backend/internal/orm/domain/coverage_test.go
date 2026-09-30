package domain

import (
	"context"
	"testing"
)

// Additional coverage tests for edge cases

func TestProcessLogicalGroupInvalidCondition(t *testing.T) {
	// Test with invalid condition structure (2 elements instead of 3)
	domain := Domain{
		[]interface{}{"|",
			[]interface{}{"field", "="}, // Missing value - only 2 elements
			[]interface{}{"name", "=", "test"},
		},
	}

	_, _, err := Parse(domain, "")
	if err == nil {
		t.Error("expected error for invalid condition structure")
	}
}

func TestProcessLogicalGroupEmptyCondition(t *testing.T) {
	// Test with empty condition array inside logical group
	domain := Domain{
		[]interface{}{"|",
			[]interface{}{}, // Empty condition
			[]interface{}{"name", "=", "test"},
		},
	}

	sql, args, err := Parse(domain, "")
	// Should skip empty condition
	if err != nil {
		t.Logf("Parse result: sql=%s, args=%v, err=%v", sql, args, err)
	}
}

func TestProcessLogicalGroupSingleElement(t *testing.T) {
	// Test with single element (only operator, no conditions)
	domain := Domain{
		[]interface{}{"|"},
	}

	sql, args, err := Parse(domain, "")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	// Should result in empty/nil since no conditions
	t.Logf("Result: sql=%s, args=%v", sql, args)
}

func TestProcessLogicalGroupDeepNesting(t *testing.T) {
	// Test deeply nested logical groups
	domain := Domain{
		[]interface{}{"&",
			[]interface{}{"|",
				[]interface{}{"name", "=", "test1"},
				[]interface{}{"|",
					[]interface{}{"name", "=", "test2"},
					[]interface{}{"name", "=", "test3"},
				},
			},
			[]interface{}{"active", "=", true},
		},
	}

	sql, args, err := Parse(domain, "")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	t.Logf("Deeply nested result: sql=%s, args=%v", sql, args)
}

func TestEvaluateDomainValueNonFunction(t *testing.T) {
	ctx := context.Background()

	// Test with non-function string value
	result := EvaluateDomainValue(ctx, "plain string")
	if result != "plain string" {
		t.Errorf("expected 'plain string', got %v", result)
	}

	// Test with integer
	result = EvaluateDomainValue(ctx, 42)
	if result != 42 {
		t.Errorf("expected 42, got %v", result)
	}

	// Test with boolean
	result = EvaluateDomainValue(ctx, true)
	if result != true {
		t.Errorf("expected true, got %v", result)
	}
}

func TestEvaluateDateExpressionInvalidArithmetic(t *testing.T) {
	ctx := context.Background()

	// Test with invalid arithmetic (non-numeric)
	result := EvaluateDomainValue(ctx, "today() + abc")
	str, ok := result.(string)
	if !ok {
		t.Fatalf("expected string, got %T", result)
	}
	// Should still return a date, just without the arithmetic applied
	if len(str) < 10 {
		t.Errorf("expected date format, got %s", str)
	}
}

func TestEvaluateDomainWithContext(t *testing.T) {
	// Test EvaluateDomain with various context values
	ctx := context.Background()
	ctx = context.WithValue(ctx, ContextKeyUserID, int64(100))
	ctx = context.WithValue(ctx, ContextKeyOrganisationID, int64(5))

	domain := Domain{
		[]interface{}{"user_id", "=", "uid()"},
		[]interface{}{"company_id", "=", "company_id()"},
	}

	result := EvaluateDomain(ctx, domain)

	// Check that function calls were evaluated
	if len(result) != 2 {
		t.Errorf("expected 2 conditions, got %d", len(result))
	}

	// First condition should have uid evaluated to 100
	if cond, ok := result[0].([]interface{}); ok {
		if len(cond) >= 3 && cond[2] != int64(100) {
			t.Errorf("expected uid() to evaluate to 100, got %v", cond[2])
		}
	}
}

func TestEvaluateDomainEmpty(t *testing.T) {
	ctx := context.Background()

	// Test with empty domain
	result := EvaluateDomain(ctx, Domain{})
	if len(result) != 0 {
		t.Errorf("expected empty domain, got %d items", len(result))
	}

	// Test with nil domain
	result = EvaluateDomain(ctx, nil)
	if result != nil && len(result) != 0 {
		t.Errorf("expected nil or empty domain")
	}
}

func TestParseStringComplexCases(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantLen int
		wantErr bool
	}{
		{
			name:    "empty string",
			input:   "",
			wantLen: 0,
			wantErr: false,
		},
		{
			name:    "empty brackets",
			input:   "[]",
			wantLen: 0,
			wantErr: false,
		},
		{
			name:    "single condition",
			input:   `[["name","=","test"]]`,
			wantLen: 1,
			wantErr: false,
		},
		{
			name:    "multiple conditions",
			input:   `[["name","=","test"],["active","=",true]]`,
			wantLen: 2,
			wantErr: false,
		},
		{
			name:    "with or operator",
			input:   `["|",["name","=","a"],["name","=","b"]]`,
			wantLen: 3,
			wantErr: false,
		},
		{
			name:    "invalid json",
			input:   `[["name","=",`,
			wantLen: 0,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ParseString(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseString() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && len(result) != tt.wantLen {
				t.Errorf("ParseString() returned %d items, want %d", len(result), tt.wantLen)
			}
		})
	}
}

func TestParseWithTableAlias(t *testing.T) {
	domain := Domain{
		[]interface{}{"name", "=", "test"},
		[]interface{}{"active", "=", true},
	}

	sql, args, err := Parse(domain, "t")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Should contain table alias
	if sql == "" {
		t.Error("expected non-empty SQL")
	}
	if len(args) != 2 {
		t.Errorf("expected 2 args, got %d", len(args))
	}
	t.Logf("SQL with alias: %s, args: %v", sql, args)
}

func TestBuildConditionAllOperators(t *testing.T) {
	tests := []struct {
		name    string
		domain  Domain
		wantErr bool
	}{
		{"equal", Domain{[]interface{}{"x", "=", "y"}}, false},
		{"unset or equal", Domain{[]interface{}{"x", "=?", "y"}}, false},
		{"not equal", Domain{[]interface{}{"x", "!=", "y"}}, false},
		{"greater than", Domain{[]interface{}{"x", ">", 5}}, false},
		{"greater equal", Domain{[]interface{}{"x", ">=", 5}}, false},
		{"less than", Domain{[]interface{}{"x", "<", 5}}, false},
		{"less equal", Domain{[]interface{}{"x", "<=", 5}}, false},
		{"like", Domain{[]interface{}{"x", "like", "%test%"}}, false},
		{"ilike", Domain{[]interface{}{"x", "ilike", "%test%"}}, false},
		{"not like", Domain{[]interface{}{"x", "not like", "%test%"}}, false},
		{"not ilike", Domain{[]interface{}{"x", "not ilike", "%test%"}}, false},
		{"=like", Domain{[]interface{}{"x", "=like", "test%"}}, false},
		{"=ilike", Domain{[]interface{}{"x", "=ilike", "Test%"}}, false},
		{"in", Domain{[]interface{}{"x", "in", []interface{}{1, 2, 3}}}, false},
		{"not in", Domain{[]interface{}{"x", "not in", []interface{}{1, 2}}}, false},
		{"is null", Domain{[]interface{}{"x", "=", nil}}, false},
		{"is not null", Domain{[]interface{}{"x", "!=", nil}}, false},
		{"child_of", Domain{[]interface{}{"x", "child_of", 5}}, false},
		{"parent_of", Domain{[]interface{}{"x", "parent_of", 5}}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			alias := ""
			if tt.name == "child_of" || tt.name == "parent_of" {
				alias = "res_partner"
			}
			sql, args, err := Parse(tt.domain, alias)
			if (err != nil) != tt.wantErr {
				t.Errorf("Parse() error = %v, wantErr %v", err, tt.wantErr)
			}
			t.Logf("%s: sql=%s, args=%v", tt.name, sql, args)
		})
	}
}
