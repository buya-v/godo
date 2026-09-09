package domain

import (
	"strings"
	"testing"
)

// Relational traversal resolves the related records first and then tests the
// relation column against their ids, so the list can be large. Binding one
// parameter per element hits the driver's 65535-parameter ceiling; a single
// array parameter has no such limit.
func TestLongIntegerInListUsesArrayParameter(t *testing.T) {
	ids := make([]interface{}, 0, inlineInListLimit+1)
	for i := 0; i <= inlineInListLimit; i++ {
		ids = append(ids, int64(i))
	}

	where, args, err := Parse(Domain{[]interface{}{"id", "in", ids}}, "res_partner")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if !strings.Contains(where, "= ANY($1)") {
		t.Errorf("expected a single array parameter, got %q", where)
	}
	if len(args) != 1 {
		t.Fatalf("expected exactly 1 bound parameter, got %d", len(args))
	}
	if _, ok := args[0].([]int64); !ok {
		t.Errorf("expected the parameter to be []int64, got %T", args[0])
	}
}

// Small lists keep the inline form, so existing behaviour and query plans are
// unchanged for the common case.
func TestShortInListStaysInline(t *testing.T) {
	where, args, err := Parse(Domain{[]interface{}{"id", "in", []interface{}{int64(1), int64(2), int64(3)}}}, "res_partner")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if strings.Contains(where, "ANY(") {
		t.Errorf("a short list must stay inline, got %q", where)
	}
	if len(args) != 3 {
		t.Errorf("expected 3 bound parameters, got %d", len(args))
	}
}

// A long list that is not all integers cannot become an int array and must keep
// the inline form rather than be silently mis-encoded.
func TestLongNonIntegerInListStaysInline(t *testing.T) {
	values := make([]interface{}, 0, inlineInListLimit+1)
	for i := 0; i <= inlineInListLimit; i++ {
		values = append(values, "name")
	}
	where, args, err := Parse(Domain{[]interface{}{"name", "in", values}}, "res_partner")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if strings.Contains(where, "ANY(") {
		t.Errorf("a non-integer list must stay inline, got %q", where)
	}
	if len(args) != len(values) {
		t.Errorf("expected %d bound parameters, got %d", len(values), len(args))
	}
}

// NOT IN has the same parameter-ceiling exposure as IN and must use the array
// form on the same terms. NULL semantics differ between `NOT IN (...)` and
// `NOT (col = ANY(...))` only when the list contains NULL, which an
// all-integer list never does.
func TestLongIntegerNotInListUsesArrayParameter(t *testing.T) {
	ids := make([]interface{}, 0, inlineInListLimit+1)
	for i := 0; i <= inlineInListLimit; i++ {
		ids = append(ids, int64(i))
	}

	where, args, err := Parse(Domain{[]interface{}{"id", "not in", ids}}, "res_partner")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if !strings.Contains(where, "NOT (") || !strings.Contains(where, "= ANY($1)") {
		t.Errorf("expected a negated array test, got %q", where)
	}
	if len(args) != 1 {
		t.Fatalf("expected exactly 1 bound parameter, got %d", len(args))
	}
}

func TestShortNotInListStaysInline(t *testing.T) {
	where, args, err := Parse(Domain{[]interface{}{"id", "not in", []interface{}{int64(1), int64(2)}}}, "res_partner")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if strings.Contains(where, "ANY(") {
		t.Errorf("a short list must stay inline, got %q", where)
	}
	if len(args) != 2 {
		t.Errorf("expected 2 bound parameters, got %d", len(args))
	}
}
