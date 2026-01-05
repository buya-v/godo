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

// TestBuildMenuTree tests the menu tree building
func TestBuildMenuTree(t *testing.T) {
	router, _ := setupTestRouter(t)

	// Create flat menu list
	parentID := int64(1)
	menus := []MenuItem{
		{ID: 1, Name: "Root Menu", Sequence: 1},
		{ID: 2, Name: "Child 1", ParentID: &parentID, Sequence: 1},
		{ID: 3, Name: "Child 2", ParentID: &parentID, Sequence: 2},
	}

	tree := router.buildMenuTree(menus)

	if len(tree) != 1 {
		t.Fatalf("Expected 1 root menu, got %d", len(tree))
	}

	root := tree[0]
	if root.Name != "Root Menu" {
		t.Errorf("Expected root name 'Root Menu', got %s", root.Name)
	}

	if len(root.Children) != 2 {
		t.Errorf("Expected 2 children, got %d", len(root.Children))
	}
}

// TestBuildMenuTreeWithOrphanChildren tests menu tree with orphan children
func TestBuildMenuTreeWithOrphanChildren(t *testing.T) {
	router, _ := setupTestRouter(t)

	// Create menu with non-existent parent
	nonExistentParent := int64(999)
	menus := []MenuItem{
		{ID: 1, Name: "Root Menu", Sequence: 1},
		{ID: 2, Name: "Orphan Child", ParentID: &nonExistentParent, Sequence: 1},
	}

	tree := router.buildMenuTree(menus)

	// Root menu should be in tree
	if len(tree) != 1 {
		t.Errorf("Expected 1 root menu, got %d", len(tree))
	}

	// Orphan shouldn't be a root (it has a parent, even if not found)
	for _, menu := range tree {
		if menu.Name == "Orphan Child" {
			t.Error("Orphan child should not be in root level")
		}
	}
}

// TestBuildMenuTreeSorting tests that children are sorted by sequence
func TestBuildMenuTreeSorting(t *testing.T) {
	router, _ := setupTestRouter(t)

	parentID := int64(1)
	menus := []MenuItem{
		{ID: 1, Name: "Root", Sequence: 1},
		{ID: 2, Name: "Third", ParentID: &parentID, Sequence: 30},
		{ID: 3, Name: "First", ParentID: &parentID, Sequence: 10},
		{ID: 4, Name: "Second", ParentID: &parentID, Sequence: 20},
	}

	tree := router.buildMenuTree(menus)

	if len(tree) != 1 || len(tree[0].Children) != 3 {
		t.Fatalf("Unexpected tree structure")
	}

	children := tree[0].Children
	if children[0].Name != "First" || children[1].Name != "Second" || children[2].Name != "Third" {
		t.Errorf("Children not sorted correctly: %v, %v, %v",
			children[0].Name, children[1].Name, children[2].Name)
	}
}

// TestBuildMenuTreeEmpty tests building tree with no menus
func TestBuildMenuTreeEmpty(t *testing.T) {
	router, _ := setupTestRouter(t)

	tree := router.buildMenuTree([]MenuItem{})

	if len(tree) != 0 {
		t.Errorf("Expected 0 menus, got %d", len(tree))
	}
}

// TestBuildMenuTreeMultipleRoots tests multiple root menus
func TestBuildMenuTreeMultipleRoots(t *testing.T) {
	router, _ := setupTestRouter(t)

	menus := []MenuItem{
		{ID: 1, Name: "Root 1", Sequence: 1},
		{ID: 2, Name: "Root 2", Sequence: 2},
		{ID: 3, Name: "Root 3", Sequence: 3},
	}

	tree := router.buildMenuTree(menus)

	if len(tree) != 3 {
		t.Errorf("Expected 3 root menus, got %d", len(tree))
	}
}

// TestFilterMenusByModelAvailabilityEmpty tests filtering with no menus
func TestFilterMenusByModelAvailabilityEmpty(t *testing.T) {
	router, _ := setupTestRouter(t)

	result := router.filterMenusByModelAvailability([]MenuItem{})
	if len(result) != 0 {
		t.Errorf("Expected 0 menus, got %d", len(result))
	}
}

// TestFilterMenusByModelAvailabilityCoreModels tests that core models are always available
func TestFilterMenusByModelAvailabilityCoreModels(t *testing.T) {
	router, _ := setupTestRouter(t)

	menus := []MenuItem{
		{
			ID:   1,
			Name: "Users",
			Action: map[string]interface{}{
				"res_model": "res.users",
			},
		},
		{
			ID:   2,
			Name: "Partners",
			Action: map[string]interface{}{
				"res_model": "res.partner",
			},
		},
	}

	result := router.filterMenusByModelAvailability(menus)

	// Core models should always be available
	if len(result) != 2 {
		t.Errorf("Expected 2 menus for core models, got %d", len(result))
	}
}

// TestFilterMenusByModelAvailabilityNoAction tests menus without actions
func TestFilterMenusByModelAvailabilityNoAction(t *testing.T) {
	router, _ := setupTestRouter(t)

	menus := []MenuItem{
		{ID: 1, Name: "Parent Menu"},
	}

	result := router.filterMenusByModelAvailability(menus)

	// Menus without actions should be kept (they're parent menus)
	if len(result) != 1 {
		t.Errorf("Expected 1 menu, got %d", len(result))
	}
}

// TestFilterMenusByModelAvailabilityWithChildren tests filtering preserves accessible children
func TestFilterMenusByModelAvailabilityWithChildren(t *testing.T) {
	router, _ := setupTestRouter(t)

	menus := []MenuItem{
		{
			ID:   1,
			Name: "Parent",
			Children: []MenuItem{
				{
					ID:   2,
					Name: "Child Users",
					Action: map[string]interface{}{
						"res_model": "res.users",
					},
				},
			},
		},
	}

	result := router.filterMenusByModelAvailability(menus)

	if len(result) != 1 {
		t.Fatalf("Expected 1 parent menu, got %d", len(result))
	}
	if len(result[0].Children) != 1 {
		t.Errorf("Expected 1 child menu, got %d", len(result[0].Children))
	}
}
