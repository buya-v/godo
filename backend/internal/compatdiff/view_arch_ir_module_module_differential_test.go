package compatdiff

import "testing"

// VIEW-001 slice 6: the same differential arch comparison the earlier fixtures
// apply is extended to ir.module.module, the last reference model MATRIX VIEW-001
// still recorded as unpinned. The list, form and search arch are fetched from
// the pinned Odoo 18 reference (godo_ref_apps) with get_views and from godo's
// GET /api/v1/views/<model>/<type>; each side's served field set and the
// recorded differences in both directions are pinned by content.
//
// godo served no ir.module.module view at all before this slice, so the list is
// seeded by base migration 000003 (base's views.xml is documentation, not
// manifest-loaded data) and the base manifest version is bumped so
// `godo module upgrade base` applies it. The list mirrors the reference's
// default-visible columns (shortdesc/author/website/installed_version/state) and
// keeps the reference's declared-but-hidden name column as optional="hide".
// module_type is declared by the reference but not registered by godo, so it is
// recorded as reference-only rather than invented.
//
// The reference's form declares shortdesc/author/website only conditionally
// (invisible="<expression>"); a conditionally declared reference field is
// recorded, not added, so godo serves no form and the whole reference set is
// pinned as reference-only with godoAbsent. The reference's search view is
// likewise a view type godo does not serve and is recorded as absent, not
// created. godo's fields_get registers no field the reference hides statically
// in the list beyond name, which the list serves as an optional-hidden column.
//
// The godo URL defaults to http://localhost:8081 in setupAppsRecordAPIHarness
// like every other differential suite; run it against the isolated dev server
// with GODO_URL=http://localhost:8082.

const view001IrModuleModuleModel = "ir.module.module"

// Reference sets captured from the pinned Odoo 18 reference (godo_ref_apps) via
// get_views; godo sets are what the isolated server serves after base migration
// 000003 and the manifest version bump. registeredHidden is the subset of the
// reference's declared set that godo registers but the reference statically
// hides, so the gap assertion must not demand it. godoAbsent records a view type
// godo does not serve at all.
var view001IrModuleModuleArches = []view001ArchPin{

	{
		model:    "ir.module.module",
		viewType: "list",
		reference: []string{
			"author", "installed_version", "module_type", "name", "shortdesc",
			"state", "website",
		},
		registeredHidden: []string{
			"name",
		},
		godo: []string{
			"author", "installed_version", "name", "shortdesc", "state",
			"website",
		},
		referenceOnly: []string{
			"module_type",
		},
		godoOnly: []string{},
		defaultVisible: []string{
			"shortdesc", "author", "website", "installed_version", "state",
		},
	},
	{
		model:    "ir.module.module",
		viewType: "form",
		reference: []string{
			"author", "description_html", "has_iap", "icon_image", "module_type",
			"shortdesc", "state", "summary", "to_buy", "website",
		},
		registeredHidden: []string{
			"state",
		},
		referenceOnly: []string{
			"author", "description_html", "has_iap", "icon_image", "module_type",
			"shortdesc", "state", "summary", "to_buy", "website",
		},
		godoOnly:   []string{},
		godoAbsent: true,
	},
	{
		model:    "ir.module.module",
		viewType: "search",
		reference: []string{
			"category_id", "name",
		},
		registeredHidden: []string{},
		referenceOnly: []string{
			"category_id", "name",
		},
		godoOnly:   []string{},
		godoAbsent: true,
	},
}

// TestDifferentialViewArchIrModuleModule extends the pinned list/form/search arch
// comparison to ir.module.module.
func TestDifferentialViewArchIrModuleModule(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	t.Logf("%s: comparing ir.module.module list/form/search arches against the pinned reference", view001Capability)

	view001RunArchPins(t, h,
		[]string{view001IrModuleModuleModel},
		view001IrModuleModuleArches)
}
