package company

import (
	"strings"
	"testing"

	dom "github.com/buya-v/godo/internal/orm/domain"
)

func TestAddCompanyDomain_ZeroCompanyID(t *testing.T) {
	domain := dom.Domain{[]interface{}{"name", "=", "test"}}

	result := AddCompanyDomain(domain, 0, "")

	// Should return original domain unchanged
	if len(result) != 1 {
		t.Errorf("expected 1 element, got %d", len(result))
	}
}

func TestAddCompanyDomain_EmptyDomain(t *testing.T) {
	domain := dom.Domain{}

	result := AddCompanyDomain(domain, 5, "")

	// Should return just the company filter
	if len(result) != 1 {
		t.Errorf("expected 1 element, got %d", len(result))
	}

	// Check that it's the company filter
	filter, ok := result[0].([]interface{})
	if !ok {
		t.Fatal("expected filter to be []interface{}")
	}
	if len(filter) != 3 {
		t.Errorf("expected 3 parts in filter, got %d", len(filter))
	}
	if filter[0] != "company_id" {
		t.Errorf("expected 'company_id', got %v", filter[0])
	}
	if filter[1] != "=" {
		t.Errorf("expected '=', got %v", filter[1])
	}
	if filter[2] != int64(5) {
		t.Errorf("expected 5, got %v", filter[2])
	}
}

func TestAddCompanyDomain_CustomCompanyField(t *testing.T) {
	domain := dom.Domain{}

	result := AddCompanyDomain(domain, 10, "custom_company_id")

	filter, ok := result[0].([]interface{})
	if !ok {
		t.Fatal("expected filter to be []interface{}")
	}
	if filter[0] != "custom_company_id" {
		t.Errorf("expected 'custom_company_id', got %v", filter[0])
	}
}

func TestAddCompanyDomain_WithExistingDomain(t *testing.T) {
	domain := dom.Domain{[]interface{}{"active", "=", true}}

	result := AddCompanyDomain(domain, 3, "")

	// Should combine with AND
	if len(result) != 1 {
		t.Errorf("expected 1 combined element, got %d", len(result))
	}
}

func TestIsCompanyAware_HasCompanyID(t *testing.T) {
	fields := map[string]interface{}{
		"id":         "integer",
		"name":       "char",
		"company_id": "many2one",
	}

	if !IsCompanyAware(fields) {
		t.Error("expected model to be company aware")
	}
}

func TestIsCompanyAware_NoCompanyID(t *testing.T) {
	fields := map[string]interface{}{
		"id":   "integer",
		"name": "char",
	}

	if IsCompanyAware(fields) {
		t.Error("expected model to not be company aware")
	}
}

func TestIsCompanyAware_EmptyFields(t *testing.T) {
	fields := map[string]interface{}{}

	if IsCompanyAware(fields) {
		t.Error("expected model with empty fields to not be company aware")
	}
}

func TestAddCompanyDomain_DefaultField(t *testing.T) {
	domain := dom.Domain{}

	// Empty string should default to "company_id"
	result := AddCompanyDomain(domain, 7, "")

	filter, ok := result[0].([]interface{})
	if !ok {
		t.Fatal("expected filter to be []interface{}")
	}
	if filter[0] != "company_id" {
		t.Errorf("expected default 'company_id', got %v", filter[0])
	}
}

// --- Regression: company scoping must not discard the caller's domain ---
//
// AddCompanyDomain previously embedded the caller domain as a dom.Domain
// operand. The parser inspects operands with .([]interface{}) assertions,
// which fail for that named type, so every caller filter -- including record
// rules already merged in by security.ApplyRecordRules -- was silently
// dropped whenever a company context was active. These tests assert on the
// generated SQL rather than on the domain's shape, which is what let the
// original defect through.

