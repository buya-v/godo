package company

import (
	"reflect"
	"strings"
	"testing"

	dom "github.com/buya-v/godo/internal/orm/domain"
)

func TestAddCompanyDomain_ZeroCompanyID(t *testing.T) {
	domain := dom.Domain{[]interface{}{"name", "=", "test"}}

	result := AddOrganisationDomain(domain, 0, "")

	// Should return original domain unchanged
	if len(result) != 1 {
		t.Errorf("expected 1 element, got %d", len(result))
	}
}

func TestAddCompanyDomain_EmptyDomain(t *testing.T) {
	domain := dom.Domain{}

	result := AddOrganisationDomain(domain, 5, "")

	// Should return just the company filter
	if len(result) != 1 {
		t.Errorf("expected 1 element, got %d", len(result))
	}

	// The company filter admits the company's records and shared ones:
	// ["|", [company_id, =, False], [company_id, =, 5]], the reference's
	// ['|', ('company_id', '=', False), ('company_id', 'in', company_ids)].
	assertCompanyFilter(t, result[0], "company_id", 5)
}

func assertCompanyFilter(t *testing.T, item interface{}, field string, companyID int64) {
	t.Helper()
	want := []interface{}{"|", []interface{}{field, "=", false}, []interface{}{field, "=", companyID}}
	if !reflect.DeepEqual(item, want) {
		t.Errorf("company filter = %#v, want %#v", item, want)
	}
}

// A record with no company is shared: the scoped SQL must match it, not only
// the scoped company's records.
func TestAddCompanyDomain_AdmitsSharedRecords(t *testing.T) {
	sql, args := mustParse(t, AddOrganisationDomain(dom.Domain{[]interface{}{"name", "=", "P"}}, 5, ""))
	if !strings.Contains(sql, "t.company_id IS NULL") {
		t.Errorf("shared (NULL company) records are excluded by %q", sql)
	}
	if !strings.Contains(sql, " OR ") || !strings.Contains(sql, "t.name") {
		t.Errorf("expected the company alternatives ORed and the caller leaf kept, got %q", sql)
	}
	found := false
	for _, arg := range args {
		if arg == int64(5) {
			found = true
		}
	}
	if !found {
		t.Errorf("company id 5 is not bound in %v", args)
	}
}

func TestAddCompanyDomain_CustomCompanyField(t *testing.T) {
	domain := dom.Domain{}

	result := AddOrganisationDomain(domain, 10, "custom_company_id")

	assertCompanyFilter(t, result[0], "custom_company_id", 10)
}

func TestAddCompanyDomain_WithExistingDomain(t *testing.T) {
	domain := dom.Domain{[]interface{}{"active", "=", true}}

	result := AddOrganisationDomain(domain, 3, "")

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

	if !IsOrganisationAware(fields) {
		t.Error("expected model to be company aware")
	}
}

func TestIsCompanyAware_NoCompanyID(t *testing.T) {
	fields := map[string]interface{}{
		"id":   "integer",
		"name": "char",
	}

	if IsOrganisationAware(fields) {
		t.Error("expected model to not be company aware")
	}
}

func TestIsCompanyAware_EmptyFields(t *testing.T) {
	fields := map[string]interface{}{}

	if IsOrganisationAware(fields) {
		t.Error("expected model with empty fields to not be company aware")
	}
}

func TestAddCompanyDomain_DefaultField(t *testing.T) {
	domain := dom.Domain{}

	// Empty string should default to "company_id"
	result := AddOrganisationDomain(domain, 7, "")

	assertCompanyFilter(t, result[0], "company_id", 7)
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
	scoped := AddOrganisationDomain(dom.Domain{[]interface{}{"name", "=", "P-A2"}}, 59, "")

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

	sql, args := mustParse(t, AddOrganisationDomain(caller, 59, ""))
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

	sql, _ := mustParse(t, AddOrganisationDomain(caller, 59, ""))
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

	sql, args := mustParse(t, AddOrganisationDomain(ruleComposed, 59, ""))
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

	sql, _ := mustParse(t, AddOrganisationDomain(caller, 59, ""))
	if !strings.Contains(sql, "t.company_id") {
		t.Errorf("company filter missing from %q", sql)
	}
	if !strings.Contains(sql, "NOT") {
		t.Errorf("caller NOT group was dropped: %q", sql)
	}
}

func TestAddCompanyDomain_CompanylessCallerStaysUnscoped(t *testing.T) {
	caller := dom.Domain{[]interface{}{"name", "=", "P-A2"}}

	sql, args := mustParse(t, AddOrganisationDomain(caller, 0, ""))
	if strings.Contains(sql, "company_id") {
		t.Errorf("company 0 must not scope the query: %q", sql)
	}
	if len(args) != 1 {
		t.Errorf("expected caller filter intact, got args %v", args)
	}
}

