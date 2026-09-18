package rest

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

func TestFormatFieldLabel(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"expected_revenue", "Expected Revenue"},
		{"name", "Name"},
		{"user_id", "User Id"},
		{"contact_name", "Contact Name"},
		{"email_from", "Email From"},
		{"", ""},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			result := formatFieldLabel(test.input)
			if result != test.expected {
				t.Errorf("formatFieldLabel(%q) = %q, want %q", test.input, result, test.expected)
			}
		})
	}
}

func TestApplyVisibility(t *testing.T) {
	showOptional := "show"
	hideOptional := "hide"

	tests := []struct {
		name      string
		fields    []ViewField
		userPrefs *UserViewPreference
		expected  []bool // expected visibility for each field
	}{
		{
			name: "no optional fields - all visible",
			fields: []ViewField{
				{Name: "name", Optional: nil},
				{Name: "email", Optional: nil},
			},
			userPrefs: nil,
			expected:  []bool{true, true},
		},
		{
			name: "optional show - visible by default",
			fields: []ViewField{
				{Name: "name", Optional: nil},
				{Name: "email", Optional: &showOptional},
			},
			userPrefs: nil,
			expected:  []bool{true, true},
		},
		{
			name: "optional hide - hidden by default",
			fields: []ViewField{
				{Name: "name", Optional: nil},
				{Name: "phone", Optional: &hideOptional},
			},
			userPrefs: nil,
			expected:  []bool{true, false},
		},
		{
			name: "user preference overrides default",
			fields: []ViewField{
				{Name: "name", Optional: nil},
				{Name: "email", Optional: &showOptional},
				{Name: "phone", Optional: &hideOptional},
			},
			userPrefs: &UserViewPreference{
				VisibleFields: []string{"phone"}, // Only phone selected as visible
			},
			expected: []bool{true, false, true}, // name always visible, email hidden (not in prefs), phone visible (in prefs)
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			applyVisibility(test.fields, test.userPrefs)

			for i, field := range test.fields {
				if field.Visible != test.expected[i] {
					t.Errorf("field %q visibility = %v, want %v", field.Name, field.Visible, test.expected[i])
				}
			}
		})
	}
}

func TestParseViewFields(t *testing.T) {
	ctx := context.Background()

	arch := `<list string="Test List">
		<field name="name"/>
		<field name="email" optional="show"/>
		<field name="phone" optional="hide"/>
		<field name="address" string="Street Address"/>
	</list>`

	fields, err := parseViewFields(ctx, nil, "test.model", arch, "list")
	if err != nil {
		t.Fatalf("parseViewFields failed: %v", err)
	}

	if len(fields) != 4 {
		t.Errorf("expected 4 fields, got %d", len(fields))
	}

	// Check field 0 - name (not optional)
	if fields[0].Name != "name" {
		t.Errorf("field 0 name = %q, want 'name'", fields[0].Name)
	}
	if fields[0].Optional != nil {
		t.Errorf("field 0 optional = %v, want nil", fields[0].Optional)
	}

	// Check field 1 - email (optional show)
	if fields[1].Name != "email" {
		t.Errorf("field 1 name = %q, want 'email'", fields[1].Name)
	}
	if fields[1].Optional == nil || *fields[1].Optional != "show" {
		t.Errorf("field 1 optional = %v, want 'show'", fields[1].Optional)
	}

	// Check field 2 - phone (optional hide)
	if fields[2].Name != "phone" {
		t.Errorf("field 2 name = %q, want 'phone'", fields[2].Name)
	}
	if fields[2].Optional == nil || *fields[2].Optional != "hide" {
		t.Errorf("field 2 optional = %v, want 'hide'", fields[2].Optional)
	}

	// Check field 3 - address (with string label override)
	if fields[3].Name != "address" {
		t.Errorf("field 3 name = %q, want 'address'", fields[3].Name)
	}
	if fields[3].Label != "Street Address" {
		t.Errorf("field 3 label = %q, want 'Street Address'", fields[3].Label)
	}
}

