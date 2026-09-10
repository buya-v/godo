package computed

import (
	"context"
	"errors"
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
)

func newOnchangeTestModel(t *testing.T, name, table string, fields []string) *registry.Model {
	t.Helper()
	fieldMap := map[string]*registry.Field{}
	for _, f := range fields {
		fieldMap[f] = registry.NewField(f, "char", f, false, false, false, "", "", "", "", nil)
	}
	return registry.NewModel(name, table, "", "", fieldMap)
}

// The whole point of the wiring: editing a field the user can see should
// recompute what depends on it, before anything is saved.
func TestOnchangeRecomputesDependentField(t *testing.T) {
	GetGraph().Clear()
	model := newOnchangeTestModel(t, "x.oc.partner", "x_oc_partner", []string{"name", "display_name"})
	GetMethodRegistry().Register("x.oc.partner", "display_name", func(_ context.Context, _ int64, record map[string]interface{}) (interface{}, error) {
		name, _ := record["name"].(string)
		return "[" + name + "]", nil
	})
	GetGraph().AddDependency("x.oc.partner.display_name", []string{"name"})

	handler := NewOnchangeHandler("x.oc.partner", model)
	values, domains, warning, err := handler(context.Background(), map[string]interface{}{"name": "Acme"}, []string{"name"}, nil)
	if err != nil {
		t.Fatalf("handler returned an error: %v", err)
	}
	if got := values["display_name"]; got != "[Acme]" {
		t.Errorf("display_name = %v, want [Acme]", got)
	}
	if domains != nil || warning != nil {
		t.Errorf("expected no domains or warning, got %v / %v", domains, warning)
	}
}

// The reference answers with only the fields that moved, not the whole form.
func TestOnchangeReturnsOnlyChangedFields(t *testing.T) {
	GetGraph().Clear()
	model := newOnchangeTestModel(t, "x.oc.only", "x_oc_only", []string{"name", "email", "display_name"})
	GetMethodRegistry().Register("x.oc.only", "display_name", func(_ context.Context, _ int64, record map[string]interface{}) (interface{}, error) {
		name, _ := record["name"].(string)
		return name, nil
	})
	GetGraph().AddDependency("x.oc.only.display_name", []string{"name"})

	handler := NewOnchangeHandler("x.oc.only", model)
	values, _, _, err := handler(context.Background(),
		map[string]interface{}{"name": "Acme", "email": "a@b.c", "display_name": "stale"},
		[]string{"name"}, nil)
	if err != nil {
		t.Fatalf("handler returned an error: %v", err)
	}
	if len(values) != 1 {
		t.Fatalf("expected only the recomputed field, got %#v", values)
	}
	if values["display_name"] != "Acme" {
		t.Errorf("display_name = %v, want Acme", values["display_name"])
	}
}

// A field whose recomputed value equals what the caller already had is not
// worth sending back.
func TestOnchangeOmitsUnchangedValues(t *testing.T) {
	GetGraph().Clear()
	model := newOnchangeTestModel(t, "x.oc.same", "x_oc_same", []string{"name", "display_name"})
	GetMethodRegistry().Register("x.oc.same", "display_name", func(_ context.Context, _ int64, record map[string]interface{}) (interface{}, error) {
		return record["name"], nil
	})
	GetGraph().AddDependency("x.oc.same.display_name", []string{"name"})

	handler := NewOnchangeHandler("x.oc.same", model)
	values, _, _, err := handler(context.Background(),
		map[string]interface{}{"name": "Acme", "display_name": "Acme"}, []string{"name"}, nil)
	if err != nil {
		t.Fatalf("handler returned an error: %v", err)
	}
	if len(values) != 0 {
		t.Errorf("expected an empty response, got %#v", values)
	}
}

// Dependencies are registered under bare field names but computed fields under
// "model.field", so "name" is a dependency key shared by every model. Without a
// model filter one model's onchange would run another model's compute
// functions.
func TestOnchangeDoesNotCrossModelBoundaries(t *testing.T) {
	GetGraph().Clear()
	partner := newOnchangeTestModel(t, "x.oc.a", "x_oc_a", []string{"name", "display_name"})
	GetMethodRegistry().Register("x.oc.a", "display_name", func(_ context.Context, _ int64, record map[string]interface{}) (interface{}, error) {
		return "A:" + record["name"].(string), nil
	})
	GetMethodRegistry().Register("x.oc.b", "display_name", func(_ context.Context, _ int64, _ map[string]interface{}) (interface{}, error) {
		return "B-SHOULD-NOT-RUN", nil
	})
	GetGraph().AddDependency("x.oc.a.display_name", []string{"name"})
	GetGraph().AddDependency("x.oc.b.display_name", []string{"name"})

	handler := NewOnchangeHandler("x.oc.a", partner)
	values, _, _, err := handler(context.Background(), map[string]interface{}{"name": "Acme"}, []string{"name"}, nil)
	if err != nil {
		t.Fatalf("handler returned an error: %v", err)
	}
	if values["display_name"] != "A:Acme" {
		t.Errorf("display_name = %v, want A:Acme", values["display_name"])
	}
	if len(values) != 1 {
		t.Errorf("another model's compute function leaked in: %#v", values)
	}
}

