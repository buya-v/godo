package operations

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/buya-v/godo/internal/db"
	dom "github.com/buya-v/godo/internal/orm/domain"
)

// functionSearchKeyword reads the string a test's leaf right-hand side carries,
// accepting both the scalar and the membership-list form the domain parser
// passes.
func functionSearchKeyword(value interface{}) string {
	switch v := value.(type) {
	case string:
		return v
	case []interface{}:
		if len(v) > 0 {
			if s, ok := v[0].(string); ok {
				return s
			}
		}
	}
	return ""
}

// registerSelectionFunction registers a function search on model/fnField that
// returns the two "selected" ids for the keyword "selected" and nothing
// otherwise, and removes the registration when the test ends.
func registerSelectionFunction(t *testing.T, model, field string, selected ...int64) func() int {
	t.Helper()
	var calls int
	RegisterFunctionSearch(model, field, func(ctx context.Context, dbPool *db.Pool, m, operator string, value interface{}) ([]int64, error) {
		calls++
		if functionSearchKeyword(value) == "selected" {
			return append([]int64(nil), selected...), nil
		}
		return nil, nil
	})
	t.Cleanup(func() { delete(functionSearchFields, model) })
	return func() int { return calls }
}

// TestFunctionSearchFieldRewrittenInSearchCountReadGroup is the APP-PROJ-001b
// registration regression: a field whose search is a Go function is rewritten
// into an id membership test before the parser compiles the WHERE clause, so
// Search, Count, Exists and ReadGroup accept the field the reference exposes as
// a searchable non-stored field (message_partner_ids).
func TestFunctionSearchFieldRewrittenInSearchCountReadGroup(t *testing.T) {
	ctx, pool, _, _, orderModel, orderTable, _, _, companyA, _, _, partnerA, _ := setupCompanyIsolationTest(t)
	base := context.Background()

	insertOrder := func(name string) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(base,
			fmt.Sprintf("INSERT INTO %s (name, company_id, partner_id) VALUES ($1, $2, $3) RETURNING id", orderTable),
			name, companyA, partnerA).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	idA := insertOrder("fn-a")
	idB := insertOrder("fn-b")
	idC := insertOrder("fn-c")

	const field = "fn_selection"
	calls := registerSelectionFunction(t, orderModel, field, idA, idB)

	selected := dom.Domain{[]interface{}{field, "in", []interface{}{"selected"}}}

	ids, err := Search(ctx, pool, orderModel, orderTable, selected, 0, 0, "")
	if err != nil {
		t.Fatalf("Search on function field: %v", err)
	}
	if len(ids) != 2 || ids[0] != idA || ids[1] != idB {
		t.Fatalf("Search ids = %v, want [%d %d]", ids, idA, idB)
	}

	count, err := Count(ctx, pool, orderModel, orderTable, dom.Domain{[]interface{}{field, "=", "selected"}})
	if err != nil {
		t.Fatalf("Count on function field: %v", err)
	}
	if count != 2 {
		t.Fatalf("Count = %d, want 2", count)
	}

	exists, err := Exists(ctx, pool, orderModel, orderTable, selected)
	if err != nil {
		t.Fatalf("Exists on function field: %v", err)
	}
	if !exists {
		t.Fatal("Exists = false, want true")
	}

	groups, total, err := ReadGroup(ctx, pool, orderModel, orderTable, selected, nil, nil, "", 0, 0)
	if err != nil {
		t.Fatalf("ReadGroup on function field: %v", err)
	}
	if total != 2 {
		t.Fatalf("ReadGroup total = %d, want 2", total)
	}
	if len(groups) != 1 {
		t.Fatalf("ReadGroup rows = %d, want 1 ungrouped row", len(groups))
	}
	if got := toInt64(groups[0]["__count"]); got != 2 {
		t.Fatalf("ReadGroup __count = %v, want 2", groups[0]["__count"])
	}
	if calls() == 0 {
		t.Fatal("function search was never invoked")
	}

	// The unselected row is invisible to every path.
	unselected := dom.Domain{[]interface{}{field, "in", []interface{}{"nomatch"}}}
	ids, err = Search(ctx, pool, orderModel, orderTable, unselected, 0, 0, "")
	if err != nil {
		t.Fatalf("Search no match: %v", err)
	}
	if len(ids) != 0 {
		t.Fatalf("Search no match ids = %v, want none", ids)
	}
	count, err = Count(ctx, pool, orderModel, orderTable, unselected)
	if err != nil {
		t.Fatalf("Count no match: %v", err)
	}
	if count != 0 {
		t.Fatalf("Count no match = %d, want 0", count)
	}
	exists, err = Exists(ctx, pool, orderModel, orderTable, unselected)
	if err != nil {
		t.Fatalf("Exists no match: %v", err)
	}
	if exists {
		t.Fatal("Exists no match = true, want false")
	}

	// Sanity: the third row is genuinely present and reachable by its owner.
	all, err := Search(ctx, pool, orderModel, orderTable, dom.Domain{}, 0, 0, "")
	if err != nil {
		t.Fatalf("Search all: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("Search all ids = %v, want 3 rows (fn-c id %d)", all, idC)
	}
}

// TestFunctionSearchFieldInsideRecordRule checks that a function-search field
// referenced by a record-rule domain is rewritten too: the rule read from
// ir_rule is not compiled to SQL (the parser only knows stored fields), so a
// rule built on message_partner_ids is only enforceable once
// resolveRuleDomainFields rewrites it after ApplyRecordRules.
func TestFunctionSearchFieldInsideRecordRule(t *testing.T) {
	ctx, pool, service, _, orderModel, orderTable, _, _, companyA, _, userID, partnerA, _ := setupCompanyIsolationTest(t)
	base := context.Background()

	var visibleA, visibleB, hidden int64
	for _, row := range []struct {
		name string
		id   *int64
	}{{"rule-visible-a", &visibleA}, {"rule-visible-b", &visibleB}, {"rule-hidden", &hidden}} {
		if err := pool.QueryRow(base,
			fmt.Sprintf("INSERT INTO %s (name, company_id, partner_id) VALUES ($1, $2, $3) RETURNING id", orderTable),
			row.name, companyA, partnerA).Scan(row.id); err != nil {
			t.Fatal(err)
		}
	}

	const field = "fn_rule_selection"
	registerSelectionFunction(t, orderModel, field, visibleA, visibleB)

	var modelID, groupID, ruleID int64
	if err := pool.QueryRow(base, "SELECT id FROM ir_model WHERE model = $1", orderModel).Scan(&modelID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(base, "SELECT gid FROM res_groups_users_rel WHERE uid = $1", userID).Scan(&groupID); err != nil {
		t.Fatal(err)
	}
	ruleDomain := fmt.Sprintf(`[["%s", "in", ["selected"]]]`, field)
	if err := pool.QueryRow(base,
		"INSERT INTO ir_rule (name, model_id, domain_force, groups, active, global) VALUES ($1, $2, $3, $4, TRUE, FALSE) RETURNING id",
		"function search rule test", modelID, ruleDomain, []int32{int32(groupID)}).Scan(&ruleID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(base, "INSERT INTO rule_group_rel (rule_id, group_id) VALUES ($1, $2)", ruleID, groupID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		clean := context.Background()
		_, _ = pool.Exec(clean, "DELETE FROM rule_group_rel WHERE rule_id = $1", ruleID)
		_, _ = pool.Exec(clean, "DELETE FROM ir_rule WHERE id = $1", ruleID)
	})
	if err := service.LoadRecordRules(base); err != nil {
		t.Fatal(err)
	}

	ids, err := Search(ctx, pool, orderModel, orderTable, dom.Domain{}, 0, 0, "")
	if err != nil {
		t.Fatalf("Search with function-search rule: %v", err)
	}
	if len(ids) != 2 || ids[0] != visibleA || ids[1] != visibleB {
		t.Fatalf("rule-restricted ids = %v, want [%d %d] (hidden id %d)", ids, visibleA, visibleB, hidden)
	}
}

// TestNestLogicalGroupsRewritesFlatMixedOperators covers the reference's flat
// prefix rule shape: a logical group whose operands carry bare operator tokens
// (["|", "&", a, "|", b, c, ...]). The parser reads those tokens as separators,
// turning the intended "a AND (b OR c)" into "a OR b OR c", so the domain must
// be nested before it is compiled. A group the rule checker composes itself (an
// n-ary OR of complete conditions with no embedded operator token) keeps its
// shape.
func TestNestLogicalGroupsRewritesFlatMixedOperators(t *testing.T) {
	flat := []interface{}{
		"|", "&", []interface{}{"a", "=", 1}, "|", []interface{}{"b", "=", 2}, []interface{}{"c", "=", 3},
		"|", []interface{}{"d", "=", 4}, []interface{}{"e", "=", 5},
	}
	want := []interface{}{
		"|",
		[]interface{}{"&", []interface{}{"a", "=", 1}, []interface{}{"|", []interface{}{"b", "=", 2}, []interface{}{"c", "=", 3}}},
		[]interface{}{"|", []interface{}{"d", "=", 4}, []interface{}{"e", "=", 5}},
	}
	if got := nestLogicalGroups(flat); !reflect.DeepEqual(got, want) {
		t.Fatalf("nestLogicalGroups(flat) = %#v, want %#v", got, want)
	}

	nary := []interface{}{"|", []interface{}{"x", "=", 1}, []interface{}{"y", "=", 2}, []interface{}{"z", "=", 3}}
	if got := nestLogicalGroups(nary); !reflect.DeepEqual(got, nary) {
		t.Fatalf("nestLogicalGroups(n-ary) = %#v, want unchanged %#v", got, nary)
	}
}

// TestFunctionSearchFieldUnsupportedOperatorRefused checks that an operator the
// membership rewrite cannot express is refused rather than mistranslated into a
// column comparison.
func TestFunctionSearchFieldUnsupportedOperatorRefused(t *testing.T) {
	ctx, pool, _, _, orderModel, orderTable, _, _, _, _, _, _, _ := setupCompanyIsolationTest(t)

	const field = "fn_selection"
	registerSelectionFunction(t, orderModel, field)

	_, err := Search(ctx, pool, orderModel, orderTable, dom.Domain{[]interface{}{field, "child_of", "selected"}}, 0, 0, "")
	if err == nil {
		t.Fatal("Search with child_of on a function field: expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "cannot be searched with operator") {
		t.Fatalf("unsupported operator error = %v", err)
	}
}
