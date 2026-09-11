package registry

import (
	"sort"
	"strings"
	"testing"
)

func TestModelDefinitionCapturesResolvedState(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.partner", "x_partner", "Partner", "base", partnerFields())); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Delegates("x.user", "x_user", "User", "base", map[string]string{"x.partner": "partner_id"}, map[string]*Field{
		"login": NewField("login", "char", "Login", true, false, true, "", "", "", "", nil),
	}); err != nil {
		t.Fatal(err)
	}

	user, _ := reg.Get("x.user")
	def := user.Definition()

	if def.Name != "x.user" || def.Table != "x_user" || def.Description != "User" || def.State != "base" {
		t.Fatalf("unexpected model definition: %+v", def)
	}
	if def.Transient || def.Abstract {
		t.Fatalf("expected concrete, non-transient definition, got transient=%v abstract=%v", def.Transient, def.Abstract)
	}
	for _, name := range []string{"name", "email", "login", "partner_id"} {
		if _, ok := def.Fields[name]; !ok {
			t.Fatalf("expected field %q in definition", name)
		}
	}
	if def.Inherits["x.partner"] != "partner_id" {
		t.Fatalf("expected delegation metadata, got %v", def.Inherits)
	}
	if def.Delegated["name"] != "x.partner" {
		t.Fatalf("expected delegated field metadata, got %v", def.Delegated)
	}
}

func TestRegistrySnapshotIsSortedAndStable(t *testing.T) {
	reg := NewRegistry()
	for _, name := range []string{"x.zeta", "x.alpha", "x.middle"} {
		if err := reg.Register(NewModel(name, name, "", "", nil)); err != nil {
			t.Fatal(err)
		}
	}

	first := reg.Snapshot()
	second := reg.Snapshot()

	if len(first) != 3 {
		t.Fatalf("expected 3 definitions, got %d", len(first))
	}
	if !sort.SliceIsSorted(first, func(i, j int) bool { return first[i].Name < first[j].Name }) {
		t.Fatalf("expected snapshot sorted by name, got %v", namesOf(first))
	}
	for i := range first {
		if first[i].Name != second[i].Name {
			t.Fatalf("snapshot is not stable: %v vs %v", namesOf(first), namesOf(second))
		}
	}
}

func TestRegistryRebuildPreservesModelsAndMetadata(t *testing.T) {
	src := NewRegistry()
	if err := src.Register(NewModel("x.partner", "x_partner", "Partner", "base", partnerFields())); err != nil {
		t.Fatal(err)
	}
	if _, err := src.Delegates("x.user", "x_user", "User", "base", map[string]string{"x.partner": "partner_id"}, map[string]*Field{
		"login": NewField("login", "char", "Login", true, false, true, "", "", "", "", nil),
	}); err != nil {
		t.Fatal(err)
	}

	dst := NewRegistry()
	if err := dst.Rebuild(src.Snapshot()); err != nil {
		t.Fatal(err)
	}

	if dst.Count() != src.Count() {
		t.Fatalf("expected %d models after rebuild, got %d", src.Count(), dst.Count())
	}
	for _, name := range src.ListAll() {
		got, ok := dst.Get(name)
		if !ok {
			t.Fatalf("expected model %q to survive rebuild", name)
		}
		if got.Table() != src.MustGet(name).Table() {
			t.Fatalf("table mismatch for %q after rebuild", name)
		}
	}

	user, _ := dst.Get("x.user")
	if parent, ok := user.DelegatedParent("name"); !ok || parent != "x.partner" {
		t.Fatalf("delegation metadata lost after rebuild: parent=%q ok=%v", parent, ok)
	}
	if user.Inherits()["x.partner"] != "partner_id" {
		t.Fatalf("inherits metadata lost after rebuild: %v", user.Inherits())
	}
}

func TestRegistryRebuildReplacesExistingModels(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.stale", "x_stale", "", "", nil)); err != nil {
		t.Fatal(err)
	}
	if err := reg.Rebuild([]Definition{{
		Name:  "x.fresh",
		Table: "x_fresh",
	}}); err != nil {
		t.Fatal(err)
	}
	if reg.Exists("x.stale") {
		t.Fatal("rebuild should replace the previous model set")
	}
	if !reg.Exists("x.fresh") {
		t.Fatal("rebuild should register the new model set")
	}
}

