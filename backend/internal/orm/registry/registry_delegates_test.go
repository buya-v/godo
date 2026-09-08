package registry

import "testing"

func partnerFields() map[string]*Field {
	return map[string]*Field{
		"name":  NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"email": NewField("email", "char", "Email", false, false, true, "", "", "", "", nil),
	}
}

func TestRegistryDelegatesCopiesParentFields(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.partner", "x_partner", "", "", partnerFields())); err != nil {
		t.Fatal(err)
	}

	child, err := reg.Delegates("x.user", "x_user", "User", "base", map[string]string{"x.partner": "partner_id"}, map[string]*Field{
		"login": NewField("login", "char", "Login", true, false, true, "", "", "", "", nil),
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"name", "email", "login", "partner_id"} {
		if _, ok := child.Fields()[name]; !ok {
			t.Fatalf("expected field %q to be present", name)
		}
	}

	if parent, ok := child.DelegatedParent("name"); !ok || parent != "x.partner" {
		t.Fatalf("expected name to be delegated from x.partner, got parent=%q ok=%v", parent, ok)
	}
	if parent, ok := child.DelegatedParent("email"); !ok || parent != "x.partner" {
		t.Fatalf("expected email to be delegated from x.partner, got parent=%q ok=%v", parent, ok)
	}
	if _, ok := child.DelegatedParent("partner_id"); ok {
		t.Fatal("delegate field partner_id must be local, not delegated")
	}
	if _, ok := child.DelegatedParent("login"); ok {
		t.Fatal("local field login must not be delegated")
	}

	inherits := child.Inherits()
	if inherits["x.partner"] != "partner_id" {
		t.Fatalf("expected x.partner -> partner_id in inherits, got %v", inherits)
	}
}

func TestRegistryDelegatesAutoCreatesDelegateField(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.partner", "x_partner", "", "", partnerFields())); err != nil {
		t.Fatal(err)
	}

	child, err := reg.Delegates("x.user", "x_user", "", "", map[string]string{"x.partner": "partner_id"}, nil)
	if err != nil {
		t.Fatal(err)
	}

	link := child.Fields()["partner_id"]
	if link == nil {
		t.Fatal("expected delegate field partner_id to be auto-created")
	}
	if link.Type() != "many2one" {
		t.Fatalf("expected many2one delegate field, got %s", link.Type())
	}
	if link.Relation() != "x.partner" {
		t.Fatalf("expected delegate field to point at x.partner, got %s", link.Relation())
	}
	if !link.Required() || !link.Store() {
		t.Fatal("delegate field must be required and stored")
	}
}

func TestRegistryDelegatesRejectsNonMany2oneDelegateField(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.partner", "x_partner", "", "", partnerFields())); err != nil {
		t.Fatal(err)
	}

	_, err := reg.Delegates("x.user", "x_user", "", "", map[string]string{"x.partner": "partner_id"}, map[string]*Field{
		"partner_id": NewField("partner_id", "char", "Link", false, false, true, "", "", "", "", nil),
	})
	if err == nil {
		t.Fatal("expected error for non-many2one delegate field")
	}
}

func TestRegistryDelegatesRejectsWrongRelationDelegateField(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.partner", "x_partner", "", "", partnerFields())); err != nil {
		t.Fatal(err)
	}

	_, err := reg.Delegates("x.user", "x_user", "", "", map[string]string{"x.partner": "partner_id"}, map[string]*Field{
		"partner_id": NewField("partner_id", "many2one", "Link", true, false, true, "res.other", "", "", "", nil),
	})
	if err == nil {
		t.Fatal("expected error for delegate field pointing at a different model")
	}
}

func TestRegistryDelegatesMissingParent(t *testing.T) {
	reg := NewRegistry()
	if _, err := reg.Delegates("x.child", "x_child", "", "", map[string]string{"x.missing": "parent_id"}, nil); err == nil {
		t.Fatal("expected missing parent error")
	}
}

func TestRegistryDelegatesRequiresParents(t *testing.T) {
	reg := NewRegistry()
	if _, err := reg.Delegates("x.child", "x_child", "", "", nil, nil); err == nil {
		t.Fatal("expected error when no parent is declared")
	}
}

func TestRegistryDelegatesEmptyName(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.partner", "x_partner", "", "", partnerFields())); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Delegates("", "x_child", "", "", map[string]string{"x.partner": "partner_id"}, nil); err == nil {
		t.Fatal("expected empty name error")
	}
}

func TestRegistryDelegatesDuplicateName(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.partner", "x_partner", "", "", partnerFields())); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(NewModel("x.dup", "x_dup", "", "", nil)); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Delegates("x.dup", "x_dup2", "", "", map[string]string{"x.partner": "partner_id"}, nil); err == nil {
		t.Fatal("expected duplicate name error")
	}
}