// A JSON-RPC call may name several allowed companies in its context. The scoped
// SQL must then use one `in` over the whole set, exactly like the reference's
// ['|', ('company_id','=',False), ('company_id','in',company_ids)] rule, rather
// than filtering on a single environment company.
func TestAddCompanyScopeDomain_MultipleCompaniesUseInList(t *testing.T) {
	caller := dom.Domain{[]interface{}{"name", "=", "P-A2"}}

	scoped := AddOrganisationScopeDomain(caller, []int64{59, 60}, "")

	wantLeaf := []interface{}{"company_id", "in", []interface{}{int64(59), int64(60)}}
	wantFilter := []interface{}{"|",
		[]interface{}{"company_id", "=", false},
		wantLeaf,
	}
	// The caller leaves live under the second operand of the AND prefix group.
	want := dom.Domain{[]interface{}{"&", wantFilter, dom.Operand(caller)}}
	if !reflect.DeepEqual(scoped, want) {
		t.Errorf("scoped domain = %#v, want %#v", scoped, want)
	}

	sql, args := mustParse(t, scoped)
	if !strings.Contains(sql, "t.company_id IS NULL") || !strings.Contains(sql, "t.company_id IN") {
		t.Errorf("scoped SQL must admit shared and multiple-company records, got %q", sql)
	}
	if !strings.Contains(sql, "t.name") {
		t.Errorf("caller filter was dropped from %q", sql)
	}
	for _, wantArg := range []int64{59, 60} {
		found := false
		for _, arg := range args {
			if arg == wantArg {
				found = true
			}
		}
		if !found {
			t.Errorf("company id %d is not bound in %v", wantArg, args)
		}
	}
}

// An empty allowed set is the "no scoping requested" case, not an empty IN.
func TestAddCompanyScopeDomain_EmptySetStaysUnscoped(t *testing.T) {
	caller := dom.Domain{[]interface{}{"name", "=", "P-A2"}}

	scoped := AddOrganisationScopeDomain(caller, nil, "")
	if !reflect.DeepEqual(scoped, caller) {
		t.Errorf("empty company set must leave the domain unchanged, got %#v", scoped)
	}
}

// The single-company form is what the REST ?company_id= path and the
// no-explicit-scope fallback still use; the multi-company refactor must not
// change its shape.
func TestAddCompanyScopeDomain_SingleCompanyKeepsEqualityLeaf(t *testing.T) {
	scoped := AddOrganisationScopeDomain(dom.Domain{}, []int64{59}, "")
	want := []interface{}{"|",
		[]interface{}{"company_id", "=", false},
		[]interface{}{"company_id", "=", int64(59)},
	}
	if !reflect.DeepEqual(scoped[0], want) {
		t.Errorf("single-company filter = %#v, want %#v", scoped[0], want)
	}
}

// The reference's global company rules are not uniform: sale.order's omits the
// False alternative the other models carry, so a company-less order is hidden.
func TestCompanyScopeAdmitsSharedPerModel(t *testing.T) {
	if OrganisationScopeAdmitsShared("sale.order") {
		t.Error("sale.order's reference rule is [('company_id','in',company_ids)] with no False; it must not admit shared records")
	}
	for _, model := range []string{"res.partner", "crm.lead", "project.project", "project.task", "res.users"} {
		if !OrganisationScopeAdmitsShared(model) {
			t.Errorf("%s keeps the shared-admitting default", model)
		}
	}
}

// AddCompanyScopeDomainForModel must compile sale.order's rule without the
// IS NULL branch, and the other models with it.
func TestAddCompanyScopeDomainForModelSaleOrderHidesShared(t *testing.T) {
	sql, args := mustParse(t, AddOrganisationScopeDomainForModel(dom.Domain{[]interface{}{"name", "=", "P"}}, []int64{7}, "sale.order"))
	if strings.Contains(sql, "IS NULL") {
		t.Errorf("sale.order scope still matches company-less rows: %q", sql)
	}
	if !strings.Contains(sql, "t.company_id = ") {
		t.Errorf("sale.order scope lost its company leaf: %q", sql)
	}
	if len(args) == 0 {
		t.Errorf("company id is not bound in %v", args)
	}
}

func TestAddCompanyScopeDomainForModelAdmitsSharedElsewhere(t *testing.T) {
	for _, model := range []string{"crm.lead", "project.project", "project.task", "res.partner"} {
		sql, _ := mustParse(t, AddOrganisationScopeDomainForModel(dom.Domain{[]interface{}{"name", "=", "P"}}, []int64{7}, model))
		if !strings.Contains(sql, "t.company_id IS NULL") {
			t.Errorf("%s must keep admitting company-less rows, got %q", model, sql)
		}
	}
}