// Editing a field nothing depends on must not produce updates.
func TestOnchangeIgnoresUnrelatedFields(t *testing.T) {
	GetGraph().Clear()
	model := newOnchangeTestModel(t, "x.oc.unrelated", "x_oc_unrelated", []string{"name", "note", "display_name"})
	GetMethodRegistry().Register("x.oc.unrelated", "display_name", func(_ context.Context, _ int64, record map[string]interface{}) (interface{}, error) {
		return record["name"], nil
	})
	GetGraph().AddDependency("x.oc.unrelated.display_name", []string{"name"})

	handler := NewOnchangeHandler("x.oc.unrelated", model)
	values, _, _, err := handler(context.Background(), map[string]interface{}{"name": "Acme", "note": "hi"}, []string{"note"}, nil)
	if err != nil {
		t.Fatalf("handler returned an error: %v", err)
	}
	if len(values) != 0 {
		t.Errorf("expected no updates for an unrelated field, got %#v", values)
	}
}

// A half-filled form is the normal state while typing, so a compute function
// that cannot cope must not fail the whole call.
func TestOnchangeSurvivesAFailingComputeFunction(t *testing.T) {
	GetGraph().Clear()
	model := newOnchangeTestModel(t, "x.oc.err", "x_oc_err", []string{"name", "bad", "good"})
	GetMethodRegistry().Register("x.oc.err", "bad", func(_ context.Context, _ int64, _ map[string]interface{}) (interface{}, error) {
		return nil, errors.New("not enough information yet")
	})
	GetMethodRegistry().Register("x.oc.err", "good", func(_ context.Context, _ int64, record map[string]interface{}) (interface{}, error) {
		return "ok:" + record["name"].(string), nil
	})
	GetGraph().AddDependency("x.oc.err.bad", []string{"name"})
	GetGraph().AddDependency("x.oc.err.good", []string{"name"})

	handler := NewOnchangeHandler("x.oc.err", model)
	values, _, _, err := handler(context.Background(), map[string]interface{}{"name": "Acme"}, []string{"name"}, nil)
	if err != nil {
		t.Fatalf("a failing compute function broke the whole onchange: %v", err)
	}
	if values["good"] != "ok:Acme" {
		t.Errorf("good = %v, want ok:Acme", values["good"])
	}
	if _, present := values["bad"]; present {
		t.Errorf("a field whose compute failed should be absent, got %#v", values)
	}
}

// A chained computed field must see the value the earlier link produced, which
// only holds if they are evaluated in dependency order.
func TestOnchangeEvaluatesChainsInDependencyOrder(t *testing.T) {
	GetGraph().Clear()
	model := newOnchangeTestModel(t, "x.oc.chain", "x_oc_chain", []string{"name", "first", "second"})
	GetMethodRegistry().Register("x.oc.chain", "first", func(_ context.Context, _ int64, record map[string]interface{}) (interface{}, error) {
		return "1(" + record["name"].(string) + ")", nil
	})
	GetMethodRegistry().Register("x.oc.chain", "second", func(_ context.Context, _ int64, record map[string]interface{}) (interface{}, error) {
		first, _ := record["first"].(string)
		return "2(" + first + ")", nil
	})
	GetGraph().AddDependency("x.oc.chain.first", []string{"name"})
	GetGraph().AddDependency("x.oc.chain.second", []string{"x.oc.chain.first"})

	handler := NewOnchangeHandler("x.oc.chain", model)
	values, _, _, err := handler(context.Background(), map[string]interface{}{"name": "Acme"}, []string{"name"}, nil)
	if err != nil {
		t.Fatalf("handler returned an error: %v", err)
	}
	if values["first"] != "1(Acme)" {
		t.Errorf("first = %v, want 1(Acme)", values["first"])
	}
	if values["second"] != "2(1(Acme))" {
		t.Errorf("second = %v, want 2(1(Acme)); the chain was evaluated out of order", values["second"])
	}
}

// An unsaved form has no id. That is not an error.
func TestOnchangeWorksWithoutARecordID(t *testing.T) {
	GetGraph().Clear()
	model := newOnchangeTestModel(t, "x.oc.noid", "x_oc_noid", []string{"name", "seen_id"})
	GetMethodRegistry().Register("x.oc.noid", "seen_id", func(_ context.Context, recordID int64, _ map[string]interface{}) (interface{}, error) {
		return recordID, nil
	})
	GetGraph().AddDependency("x.oc.noid.seen_id", []string{"name"})

	handler := NewOnchangeHandler("x.oc.noid", model)
	values, _, _, err := handler(context.Background(), map[string]interface{}{"name": "Acme"}, []string{"name"}, nil)
	if err != nil {
		t.Fatalf("handler returned an error: %v", err)
	}
	if values["seen_id"] != int64(0) {
		t.Errorf("seen_id = %v, want 0 for an unsaved form", values["seen_id"])
	}
}
