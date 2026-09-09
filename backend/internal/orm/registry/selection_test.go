package registry

import "testing"

// Selection options were not modelled at all: fields_get returned no legal
// values, so a client could not render a dropdown, and nothing validated a
// write -- crm.lead.type accepted "banana" and stored it, where Odoo answers
// "Wrong value for crm.lead.type: 'banana'".
func TestFieldSelection(t *testing.T) {
	field := NewField("type", "selection", "Type", false, false, true, "", "", "", "", nil).
		SetSelection("lead", "Lead", "opportunity", "Opportunity")

	options := field.Selection()
	if len(options) != 2 {
		t.Fatalf("expected 2 options, got %d", len(options))
	}
	if options[0].Value != "lead" || options[0].Label != "Lead" {
		t.Errorf("first option = %+v, want {lead Lead}", options[0])
	}

	for _, valid := range []string{"lead", "opportunity", ""} {
		if !field.IsValidSelectionValue(valid) {
			t.Errorf("%q must be accepted", valid)
		}
	}
	for _, invalid := range []string{"banana", "Lead", "LEAD"} {
		if field.IsValidSelectionValue(invalid) {
			t.Errorf("%q must be rejected", invalid)
		}
	}
}

// A field that has not declared options keeps its previous behaviour, so the
// selection fields that have not been annotated yet are not suddenly rejected.
func TestFieldWithoutSelectionAcceptsAnything(t *testing.T) {
	field := NewField("state", "selection", "State", false, false, true, "", "", "", "", nil)
	if len(field.Selection()) != 0 {
		t.Fatal("expected no declared options")
	}
	for _, value := range []string{"draft", "anything", ""} {
		if !field.IsValidSelectionValue(value) {
			t.Errorf("%q must be accepted when no options are declared", value)
		}
	}
}

func TestSetSelectionIgnoresOddPairs(t *testing.T) {
	field := NewField("type", "selection", "Type", false, false, true, "", "", "", "", nil).
		SetSelection("lead", "Lead", "orphan")
	if len(field.Selection()) != 0 {
		t.Errorf("an unpaired value list must be ignored, got %+v", field.Selection())
	}
}
