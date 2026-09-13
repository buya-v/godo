package operations

import (
	"testing"

	dom "github.com/buya-v/godo/internal/orm/domain"
)

func TestDomainReferencesFieldFindsNestedDisplayName(t *testing.T) {
	domain := dom.Domain{[]interface{}{
		"|",
		[]interface{}{"name", "ilike", "x"},
		[]interface{}{"display_name", "=", "Acme, John"},
	}}
	if !domainReferencesField([]interface{}(domain), "display_name") {
		t.Fatal("expected nested display_name leaf to be detected")
	}
	if domainReferencesField([]interface{}(domain), "email") {
		t.Fatal("did not expect email to be reported present")
	}
}

func TestDomainReferencesFieldHandlesNestedDomains(t *testing.T) {
	domain := dom.Domain{
		[]interface{}{"active", "=", true},
		dom.Domain{[]interface{}{"display_name", "ilike", "acme"}},
	}
	if !domainReferencesField([]interface{}(domain), "display_name") {
		t.Fatal("expected display_name inside a nested dom.Domain to be detected")
	}
}

func TestRewriteComputedNameItemsEquality(t *testing.T) {
	values := map[int64]string{1: "Acme, John", 2: "Acme, Jane", 3: "Other"}
	got := rewriteComputedNameItems(
		[]interface{}{[]interface{}{"display_name", "=", "Acme, John"}},
		values,
	)
	want := dom.Domain{[]interface{}{"id", "in", []interface{}{int64(1)}}}
	if !domainsEqual(got, []interface{}(want)) {
		t.Fatalf("equality rewrite = %#v, want %#v", got, []interface{}(want))
	}
}

func TestRewriteComputedNameItemsIlikeIsSubstringAndCaseInsensitive(t *testing.T) {
	values := map[int64]string{1: "Acme, John", 2: "Acme, Jane", 3: "Other"}
	got := rewriteComputedNameItems(
		[]interface{}{[]interface{}{"display_name", "ilike", "jane"}},
		values,
	)
	want := dom.Domain{[]interface{}{"id", "in", []interface{}{int64(2)}}}
	if !domainsEqual(got, []interface{}(want)) {
		t.Fatalf("ilike rewrite = %#v, want %#v", got, []interface{}(want))
	}
}

func TestRewriteComputedNameItemsLeadingWildcard(t *testing.T) {
	values := map[int64]string{1: "Acme, John", 2: "Other"}
	got := rewriteComputedNameItems(
		[]interface{}{[]interface{}{"display_name", "ilike", "%John"}},
		values,
	)
	want := dom.Domain{[]interface{}{"id", "in", []interface{}{int64(1)}}}
	if !domainsEqual(got, []interface{}(want)) {
		t.Fatalf("leading wildcard rewrite = %#v, want %#v", got, []interface{}(want))
	}
}

func TestRewriteComputedNameItemsNotEqual(t *testing.T) {
	values := map[int64]string{1: "Acme, John", 2: "Other"}
	got := rewriteComputedNameItems(
		[]interface{}{[]interface{}{"display_name", "!=", "Acme, John"}},
		values,
	)
	want := dom.Domain{[]interface{}{"id", "in", []interface{}{int64(2)}}}
	if !domainsEqual(got, []interface{}(want)) {
		t.Fatalf("not-equal rewrite = %#v, want %#v", got, []interface{}(want))
	}
}

func TestRewriteComputedNameItemsNoMatchIsFalseId(t *testing.T) {
	values := map[int64]string{1: "Acme, John"}
	got := rewriteComputedNameItems(
		[]interface{}{[]interface{}{"display_name", "=", "Does Not Exist"}},
		values,
	)
	want := dom.Domain{[]interface{}{"id", "=", int64(0)}}
	if !domainsEqual(got, []interface{}(want)) {
		t.Fatalf("no-match rewrite = %#v, want %#v", got, []interface{}(want))
	}
}

func TestRewriteComputedNameItemsKeepsOtherFieldsAndNesting(t *testing.T) {
	values := map[int64]string{1: "Acme, John", 2: "Other"}
	got := rewriteComputedNameItems(
		[]interface{}{
			"&",
			[]interface{}{"active", "=", true},
			[]interface{}{"display_name", "=", "Acme, John"},
		},
		values,
	)
	want := []interface{}{
		"&",
		[]interface{}{"active", "=", true},
		[]interface{}{"id", "in", []interface{}{int64(1)}},
	}
	if !domainsEqual(got, want) {
		t.Fatalf("nested rewrite = %#v, want %#v", got, want)
	}
}

func TestRewriteComputedNameItemsUnsupportedOperatorIsLeftAlone(t *testing.T) {
	values := map[int64]string{1: "Acme, John"}
	got := rewriteComputedNameItems(
		[]interface{}{[]interface{}{"display_name", "=?", "Acme, John"}},
		values,
	)
	want := []interface{}{[]interface{}{"display_name", "=?", "Acme, John"}}
	if !domainsEqual(got, want) {
		t.Fatalf("unsupported operator rewrite = %#v, want untouched %#v", got, want)
	}
}

func TestComputedNameMatchesSemantics(t *testing.T) {
	cases := []struct {
		operator string
		want     interface{}
		got      string
		match    bool
	}{
		{"=", "Acme, John", "Acme, John", true},
		{"=", "acme, john", "Acme, John", false},
		{"!=", "Other", "Acme, John", true},
		{"like", "cme", "Acme, John", true},
		{"like", "%Acme%", "Acme, John", true},
		{"not like", "zzz", "Acme, John", true},
		{"ilike", "ACME", "Acme, John", true},
		{"not ilike", "ACME", "Acme, John", false},
		{"=like", "Acme%", "Acme, John", true},
		{"=like", "cme%", "Acme, John", false},
		{"=ilike", "acme%", "Acme, John", true},
		{"in", []interface{}{"Other", "Acme, John"}, "Acme, John", true},
		{"in", []interface{}{"Other"}, "Acme, John", false},
		{"not in", []interface{}{"Other"}, "Acme, John", true},
	}
	for _, test := range cases {
		got, ok := computedNameMatches(test.operator, test.want, test.got)
		if !ok {
			t.Errorf("operator %q unexpectedly unsupported", test.operator)
			continue
		}
		if got != test.match {
			t.Errorf("operator %q want %v got %v", test.operator, test.match, got)
		}
	}
}

func TestComputedNameMatchesUnderscoreWildcard(t *testing.T) {
	got, ok := computedNameMatches("like", "Acme, J_hn", "Acme, John")
	if !ok || !got {
		t.Fatalf("underscore wildcard should match: ok=%v got=%v", ok, got)
	}
}

func TestComputedNameMatchesRejectsNonStringValue(t *testing.T) {
	if _, ok := computedNameMatches("=", int64(5), "Acme"); ok {
		t.Fatal("non-string equality value should be reported unsupported")
	}
}

// domainsEqual compares the nested []interface{} structure the domain API uses.
func domainsEqual(a, b []interface{}) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		switch av := a[i].(type) {
		case []interface{}:
			bv, ok := b[i].([]interface{})
			if !ok || !domainsEqual(av, bv) {
				return false
			}
		default:
			if a[i] != b[i] {
				return false
			}
		}
	}
	return true
}
