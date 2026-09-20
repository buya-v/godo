package testutil

import (
	"fmt"
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
)

// SelectionOption is the value/label pair the ORM exposes for a selection
// field, mirroring Odoo's [value, label] pairs.
type SelectionOption struct {
	Value string
	Label string
}

// AssertSelectionValues checks that a registered selection field declares
// exactly the expected options, in order, and that the field accepts every
// declared value while rejecting one that is not declared. It mirrors the
// check validateSelectionValues performs on Create and Write, so a field that
// fails this assertion is exactly one whose out-of-range values are rejected
// by the write path.
func AssertSelectionValues(t *testing.T, modelName, fieldName string, expected []SelectionOption) {
	t.Helper()

	field, err := FieldForModel(modelName, fieldName)
	if err != nil {
		t.Fatal(err)
	}

	optionPairs := field.Selection()
	if len(optionPairs) != len(expected) {
		t.Fatalf("%s.%s: got %d selection options, want %d (%v)",
			modelName, fieldName, len(optionPairs), len(expected), optionPairs)
	}
	for i, want := range expected {
		if optionPairs[i].Value != want.Value || optionPairs[i].Label != want.Label {
			t.Fatalf("%s.%s option %d: got [%q, %q], want [%q, %q]",
				modelName, fieldName, i,
				optionPairs[i].Value, optionPairs[i].Label, want.Value, want.Label)
		}
	}

	for _, want := range expected {
		if !field.IsValidSelectionValue(want.Value) {
			t.Errorf("%s.%s rejects its own declared value %q", modelName, fieldName, want.Value)
		}
	}
	if field.IsValidSelectionValue(SelectionOutOfRangeValue) {
		t.Errorf("%s.%s accepts out-of-range value %q", modelName, fieldName, SelectionOutOfRangeValue)
	}
}

// SelectionOutOfRangeValue is deliberately absent from every option list the
// shared models declare.
const SelectionOutOfRangeValue = "__godo_not_a_selection_value__"

// FieldForModel fetches a field from a registered model, failing the test with
// a descriptive error when either the model or the field is missing.
func FieldForModel(modelName, fieldName string) (*registry.Field, error) {
	model, ok := registry.GetRegistry().Get(modelName)
	if !ok {
		return nil, fmt.Errorf("model %s is not registered", modelName)
	}
	field, ok := model.Fields()[fieldName]
	if !ok {
		return nil, fmt.Errorf("field %s.%s is not registered", modelName, fieldName)
	}
	return field, nil
}
