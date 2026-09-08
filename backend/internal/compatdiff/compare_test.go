package compatdiff

import (
	"strings"
	"testing"
)

func TestCompareEquivalentObservations(t *testing.T) {
	reference := Observation{
		Scenario:   "partner-create",
		Capability: "ORM-002",
		Operation:  "create",
		Result:     map[string]interface{}{"name": "Ada", "active": true},
		SideEffects: []SideEffect{
			{Kind: "update", Model: "res.partner", Values: map[string]interface{}{"active": true}},
			{Kind: "create", Model: "res.partner", Values: map[string]interface{}{"name": "Ada"}},
		},
		Metadata: map[string]interface{}{"duration_ms": 12.0},
	}
	candidate := Observation{
		Scenario:   "partner-create",
		Capability: "ORM-002",
		Operation:  "create",
		Result:     map[string]interface{}{"active": true, "name": "Ada"},
		SideEffects: []SideEffect{
			{Kind: "create", Model: "res.partner", Values: map[string]interface{}{"name": "Ada"}},
			{Kind: "update", Model: "res.partner", Values: map[string]interface{}{"active": true}},
		},
		Metadata: map[string]interface{}{"duration_ms": 4.0},
	}

	if err := Compare(reference, candidate, Options{IgnoreMetadataKeys: []string{"duration_ms"}}); err != nil {
		t.Fatal(err)
	}
}

func TestCompareCanIgnoreEquivalentErrorMessages(t *testing.T) {
	reference := Observation{
		Scenario:   "required-name",
		Capability: "ORM-002",
		Operation:  "create",
		Error:      &ObservedError{Category: "validation", Message: "name is required"},
	}
	candidate := reference
	candidate.Error = &ObservedError{Category: "validation", Message: "missing required field: name"}

	if err := Compare(reference, candidate, Options{IgnoreErrorMessage: true}); err != nil {
		t.Fatal(err)
	}
}

func TestCompareReportsMismatch(t *testing.T) {
	reference := Observation{
		Scenario:   "partner-active",
		Capability: "ORM-002",
		Operation:  "read",
		Result:     map[string]interface{}{"active": true},
	}
	candidate := reference
	candidate.Result = map[string]interface{}{"active": false}

	err := Compare(reference, candidate, Options{})
	if err == nil {
		t.Fatal("expected mismatch")
	}
	if !strings.Contains(err.Error(), "reference") || !strings.Contains(err.Error(), "candidate") {
		t.Fatalf("mismatch should include both observations: %v", err)
	}
}

func TestCompareDoesNotMutateInputs(t *testing.T) {
	reference := Observation{
		Scenario:   "metadata",
		Capability: "TEST-001",
		Operation:  "compare",
		Metadata:   map[string]interface{}{"ignored": "keep me"},
	}
	candidate := reference

	if err := Compare(reference, candidate, Options{IgnoreMetadataKeys: []string{"ignored"}}); err != nil {
		t.Fatal(err)
	}
	if reference.Metadata["ignored"] != "keep me" {
		t.Fatal("Compare mutated its input")
	}
}