func TestRegistryRebuildRejectsEmptyName(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Rebuild([]Definition{{Name: "", Table: "x_empty"}}); err == nil {
		t.Fatal("expected error for empty model name")
	}
}

func TestRegistryRebuildRejectsDuplicateDefinition(t *testing.T) {
	reg := NewRegistry()
	defs := []Definition{
		{Name: "x.dup", Table: "x_dup_a"},
		{Name: "x.dup", Table: "x_dup_b"},
	}
	if err := reg.Rebuild(defs); err == nil {
		t.Fatal("expected error for duplicate model definition")
	}
}

func TestRegistryRebuildRejectsUnknownDelegateParent(t *testing.T) {
	reg := NewRegistry()
	defs := []Definition{
		{Name: "x.child", Table: "x_child", Inherits: map[string]string{"x.missing": "parent_id"}},
	}
	if err := reg.Rebuild(defs); err == nil {
		t.Fatal("expected error for delegation to an unknown parent")
	}
}

func TestRegistryRebuildDetectsDelegationCycle(t *testing.T) {
	reg := NewRegistry()
	defs := []Definition{
		{Name: "x.a", Table: "x_a", Inherits: map[string]string{"x.b": "b_id"}},
		{Name: "x.b", Table: "x_b", Inherits: map[string]string{"x.a": "a_id"}},
	}
	if err := reg.Rebuild(defs); err == nil {
		t.Fatal("expected error for delegation inheritance cycle")
	}
}

func TestRegistryRebuildAllowsAcyclicDelegationChain(t *testing.T) {
	reg := NewRegistry()
	defs := []Definition{
		{Name: "x.base", Table: "x_base"},
		{Name: "x.mid", Table: "x_mid", Inherits: map[string]string{"x.base": "base_id"}},
		{Name: "x.top", Table: "x_top", Inherits: map[string]string{"x.mid": "mid_id"}},
	}
	if err := reg.Rebuild(defs); err != nil {
		t.Fatalf("expected acyclic delegation chain to rebuild, got %v", err)
	}
	if reg.Count() != 3 {
		t.Fatalf("expected 3 models, got %d", reg.Count())
	}
}

func TestRegistryRebuildPreservesClassInheritanceBases(t *testing.T) {
	src := NewRegistry()
	if err := src.Register(NewModel("x.partner", "x_partner", "", "", partnerFields())); err != nil {
		t.Fatal(err)
	}
	if _, err := src.Inherit("x.user", "x_user", "", "", []string{"x.partner"}, nil); err != nil {
		t.Fatal(err)
	}

	dst := NewRegistry()
	if err := dst.Rebuild(src.Snapshot()); err != nil {
		t.Fatal(err)
	}

	user, _ := dst.Get("x.user")
	if got := user.Bases(); len(got) != 1 || got[0] != "x.partner" {
		t.Fatalf("class-inheritance bases lost after rebuild: %v", got)
	}
}

func TestRegistryRebuildRejectsUnknownInheritParent(t *testing.T) {
	reg := NewRegistry()
	defs := []Definition{
		{Name: "x.child", Table: "x_child", Bases: []string{"x.missing"}},
	}
	if err := reg.Rebuild(defs); err == nil {
		t.Fatal("expected error for class inheritance from an unknown parent")
	}
}

func TestRegistryRebuildDetectsClassInheritanceCycle(t *testing.T) {
	reg := NewRegistry()
	defs := []Definition{
		{Name: "x.a", Table: "x_a", Bases: []string{"x.b"}},
		{Name: "x.b", Table: "x_b", Bases: []string{"x.a"}},
	}
	if err := reg.Rebuild(defs); err == nil {
		t.Fatal("expected error for class-inheritance cycle")
	}
}

func TestRegistryRebuildDetectsMixedInheritanceCycle(t *testing.T) {
	reg := NewRegistry()
	defs := []Definition{
		{Name: "x.a", Table: "x_a", Bases: []string{"x.b"}},
		{Name: "x.b", Table: "x_b", Inherits: map[string]string{"x.a": "a_id"}},
	}
	if err := reg.Rebuild(defs); err == nil {
		t.Fatal("expected error for mixed class/delegation inheritance cycle")
	}
}

