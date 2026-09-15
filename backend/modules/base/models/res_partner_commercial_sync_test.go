package models

import (
	"context"
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

func TestResPartnerRefID(t *testing.T) {
	cases := []struct {
		raw  interface{}
		want int64
		ok   bool
	}{
		{int(7), 7, true},
		{int32(7), 7, true},
		{int64(7), 7, true},
		{float64(7), 7, true},
		{float32(7), 7, true},
		{"7", 0, false},
		{nil, 0, false},
		{false, 0, false},
	}
	for _, c := range cases {
		got, ok := resPartnerRefID(c.raw)
		if got != c.want || ok != c.ok {
			t.Errorf("resPartnerRefID(%#v) = (%d, %v), want (%d, %v)", c.raw, got, ok, c.want, c.ok)
		}
	}
}

// TestResPartnerCommercialSyncIntegration drives the two hooks against real
// PostgreSQL: a contact created under a company inherits vat/company_registry,
// a write on the company propagates, and re-parenting copies both fields from
// the new commercial partner.
func TestResPartnerCommercialSyncIntegration(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()
	reg := registry.GetRegistry()

	insert := func(name string, isCompany bool, vat, companyRegistry string, parent interface{}) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, `
INSERT INTO res_partner (name, is_company, vat, company_registry, parent_id)
VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			name, isCompany, vat, companyRegistry, parent).Scan(&id); err != nil {
			t.Fatalf("insert res_partner %s: %v", name, err)
		}
		return id
	}
	read := func(id int64) (string, string) {
		t.Helper()
		var vat, companyRegistry string
		if err := pool.QueryRow(ctx,
			`SELECT COALESCE(vat, ''), COALESCE(company_registry, '') FROM res_partner WHERE id = $1`,
			id).Scan(&vat, &companyRegistry); err != nil {
			t.Fatalf("read res_partner %d: %v", id, err)
		}
		return vat, companyRegistry
	}

	companyA := insert("ZQ7CS-A", true, "ZQ7A-VAT", "ZQ7A-REG", nil)
	companyB := insert("ZQ7CS-B", true, "ZQ7B-VAT", "ZQ7B-REG", nil)
	var child int64
	defer func() {
		for _, id := range []int64{child, companyA, companyB} {
			if id != 0 {
				_, _ = pool.Exec(ctx, `DELETE FROM res_partner WHERE id = $1`, id)
			}
		}
	}()

	// Create-time defaults: the contact picks up its parent company's values.
	values := map[string]interface{}{"name": "ZQ7CS-C", "parent_id": companyA}
	if err := resPartnerCreateCommercialDefaults(ctx, pool, reg, values); err != nil {
		t.Fatalf("resPartnerCreateCommercialDefaults: %v", err)
	}
	if values["vat"] != "ZQ7A-VAT" || values["company_registry"] != "ZQ7A-REG" {
		t.Fatalf("create defaults copied vat=%v company_registry=%v, want the company values",
			values["vat"], values["company_registry"])
	}
	// A company is its own commercial partner: the hook must not touch it.
	companyValues := map[string]interface{}{"name": "ZQ7CS-D", "is_company": true, "parent_id": companyA}
	if err := resPartnerCreateCommercialDefaults(ctx, pool, reg, companyValues); err != nil {
		t.Fatalf("resPartnerCreateCommercialDefaults (company): %v", err)
	}
	if _, ok := companyValues["vat"]; ok {
		t.Errorf("create defaults touched a company's own vat: %v", companyValues["vat"])
	}

	// A company with neither commercial field set: its new contact gets them
	// unset (nil, stored as NULL) rather than an empty string, as the
	// reference reads them back as False.
	var companyNull int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO res_partner (name, is_company) VALUES ('ZQ7CS-N', true) RETURNING id`).Scan(&companyNull); err != nil {
		t.Fatalf("insert company without commercial fields: %v", err)
	}
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM res_partner WHERE id = $1`, companyNull) }()
	nullValues := map[string]interface{}{"name": "ZQ7CS-NC", "parent_id": companyNull}
	if err := resPartnerCreateCommercialDefaults(ctx, pool, reg, nullValues); err != nil {
		t.Fatalf("resPartnerCreateCommercialDefaults (unset company fields): %v", err)
	}
	for _, field := range []string{"vat", "company_registry"} {
		if value, ok := nullValues[field]; !ok || value != nil {
			t.Errorf("create defaults for a company without %s set %s=%#v (present=%v), want nil", field, field, value, ok)
		}
	}

	child = insert("ZQ7CS-C", false, values["vat"].(string), values["company_registry"].(string), companyA)

	if vat, registry := read(child); vat != "ZQ7A-VAT" || registry != "ZQ7A-REG" {
		t.Fatalf("child after create = (%q, %q), want company A values", vat, registry)
	}

	// Writing vat on the company propagates to the child; the untouched
	// company_registry keeps the company's older value. The row update happens
	// before the post-write hook, exactly as operations.Write orders it.
	if _, err := pool.Exec(ctx, `UPDATE res_partner SET vat = $1 WHERE id = $2`, "ZQ7A-VAT2", companyA); err != nil {
		t.Fatalf("write company vat: %v", err)
	}
	if err := resPartnerSyncCommercialOnWrite(ctx, pool, reg, "res.partner", []int64{companyA},
		map[string]interface{}{"vat": "ZQ7A-VAT2"}); err != nil {
		t.Fatalf("resPartnerSyncCommercialOnWrite (vat): %v", err)
	}
	if vat, registry := read(child); vat != "ZQ7A-VAT2" || registry != "ZQ7A-REG" {
		t.Fatalf("child after company vat write = (%q, %q), want (ZQ7A-VAT2, ZQ7A-REG)", vat, registry)
	}

	// Re-parenting copies both fields from the new commercial partner.
	if _, err := pool.Exec(ctx, `UPDATE res_partner SET parent_id = $1 WHERE id = $2`, companyB, child); err != nil {
		t.Fatalf("re-parent child: %v", err)
	}
	if err := resPartnerSyncCommercialOnWrite(ctx, pool, reg, "res.partner", []int64{child},
		map[string]interface{}{"parent_id": companyB}); err != nil {
		t.Fatalf("resPartnerSyncCommercialOnWrite (parent_id): %v", err)
	}
	if vat, registry := read(child); vat != "ZQ7B-VAT" || registry != "ZQ7B-REG" {
		t.Fatalf("child after re-parent = (%q, %q), want company B values", vat, registry)
	}
}
