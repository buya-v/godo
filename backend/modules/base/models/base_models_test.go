package models_test

import (
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"

	// Import the models package from the base module to ensure its init() functions are run
	_ "github.com/buya-v/godo/modules/base/models"

	// Register the project models too, so the blocked project.task fields below
	// can be fetched from the registry.
	_ "github.com/buya-v/godo/modules/project"
)

func TestBaseModelsRegistration(t *testing.T) {
	// Get the global registry
	reg := registry.GetRegistry()

	// List of models expected to be registered by the base module's init() functions
	// Note: Product models are in a separate module and not included here
	expectedModels := []string{
		"res.users",
		"ir.model",
		"ir.model.fields",
		"res.partner",
		"res.company",
		"res.groups",
		"ir.model.access",
		"ir.rule",
	}

	// Verify each expected model is registered
	for _, modelName := range expectedModels {
		model, ok := reg.Get(modelName)
		if !ok {
			t.Errorf("Model '%s' was not found in the registry", modelName)
		}
		if model == nil {
			t.Errorf("Model '%s' was found but is nil", modelName)
		}
		// Optionally, you can add more assertions about the model's fields, etc.
	}

	// Verify that the total count of registered models is as expected
	// This assumes only these models are registered globally by default.
	// If other tests or modules register models, this count will need adjustment.
	if reg.Count() < len(expectedModels) {
		t.Errorf("Expected at least %d models to be registered, but found %d", len(expectedModels), reg.Count())
	}
}

// TestAnnotatedSelectionFields pins the shared base selection fields to the
// pinned reference's own fields_get options and proves each now rejects a value
// outside that list, while still accepting every value inside it.
func TestAnnotatedSelectionFields(t *testing.T) {
	testutil.AssertSelectionValues(t, "ir.attachment", "type", []testutil.SelectionOption{
		{Value: "url", Label: "URL"},
		{Value: "binary", Label: "File"},
	})
	testutil.AssertSelectionValues(t, "ir.actions.report", "binding_type", []testutil.SelectionOption{
		{Value: "action", Label: "Action"},
		{Value: "report", Label: "Report"},
	})
}

// TestResCompanyOrganisationTypeSelection pins res.company.organisation_type,
// a deliberate godo-only classification (REF-001j): the pinned reference
// declares no field that classifies the organisation, so its four options are
// godo's own. They are annotated from day one so validateSelectionValues
// rejects an out-of-range value on create and write; an un-annotated selection
// field would accept any value. AssertSelectionValues asserts both the declared
// options and that rejection with the same predicate the create/write paths
// use, without weakening either.
func TestResCompanyOrganisationTypeSelection(t *testing.T) {
	testutil.AssertSelectionValues(t, "res.company", "organisation_type", []testutil.SelectionOption{
		{Value: "company", Label: "Company"},
		{Value: "government", Label: "Government"},
		{Value: "ngo", Label: "Non-Governmental"},
		{Value: "other", Label: "Other"},
	})
}

// TestBlockedSelectionFieldsStayUnannotated pins the three selection fields
// ORM-006e deliberately left without options: each has a reference counterpart
// that declares a selection, but godo already stores rows whose value the
// reference does not declare, so annotating the field would make every one of
// those rows unwritable. ORM-006f pins the metadata state -- the reference
// declares a selection and godo declares none -- rather than godo's stored
// values, because the stored data moves with each database while "godo declares
// no options here" is stable and is exactly the condition that must not change
// silently. Annotating any of these is a data migration, not an annotation:
// migrate the out-of-list stored values to the reference's vocabulary FIRST, in
// a separate owner-approved slice, then annotate the field and delete the pin.
//
// testutil.AssertSelectionValues does not fit here: it asserts that godo
// declares exactly the expected options, and these fields must declare none.
// The reference options below were measured with fields_get on the pinned
// reference (godo_ref_apps) on 2026-09-20 and godo declares none of them; the
// storedOutside text records the godo values outside that list, so a reader can
// see the data the migration has to move.
func TestBlockedSelectionFieldsStayUnannotated(t *testing.T) {
	cases := []struct {
		model     string
		field     string
		reference []testutil.SelectionOption
		// storedOutside names the godo values the reference does not declare.
		storedOutside string
	}{
		{
			model: "ir.actions.report",
			field: "report_type",
			reference: []testutil.SelectionOption{
				{Value: "qweb-html", Label: "HTML"},
				{Value: "qweb-pdf", Label: "PDF"},
				{Value: "qweb-text", Label: "Text"},
			},
			storedOutside: "NULL, csv, html, pdf, text and xlsx rows",
		},
		{
			model: "project.task",
			field: "priority",
			reference: []testutil.SelectionOption{
				{Value: "0", Label: "Low"},
				{Value: "1", Label: "High"},
			},
			storedOutside: "rows storing 'normal'",
		},
		{
			model: "project.task",
			field: "state",
			reference: []testutil.SelectionOption{
				{Value: "01_in_progress", Label: "In Progress"},
				{Value: "02_changes_requested", Label: "Changes Requested"},
				{Value: "03_approved", Label: "Approved"},
				{Value: "1_done", Label: "Done"},
				{Value: "1_canceled", Label: "Cancelled"},
				{Value: "04_waiting_normal", Label: "Waiting"},
			},
			storedOutside: "rows storing 'normal'",
		},
	}

	for _, tc := range cases {
		t.Run(tc.model+"."+tc.field, func(t *testing.T) {
			// The reference declares a selection; an empty recorded list would
			// mean this pin had lost the reference's side of the fact.
			if len(tc.reference) == 0 {
				t.Fatalf("%s.%s: the pinned reference declares a selection, but none was recorded", tc.model, tc.field)
			}

			field, err := testutil.FieldForModel(tc.model, tc.field)
			if err != nil {
				t.Fatal(err)
			}
			if got := field.Selection(); len(got) != 0 {
				t.Fatalf("%s.%s now declares %d options (%v); it must stay unannotated. "+
					"The pinned reference declares %v, but godo already stores values outside that list "+
					"(%s), so declaring the reference's options would make every one of those rows unwritable. "+
					"Migrate the out-of-list stored values to the reference's vocabulary FIRST, in a separate "+
					"owner-approved slice, and only then annotate the field and delete this pin.",
					tc.model, tc.field, len(got), got, tc.reference, tc.storedOutside)
			}
		})
	}
}
