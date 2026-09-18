package compatdiff

import (
	"encoding/xml"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// VIEW-001a pins the visibility modifiers the view endpoint reports. The
// pinned reference's list arches declare column_invisible (a column the client
// must never show) on fields godo's own arches declare optional:hide (a column
// the user can toggle back on); its form and search arches declare invisible
// expressions. Part 1 stored the raw expression in ViewField.Invisible but
// served only `optional`; these fixtures compare the raw optional / invisible /
// column_invisible modifier the reference arch carries with what godo's
// /api/v1/views endpoint reports.
//
// The comparison is over list views across three models (res.partner plus
// account.move.line and product.product), where every field is declared once.
// Form invisible expressions are already pinned per field by
// view001AccountMoveFormConditionPin. Fields only one side declares are a
// field-set divergence pinned by the arch fixtures and are skipped here.

// view001Modifiers is the raw modifier triple one arch carries for a field. An
// absent attribute and an empty one are the same value.
type view001Modifiers struct {
	Optional        string
	Invisible       string
	ColumnInvisible string
}

// view001ModifierMismatch records a field both arches declare whose modifiers
// differ. These are recorded divergences, not defects to be fixed here:
// changing godo's stored arches to match the reference is a separate slice.
type view001ModifierMismatch struct {
	Model string
	Field string
	Ref   view001Modifiers
	Godo  view001Modifiers
}

// view001ModifierMismatches is the recorded divergence set. The reference
// marks complete_name, move_id and active column_invisible="True" -- a column
// that must never be shown -- while godo's stored arch marks them
// optional="hide", a column the user can toggle back on. It also marks the
// account.move.line name and partner_id columns optional="show" where godo
// declares no optional, so godo's columns cannot be toggled at all. The
// endpoint reports each side faithfully, so the client-visible difference is
// real and recorded rather than papered over.
var view001ModifierMismatches = []view001ModifierMismatch{
	{
		Model: view001AccountMoveLineModel,
		Field: "move_id",
		Ref:   view001Modifiers{ColumnInvisible: "True"},
		Godo:  view001Modifiers{Optional: "hide"},
	},
	{
		Model: view001AccountMoveLineModel,
		Field: "name",
		Ref:   view001Modifiers{Optional: "show"},
		Godo:  view001Modifiers{},
	},
	{
		Model: view001AccountMoveLineModel,
		Field: "partner_id",
		Ref:   view001Modifiers{Optional: "show"},
		Godo:  view001Modifiers{},
	},
	{
		Model: view001ProductModel,
		Field: "active",
		Ref:   view001Modifiers{ColumnInvisible: "True"},
		Godo:  view001Modifiers{Optional: "hide"},
	},
	{
		Model: "res.partner",
		Field: "complete_name",
		Ref:   view001Modifiers{ColumnInvisible: "True"},
		Godo:  view001Modifiers{Optional: "hide"},
	},
}

func TestDifferentialViewArchVisibilityModifiers(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	t.Logf("VIEW-001a: comparing list-arch optional/invisible/column_invisible modifiers against the pinned reference")

	models := []string{"res.partner", view001AccountMoveLineModel, view001ProductModel}
	var got []view001ModifierMismatch
	for _, model := range models {
		reference := view001ArchModifiers(t, view001ReferenceArch(t, h, model, "list"))
		godo := map[string]view001Modifiers{}
		for _, field := range view001GodoArch(t, h, model, "list").Fields {
			modifiers := view001Modifiers{
				Invisible:       field.Invisible,
				ColumnInvisible: field.ColumnInvisible,
			}
			if field.Optional != nil {
				modifiers.Optional = *field.Optional
			}
			godo[field.Name] = modifiers
		}

		names := make([]string, 0, len(reference))
		for name := range reference {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			godModifiers, declared := godo[name]
			if !declared {
				continue
			}
			if godModifiers != reference[name] {
				got = append(got, view001ModifierMismatch{
					Model: model,
					Field: name,
					Ref:   reference[name],
					Godo:  godModifiers,
				})
			}
		}
	}

	sort.Slice(got, func(i, j int) bool { return got[i].Model+got[i].Field < got[j].Model+got[j].Field })
	if got == nil {
		got = []view001ModifierMismatch{}
	}
	want := append([]view001ModifierMismatch(nil), view001ModifierMismatches...)
	sort.Slice(want, func(i, j int) bool { return want[i].Model+want[i].Field < want[j].Model+want[j].Field })
	if !reflect.DeepEqual(got, want) {
		t.Errorf("list-arch modifier divergences = %#v, want %#v", got, want)
	}
}

// view001ArchModifiers returns the raw optional / invisible / column_invisible
// modifier of every top-level field in an arch, keyed by field name. A field
// declared more than once keeps its first occurrence; the list arches compared
// here declare each field once.
func view001ArchModifiers(t *testing.T, arch string) map[string]view001Modifiers {
	t.Helper()
	out := map[string]view001Modifiers{}
	decoder := xml.NewDecoder(strings.NewReader(arch))
	var stack []string
	depth := 0
	for {
		token, err := decoder.Token()
		if err != nil {
			break
		}
		switch element := token.(type) {
		case xml.StartElement:
			parent := ""
			if len(stack) > 0 {
				parent = stack[len(stack)-1]
			}
			local := element.Name.Local
			if view001EmbedsX2Many(parent, local) {
				depth++
			}
			if local == "field" && depth == 0 {
				var name string
				modifiers := view001Modifiers{}
				for _, attr := range element.Attr {
					switch attr.Name.Local {
					case "name":
						name = attr.Value
					case "optional":
						modifiers.Optional = attr.Value
					case "invisible":
						modifiers.Invisible = attr.Value
					case "column_invisible":
						modifiers.ColumnInvisible = attr.Value
					}
				}
				if name != "" {
					if _, seen := out[name]; !seen {
						out[name] = modifiers
					}
				}
			}
			stack = append(stack, local)
		case xml.EndElement:
			local := element.Name.Local
			if len(stack) >= 2 && view001EmbedsX2Many(stack[len(stack)-2], local) {
				depth--
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	return out
}