func TestRegistryRebuildRejectsUnknownMany2oneRelation(t *testing.T) {
	reg := NewRegistry()
	defs := []Definition{
		{
			Name:  "x.lead",
			Table: "x_lead",
			Fields: map[string]*Field{
				"country_id": NewField("country_id", "many2one", "Country", false, false, false, "res.country", "", "", "", nil),
			},
		},
	}
	if err := reg.Rebuild(defs); err == nil {
		t.Fatal("expected error for many2one relation to an unknown model")
	}
}

func TestRegistryRebuildRejectsUnknownOne2manyRelation(t *testing.T) {
	reg := NewRegistry()
	defs := []Definition{
		{
			Name:  "x.category",
			Table: "x_category",
			Fields: map[string]*Field{
				"child_ids": NewField("child_ids", "one2many", "Children", false, false, false, "x.missing,parent_id", "", "", "", nil),
			},
		},
	}
	if err := reg.Rebuild(defs); err == nil {
		t.Fatal("expected error for one2many relation to an unknown comodel")
	}
}

func TestRegistryRebuildRejectsUnknownMany2manyRelation(t *testing.T) {
	reg := NewRegistry()
	defs := []Definition{
		{
			Name:  "x.lead",
			Table: "x_lead",
			Fields: map[string]*Field{
				"tag_ids": NewField("tag_ids", "many2many", "Tags", false, false, false, "x.missing", "", "", "", nil),
			},
		},
	}
	if err := reg.Rebuild(defs); err == nil {
		t.Fatal("expected error for many2many relation to an unknown model")
	}
}

func TestRegistryRebuildAllowsValidRelations(t *testing.T) {
	reg := NewRegistry()
	defs := []Definition{
		{
			Name:  "res.country",
			Table: "res_country",
			Fields: map[string]*Field{
				"id": NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
			},
		},
		{
			Name:  "x.category",
			Table: "x_category",
			Fields: map[string]*Field{
				"child_ids": NewField("child_ids", "one2many", "Children", false, false, false, "x.category,parent_id", "", "", "", nil),
			},
		},
		{
			Name:  "x.lead",
			Table: "x_lead",
			Fields: map[string]*Field{
				"country_id": NewField("country_id", "many2one", "Country", false, false, false, "res.country", "", "", "", nil),
				"tag_ids":    NewField("tag_ids", "many2many", "Tags", false, false, false, "x.category", "", "", "", nil).SetRelationTable("x_lead_x_category_rel", "x_lead_id", "x_category_id"),
			},
		},
	}
	if err := reg.Rebuild(defs); err != nil {
		t.Fatalf("expected valid relations to rebuild, got %v", err)
	}
}

func TestRegistryRebuildRejectsUndeclaredMany2manyJunction(t *testing.T) {
	reg := NewRegistry()
	defs := []Definition{
		{
			Name:  "x.category",
			Table: "x_category",
			Fields: map[string]*Field{
				"id": NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
			},
		},
		{
			Name:  "x.lead",
			Table: "x_lead",
			Fields: map[string]*Field{
				"tag_ids": NewField("tag_ids", "many2many", "Tags", false, false, false, "x.category", "", "", "", nil),
			},
		},
	}
	err := reg.Rebuild(defs)
	if err == nil {
		t.Fatal("expected error for many2many without a declared junction table")
	}
	if !strings.Contains(err.Error(), "declared junction table") {
		t.Fatalf("error = %v, want one naming the missing junction declaration", err)
	}
}

func TestRegistryRebuildAllowsArrayStoredMany2many(t *testing.T) {
	reg := NewRegistry()
	defs := []Definition{
		{
			Name:  "x.category",
			Table: "x_category",
			Fields: map[string]*Field{
				"id": NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
			},
		},
		{
			Name:  "ir.ui.menu",
			Table: "ir_ui_menu",
			Fields: map[string]*Field{
				"groups_id": NewField("groups_id", "many2many", "Groups", false, false, false, "x.category", "", "", "", nil).SetArrayStored(),
			},
		},
	}
	if err := reg.Rebuild(defs); err != nil {
		t.Fatalf("expected array-stored many2many to rebuild, got %v", err)
	}
}

