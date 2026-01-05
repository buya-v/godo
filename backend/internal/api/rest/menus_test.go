package rest

import (
	"testing"
)

func TestIsCoreModel(t *testing.T) {
	tests := []struct {
		model    string
		expected bool
	}{
		// Core models (res.*)
		{"res.users", true},
		{"res.partner", true},
		{"res.company", true},
		{"res.groups", true},

		// Core models (ir.*)
		{"ir.model", true},
		{"ir.rule", true},
		{"ir.model.access", true},
		{"ir.ui.view", true},

		// Non-core models
		{"product.product", false},
		{"product.category", false},
		{"sale.order", false},
		{"crm.lead", false},
		{"account.invoice", false},

		// Edge cases
		{"", false},
		{"r", false},
		{"i", false},
		{"re", false},
		{"ir", false},
		{"res", false},
		{"res_partner", false}, // underscore, not dot
	}

	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			result := isCorModel(tt.model)
			if result != tt.expected {
				t.Errorf("isCorModel(%q) = %v, want %v", tt.model, result, tt.expected)
			}
		})
	}
}

func TestMenuItem_Structure(t *testing.T) {
	action := map[string]interface{}{
		"id":        int64(1),
		"name":      "Test Action",
		"type":      "ir.actions.act_window",
		"res_model": "res.partner",
	}

	menu := MenuItem{
		ID:       1,
		Name:     "Partners",
		ParentID: nil,
		Sequence: 10,
		Action:   action,
		Children: []MenuItem{},
	}

	if menu.Name != "Partners" {
		t.Errorf("expected name 'Partners', got %s", menu.Name)
	}
	if menu.Action == nil {
		t.Error("expected action to be set")
	}
	if menu.Action["res_model"] != "res.partner" {
		t.Errorf("expected res_model 'res.partner', got %v", menu.Action["res_model"])
	}
}

func TestMenuItem_WithParent(t *testing.T) {
	parentID := int64(1)
	menu := MenuItem{
		ID:       2,
		Name:     "Child Menu",
		ParentID: &parentID,
		Sequence: 20,
	}

	if menu.ParentID == nil {
		t.Error("expected ParentID to be set")
	}
	if *menu.ParentID != 1 {
		t.Errorf("expected ParentID 1, got %d", *menu.ParentID)
	}
}

func TestMenuItem_WithChildren(t *testing.T) {
	child1 := MenuItem{ID: 2, Name: "Child 1", Sequence: 10}
	child2 := MenuItem{ID: 3, Name: "Child 2", Sequence: 20}

	parent := MenuItem{
		ID:       1,
		Name:     "Parent",
		Children: []MenuItem{child1, child2},
	}

	if len(parent.Children) != 2 {
		t.Errorf("expected 2 children, got %d", len(parent.Children))
	}
	if parent.Children[0].Name != "Child 1" {
		t.Errorf("expected first child 'Child 1', got %s", parent.Children[0].Name)
	}
}

func TestMenuItem_WithActionID(t *testing.T) {
	actionID := int64(5)
	menu := MenuItem{
		ID:         1,
		Name:       "Test Menu",
		ActionID:   &actionID,
		ActionType: "window",
	}

	if menu.ActionID == nil {
		t.Error("expected ActionID to be set")
	}
	if *menu.ActionID != 5 {
		t.Errorf("expected ActionID 5, got %d", *menu.ActionID)
	}
	if menu.ActionType != "window" {
		t.Errorf("expected ActionType 'window', got %s", menu.ActionType)
	}
}

func TestMenuItem_WithGroupsIDs(t *testing.T) {
	menu := MenuItem{
		ID:        1,
		Name:      "Admin Menu",
		GroupsIDs: []int64{1, 2, 3},
	}

	if len(menu.GroupsIDs) != 3 {
		t.Errorf("expected 3 groups, got %d", len(menu.GroupsIDs))
	}
	if menu.GroupsIDs[0] != 1 {
		t.Errorf("expected first group ID 1, got %d", menu.GroupsIDs[0])
	}
}

func TestGetInt64(t *testing.T) {
	tests := []struct {
		name     string
		input    interface{}
		expected int64
	}{
		{"int64", int64(100), 100},
		{"int", int(50), 50},
		{"float64", float64(75.5), 75},
		{"nil", nil, 0},
		{"string", "100", 0},
		{"bool", true, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := getInt64(tt.input)
			if result != tt.expected {
				t.Errorf("getInt64(%v) = %d, want %d", tt.input, result, tt.expected)
			}
		})
	}
}

func TestGetInt(t *testing.T) {
	tests := []struct {
		name     string
		input    interface{}
		expected int
	}{
		{"int64", int64(100), 100},
		{"int", int(50), 50},
		{"float64", float64(75.5), 75},
		{"nil", nil, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := getInt(tt.input)
			if result != tt.expected {
				t.Errorf("getInt(%v) = %d, want %d", tt.input, result, tt.expected)
			}
		})
	}
}

func TestGetString(t *testing.T) {
	tests := []struct {
		name     string
		input    interface{}
		expected string
	}{
		{"string", "hello", "hello"},
		{"int", 42, "42"},
		{"float", 3.14, "3.14"},
		{"nil", nil, ""},
		{"bool true", true, "true"},
		{"bool false", false, "false"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := getString(tt.input)
			if result != tt.expected {
				t.Errorf("getString(%v) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}
