package models_test

import (
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"

	// Import the models package from the base module to ensure its init() functions are run.
	_ "github.com/buya-v/godo/modules/base/models"
)

// TestResLangModelRegistration pins the res.lang model that I18N-001 needs:
// the language table the active-language lookup and the formatting defaults
// read. It asserts the model is registered with the reference's stored fields
// so a later change cannot silently drop one.
func TestResLangModelRegistration(t *testing.T) {
	model, ok := registry.GetRegistry().Get("res.lang")
	if !ok {
		t.Fatal("model res.lang is not registered")
	}
	if got, want := model.Table(), "res_lang"; got != want {
		t.Errorf("res.lang table = %q, want %q", got, want)
	}

	wantTypes := map[string]string{
		"id":            "integer",
		"name":          "char",
		"code":          "char",
		"iso_code":      "char",
		"url_code":      "char",
		"direction":     "selection",
		"date_format":   "char",
		"time_format":   "char",
		"week_start":    "selection",
		"grouping":      "char",
		"decimal_point": "char",
		"thousands_sep": "char",
		"active":        "boolean",
	}
	fields := model.Fields()
	for name, wantType := range wantTypes {
		field, ok := fields[name]
		if !ok {
			t.Errorf("res.lang is missing field %q", name)
			continue
		}
		if got := field.Type(); got != wantType {
			t.Errorf("res.lang.%s type = %q, want %q", name, got, wantType)
		}
	}
	for _, name := range []string{"name", "code"} {
		if field, ok := fields[name]; ok && !field.Required() {
			t.Errorf("res.lang.%s should be required", name)
		}
	}

	direction, ok := fields["direction"]
	if !ok {
		t.Fatal("res.lang.direction is not registered")
	}
	if got := selectionValues(direction.Selection()); !equalStrings(got, []string{"ltr", "rtl"}) {
		t.Errorf("res.lang.direction selection = %v, want [ltr rtl]", got)
	}

	weekStart, ok := fields["week_start"]
	if !ok {
		t.Fatal("res.lang.week_start is not registered")
	}
	if got := selectionValues(weekStart.Selection()); !equalStrings(got, []string{"1", "2", "3", "4", "5", "6", "7"}) {
		t.Errorf("res.lang.week_start selection = %v, want the seven weekday values", got)
	}
}

func selectionValues(options []registry.SelectionOption) []string {
	values := make([]string, len(options))
	for i, option := range options {
		values[i] = option.Value
	}
	return values
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