func TestRegistryRebuildAllowsAcyclicClassInheritanceChain(t *testing.T) {
	reg := NewRegistry()
	defs := []Definition{
		{Name: "x.base", Table: "x_base"},
		{Name: "x.mid", Table: "x_mid", Bases: []string{"x.base"}},
		{Name: "x.top", Table: "x_top", Bases: []string{"x.mid"}},
	}
	if err := reg.Rebuild(defs); err != nil {
		t.Fatalf("expected acyclic class-inheritance chain to rebuild, got %v", err)
	}
	if reg.Count() != 3 {
		t.Fatalf("expected 3 models, got %d", reg.Count())
	}
}

func TestRegistryListAndListAllAreSorted(t *testing.T) {
	reg := NewRegistry()
	for _, name := range []string{"x.zeta", "x.alpha", "x.middle"} {
		if err := reg.Register(NewModel(name, name, "", "", nil)); err != nil {
			t.Fatal(err)
		}
	}
	if err := reg.Register(NewAbstractModel("x.abstract", "", nil)); err != nil {
		t.Fatal(err)
	}

	if !sort.StringsAreSorted(reg.List()) {
		t.Fatalf("expected List to be sorted, got %v", reg.List())
	}
	if !sort.StringsAreSorted(reg.ListAll()) {
		t.Fatalf("expected ListAll to be sorted, got %v", reg.ListAll())
	}
}

func TestRegistryRebuildRejectsClassInheritanceFieldTypeConflict(t *testing.T) {
	reg := NewRegistry()
	defs := []Definition{
		{
			Name:  "x.partner",
			Table: "x_partner",
			Fields: map[string]*Field{
				"value": NewField("value", "char", "Value", false, false, true, "", "", "", "", nil),
			},
		},
		{
			Name:  "x.child",
			Table: "x_child",
			Bases: []string{"x.partner"},
			Fields: map[string]*Field{
				"value": NewField("value", "integer", "Value", false, false, true, "", "", "", "", nil),
			},
		},
	}
	if err := reg.Rebuild(defs); err == nil {
		t.Fatal("expected type conflict for class-inheritance field override")
	}
}

func TestRegistryRebuildRejectsClassInheritanceFieldRelationConflict(t *testing.T) {
	reg := NewRegistry()
	defs := []Definition{
		{Name: "res.country", Table: "res_country"},
		{Name: "res.country.state", Table: "res_country_state"},
		{
			Name:  "x.partner",
			Table: "x_partner",
			Fields: map[string]*Field{
				"country_id": NewField("country_id", "many2one", "Country", false, false, true, "res.country", "", "", "", nil),
			},
		},
		{
			Name:  "x.child",
			Table: "x_child",
			Bases: []string{"x.partner"},
			Fields: map[string]*Field{
				"country_id": NewField("country_id", "many2one", "Country", false, false, true, "res.country.state", "", "", "", nil),
			},
		},
	}
	if err := reg.Rebuild(defs); err == nil {
		t.Fatal("expected relation conflict for class-inheritance field override")
	}
}

func TestRegistryRebuildRejectsDelegationFieldTypeConflict(t *testing.T) {
	reg := NewRegistry()
	defs := []Definition{
		{
			Name:  "x.partner",
			Table: "x_partner",
			Fields: map[string]*Field{
				"name": NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
			},
		},
		{
			Name:     "x.user",
			Table:    "x_user",
			Inherits: map[string]string{"x.partner": "partner_id"},
			Fields: map[string]*Field{
				"name":       NewField("name", "integer", "Name", false, false, true, "", "", "", "", nil),
				"partner_id": NewField("partner_id", "many2one", "Partner", true, false, true, "x.partner", "", "", "", nil),
			},
		},
	}
	if err := reg.Rebuild(defs); err == nil {
		t.Fatal("expected type conflict for delegation field override")
	}
}

