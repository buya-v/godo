package compatdiff

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// TestDifferentialLeadToQuotation drives APP-CRM-001's scenario on the pinned
// reference (godo_ref_apps, which has crm and sale_crm) and on godo: a lead is
// converted to an opportunity with crm.lead.convert_opportunity, given a
// customer, and turned into a quotation through sale_crm's
// action_new_quotation, whose context defaults the new sale.order applies.
// Ids differ between the systems, so each step compares shapes and names.
func TestDifferentialLeadToQuotation(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")
	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s: %v", refURL, err)
	}
	// t.Cleanup, not defer: the fixtures are removed in t.Cleanup, which runs
	// after this function returns, and a deferred cancel would already have
	// cancelled the context every cleanup call uses.
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Skipf("reference database %q is not reachable: %v", refDB, err)
	}

	prefix := fmt.Sprintf("%s-CRM-%d", seedPrefix, time.Now().UnixNano())
	type side struct {
		name string
		call func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass, error)
	}
	sides := []side{{"godo", h.godoExecuteKW}, {"reference", h.odooExecuteKW}}
	must := func(t *testing.T, s side, model, method string, args []interface{}, kwargs map[string]interface{}) interface{} {
		t.Helper()
		result, class, err := s.call(t, model, method, args, kwargs)
		if err != nil || class != nil {
			t.Fatalf("%s %s.%s: %v %+v", s.name, model, method, err, class)
		}
		return result
	}

	type outcome struct {
		convertedType       interface{}
		partnerAfterConvert bool
		stageSet            bool
		actionShape         []interface{}
		defaultPartnerIsCus bool
		quotationPartner    interface{}
		quotationState      interface{}
		quotationOrigin     string
		quotationIsLead     bool
	}
	outcomes := map[string]outcome{}

	for _, s := range sides {
		s := s
		partner := firstID(must(t, s, "res.partner", "create", []interface{}{map[string]interface{}{"name": prefix + " Customer"}}, nil))
		lead := firstID(must(t, s, "crm.lead", "create", []interface{}{map[string]interface{}{
			"name": prefix + " Lead", "type": "lead", "contact_name": "Jane Roe", "email_from": "jane@zq7crm.example",
		}}, nil))
		var quotation int64
		t.Cleanup(func() {
			if quotation != 0 {
				_, _, _ = s.call(t, "sale.order", "unlink", []interface{}{[]interface{}{quotation}}, nil)
			}
			_, _, _ = s.call(t, "crm.lead", "unlink", []interface{}{[]interface{}{lead}}, nil)
			_, _, _ = s.call(t, "res.partner", "unlink", []interface{}{[]interface{}{partner}}, nil)
		})

		// The reference's convert_opportunity takes the customer as a record,
		// which RPC can only pass as False: the lead becomes an opportunity with
		// no customer and gets its team's first stage.
		if must(t, s, "crm.lead", "convert_opportunity", []interface{}{[]interface{}{lead}, false}, nil) != true {
			t.Fatalf("%s convert_opportunity did not return true", s.name)
		}
		converted := firstRecord(t, s.name+" crm.lead", must(t, s, "crm.lead", "read", []interface{}{[]interface{}{lead}}, map[string]interface{}{"fields": []interface{}{"type", "partner_id", "stage_id"}}))

		must(t, s, "crm.lead", "write", []interface{}{[]interface{}{lead}, map[string]interface{}{"partner_id": partner}}, nil)
		action, _ := must(t, s, "crm.lead", "action_new_quotation", []interface{}{[]interface{}{lead}}, nil).(map[string]interface{})
		actionContext, _ := action["context"].(map[string]interface{})

		// Open the quotation the way the client does: create with the action's
		// context, whose default_* values the new order applies.
		quotation = firstID(must(t, s, "sale.order", "create", []interface{}{map[string]interface{}{}}, map[string]interface{}{"context": actionContext}))
		order := firstRecord(t, s.name+" sale.order", must(t, s, "sale.order", "read", []interface{}{[]interface{}{quotation}}, map[string]interface{}{"fields": []interface{}{"partner_id", "state", "origin", "opportunity_id"}}))
		orderPartner := m2oIDOrZero(order["partner_id"])
		orderOrigin, _ := order["origin"].(string)
		partnerName := ""
		if orderPartner != 0 {
			named := firstRecord(t, s.name+" res.partner", must(t, s, "res.partner", "read", []interface{}{[]interface{}{orderPartner}}, map[string]interface{}{"fields": []interface{}{"name"}}))
			partnerName, _ = named["name"].(string)
		}

		outcomes[s.name] = outcome{
			convertedType:       converted["type"],
			partnerAfterConvert: m2oIDOrZero(converted["partner_id"]) != 0,
			stageSet:            m2oIDOrZero(converted["stage_id"]) != 0,
			actionShape:         []interface{}{action["type"], action["res_model"], action["view_mode"], action["target"]},
			defaultPartnerIsCus: m2oIDOrZero(actionContext["default_partner_id"]) == partner,
			quotationPartner:    partnerName,
			quotationState:      order["state"],
			// The quotation must record where it came from: its origin is the
			// opportunity's name and its opportunity_id points at that lead.
			quotationOrigin: orderOrigin,
			quotationIsLead: m2oIDOrZero(order["opportunity_id"]) == lead,
		}
	}

	godo, ref := outcomes["godo"], outcomes["reference"]
	compare := func(scenario string, g, r interface{}) {
		t.Helper()
		h.compareRecordResult(t, scenario, g, r)
	}
	compare("crm-convert-type", godo.convertedType, ref.convertedType)
	compare("crm-convert-clears-customer", godo.partnerAfterConvert, ref.partnerAfterConvert)
	compare("crm-convert-assigns-stage", godo.stageSet, ref.stageSet)
	compare("crm-quotation-action-shape", godo.actionShape, ref.actionShape)
	compare("crm-quotation-default-partner", godo.defaultPartnerIsCus, ref.defaultPartnerIsCus)
	compare("crm-quotation-carries-partner", godo.quotationPartner, ref.quotationPartner)
	compare("crm-quotation-state", godo.quotationState, ref.quotationState)
	compare("crm-quotation-origin", godo.quotationOrigin, ref.quotationOrigin)
	compare("crm-quotation-links-opportunity", godo.quotationIsLead, ref.quotationIsLead)
}

// m2oIDOrZero reads a many2one value in either wire form -- godo's bare id or
// the reference's [id, name] pair -- and returns 0 when empty.
func m2oIDOrZero(value interface{}) int64 {
	switch typed := value.(type) {
	case []interface{}:
		if len(typed) > 0 {
			return asInt64(typed[0])
		}
	case nil, bool:
		return 0
	default:
		return asInt64(typed)
	}
	return 0
}
