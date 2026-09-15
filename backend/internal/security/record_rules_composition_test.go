package security

import (
	"context"
	"reflect"
	"strings"
	"testing"

	dom "github.com/buya-v/godo/internal/orm/domain"
)

// This file locks the record-rule composition to Odoo semantics and asserts it
// on GENERATED SQL (via dom.Parse), never on domain shape. The multi-rule union
// defect survived a fully green suite because shape-only assertions cannot see
// that a domain has an infix "|" between leaves, which the parser discards:
// RuleChecker.ApplyRules used to emit [leafA, "|", leafB] and the parser
// silently dropped the operator string, producing "rule1 AND ( )"-style SQL.
// Every operand composed below is a plain []interface{} through dom.Operand so
// the parser's .([]interface{}) assertions always succeed.

// recordRuleDomain builds a single-leaf rule domain: [field, "=", value].
func recordRuleDomain(field string, value int64) dom.Domain {
	return dom.Domain{[]interface{}{field, "=", value}}
}

// newRecordRule builds an active rule; when global is false the rule applies
// only to users holding one of the supplied groups.
func newRecordRule(d dom.Domain, global bool, groups ...string) *RecordRule {
	return &RecordRule{Model: "res.partner", Domain: d, Active: true, Global: global, Groups: groups}
}

// applyRulesSQL applies rules to baseDomain and returns the generated SQL and
// bound arguments, failing the test if ApplyRules or dom.Parse errors.
func applyRulesSQL(t *testing.T, rules []*RecordRule, base dom.Domain, userID int64, groups []string) (string, []interface{}) {
	t.Helper()
	rc := NewRuleChecker()
	for _, rule := range rules {
		rc.AddRule(rule)
	}
	modified, err := rc.ApplyRules(context.Background(), "res.partner", base, userID, groups)
	if err != nil {
		t.Fatalf("ApplyRules() error = %v", err)
	}
	sql, args, err := dom.Parse(modified, "t")
	if err != nil {
		t.Fatalf("composed domain must parse: %v (domain %#v)", err, modified)
	}
	return sql, args
}

func TestApplyRecordRulesComposition_TwoGroupRulesUnion(t *testing.T) {
	rules := []*RecordRule{
		newRecordRule(recordRuleDomain("user_id", 1), false, "g1"),
		newRecordRule(recordRuleDomain("user_id", 2), false, "g2"),
	}
	sql, args := applyRulesSQL(t, rules, dom.Domain{}, 7, []string{"g1", "g2"})

	want := "t.user_id = $1 OR t.user_id = $2"
	if !strings.Contains(sql, want) {
		t.Errorf("rules from two groups must be ORed together\n got: %s\nwant substring: %s", sql, want)
	}
	if len(args) != 2 {
		t.Errorf("both rule leaves must be bound, got %d args %#v (sql %s)", len(args), args, sql)
	}
}

func TestApplyRecordRulesComposition_ThreeGroupRulesUnion(t *testing.T) {
	rules := []*RecordRule{
		newRecordRule(recordRuleDomain("user_id", 1), false, "g1"),
		newRecordRule(recordRuleDomain("user_id", 2), false, "g2"),
		newRecordRule(recordRuleDomain("user_id", 3), false, "g3"),
	}
	sql, args := applyRulesSQL(t, rules, dom.Domain{}, 7, []string{"g1", "g2", "g3"})

	// Odoo's "|" is strictly binary, so the union of three rules nests
	// pairwise instead of emitting a flat n-ary ["|", r1, r2, r3] that the
	// reference would read as (r1 OR r2) AND r3.
	want := "t.user_id = $1 OR (t.user_id = $2 OR t.user_id = $3)"
	if !strings.Contains(sql, want) {
		t.Errorf("all three group rules must be ORed together\n got: %s\nwant substring: %s", sql, want)
	}
	if len(args) != 3 {
		t.Errorf("all three rule leaves must be bound, got %d args %#v (sql %s)", len(args), args, sql)
	}
}

func TestApplyRecordRulesComposition_GroupUnionWithBaseDomain(t *testing.T) {
	base := dom.Domain{[]interface{}{"active", "=", true}}
	rules := []*RecordRule{
		newRecordRule(recordRuleDomain("user_id", 1), false, "g1"),
		newRecordRule(recordRuleDomain("user_id", 2), false, "g2"),
	}
	sql, args := applyRulesSQL(t, rules, base, 7, []string{"g1", "g2"})

	want := "t.active = $1 AND (t.user_id = $2 OR t.user_id = $3)"
	if !strings.Contains(sql, want) {
		t.Errorf("base domain must be ANDed with the group union\n got: %s\nwant substring: %s", sql, want)
	}
	if len(args) != 3 {
		t.Errorf("base leaf plus both rule leaves must be bound, got %d args %#v (sql %s)", len(args), args, sql)
	}
}

func TestApplyRecordRulesComposition_SingleGroupRuleUnchanged(t *testing.T) {
	ruleDomain := recordRuleDomain("user_id", 5)
	sql, args := applyRulesSQL(t, []*RecordRule{newRecordRule(ruleDomain, false, "g1")}, dom.Domain{}, 7, []string{"g1"})

	wantSQL, wantArgs, err := dom.Parse(ruleDomain, "t")
	if err != nil {
		t.Fatalf("rule domain must parse: %v", err)
	}
	if sql != wantSQL {
		t.Errorf("single group rule must keep its original SQL\n got: %s\nwant: %s", sql, wantSQL)
	}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Errorf("single group rule args mismatch: got %#v want %#v", args, wantArgs)
	}
}

