package registry

import (
	"sync"
	"testing"
)

func TestNewModel(t *testing.T) {
	fields := map[string]*Field{
		"name": NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
	}
	model := NewModel("res.partner", "res_partner", "Partner", "base", fields)

	if model.Name() != "res.partner" {
		t.Errorf("expected name 'res.partner', got '%s'", model.Name())
	}
	if model.Table() != "res_partner" {
		t.Errorf("expected table 'res_partner', got '%s'", model.Table())
	}
	if model.Description() != "Partner" {
		t.Errorf("expected description 'Partner', got '%s'", model.Description())
	}
	if model.State() != "base" {
		t.Errorf("expected state 'base', got '%s'", model.State())
	}
	if len(model.Fields()) != 1 {
		t.Errorf("expected 1 field, got %d", len(model.Fields()))
	}
}

func TestNewField(t *testing.T) {
	depends := []string{"field1", "field2"}
	field := NewField("total", "float", "Total Amount", true, true, true, "", "btree", "Help text", "_compute_total", depends)

	if field.Name() != "total" {
		t.Errorf("expected name 'total', got '%s'", field.Name())
	}
	if field.Type() != "float" {
		t.Errorf("expected type 'float', got '%s'", field.Type())
	}
	if field.Description() != "Total Amount" {
		t.Errorf("expected description 'Total Amount', got '%s'", field.Description())
	}
	if !field.Required() {
		t.Error("expected Required() to be true")
	}
	if !field.Readonly() {
		t.Error("expected Readonly() to be true")
	}
	if !field.Store() {
		t.Error("expected Store() to be true")
	}
	if field.Index() != "btree" {
		t.Errorf("expected index 'btree', got '%s'", field.Index())
	}
	if field.Help() != "Help text" {
		t.Errorf("expected help 'Help text', got '%s'", field.Help())
	}
	if field.Compute() != "_compute_total" {
		t.Errorf("expected compute '_compute_total', got '%s'", field.Compute())
	}
	if len(field.Depends()) != 2 {
		t.Errorf("expected 2 depends, got %d", len(field.Depends()))
	}
	if field.Translate() {
		t.Error("expected Translate() to be false by default")
	}
}

func TestFieldSetTranslate(t *testing.T) {
	field := NewField("name", "char", "Name", false, false, true, "", "", "", "", nil)

	if field.Translate() {
		t.Error("expected Translate() to be false initially")
	}

	result := field.SetTranslate(true)

	if !field.Translate() {
		t.Error("expected Translate() to be true after SetTranslate(true)")
	}
	if result != field {
		t.Error("SetTranslate should return the field for chaining")
	}
}

func TestFieldRelation(t *testing.T) {
	field := NewField("partner_id", "many2one", "Partner", false, false, true, "res.partner", "", "", "", nil)

	if field.Relation() != "res.partner" {
		t.Errorf("expected relation 'res.partner', got '%s'", field.Relation())
	}
}

// newTestRegistry creates a new registry for testing (isolated from global)
func newTestRegistry() *Registry {
	return &Registry{
		models: make(map[string]*Model),
	}
}

func TestRegistryRegister(t *testing.T) {
	reg := newTestRegistry()

	model := NewModel("test.model", "test_model", "Test Model", "test", nil)
	err := reg.Register(model)
	if err != nil {
		t.Errorf("unexpected error registering model: %v", err)
	}

	if !reg.Exists("test.model") {
		t.Error("model should exist after registration")
	}
}

func TestRegistryRegisterEmptyName(t *testing.T) {
	reg := newTestRegistry()

	model := NewModel("", "test_table", "Test", "test", nil)
	err := reg.Register(model)
	if err == nil {
		t.Error("expected error registering model with empty name")
	}
}

func TestRegistryRegisterDuplicate(t *testing.T) {
	reg := newTestRegistry()

	model1 := NewModel("test.model", "test_model", "Test Model 1", "test", nil)
	model2 := NewModel("test.model", "test_model2", "Test Model 2", "test", nil)

	err := reg.Register(model1)
	if err != nil {
		t.Errorf("unexpected error registering first model: %v", err)
	}

	err = reg.Register(model2)
	if err == nil {
		t.Error("expected error registering duplicate model")
	}
}

