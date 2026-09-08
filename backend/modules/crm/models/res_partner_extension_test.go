package models_test

import (
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"

	// Import CRM models to run their init() functions, which extend res.partner.
	_ "github.com/buya-v/godo/modules/crm/models"
)

func TestCrmExtendsResPartner(t *testing.T) {
	reg := registry.GetRegistry()

	partner, ok := reg.Get("res.partner")
	if !ok {
		t.Fatal("res.partner is not registered")
	}

	if _, ok := partner.Fields()["opportunity_count"]; !ok {
		t.Fatal("expected crm module to extend res.partner with opportunity_count")
	}

	// The base fields must remain intact after the extension.
	for _, name := range []string{"name", "email", "phone", "is_company", "company_id"} {
		if _, ok := partner.Fields()[name]; !ok {
			t.Fatalf("expected base field %q to survive the extension", name)
		}
	}
}

func TestCrmResPartnerExtensionSurvivesRebuild(t *testing.T) {
	reg := registry.GetRegistry()
	snapshot := reg.Snapshot()

	rebuilt := registry.NewRegistry()
	if err := rebuilt.Rebuild(snapshot); err != nil {
		t.Fatalf("rebuild from snapshot failed: %v", err)
	}

	partner, ok := rebuilt.Get("res.partner")
	if !ok {
		t.Fatal("res.partner is missing after rebuild")
	}
	if _, ok := partner.Fields()["opportunity_count"]; !ok {
		t.Fatal("expected the extended field opportunity_count to survive rebuild")
	}
}