func TestParseViewFields_EmptyArch(t *testing.T) {
	ctx := context.Background()

	arch := `<list></list>`
	fields, err := parseViewFields(ctx, nil, "test.model", arch, "list")
	if err != nil {
		t.Fatalf("parseViewFields failed: %v", err)
	}
	if len(fields) != 0 {
		t.Errorf("expected 0 fields, got %d", len(fields))
	}
}

func TestParseViewFields_DuplicateFields(t *testing.T) {
	ctx := context.Background()

	arch := `<list>
		<field name="name"/>
		<field name="name"/>
		<field name="email"/>
	</list>`

	fields, err := parseViewFields(ctx, nil, "test.model", arch, "list")
	if err != nil {
		t.Fatalf("parseViewFields failed: %v", err)
	}

	// Duplicates should be skipped
	if len(fields) != 2 {
		t.Errorf("expected 2 fields (duplicates skipped), got %d", len(fields))
	}
}

func TestParseViewFields_ReadonlyRequired(t *testing.T) {
	ctx := context.Background()

	arch := `<form>
		<field name="name" readonly="1" required="1"/>
		<field name="email" readonly="true" required="true"/>
		<field name="phone" readonly="0" required="0"/>
	</form>`

	fields, err := parseViewFields(ctx, nil, "test.model", arch, "form")
	if err != nil {
		t.Fatalf("parseViewFields failed: %v", err)
	}

	if len(fields) != 3 {
		t.Fatalf("expected 3 fields, got %d", len(fields))
	}

	// Field 0 - readonly="1" required="1"
	if !fields[0].Readonly {
		t.Error("expected field 0 readonly=true")
	}
	if !fields[0].Required {
		t.Error("expected field 0 required=true")
	}

	// Field 1 - readonly="true" required="true"
	if !fields[1].Readonly {
		t.Error("expected field 1 readonly=true")
	}
	if !fields[1].Required {
		t.Error("expected field 1 required=true")
	}

	// Field 2 - readonly="0" required="0"
	if fields[2].Readonly {
		t.Error("expected field 2 readonly=false")
	}
	if fields[2].Required {
		t.Error("expected field 2 required=false")
	}
}

func TestParseViewFields_Invisible(t *testing.T) {
	ctx := context.Background()

	arch := `<form>
		<field name="state"/>
		<field name="note" invisible="state == 'draft'"/>
		<field name="legacy" invisible="1"/>
	</form>`

	fields, err := parseViewFields(ctx, nil, "test.model", arch, "form")
	if err != nil {
		t.Fatalf("parseViewFields failed: %v", err)
	}
	if len(fields) != 3 {
		t.Fatalf("expected 3 fields, got %d", len(fields))
	}

	// A non-literal modifier is passed through raw for the client to evaluate.
	if fields[1].Invisible != "state == 'draft'" {
		t.Errorf("field 1 invisible = %q, want %q", fields[1].Invisible, "state == 'draft'")
	}
	// A literal invisible is a static hide and is not a client modifier.
	if fields[2].Invisible != "" {
		t.Errorf("field 2 invisible = %q, want empty", fields[2].Invisible)
	}
}