func mustParse(t *testing.T, d dom.Domain) (string, []interface{}) {
	t.Helper()
	sql, args, err := dom.Parse(d, "t")
	if err != nil {
		t.Fatalf("domain must parse: %v", err)
	}
	return sql, args
}

func TestAddCompanyDomain_PreservesSingleCallerLeaf(t *testing.T) {
	scoped := AddCompanyDomain(dom.Domain{[]interface{}{"name", "=", "P-A2"}}, 59, "")

	sql, args := mustParse(t, scoped)
	if !strings.Contains(sql, "t.company_id") {
		t.Errorf("company filter missing from %q", sql)
	}
	if !strings.Contains(sql, "t.name") {
		t.Errorf("caller filter was dropped from %q", sql)
	}
	if len(args) != 2 {
		t.Errorf("expected 2 args (company, name), got %d: %v", len(args), args)
	}
}

func TestAddCompanyDomain_PreservesMultipleCallerLeaves(t *testing.T) {
	caller := dom.Domain{
		[]interface{}{"name", "=", "P-A2"},
		[]interface{}{"active", "=", true},
	}

	sql, args := mustParse(t, AddCompanyDomain(caller, 59, ""))
	for _, want := range []string{"t.company_id", "t.name", "t.active"} {
		if !strings.Contains(sql, want) {
			t.Errorf("%s missing from %q", want, sql)
		}
	}
	if len(args) != 3 {
		t.Errorf("expected 3 args, got %d: %v", len(args), args)
	}
}

func TestAddCompanyDomain_PreservesCallerOrGroup(t *testing.T) {
	caller := dom.Domain{[]interface{}{"|",
		[]interface{}{"name", "=", "A"},
		[]interface{}{"name", "=", "B"},
	}}

	sql, _ := mustParse(t, AddCompanyDomain(caller, 59, ""))
	if !strings.Contains(sql, "t.company_id") {
		t.Errorf("company filter missing from %q", sql)
	}
	if !strings.Contains(sql, " OR ") {
		t.Errorf("caller OR group was flattened or dropped: %q", sql)
	}
}

// A domain that has already been through security.ApplyRecordRules arrives in
// prefix form as ["&", baseOperand, ruleOperand]. Search applies record rules
// before company scoping, so a regression here silently disables row-level
// security on every company-aware model.
func TestAddCompanyDomain_PreservesRecordRuleComposition(t *testing.T) {
	ruleComposed := dom.Domain{"&",
		[]interface{}{"name", "=", "P-A2"},
		[]interface{}{"user_id", "=", int64(7)},
	}

	sql, args := mustParse(t, AddCompanyDomain(ruleComposed, 59, ""))
	for _, want := range []string{"t.company_id", "t.name", "t.user_id"} {
		if !strings.Contains(sql, want) {
			t.Errorf("record rule composition lost %s: %q", want, sql)
		}
	}
	if len(args) != 3 {
		t.Errorf("expected 3 args, got %d: %v", len(args), args)
	}
}

func TestAddCompanyDomain_PreservesCallerNotGroup(t *testing.T) {
	caller := dom.Domain{[]interface{}{"!",
		[]interface{}{"name", "=", "hidden"},
	}}

	sql, _ := mustParse(t, AddCompanyDomain(caller, 59, ""))
	if !strings.Contains(sql, "t.company_id") {
		t.Errorf("company filter missing from %q", sql)
	}
	if !strings.Contains(sql, "NOT") {
		t.Errorf("caller NOT group was dropped: %q", sql)
	}
}

func TestAddCompanyDomain_CompanylessCallerStaysUnscoped(t *testing.T) {
	caller := dom.Domain{[]interface{}{"name", "=", "P-A2"}}

	sql, args := mustParse(t, AddCompanyDomain(caller, 0, ""))
	if strings.Contains(sql, "company_id") {
		t.Errorf("company 0 must not scope the query: %q", sql)
	}
	if len(args) != 1 {
		t.Errorf("expected caller filter intact, got args %v", args)
	}
}