func TestRegistryRebuildAllowsCompatibleInheritedFieldOverride(t *testing.T) {
	reg := NewRegistry()
	defs := []Definition{
		{
			Name:  "x.partner",
			Table: "x_partner",
			Fields: map[string]*Field{
				"name": NewField("name", "char", "Name", false, false, true, "", "", "", "", nil),
			},
		},
		{
			Name:  "x.child",
			Table: "x_child",
			Bases: []string{"x.partner"},
			Fields: map[string]*Field{
				"name": NewField("name", "char", "Child Name", true, false, true, "", "", "", "", nil),
			},
		},
	}
	if err := reg.Rebuild(defs); err != nil {
		t.Fatalf("expected compatible override to rebuild, got %v", err)
	}
	if !reg.Exists("x.child") {
		t.Fatal("expected child model to be registered")
	}
}

func TestRegistryValidateAcceptsSoundRegistry(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("res.country", "res_country", "", "", map[string]*Field{
		"id": NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(NewModel("x.partner", "x_partner", "", "", map[string]*Field{
		"country_id": NewField("country_id", "many2one", "Country", false, false, true, "res.country", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}

	if err := reg.Validate(); err != nil {
		t.Fatalf("expected sound registry to validate, got %v", err)
	}
}

func TestRegistryValidateDetectsInvalidRelationWithoutMutation(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.partner", "x_partner", "", "", map[string]*Field{
		"country_id": NewField("country_id", "many2one", "Country", false, false, true, "res.country", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}

	before := reg.Count()
	if err := reg.Validate(); err == nil {
		t.Fatal("expected validation error for a dangling many2one relation")
	}
	if reg.Count() != before {
		t.Fatalf("Validate must not mutate the registry: count changed %d -> %d", before, reg.Count())
	}
	if _, ok := reg.Get("x.partner"); !ok {
		t.Fatal("Validate must preserve existing models")
	}
}

func TestRegistryRebuildRejectsEmptyComodelField(t *testing.T) {
	// one2many and many2many are inherently relational and must name a comodel.
	for _, typ := range []string{"one2many", "many2many"} {
		t.Run(typ, func(t *testing.T) {
			reg := NewRegistry()
			defs := []Definition{{
				Name:  "x.lead",
				Table: "x_lead",
				Fields: map[string]*Field{
					"rel": NewField("rel", typ, "Rel", false, false, false, "", "", "", "", nil),
				},
			}}
			if err := reg.Rebuild(defs); err == nil {
				t.Fatalf("expected empty %s relation to be rejected", typ)
			}
		})
	}
}

func TestRegistryRebuildAllowsPolymorphicMany2oneWithoutRelation(t *testing.T) {
	// many2one may carry an empty relation as a polymorphic reference, where the
	// target model is decided at runtime rather than declared on the field.
	reg := NewRegistry()
	defs := []Definition{{
		Name:  "x.polymorphic",
		Table: "x_polymorphic",
		Fields: map[string]*Field{
			"target_id": NewField("target_id", "many2one", "Target", false, false, false, "", "", "", "", nil),
		},
	}}
	if err := reg.Rebuild(defs); err != nil {
		t.Fatalf("expected polymorphic many2one with empty relation to rebuild, got %v", err)
	}
}

func TestRegistryRebuildRejectsConflictingFieldName(t *testing.T) {
	reg := NewRegistry()
	defs := []Definition{{
		Name:  "x.lead",
		Table: "x_lead",
		Fields: map[string]*Field{
			"name": NewField("title", "char", "Name", false, false, true, "", "", "", "", nil),
		},
	}}
	if err := reg.Rebuild(defs); err == nil {
		t.Fatal("expected a field whose internal name differs from its map key to be rejected")
	}
}

func TestRegistryValidateRejectsConflictingFieldName(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.lead", "x_lead", "", "", map[string]*Field{
		"name": NewField("title", "char", "Name", false, false, true, "", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}
	if err := reg.Validate(); err == nil {
		t.Fatal("expected Validate to reject a conflicting field name")
	}
}

func namesOf(defs []Definition) []string {
	names := make([]string, len(defs))
	for i, def := range defs {
		names[i] = def.Name
	}
	return names
}
