package compatdiff

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"
)

// TestDifferentialCRMConversion is APP-CRM-001b's differential between the
// pinned Odoo reference (godo_ref_apps, crm + sale_crm) and godo for the
// lead-to-opportunity conversion and the quotation action that opens from it.
// It measures each side step by step: the lead before and after
// crm.lead.convert_opportunity (type, customer, stage, probability,
// date_conversion) and sale_crm's crm.lead.action_new_quotation window action
// (res_model, view_mode, target and its default_* keys), then opens the
// quotation the way the client does and compares where it came from.
//
// A reference context key whose sale.order field godo does not model is
// recorded as a gap, not invented: the test asserts the pinned reference still
// carries it and godo still does not.
func TestDifferentialCRMConversion(t *testing.T) {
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
	login, err := h.godo.Login(ctx, "admin", "admin")
	if err != nil {
		t.Skipf("godo backend is not reachable at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Skipf("reference database %q is not reachable: %v", refDB, err)
	}

	prefix := fmt.Sprintf("%s-CRMConversion-%d", seedPrefix, time.Now().UnixNano())
	type side struct {
		name string
		// userID is the authenticated user on this side; the lead carries it so
		// the action's default_user_id can be compared without depending on
		// godo's crm.lead.user_id lacking the reference's create-time default.
		userID int64
		call   func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass, error)
	}
	sides := []side{
		{"godo", login.UserID, h.godoExecuteKW},
		{"reference", h.odoo.UID, h.odooExecuteKW},
	}
	must := func(t *testing.T, s side, model, method string, args []interface{}, kwargs map[string]interface{}) interface{} {
		t.Helper()
		result, class, err := s.call(t, model, method, args, kwargs)
		if err != nil || class != nil {
			t.Fatalf("%s %s.%s: %v %+v", s.name, model, method, err, class)
		}
		return result
	}
	str := func(value interface{}) string {
		text, _ := value.(string)
		return text
	}

	type outcome struct {
		probabilityBefore   interface{}
		probabilityAfter    interface{}
		convertedType       interface{}
		partnerAfterConvert bool
		stageName           string
		dateConversion      string
		hasDateConversion   bool
		actionResModel      interface{}
		actionViewMode      interface{}
		actionTarget        interface{}
		defaultPartner      bool
		defaultCompany      bool
		defaultOpportunity  bool
		defaultOrigin       string
		defaultUser         bool
		orderPartner        string
		orderState          interface{}
		orderOrigin         string
		orderOpportunity    bool
		contextKeys         map[string]bool
	}
	outcomes := map[string]outcome{}

	for _, s := range sides {
		s := s
		partner := firstID(must(t, s, "res.partner", "create", []interface{}{map[string]interface{}{"name": prefix + " Customer"}}, nil))
		lead := firstID(must(t, s, "crm.lead", "create", []interface{}{map[string]interface{}{
			"name": prefix + " Lead", "type": "lead", "contact_name": "Jane Roe",
			"email_from": "jane@zq7crm.example", "user_id": s.userID,
		}}, nil))
		var quotation int64
		t.Cleanup(func() {
			if quotation != 0 {
				_, _, _ = s.call(t, "sale.order", "unlink", []interface{}{[]interface{}{quotation}}, nil)
			}
			_, _, _ = s.call(t, "crm.lead", "unlink", []interface{}{[]interface{}{lead}}, nil)
			_, _, _ = s.call(t, "res.partner", "unlink", []interface{}{[]interface{}{partner}}, nil)
		})

		commonFields := []interface{}{"type", "partner_id", "stage_id", "probability"}
		leadFields := map[string]interface{}{"fields": commonFields}
		before := firstRecord(t, s.name+" crm.lead before", must(t, s, "crm.lead", "read", []interface{}{[]interface{}{lead}}, leadFields))

		// The reference's convert_opportunity(partner, ...) takes the customer
		// as a res.partner record ("param customer : res.partner record"), and
		// JSON-RPC cannot marshal a recordset, so its partner argument is only
		// passable as False. Passing False converts the lead with no customer
		// and keeps (or, for godo, gains) its team's first stage.
		if must(t, s, "crm.lead", "convert_opportunity", []interface{}{[]interface{}{lead}, false}, nil) != true {
			t.Fatalf("%s convert_opportunity did not return true", s.name)
		}
		after := firstRecord(t, s.name+" crm.lead after", must(t, s, "crm.lead", "read", []interface{}{[]interface{}{lead}}, leadFields))

		// The record argument has no RPC equivalent, so the "customer linked by
		// the conversion itself" step cannot be compared: over RPC the
		// reference raises AttributeError ("int object has no attribute 'id'")
		// when handed the id, while godo takes the id. Measure both and record
		// the divergence rather than pretend the surfaces agree.
		probeLead := firstID(must(t, s, "crm.lead", "create", []interface{}{map[string]interface{}{
			"name": prefix + " Partner-argument lead", "type": "lead",
		}}, nil))
		t.Cleanup(func() {
			_, _, _ = s.call(t, "crm.lead", "unlink", []interface{}{[]interface{}{probeLead}}, nil)
		})
		probeResult, probeClass, _ := s.call(t, "crm.lead", "convert_opportunity", []interface{}{[]interface{}{probeLead}, partner}, nil)
		if s.name == "godo" {
			if probeClass != nil {
				t.Fatalf("godo convert_opportunity with an explicit partner id: %+v", probeClass)
			}
			linked := firstRecord(t, "godo crm.lead explicit partner", must(t, s, "crm.lead", "read", []interface{}{[]interface{}{probeLead}}, map[string]interface{}{"fields": []interface{}{"partner_id"}}))
			if m2oIDOrZero(linked["partner_id"]) != partner {
				t.Errorf("godo convert_opportunity did not link the explicit partner %d: %v", partner, linked["partner_id"])
			}
			if probeResult != true {
				t.Errorf("godo convert_opportunity with an explicit partner id returned %v", probeResult)
			}
		} else if probeClass == nil {
			t.Logf("recorded divergence: the reference's convert_opportunity accepted an int partner over RPC and linked it; godo also takes the id, so the surfaces now agree")
		} else {
			t.Logf("recorded divergence: the reference's convert_opportunity takes a res.partner record and rejects an int partner id over RPC (%s); godo takes the id and links it", probeClass.Message)
		}

		stageName := ""
		if stageID := m2oIDOrZero(after["stage_id"]); stageID != 0 {
			stage := firstRecord(t, s.name+" crm.stage", must(t, s, "crm.stage", "read", []interface{}{[]interface{}{stageID}}, map[string]interface{}{"fields": []interface{}{"name"}}))
			stageName = str(stage["name"])
		}

		// date_conversion is read where the model has it: the reference stamps
		// it on conversion, godo has no such field.
		hasDateConversion := false
		if fields, ok := must(t, s, "crm.lead", "fields_get", []interface{}{[]interface{}{"date_conversion"}}, nil).(map[string]interface{}); ok {
			_, hasDateConversion = fields["date_conversion"]
		}
		dateConversion := ""
		if hasDateConversion {
			converted := firstRecord(t, s.name+" crm.lead date_conversion", must(t, s, "crm.lead", "read", []interface{}{[]interface{}{lead}}, map[string]interface{}{"fields": []interface{}{"date_conversion"}}))
			dateConversion = str(converted["date_conversion"])
		}

		must(t, s, "crm.lead", "write", []interface{}{[]interface{}{lead}, map[string]interface{}{"partner_id": partner}}, nil)
		action, ok := must(t, s, "crm.lead", "action_new_quotation", []interface{}{[]interface{}{lead}}, nil).(map[string]interface{})
		if !ok {
			t.Fatalf("%s action_new_quotation did not return an action", s.name)
		}
		actionContext, _ := action["context"].(map[string]interface{})
		contextKeys := map[string]bool{}
		for key := range actionContext {
			contextKeys[key] = true
		}

		// Open the quotation the way the client does: create with the action's
		// context, whose default_* values the new order applies.
		quotation = firstID(must(t, s, "sale.order", "create", []interface{}{map[string]interface{}{}}, map[string]interface{}{"context": actionContext}))
		order := firstRecord(t, s.name+" sale.order", must(t, s, "sale.order", "read", []interface{}{[]interface{}{quotation}}, map[string]interface{}{"fields": []interface{}{"partner_id", "user_id", "state", "origin", "opportunity_id"}}))
		orderPartner := m2oIDOrZero(order["partner_id"])
		orderPartnerName := ""
		if orderPartner != 0 {
			named := firstRecord(t, s.name+" res.partner", must(t, s, "res.partner", "read", []interface{}{[]interface{}{orderPartner}}, map[string]interface{}{"fields": []interface{}{"name"}}))
			orderPartnerName = str(named["name"])
		}

		outcomes[s.name] = outcome{
			probabilityBefore:   before["probability"],
			probabilityAfter:    after["probability"],
			convertedType:       after["type"],
			partnerAfterConvert: m2oIDOrZero(after["partner_id"]) != 0,
			stageName:           stageName,
			dateConversion:      dateConversion,
			hasDateConversion:   hasDateConversion,
			actionResModel:      action["res_model"],
			actionViewMode:      action["view_mode"],
			actionTarget:        action["target"],
			defaultPartner:      m2oIDOrZero(actionContext["default_partner_id"]) == partner,
			defaultCompany:      m2oIDOrZero(actionContext["default_company_id"]) != 0,
			defaultOpportunity:  m2oIDOrZero(actionContext["default_opportunity_id"]) == lead,
			defaultOrigin:       str(actionContext["default_origin"]),
			defaultUser:         asInt64(actionContext["default_user_id"]) == s.userID,
			orderPartner:        orderPartnerName,
			orderState:          order["state"],
			orderOrigin:         str(order["origin"]),
			orderOpportunity:    m2oIDOrZero(order["opportunity_id"]) == lead,
			contextKeys:         contextKeys,
		}
	}

	godo, ref := outcomes["godo"], outcomes["reference"]
	compare := func(scenario string, g, r interface{}) {
		t.Helper()
		h.compareRecordResult(t, scenario, g, r)
	}
	compare("crm-convert-type", godo.convertedType, ref.convertedType)
	compare("crm-convert-clears-customer", godo.partnerAfterConvert, ref.partnerAfterConvert)
	compare("crm-convert-stage", godo.stageName, ref.stageName)
	// probability is recorded, not asserted for equality. The reference computes
	// crm.lead.probability from its predictive lead scoring (the pinned database
	// carries ir.config_parameter crm.pls_start_date and crm.pls_fields), so a
	// fresh lead reads a scored value that drifts with that database's own
	// history -- 1.92 when this was measured in review -- while godo declares
	// probability as a plain stored float with no scoring model and reads 0.
	// Asserting equality would compare a value godo does not model, and would
	// fail or pass depending on how many leads the reference happens to hold.
	// What is comparable is that conversion leaves the field alone on both
	// sides, so that is what this asserts.
	compare("crm-convert-probability-unchanged-by-conversion",
		godo.probabilityBefore == godo.probabilityAfter,
		ref.probabilityBefore == ref.probabilityAfter)
	t.Logf("recorded gap: after conversion crm.lead.probability reads %v on the reference (predictive lead scoring) and %v on godo (no scoring model)",
		ref.probabilityAfter, godo.probabilityAfter)
	compare("crm-quotation-res-model", godo.actionResModel, ref.actionResModel)
	compare("crm-quotation-view-mode", godo.actionViewMode, ref.actionViewMode)
	compare("crm-quotation-target", godo.actionTarget, ref.actionTarget)
	compare("crm-quotation-default-partner", godo.defaultPartner, ref.defaultPartner)
	compare("crm-quotation-default-company", godo.defaultCompany, ref.defaultCompany)
	compare("crm-quotation-default-opportunity", godo.defaultOpportunity, ref.defaultOpportunity)
	compare("crm-quotation-default-origin", godo.defaultOrigin, ref.defaultOrigin)
	compare("crm-quotation-default-user", godo.defaultUser, ref.defaultUser)
	compare("crm-quotation-order-partner", godo.orderPartner, ref.orderPartner)
	compare("crm-quotation-order-state", godo.orderState, ref.orderState)
	compare("crm-quotation-order-origin", godo.orderOrigin, ref.orderOrigin)
	compare("crm-quotation-order-links-opportunity", godo.orderOpportunity, ref.orderOpportunity)

	// date_conversion is the one conversion step the comparison can only
	// record: the reference's crm.lead stamps it, godo's has no such field.
	if ref.hasDateConversion && !godo.hasDateConversion {
		if ref.dateConversion == "" {
			t.Errorf("the pinned reference did not stamp crm.lead.date_conversion on conversion")
		}
		t.Logf("recorded gap: the reference stamps crm.lead.date_conversion on conversion; godo has no date_conversion field, so it cannot stamp one")
	} else if godo.hasDateConversion {
		compare("crm-convert-date-conversion", godo.dateConversion, ref.dateConversion)
	}

	// Every remaining reference default_*/search_default_* context key names a
	// sale.order field godo does not model, so it is recorded rather than
	// invented. The expected set is pinned: if the reference stops carrying one
	// or godo starts inventing it, this must be revisited.
	comparedKeys := map[string]bool{
		"default_partner_id": true, "default_company_id": true, "default_opportunity_id": true,
		"default_origin": true, "default_user_id": true,
	}
	var gaps []string
	for key := range ref.contextKeys {
		if !strings.HasPrefix(key, "default_") && !strings.HasPrefix(key, "search_default_") {
			continue
		}
		if !comparedKeys[key] {
			gaps = append(gaps, key)
		}
	}
	sort.Strings(gaps)
	expectedGaps := []string{
		"default_campaign_id", "default_medium_id", "default_source_id",
		"default_tag_ids", "default_team_id", "search_default_opportunity_id",
	}
	for _, key := range expectedGaps {
		found := false
		for _, gap := range gaps {
			if gap == key {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("the pinned reference no longer carries context key %q, so the recorded gap list is stale", key)
		}
		if godo.contextKeys[key] {
			t.Errorf("godo returns context key %q, which its sale.order does not model", key)
		}
	}
	t.Logf("recorded gaps (reference context keys with no matching sale.order field on godo; not invented): %v", gaps)
}
