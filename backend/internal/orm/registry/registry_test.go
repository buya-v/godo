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
