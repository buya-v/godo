package models_test

import (
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"

	// Import the models package from the base module to ensure its init() functions are run
	_ "github.com/buya-v/godo/modules/base/models"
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