func TestApplyRecordRulesComposition_SingleMultiLeafGroupRuleUnchanged(t *testing.T) {
	ruleDomain := dom.Domain{
		[]interface{}{"state", "=", "draft"},
		[]interface{}{"user_id", "=", int64(9)},
	}
	sql, args := applyRulesSQL(t, []*RecordRule{newRecordRule(ruleDomain, false, "g1")}, dom.Domain{}, 7, []string{"g1"})

	wantSQL, wantArgs, err := dom.Parse(ruleDomain, "t")
	if err != nil {
		t.Fatalf("rule domain must parse: %v", err)
	}
	if sql != wantSQL {
		t.Errorf("single multi-leaf rule must keep its original ANDed SQL\n got: %s\nwant: %s", sql, wantSQL)
	}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Errorf("single multi-leaf rule args mismatch: got %#v want %#v", args, wantArgs)
	}
}

func TestApplyRecordRulesComposition_SingleGlobalRuleUnchanged(t *testing.T) {
	ruleDomain := recordRuleDomain("company_id", 10)
	sql, args := applyRulesSQL(t, []*RecordRule{newRecordRule(ruleDomain, true)}, dom.Domain{}, 7, nil)

	wantSQL, wantArgs, err := dom.Parse(ruleDomain, "t")
	if err != nil {
		t.Fatalf("rule domain must parse: %v", err)
	}
	if sql != wantSQL {
		t.Errorf("single global rule must keep its original SQL\n got: %s\nwant: %s", sql, wantSQL)
	}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Errorf("single global rule args mismatch: got %#v want %#v", args, wantArgs)
	}
}

func TestApplyRecordRulesComposition_GlobalAndsGroupUnion(t *testing.T) {
	rules := []*RecordRule{
		newRecordRule(recordRuleDomain("company_id", 10), true),
		newRecordRule(recordRuleDomain("user_id", 1), false, "g1"),
		newRecordRule(recordRuleDomain("user_id", 2), false, "g2"),
	}
	sql, args := applyRulesSQL(t, rules, dom.Domain{}, 7, []string{"g1", "g2"})

	want := "t.company_id = $1 AND (t.user_id = $2 OR t.user_id = $3)"
	if !strings.Contains(sql, want) {
		t.Errorf("global rule must be ANDed with the group union\n got: %s\nwant substring: %s", sql, want)
	}
	if len(args) != 3 {
		t.Errorf("global leaf plus both group leaves must be bound, got %d args %#v (sql %s)", len(args), args, sql)
	}
}

func TestApplyRecordRulesComposition_GlobalAndsSingleGroupRule(t *testing.T) {
	rules := []*RecordRule{
		newRecordRule(recordRuleDomain("company_id", 10), true),
		newRecordRule(recordRuleDomain("user_id", 1), false, "g1"),
	}
	sql, args := applyRulesSQL(t, rules, dom.Domain{}, 7, []string{"g1"})

	want := "t.company_id = $1 AND t.user_id = $2"
	if !strings.Contains(sql, want) {
		t.Errorf("global rule must be ANDed with the group rule, not ORed\n got: %s\nwant substring: %s", sql, want)
	}
	if strings.Contains(sql, "OR") {
		t.Errorf("global-vs-group interaction must not OR the rules together: %s", sql)
	}
	if len(args) != 2 {
		t.Errorf("global leaf plus group leaf must be bound, got %d args %#v (sql %s)", len(args), args, sql)
	}
}

func TestApplyRecordRulesComposition_TwoGlobalRulesAnded(t *testing.T) {
	rules := []*RecordRule{
		newRecordRule(recordRuleDomain("company_id", 10), true),
		newRecordRule(recordRuleDomain("active", 1), true),
	}
	sql, args := applyRulesSQL(t, rules, dom.Domain{}, 7, nil)

	want := "t.company_id = $1 AND t.active = $2"
	if !strings.Contains(sql, want) {
		t.Errorf("global rules must be ANDed together\n got: %s\nwant substring: %s", sql, want)
	}
	if len(args) != 2 {
		t.Errorf("both global leaves must be bound, got %d args %#v (sql %s)", len(args), args, sql)
	}
}

func TestApplyRecordRulesComposition_ZeroApplicableRulesPreservesBase(t *testing.T) {
	base := dom.Domain{[]interface{}{"active", "=", true}}
	rules := []*RecordRule{newRecordRule(recordRuleDomain("user_id", 1), false, "g1")}
	// User 7 is in "other", so the g1 rule does not apply.
	sql, args := applyRulesSQL(t, rules, base, 7, []string{"other"})

	wantSQL, wantArgs, err := dom.Parse(base, "t")
	if err != nil {
		t.Fatalf("base domain must parse: %v", err)
	}
	if sql != wantSQL {
		t.Errorf("base domain must survive untouched when no rule applies\n got: %s\nwant: %s", sql, wantSQL)
	}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Errorf("base args mismatch: got %#v want %#v", args, wantArgs)
	}
}
