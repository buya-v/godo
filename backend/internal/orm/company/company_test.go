package company

import (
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