func TestRegistryGet(t *testing.T) {
	reg := newTestRegistry()

	model := NewModel("test.model", "test_model", "Test Model", "test", nil)
	reg.Register(model)

	retrieved, ok := reg.Get("test.model")
	if !ok {
		t.Error("expected to find model")
	}
	if retrieved.Name() != "test.model" {
		t.Errorf("expected model name 'test.model', got '%s'", retrieved.Name())
	}

	// Test non-existent model
	_, ok = reg.Get("non.existent")
	if ok {
		t.Error("expected not to find non-existent model")
	}
}

func TestRegistryMustGet(t *testing.T) {
	reg := newTestRegistry()

	model := NewModel("test.model", "test_model", "Test Model", "test", nil)
	reg.Register(model)

	retrieved := reg.MustGet("test.model")
	if retrieved.Name() != "test.model" {
		t.Errorf("expected model name 'test.model', got '%s'", retrieved.Name())
	}
}

func TestRegistryMustGetPanics(t *testing.T) {
	reg := newTestRegistry()

	defer func() {
		if r := recover(); r == nil {
			t.Error("expected MustGet to panic for non-existent model")
		}
	}()

	reg.MustGet("non.existent")
}

func TestRegistryExists(t *testing.T) {
	reg := newTestRegistry()

	model := NewModel("test.model", "test_model", "Test Model", "test", nil)
	reg.Register(model)

	if !reg.Exists("test.model") {
		t.Error("expected Exists to return true for registered model")
	}

	if reg.Exists("non.existent") {
		t.Error("expected Exists to return false for non-existent model")
	}
}

func TestRegistryList(t *testing.T) {
	reg := newTestRegistry()

	models := []string{"model.a", "model.b", "model.c"}
	for _, name := range models {
		reg.Register(NewModel(name, name, name, "test", nil))
	}

	list := reg.List()
	if len(list) != 3 {
		t.Errorf("expected 3 models, got %d", len(list))
	}

	// Check all models are in the list
	modelMap := make(map[string]bool)
	for _, name := range list {
		modelMap[name] = true
	}
	for _, name := range models {
		if !modelMap[name] {
			t.Errorf("model '%s' not found in list", name)
		}
	}
}

func TestRegistryCount(t *testing.T) {
	reg := newTestRegistry()

	if reg.Count() != 0 {
		t.Errorf("expected count 0, got %d", reg.Count())
	}

	reg.Register(NewModel("model.a", "model_a", "A", "test", nil))
	if reg.Count() != 1 {
		t.Errorf("expected count 1, got %d", reg.Count())
	}

	reg.Register(NewModel("model.b", "model_b", "B", "test", nil))
	if reg.Count() != 2 {
		t.Errorf("expected count 2, got %d", reg.Count())
	}
}

func TestRegistryClear(t *testing.T) {
	reg := newTestRegistry()

	reg.Register(NewModel("model.a", "model_a", "A", "test", nil))
	reg.Register(NewModel("model.b", "model_b", "B", "test", nil))

	if reg.Count() != 2 {
		t.Errorf("expected count 2 before clear, got %d", reg.Count())
	}

	reg.Clear()

	if reg.Count() != 0 {
		t.Errorf("expected count 0 after clear, got %d", reg.Count())
	}
}

func TestRegistryConcurrentAccess(t *testing.T) {
	reg := newTestRegistry()

	// Test concurrent reads and writes
	var wg sync.WaitGroup
	numGoroutines := 100

	// Start writers
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			name := "model." + string(rune('a'+id%26))
			// Ignore errors from duplicate registrations
			reg.Register(NewModel(name, name, name, "test", nil))
		}(i)
	}

	// Start readers
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			reg.List()
			reg.Count()
			reg.Exists("model.a")
			reg.Get("model.a")
		}()
	}

	wg.Wait()

	// Just verify no panics occurred and registry is in valid state
	if reg.Count() > 26 {
		t.Errorf("expected at most 26 models, got %d", reg.Count())
	}
}

func TestGetRegistrySingleton(t *testing.T) {
	reg1 := GetRegistry()
	reg2 := GetRegistry()

	if reg1 != reg2 {
		t.Error("GetRegistry should return the same instance")
	}
}

func TestRegistryExtend(t *testing.T) {
	reg := NewRegistry()
	base := NewModel("x.base", "x_base", "", "", map[string]*Field{
		"name": NewField("name", "char", "Name", false, false, true, "", "", "", "", nil),
	})
	if err := reg.Register(base); err != nil {
		t.Fatal(err)
	}
	if err := reg.Extend("x.base", map[string]*Field{
		"code": NewField("code", "char", "Code", false, false, true, "", "", "", "", nil),
	}); err != nil {
		t.Fatal(err)
	}
	model, _ := reg.Get("x.base")
	if _, ok := model.Fields()["code"]; !ok {
		t.Fatal("extension field was not registered")
	}
	if err := reg.Extend("missing", nil); err == nil {
		t.Fatal("expected missing model error")
	}
}