func TestParseViewFields_ColumnInvisible(t *testing.T) {
	ctx := context.Background()

	arch := `<list>
		<field name="state"/>
		<field name="note" column_invisible="state == 'draft'"/>
		<field name="legacy" column_invisible="1"/>
	</list>`

	fields, err := parseViewFields(ctx, nil, "test.model", arch, "list")
	if err != nil {
		t.Fatalf("parseViewFields failed: %v", err)
	}
	if len(fields) != 3 {
		t.Fatalf("expected 3 fields, got %d", len(fields))
	}

	// column_invisible is served as its own modifier, not folded into
	// invisible, so a client can tell a never-show column from a form element
	// hidden by an invisible expression.
	if fields[1].ColumnInvisible != "state == 'draft'" {
		t.Errorf("field 1 column_invisible = %q, want %q", fields[1].ColumnInvisible, "state == 'draft'")
	}
	if fields[1].Invisible != "" {
		t.Errorf("field 1 invisible = %q, want empty", fields[1].Invisible)
	}
	// A literal column_invisible is still served: the reference declares
	// column_invisible="True" on columns the client must never show.
	if fields[2].ColumnInvisible != "1" {
		t.Errorf("field 2 column_invisible = %q, want %q", fields[2].ColumnInvisible, "1")
	}

	// The endpoint carries the modifier under its own JSON key alongside
	// optional and invisible.
	payload, err := json.Marshal(fields[1])
	if err != nil {
		t.Fatalf("marshal view field: %v", err)
	}
	if !strings.Contains(string(payload), `"column_invisible":"state == 'draft'"`) {
		t.Errorf("marshalled view field %s does not carry column_invisible", payload)
	}
}

func TestParseViewFields_Widget(t *testing.T) {
	ctx := context.Background()

	arch := `<form>
		<field name="email" widget="email"/>
		<field name="url" widget="url"/>
		<field name="amount" widget="monetary"/>
	</form>`

	fields, err := parseViewFields(ctx, nil, "test.model", arch, "form")
	if err != nil {
		t.Fatalf("parseViewFields failed: %v", err)
	}

	if len(fields) != 3 {
		t.Fatalf("expected 3 fields, got %d", len(fields))
	}

	if fields[0].Widget != "email" {
		t.Errorf("field 0 widget = %q, want 'email'", fields[0].Widget)
	}
	if fields[1].Widget != "url" {
		t.Errorf("field 1 widget = %q, want 'url'", fields[1].Widget)
	}
	if fields[2].Widget != "monetary" {
		t.Errorf("field 2 widget = %q, want 'monetary'", fields[2].Widget)
	}
}

func TestViewField_JSONTags(t *testing.T) {
	// Test that ViewField struct has proper JSON serialization
	optional := "show"
	field := ViewField{
		Name:     "email",
		Label:    "Email Address",
		Type:     "char",
		Widget:   "email",
		Optional: &optional,
		Visible:  true,
		Readonly: false,
		Required: true,
	}

	if field.Name != "email" {
		t.Errorf("expected name 'email', got %s", field.Name)
	}
	if field.Optional == nil || *field.Optional != "show" {
		t.Error("expected optional to be 'show'")
	}
}

func TestViewDefinition_Fields(t *testing.T) {
	fields := []ViewField{
		{Name: "id", Label: "ID", Type: "integer", Visible: true},
		{Name: "name", Label: "Name", Type: "char", Visible: true},
	}

	viewDef := ViewDefinition{
		ViewID:      1,
		Model:       "res.partner",
		Type:        "list",
		Name:        "Partner List",
		Fields:      fields,
		HasOptional: false,
	}

	if viewDef.ViewID != 1 {
		t.Errorf("expected ViewID 1, got %d", viewDef.ViewID)
	}
	if viewDef.Model != "res.partner" {
		t.Errorf("expected Model 'res.partner', got %s", viewDef.Model)
	}
	if len(viewDef.Fields) != 2 {
		t.Errorf("expected 2 fields, got %d", len(viewDef.Fields))
	}
	if viewDef.HasOptional {
		t.Error("expected HasOptional to be false")
	}
}

func TestUserViewPreference_EmptyFields(t *testing.T) {
	pref := UserViewPreference{
		UserID:        1,
		ViewID:        2,
		VisibleFields: []string{},
	}

	if pref.UserID != 1 {
		t.Errorf("expected UserID 1, got %d", pref.UserID)
	}
	if len(pref.VisibleFields) != 0 {
		t.Errorf("expected 0 visible fields, got %d", len(pref.VisibleFields))
	}
}

