package jsonrpc

import (
	"reflect"
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
)

func TestContextDefaultsFillOnlyUnsetRegisteredFields(t *testing.T) {
	model := registry.NewModel("sale.order", "sale_order", "", "", map[string]*registry.Field{
		"partner_id": registry.NewField("partner_id", "many2one", "Customer", false, false, true, "res.partner", "", "", "", nil),
		"company_id": registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", nil),
		"note":       registry.NewField("note", "text", "Note", false, false, true, "", "", "", "", nil),
	})
	kwargs := map[string]interface{}{"context": map[string]interface{}{
		"default_partner_id":     float64(7),
		"default_company_id":     float64(1),
		"default_note":           false,
		"default_opportunity_id": float64(20), // not a godo sale.order field
		"lang":                   "en_US",
	}}
	values := map[string]interface{}{"company_id": float64(3)}
	applyContextDefaults(model, contextDefaults(kwargs), values)

	want := map[string]interface{}{"partner_id": float64(7), "company_id": float64(3)}
	if !reflect.DeepEqual(values, want) {
		t.Fatalf("values = %v, want %v (an explicit value wins, a false default and an unknown field set nothing)", values, want)
	}
}