func TestRegistryExtendRejectsIncompatibleField(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.base", "x_base", "", "", map[string]*Field{
		"value": NewField("value", "char", "Value", false, false, true, "", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}
	if err := reg.Extend("x.base", map[string]*Field{
		"value": NewField("value", "integer", "Value", false, false, true, "", "", "", "", nil),
	}); err == nil {
		t.Fatal("expected type conflict when replacing field")
	}
}

func TestRegistryInheritCopiesParentFields(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.partner", "x_partner", "", "", map[string]*Field{
		"name":  NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"email": NewField("email", "char", "Email", false, false, true, "", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}

	child, err := reg.Inherit("x.user", "x_user", "User", "base", []string{"x.partner"}, map[string]*Field{
		"login": NewField("login", "char", "Login", true, false, true, "", "", "", "", nil),
	})
	if err != nil {
		t.Fatal(err)
	}

	fields := child.Fields()
	for _, name := range []string{"name", "email", "login"} {
		if _, ok := fields[name]; !ok {
			t.Fatalf("expected inherited/own field %q to be present", name)
		}
	}
	if got := child.Table(); got != "x_user" {
		t.Fatalf("expected table x_user, got %s", got)
	}
	if got := child.Description(); got != "User" {
		t.Fatalf("expected description User, got %s", got)
	}
}

func TestRegistryInheritMultipleParents(t *testing.T) {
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

	child, err := reg.Inherit("x.composed", "x_composed", "", "", []string{"x.mixin.a", "x.mixin.b"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := child.Fields()["name"]; !ok {
		t.Fatal("expected field from first parent")
	}
	if _, ok := child.Fields()["active"]; !ok {
		t.Fatal("expected field from second parent")
	}
}

func TestRegistryInheritMissingParent(t *testing.T) {
	reg := NewRegistry()
	if _, err := reg.Inherit("x.child", "x_child", "", "", []string{"x.missing"}, nil); err == nil {
		t.Fatal("expected missing parent error")
	}
}

func TestRegistryInheritRecordsBases(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.mixin.a", "x_mixin_a", "", "", nil)); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(NewModel("x.mixin.b", "x_mixin_b", "", "", nil)); err != nil {
		t.Fatal(err)
	}

	child, err := reg.Inherit("x.child", "x_child", "", "", []string{"x.mixin.a", "x.mixin.b"}, nil)
	if err != nil {
		t.Fatal(err)
	}

	bases := child.Bases()
	if len(bases) != 2 || bases[0] != "x.mixin.a" || bases[1] != "x.mixin.b" {
		t.Fatalf("expected class-inheritance bases to be preserved in order, got %v", bases)
	}

	// Bases must return a defensive copy so callers cannot mutate model state.
	bases[0] = "mutated"
	if got := child.Bases(); got[0] != "x.mixin.a" {
		t.Fatalf("Bases() must return a defensive copy, got %v", got)
	}
}

func TestRegistryInheritEmptyName(t *testing.T) {
	reg := NewRegistry()
	if _, err := reg.Inherit("", "x_child", "", "", []string{}, nil); err == nil {
		t.Fatal("expected empty name error")
	}
}

func TestRegistryInheritDuplicateName(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.dup", "x_dup", "", "", nil)); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Inherit("x.dup", "x_dup2", "", "", []string{}, nil); err == nil {
		t.Fatal("expected duplicate name error")
	}
}

func TestRegistryInheritOverridesParentField(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.partner", "x_partner", "", "", map[string]*Field{
		"name": NewField("name", "char", "Name", false, false, true, "", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}

	child, err := reg.Inherit("x.supplier", "x_supplier", "", "", []string{"x.partner"}, map[string]*Field{
		"name": NewField("name", "char", "Supplier Name", true, false, true, "", "", "", "", nil),
	})
	if err != nil {
		t.Fatal(err)
	}

	field := child.Fields()["name"]
	if field.Description() != "Supplier Name" {
		t.Fatalf("expected override description, got %s", field.Description())
	}
	if !field.Required() {
		t.Fatal("expected override to mark field required")
	}

	// The parent's field definition must be unaffected by the child override.
	parent, _ := reg.Get("x.partner")
	parentField := parent.Fields()["name"]
	if parentField.Description() != "Name" || parentField.Required() {
		t.Fatal("parent field was mutated by child override")
	}
}

