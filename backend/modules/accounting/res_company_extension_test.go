package accounting

import (
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
)

// TestResCompanyIncotermField pins the registry surface of APP-ACC-001h: the
// company carries a stored many2one to account.incoterms labelled "Default
// incoterm", the field the pinned reference adds in the account module
// (account/models/company.py) and exposes to its settings form as a related,
// non-stored res.config.settings.incoterm_id.
//
// The field is registered by accounting's res_company_extension.go, not by
// base: base has no dependency on accounting, so a relation to
// account.incoterms declared in base makes a base-only registry rebuild fail.
func TestResCompanyIncotermField(t *testing.T) {
	model, ok := registry.GetRegistry().Get("res.company")
	if !ok {
		t.Fatal("res.company is not registered")
	}
	field, ok := model.Fields()["incoterm_id"]
	if !ok {
		t.Fatal("res.company.incoterm_id is not registered")
	}
	if field.Type() != "many2one" {
		t.Errorf("res.company.incoterm_id type = %q, want many2one", field.Type())
	}
	if field.Relation() != "account.incoterms" {
		t.Errorf("res.company.incoterm_id relation = %q, want account.incoterms", field.Relation())
	}
	if field.Description() != "Default incoterm" {
		t.Errorf("res.company.incoterm_id label = %q, want %q", field.Description(), "Default incoterm")
	}
	if !field.Store() {
		t.Error("res.company.incoterm_id is not stored")
	}
	if field.Required() {
		t.Error("res.company.incoterm_id is required; the reference leaves it optional")
	}
}