func TestRegistryDelegatesEmptyDelegateField(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.partner", "x_partner", "", "", partnerFields())); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Delegates("x.child", "x_child", "", "", map[string]string{"x.partner": ""}, nil); err == nil {
		t.Fatal("expected empty delegate field error")
	}
}

func TestRegistryDelegatesLocalOverrideBecomesLocal(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.partner", "x_partner", "", "", partnerFields())); err != nil {
		t.Fatal(err)
	}

	child, err := reg.Delegates("x.supplier", "x_supplier", "", "", map[string]string{"x.partner": "partner_id"}, map[string]*Field{
		"name": NewField("name", "char", "Supplier Name", true, false, true, "", "", "", "", nil),
	})
	if err != nil {
		t.Fatal(err)
	}

	if child.Fields()["name"].Description() != "Supplier Name" {
		t.Fatalf("expected overridden description, got %s", child.Fields()["name"].Description())
	}
	if _, ok := child.DelegatedParent("name"); ok {
		t.Fatal("locally overridden field must not remain delegated")
	}

	parent, _ := reg.Get("x.partner")
	if parent.Fields()["name"].Description() != "Name" {
		t.Fatal("parent field definition was mutated by child override")
	}
}

func TestRegistryDelegatesRejectsTypeConflict(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.partner", "x_partner", "", "", map[string]*Field{
		"value": NewField("value", "char", "Value", false, false, true, "", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}

	if _, err := reg.Delegates("x.child", "x_child", "", "", map[string]string{"x.partner": "partner_id"}, map[string]*Field{
		"value": NewField("value", "integer", "Value", false, false, true, "", "", "", "", nil),
	}); err == nil {
		t.Fatal("expected type conflict when overriding a delegated field")
	}
}

func TestRegistryDelegatesMultipleParents(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.mixin.a", "x_mixin_a", "", "", map[string]*Field{
		"name": NewField("name", "char", "Name", false, false, true, "", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(NewModel("x.mixin.b", "x_mixin_b", "", "", map[string]*Field{
		"active": NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}

	child, err := reg.Delegates("x.composed", "x_composed", "", "", map[string]string{
		"x.mixin.a": "a_id",
		"x.mixin.b": "b_id",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"name", "active", "a_id", "b_id"} {
		if _, ok := child.Fields()[name]; !ok {
			t.Fatalf("expected field %q to be present", name)
		}
	}
	if parent, ok := child.DelegatedParent("name"); !ok || parent != "x.mixin.a" {
		t.Fatalf("expected name delegated from x.mixin.a, got %q", parent)
	}
	if parent, ok := child.DelegatedParent("active"); !ok || parent != "x.mixin.b" {
		t.Fatalf("expected active delegated from x.mixin.b, got %q", parent)
	}

	inherits := child.Inherits()
	if inherits["x.mixin.a"] != "a_id" || inherits["x.mixin.b"] != "b_id" {
		t.Fatalf("unexpected inherits map: %v", inherits)
	}
}

func TestRegistryDelegatesRejectsIncompatibleParents(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.a", "x_a", "", "", map[string]*Field{
		"value": NewField("value", "char", "Value", false, false, true, "", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(NewModel("x.b", "x_b", "", "", map[string]*Field{
		"value": NewField("value", "integer", "Value", false, false, true, "", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}

	if _, err := reg.Delegates("x.child", "x_child", "", "", map[string]string{
		"x.a": "a_id",
		"x.b": "b_id",
	}, nil); err == nil {
		t.Fatal("expected type conflict between incompatible parents")
	}
}

func TestRegistryDelegatesRejectsDelegateFieldCollision(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.partner", "x_partner", "", "", map[string]*Field{
		"partner_id": NewField("partner_id", "many2one", "Link", false, false, true, "res.other", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}

	if _, err := reg.Delegates("x.child", "x_child", "", "", map[string]string{"x.partner": "partner_id"}, nil); err == nil {
		t.Fatal("expected error when delegate field collides with a parent field")
	}
}

func TestRegistryDelegatesDefensiveMetadataCopies(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.partner", "x_partner", "", "", partnerFields())); err != nil {
		t.Fatal(err)
	}
	child, err := reg.Delegates("x.user", "x_user", "", "", map[string]string{"x.partner": "partner_id"}, nil)
	if err != nil {
		t.Fatal(err)
	}

	child.Inherits()["x.partner"] = "mutated"
	if child.Inherits()["x.partner"] != "partner_id" {
		t.Fatal("Inherits() must return a defensive copy")
	}

	child.DelegatedFields()["name"] = "mutated"
	if child.DelegatedFields()["name"] != "x.partner" {
		t.Fatal("DelegatedFields() must return a defensive copy")
	}
}
