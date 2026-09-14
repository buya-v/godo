package compatdiff

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// Differential coverage for ORM-007's remaining res.partner._get_complete_name
// leg: naming a nameless contact of a displayed address type after that type.
// The pinned reference's res.partner carries two fields godo did not model, so
// the leg could not fire at all:
//
//	type         selection 'Address Type' -- contact / invoice / delivery /
//	             other -- default 'contact', stored
//	company_name char 'Company Name', stored
//
// Odoo 18's _compute_complete_name builds complete_name as
//
//	complete_name = name (no company_name and no parent_id)
//	              = "<commercial_company_name or parent name>, <name>" otherwise
//	name = type's label when empty and type in invoice/delivery/other
//
// and strips the result. This test creates one company, four children -- a
// nameless invoice child, a nameless delivery child, a nameless contact child
// and a named 'other' child -- plus a standalone partner whose company_name
// alone satisfies the prefix guard, then compares each record's display_name
// and complete_name across the two systems. Every record carries a ZQ7 prefix
// and is removed from both sides at the end, children before their company.
func TestPartnerCompleteNameDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping partner complete-name differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Skipf("Odoo reference database %q is not reachable or admin login failed: %v", refDB, err)
	}

	// The leg only means something where the reference declares the two fields
	// the compute reads; an older database would make the comparison vacuous.
	var refFields map[string]interface{}
	if err := h.odoo.ExecuteKW(ctx, "res.partner", "fields_get",
		[]interface{}{[]interface{}{"type", "company_name"}}, nil, &refFields); err != nil {
		t.Skipf("Odoo reference database %q has no res.partner model (%v)", refDB, err)
	}
	for _, field := range []string{"type", "company_name"} {
		if _, ok := refFields[field]; !ok {
			t.Skipf("Odoo reference database %q does not declare res.partner.%s; "+
				"this differential needs an Odoo 18 database", refDB, field)
		}
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	const prefix = "ZQ7ORM7"
	companyName := prefix + "-Company-" + suffix
	otherName := prefix + "-Dock-" + suffix
	companyNameOnly := prefix + "-Ltd-" + suffix // company_name with no parent

	var gCompany, gInvoice, gDelivery, gContact, gOther, gCompanyName int64
	var oCompany, oInvoice, oDelivery, oContact, oOther, oCompanyName int64
	t.Cleanup(func() {
		// The test context is canceled by the time cleanups run, so use a fresh
		// one to actually remove the records. Children before their company.
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		for _, record := range []struct {
			model string
			id    int64
		}{
			{"res.partner", gInvoice}, {"res.partner", gDelivery},
			{"res.partner", gContact}, {"res.partner", gOther},
			{"res.partner", gCompany}, {"res.partner", gCompanyName},
		} {
			if record.id != 0 {
				h.godoDeleteModel(t, record.model, record.id)
			}
		}
		for _, record := range []struct {
			model string
			id    int64
		}{
			{"res.partner", oInvoice}, {"res.partner", oDelivery},
			{"res.partner", oContact}, {"res.partner", oOther},
			{"res.partner", oCompany}, {"res.partner", oCompanyName},
		} {
			if record.id != 0 {
				h.odooUnlinkModel(t, record.model, record.id)
			}
		}
	})

	// The same fixture on both systems. Nameless children are created with an
	// explicit empty name so the reference's label substitution is the only
	// thing that can fill it.
	gCompany = cfCreate(t, h, "godo", "res.partner", map[string]interface{}{"name": companyName, "is_company": true})
	oCompany = cfCreate(t, h, "odoo", "res.partner", map[string]interface{}{"name": companyName, "is_company": true})
	gInvoice = cfCreate(t, h, "godo", "res.partner", map[string]interface{}{"name": "", "type": "invoice", "parent_id": gCompany})
	oInvoice = cfCreate(t, h, "odoo", "res.partner", map[string]interface{}{"name": "", "type": "invoice", "parent_id": oCompany})
	gDelivery = cfCreate(t, h, "godo", "res.partner", map[string]interface{}{"name": "", "type": "delivery", "parent_id": gCompany})
	oDelivery = cfCreate(t, h, "odoo", "res.partner", map[string]interface{}{"name": "", "type": "delivery", "parent_id": oCompany})
	gContact = cfCreate(t, h, "godo", "res.partner", map[string]interface{}{"name": "", "type": "contact", "parent_id": gCompany})
	oContact = cfCreate(t, h, "odoo", "res.partner", map[string]interface{}{"name": "", "type": "contact", "parent_id": oCompany})
	gOther = cfCreate(t, h, "godo", "res.partner", map[string]interface{}{"name": otherName, "type": "other", "parent_id": gCompany})
	oOther = cfCreate(t, h, "odoo", "res.partner", map[string]interface{}{"name": otherName, "type": "other", "parent_id": oCompany})
	gCompanyName = cfCreate(t, h, "godo", "res.partner", map[string]interface{}{"name": "", "company_name": companyNameOnly})
	oCompanyName = cfCreate(t, h, "odoo", "res.partner", map[string]interface{}{"name": "", "company_name": companyNameOnly})

	cases := []struct {
		scenario string
		want     string
		godoID   int64
		odooID   int64
	}{
		{"company keeps its own name", companyName, gCompany, oCompany},
		{"nameless invoice child takes the type label", companyName + ", Invoice Address", gInvoice, oInvoice},
		{"nameless delivery child takes the type label", companyName + ", Delivery Address", gDelivery, oDelivery},
		{"nameless contact child has no label to take", companyName + ",", gContact, oContact},
		{"named other child keeps its name under the prefix", companyName + ", " + otherName, gOther, oOther},
		{"company_name alone supplies the prefix", companyNameOnly + ",", gCompanyName, oCompanyName},
	}
	for _, c := range cases {
		var godoValue, odooValue string
		for _, side := range []string{"godo", "odoo"} {
			id := c.godoID
			if side == "odoo" {
				id = c.odooID
			}
			row := cfRead(t, h, side, "res.partner", id, []string{"display_name", "complete_name"})
			display := cfString(row["display_name"])
			complete := cfString(row["complete_name"])
			if side == "godo" {
				godoValue = display
			} else {
				odooValue = display
			}
			if display != c.want {
				t.Errorf("%s: [%s] display_name = %q, want %q", c.scenario, side, display, c.want)
			}
			if complete != c.want {
				t.Errorf("%s: [%s] complete_name = %q, want %q", c.scenario, side, complete, c.want)
			}
		}
		if godoValue != odooValue {
			t.Errorf("%s: display_name diverges: godo %q != reference %q", c.scenario, godoValue, odooValue)
		}
	}

	// The stored complete_name must follow a later dependency write too, not
	// only the create-time compute: flipping the contact child's type to
	// 'invoice' turns the empty name into the label on both sides.
	cfWrite(t, h, "godo", "res.partner", gContact, map[string]interface{}{"type": "invoice"})
	cfWrite(t, h, "odoo", "res.partner", oContact, map[string]interface{}{"type": "invoice"})
	wantFlipped := companyName + ", Invoice Address"
	gFlip := cfString(cfRead(t, h, "godo", "res.partner", gContact, []string{"complete_name"})["complete_name"])
	oFlip := cfString(cfRead(t, h, "odoo", "res.partner", oContact, []string{"complete_name"})["complete_name"])
	if gFlip != wantFlipped {
		t.Errorf("complete_name after type write: godo = %q, want %q", gFlip, wantFlipped)
	}
	if oFlip != wantFlipped {
		t.Errorf("complete_name after type write: reference = %q, want %q", oFlip, wantFlipped)
	}
}

// cfCreate creates one record over execute_kw and returns its id.
func cfCreate(t *testing.T, h *diffHarness, side, model string, values map[string]interface{}) int64 {
	t.Helper()
	id := int64(cfFloat(cfExec(t, h, side, model, "create", []interface{}{values}, nil)))
	if id == 0 {
		t.Fatalf("[%s] %s create %v returned no id", side, model, values)
	}
	return id
}
