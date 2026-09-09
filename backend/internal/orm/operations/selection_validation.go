package operations

import (
	"fmt"

	"github.com/buya-v/godo/internal/orm/registry"
)

// validateSelectionValues rejects a value that is not one of a selection
// field's declared options, matching Odoo's
// "Wrong value for <model>.<field>: '<value>'".
//
// Selection options were not modelled at all before, so any string persisted
// into a selection column and a record could reach a state no code path
// expects. Fields with no declared options are left unvalidated, so this cannot
// break the 24 selection fields that have not declared theirs yet.
func validateSelectionValues(model *registry.Model, modelName string, values map[string]interface{}) error {
	if model == nil {
		return nil
	}
	for fieldName, raw := range values {
		field, known := model.Fields()[fieldName]
		if !known || field.Type() != "selection" {
			continue
		}
		if len(field.Selection()) == 0 {
			continue
		}
		text, isText := raw.(string)
		if !isText {
			continue
		}
		if !field.IsValidSelectionValue(text) {
			return fmt.Errorf("Wrong value for %s.%s: %q", modelName, fieldName, text)
		}
	}
	return nil
}
