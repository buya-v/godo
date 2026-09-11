package sales

import (
	"context"
	"testing"

	"github.com/buya-v/godo/internal/api/rest"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// TestSaleArchFieldsAreRegistered pins the registry side of the VIEW-001
// defect: data/views.xml names fields that had no registry entry, so the view
// parser could not resolve their type. Each entry below is a field that appears
// in an arch and the type Odoo 18 gives it.
func TestSaleArchFieldsAreRegistered(t *testing.T) {
	cases := []struct {
		model        string
		field        string
		wantType     string
		wantRelation string
	}{
		{"sale.order", "company_id", "many2one", "res.company"},
		{"sale.order", "validity_date", "date", ""},
		{"sale.order.line", "sequence", "integer", ""},
		{"sale.order.line", "discount", "float", ""},
		{"sale.order.line", "price_total", "float", ""},
	}

	reg := registry.GetRegistry()
	for _, tc := range cases {
		modelDef, ok := reg.Get(tc.model)
		if !ok {
			t.Fatalf("%s is not registered", tc.model)
		}
		field, ok := modelDef.Fields()[tc.field]
		if !ok {
			t.Errorf("%s.%s is referenced by a view arch but not registered", tc.model, tc.field)
			continue
		}
		if got := field.Type(); got != tc.wantType {
			t.Errorf("%s.%s type = %q, want %q", tc.model, tc.field, got, tc.wantType)
		}
		if got := field.Relation(); got != tc.wantRelation {
			t.Errorf("%s.%s relation = %q, want %q", tc.model, tc.field, got, tc.wantRelation)
		}
		if !field.Store() {
			t.Errorf("%s.%s is not stored; view fields must map to a column", tc.model, tc.field)
		}
	}
}

// TestSaleOrderArchResolvesFieldTypes drives the real view parser against the
// registry fallback, which is the path the API uses when a field has no
// ir_model_fields row. Before the registry entries were added the fields below
// came back with an empty Type.
func TestSaleOrderArchResolvesFieldTypes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	arch := `<form string="Sales Order">
		<sheet>
			<group>
				<field name="company_id"/>
				<field name="validity_date"/>
			</group>
			<notebook>
				<page string="Order Lines">
					<field name="order_line">
						<list editable="bottom">
							<field name="sequence" widget="handle"/>
							<field name="discount"/>
							<field name="price_total"/>
						</list>
					</field>
				</page>
			</notebook>
		</sheet>
	</form>`

	var viewID int
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_ui_view (name, model, type, arch, active)
		VALUES ('sale.order.form.registry-test', 'sale.order', 'form', $1, true)
		RETURNING id
	`, arch).Scan(&viewID)
	if err != nil {
		t.Fatalf("insert ir_ui_view: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM ir_ui_view WHERE id = $1`, viewID)
	})

	def, err := rest.GetViewDefinitionByID(ctx, pool, viewID, 0)
	if err != nil {
		t.Fatalf("GetViewDefinitionByID: %v", err)
	}
	if def == nil {
		t.Fatal("GetViewDefinitionByID returned nil for the seeded view")
	}

	top := make(map[string]rest.ViewField, len(def.Fields))
	for _, f := range def.Fields {
		top[f.Name] = f
	}

	for name, wantType := range map[string]string{
		"company_id":    "many2one",
		"validity_date": "date",
	} {
		field, ok := top[name]
		if !ok {
			t.Errorf("parsed form is missing %s", name)
			continue
		}
		if field.Type != wantType {
			t.Errorf("parsed %s type = %q, want %q", name, field.Type, wantType)
		}
	}

	orderLine, ok := top["order_line"]
	if !ok {
		t.Fatal("parsed form is missing order_line")
	}
	line := make(map[string]rest.ViewField, len(orderLine.Fields))
	for _, f := range orderLine.Fields {
		line[f.Name] = f
	}

	for name, wantType := range map[string]string{
		"sequence":    "integer",
		"discount":    "float",
		"price_total": "float",
	} {
		field, ok := line[name]
		if !ok {
			t.Errorf("parsed order_line editor is missing %s", name)
			continue
		}
		if field.Type != wantType {
			t.Errorf("parsed order_line.%s type = %q, want %q", name, field.Type, wantType)
		}
	}
}