func TestSavePreferencesRequest_EmptyFields(t *testing.T) {
	req := SavePreferencesRequest{
		VisibleFields: []string{},
	}

	if len(req.VisibleFields) != 0 {
		t.Errorf("expected 0 fields, got %d", len(req.VisibleFields))
	}
}

func TestFieldMetadata_EmptyRequired(t *testing.T) {
	meta := FieldMetadata{
		Name:     "notes",
		Label:    "Notes",
		Type:     "text",
		Required: false,
	}

	if meta.Required {
		t.Error("expected required to be false")
	}
}

// registerRelationTestModel registers a uniquely named model in the global
// registry so that view parsing can resolve relation metadata through the
// registry fallback without depending on the shared bootstrap models.
func registerRelationTestModel(t *testing.T) string {
	t.Helper()

	modelName := fmt.Sprintf("test.view.relation.%d", time.Now().UnixNano())
	fields := map[string]*registry.Field{
		"id":         registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":       registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"partner_id": registry.NewField("partner_id", "many2one", "Partner", false, false, true, "res.partner", "", "", "", nil),
		"tag_ids":    registry.NewField("tag_ids", "many2many", "Tags", false, false, true, "test.tag", "", "", "", nil),
		"line_ids":   registry.NewField("line_ids", "one2many", "Lines", false, false, true, "test.line", "", "", "", nil),
	}

	err := registry.GetRegistry().Register(registry.NewModel(modelName, "test_view_relation", "Test View Relation", "", fields))
	if err != nil && !strings.Contains(err.Error(), "already registered") {
		t.Fatalf("register relation test model %s: %v", modelName, err)
	}

	return modelName
}

func TestParseViewFields_RelationFromRegistry(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	modelName := registerRelationTestModel(t)

	arch := `<list>
		<field name="name"/>
		<field name="partner_id"/>
		<field name="tag_ids"/>
		<field name="line_ids"/>
	</list>`

	fields, err := parseViewFields(ctx, pool, modelName, arch, "list")
	if err != nil {
		t.Fatalf("parseViewFields: %v", err)
	}

	got := make(map[string]string, len(fields))
	for _, f := range fields {
		got[f.Name] = f.Relation
	}

	if got["name"] != "" {
		t.Errorf("name relation = %q, want empty", got["name"])
	}
	if got["partner_id"] != "res.partner" {
		t.Errorf("partner_id relation = %q, want res.partner", got["partner_id"])
	}
	if got["tag_ids"] != "test.tag" {
		t.Errorf("tag_ids relation = %q, want test.tag", got["tag_ids"])
	}
	if got["line_ids"] != "test.line" {
		t.Errorf("line_ids relation = %q, want test.line", got["line_ids"])
	}
}

func TestParseFormLayout_RelationFromRegistry(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	modelName := registerRelationTestModel(t)

	arch := `<form>
		<group>
			<field name="name"/>
			<field name="partner_id"/>
		</group>
	</form>`

	layout, err := parseFormLayout(ctx, pool, modelName, arch)
	if err != nil {
		t.Fatalf("parseFormLayout: %v", err)
	}
	if layout == nil {
		t.Fatal("parseFormLayout returned nil layout")
	}

	got := make(map[string]string)
	for _, group := range layout.Sheet {
		for _, f := range group.Fields {
			got[f.Name] = f.Relation
		}
	}

	if got["name"] != "" {
		t.Errorf("name relation = %q, want empty", got["name"])
	}
	if got["partner_id"] != "res.partner" {
		t.Errorf("partner_id relation = %q, want res.partner", got["partner_id"])
	}
}