func TestRegistryInheritRejectsTypeConflict(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.partner", "x_partner", "", "", map[string]*Field{
		"value": NewField("value", "char", "Value", false, false, true, "", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Inherit("x.child", "x_child", "", "", []string{"x.partner"}, map[string]*Field{
		"value": NewField("value", "integer", "Value", false, false, true, "", "", "", "", nil),
	}); err == nil {
		t.Fatal("expected type conflict when overriding parent field")
	}
}

func TestRegistryInheritRejectsRelationConflict(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.partner", "x_partner", "", "", map[string]*Field{
		"country_id": NewField("country_id", "many2one", "Country", false, false, true, "res.country", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Inherit("x.child", "x_child", "", "", []string{"x.partner"}, map[string]*Field{
		"country_id": NewField("country_id", "many2one", "Country", false, false, true, "res.other", "", "", "", nil),
	}); err == nil {
		t.Fatal("expected relation conflict when overriding parent field")
	}
}

func TestRegistryInheritRejectsIncompatibleParents(t *testing.T) {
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
	if _, err := reg.Inherit("x.child", "x_child", "", "", []string{"x.a", "x.b"}, nil); err == nil {
		t.Fatal("expected type conflict between incompatible parents")
	}
}

func TestNewAbstractModel(t *testing.T) {
	fields := map[string]*Field{
		"name": NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
	}
	model := NewAbstractModel("x.mixin", "Shared mixin", fields)

	if !model.Abstract() {
		t.Fatal("expected abstract model to be marked abstract")
	}
	if model.Table() != "" {
		t.Fatalf("expected empty table for abstract model, got %q", model.Table())
	}
	if model.Name() != "x.mixin" {
		t.Fatalf("expected name x.mixin, got %q", model.Name())
	}
	if model.Description() != "Shared mixin" {
		t.Fatalf("expected description Shared mixin, got %q", model.Description())
	}
	if _, ok := model.Fields()["name"]; !ok {
		t.Fatal("expected field name to be present")
	}
}

func TestSetAbstract(t *testing.T) {
	model := NewModel("x.model", "x_model", "Model", "", nil)
	if model.Abstract() {
		t.Fatal("expected model to be concrete by default")
	}
	result := model.SetAbstract()
	if !model.Abstract() {
		t.Fatal("expected SetAbstract to mark model abstract")
	}
	if result != model {
		t.Fatal("SetAbstract should return the model for chaining")
	}
}

func TestRegistryListExcludesAbstract(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewModel("x.concrete", "x_concrete", "", "", nil)); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(NewAbstractModel("x.abstract", "", map[string]*Field{
		"name": NewField("name", "char", "Name", false, false, true, "", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}

	list := reg.List()
	if len(list) != 1 || list[0] != "x.concrete" {
		t.Fatalf("expected List to return only concrete models, got %v", list)
	}

	all := reg.ListAll()
	if len(all) != 2 {
		t.Fatalf("expected ListAll to return both models, got %v", all)
	}

	if reg.Count() != 2 {
		t.Fatalf("expected Count to report both registered models, got %d", reg.Count())
	}
}

func TestRegistryInheritFromAbstractParent(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NewAbstractModel("x.mixin", "", map[string]*Field{
		"name": NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}

	child, err := reg.Inherit("x.partner", "x_partner", "Partner", "base", []string{"x.mixin"}, map[string]*Field{
		"email": NewField("email", "char", "Email", false, false, true, "", "", "", "", nil),
	})
	if err != nil {
		t.Fatal(err)
	}

	if child.Abstract() {
		t.Fatal("expected inheriting concrete model to remain concrete")
	}
	if child.Table() != "x_partner" {
		t.Fatalf("expected table x_partner, got %q", child.Table())
	}
	for _, name := range []string{"name", "email"} {
		if _, ok := child.Fields()[name]; !ok {
			t.Fatalf("expected inherited/own field %q to be present", name)
		}
	}
}

func TestRegistryInheritMissingAbstractParent(t *testing.T) {
	reg := NewRegistry()
	if _, err := reg.Inherit("x.child", "x_child", "", "", []string{"x.missing.mixin"}, nil); err == nil {
		t.Fatal("expected error when inheriting from an unregistered abstract parent")
	}
}