// registerNestedRelationTestModel registers a parent model with an x2many
// field pointing at a registered child model, so nested view fields can be
// resolved against the child model through the registry fallback.
func registerNestedRelationTestModel(t *testing.T) (parent, child string) {
	t.Helper()

	n := time.Now().UnixNano()
	child = fmt.Sprintf("test.view.child.%d", n)
	parent = fmt.Sprintf("test.view.parent.%d", n)

	childFields := map[string]*registry.Field{
		"id":         registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":       registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"product_id": registry.NewField("product_id", "many2one", "Product", false, false, true, "product.product", "", "", "", nil),
		"quantity":   registry.NewField("quantity", "float", "Quantity", false, false, false, "", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(registry.NewModel(child, "test_view_child", "Test View Child", "", childFields)); err != nil && !strings.Contains(err.Error(), "already registered") {
		t.Fatalf("register child test model %s: %v", child, err)
	}

	parentFields := map[string]*registry.Field{
		"id":         registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":       registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"order_line": registry.NewField("order_line", "one2many", "Order Lines", false, false, true, child, "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(registry.NewModel(parent, "test_view_parent", "Test View Parent", "", parentFields)); err != nil && !strings.Contains(err.Error(), "already registered") {
		t.Fatalf("register parent test model %s: %v", parent, err)
	}

	return parent, child
}

// findViewField returns the top-level field with the given name.
func findViewField(t *testing.T, fields []ViewField, name string) *ViewField {
	t.Helper()
	for i := range fields {
		if fields[i].Name == name {
			return &fields[i]
		}
	}
	t.Fatalf("top-level field %q not found in %+v", name, fields)
	return nil
}

// Nested columns of an x2many must be attached to that x2many and resolved
// against the relation's model, not flattened into the parent view's fields.
func TestParseViewFields_NestedX2ManyFieldsAttachToParent(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	parent, child := registerNestedRelationTestModel(t)

	arch := `<list>
		<field name="name"/>
		<field name="order_line">
			<list editable="bottom">
				<field name="product_id"/>
				<field name="quantity"/>
			</list>
		</field>
	</list>`

	fields, err := parseViewFields(ctx, pool, parent, arch, "list")
	if err != nil {
		t.Fatalf("parseViewFields: %v", err)
	}

	// Only the two top-level fields may appear; the nested columns must not.
	if len(fields) != 2 {
		t.Fatalf("top-level fields = %d (%+v), want 2", len(fields), fields)
	}
	for _, name := range []string{"product_id", "quantity"} {
		for _, f := range fields {
			if f.Name == name {
				t.Errorf("nested field %q leaked to top level", name)
			}
		}
	}

	orderLine := findViewField(t, fields, "order_line")
	if orderLine.Relation != child {
		t.Fatalf("order_line relation = %q, want %q", orderLine.Relation, child)
	}
	if orderLine.Type != "one2many" {
		t.Errorf("order_line type = %q, want one2many", orderLine.Type)
	}
	if len(orderLine.Fields) != 2 {
		t.Fatalf("order_line fields = %d (%+v), want 2", len(orderLine.Fields), orderLine.Fields)
	}

	// Resolved against the CHILD model: the parent has no product_id or
	// quantity, so these would carry no type/relation if misattributed.
	nested := make(map[string]ViewField, len(orderLine.Fields))
	for _, f := range orderLine.Fields {
		nested[f.Name] = f
	}
	if got := nested["product_id"].Relation; got != "product.product" {
		t.Errorf("nested product_id relation = %q, want product.product", got)
	}
	if got := nested["product_id"].Type; got != "many2one" {
		t.Errorf("nested product_id type = %q, want many2one", got)
	}
	if got := nested["quantity"].Type; got != "float" {
		t.Errorf("nested quantity type = %q, want float", got)
	}
	if got := nested["quantity"].Label; got != "Quantity" {
		t.Errorf("nested quantity label = %q, want Quantity", got)
	}
}

// A child field that shares a name with a top-level field must survive: the
// nested dedupe key is scoped to its parent, not the whole view.
func TestParseViewFields_NestedDedupeIsPerParent(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	parent, _ := registerNestedRelationTestModel(t)

	arch := `<form>
		<group>
			<field name="name"/>
		</group>
		<field name="order_line">
			<list editable="bottom">
				<field name="name"/>
				<field name="quantity"/>
			</list>
		</field>
	</form>`

	fields, err := parseViewFields(ctx, pool, parent, arch, "form")
	if err != nil {
		t.Fatalf("parseViewFields: %v", err)
	}

	orderLine := findViewField(t, fields, "order_line")
	if len(orderLine.Fields) != 2 {
		t.Fatalf("order_line fields = %d (%+v), want 2", len(orderLine.Fields), orderLine.Fields)
	}
	if orderLine.Fields[0].Name != "name" {
		t.Errorf("first nested field = %q, want name", orderLine.Fields[0].Name)
	}
}

// parseFormLayout must also attach nested editor columns to the x2many.
func TestParseFormLayout_NestedX2ManyFieldsAttachToParent(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	parent, child := registerNestedRelationTestModel(t)

	arch := `<form>
		<sheet>
			<notebook>
				<page string="Order Lines">
					<field name="order_line">
						<list editable="bottom">
							<field name="product_id"/>
							<field name="quantity"/>
						</list>
					</field>
				</page>
			</notebook>
		</sheet>
	</form>`

	layout, err := parseFormLayout(ctx, pool, parent, arch)
	if err != nil {
		t.Fatalf("parseFormLayout: %v", err)
	}
	if layout == nil || layout.Notebook == nil || len(layout.Notebook.Pages) != 1 {
		t.Fatalf("unexpected layout: %+v", layout)
	}

	page := layout.Notebook.Pages[0]
	if len(page.Fields) != 1 {
		t.Fatalf("page fields = %d (%+v), want 1", len(page.Fields), page.Fields)
	}
	orderLine := page.Fields[0]
	if orderLine.Name != "order_line" || orderLine.Relation != child {
		t.Fatalf("order_line = %+v, want name order_line relation %q", orderLine, child)
	}
	if len(orderLine.Fields) != 2 {
		t.Fatalf("order_line fields = %d (%+v), want 2", len(orderLine.Fields), orderLine.Fields)
	}
	if orderLine.Fields[0].Name != "product_id" || orderLine.Fields[0].Relation != "product.product" {
		t.Errorf("nested product_id = %+v, want relation product.product", orderLine.Fields[0])
	}
	if orderLine.Fields[1].Name != "quantity" || orderLine.Fields[1].Type != "float" {
		t.Errorf("nested quantity = %+v, want type float", orderLine.Fields[1])
	}
}

func TestParseViewDateStart(t *testing.T) {
	tests := []struct {
		name string
		arch string
		want string
	}{
		{
			name: "calendar with date_start",
			arch: `<calendar string="Sales Orders" create="0" mode="month" date_start="activity_date_deadline" color="state"><field name="partner_id"/></calendar>`,
			want: "activity_date_deadline",
		},
		{
			name: "calendar without date_start",
			arch: `<calendar string="Leads" mode="month"><field name="name"/></calendar>`,
			want: "",
		},
		{
			name: "non-calendar arch",
			arch: `<graph string="Sales Orders"><field name="amount_total" type="measure"/></graph>`,
			want: "",
		},
		{
			name: "pivot arch with date_start",
			arch: `<pivot string="Pipeline" date_start="create_date"><field name="stage_id"/></pivot>`,
			want: "",
		},
		{
			name: "whitespace and xml declaration",
			arch: "<?xml version=\"1.0\"?>\n  <calendar date_start=\"date_order\"/>\n",
			want: "date_order",
		},
		{
			name: "empty arch",
			arch: "",
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseViewDateStart(tt.arch); got != tt.want {
				t.Errorf("parseViewDateStart(%q) = %q, want %q", tt.arch, got, tt.want)
			}
		})
	}
}
