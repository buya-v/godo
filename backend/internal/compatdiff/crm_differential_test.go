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

// m2oName reads the display name from a many2one value in either wire form
// and returns nil when the relation is empty.
func m2oName(value interface{}) interface{} {
	if pair, ok := value.([]interface{}); ok && len(pair) > 1 {
		return pair[1]
	}
	return nil
}

// TestDifferentialCRMLostReason pins APP-CRM-001c against the pinned reference:
// crm.lead must declare lost_reason_id as a many2one to crm.lost.reason with the
// reference's label and no plain lost_reason field, and a lead whose reason is
// set must read that reason back as [id, name]. The reference marks a lead lost
// through crm.lead.action_set_lost, which archives the lead and then writes the
// reason; godo has no such method, so this fixture performs the underlying write
// on both sides and records the missing wrapper as a gap rather than inventing
// it.
func TestDifferentialCRMLostReason(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")
	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s: %v", refURL, err)
	}
	// t.Cleanup, not defer: the fixtures are removed in t.Cleanup after this
	// function returns, so a deferred cancel would beat them to the context.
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

	prefix := fmt.Sprintf("%s-CRMLOST-%d", seedPrefix, time.Now().UnixNano())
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
	// declaration reads the field's label, type, relation and flags, and pins
	// the stale plain name by absence: the reference answers a fields_get for a
	// name it does not declare by omitting it, so asking for both is how the
	// old name is proved gone on either side.
	declaration := func(t *testing.T, s side) map[string]interface{} {
		t.Helper()
		fields, ok := must(t, s, "crm.lead", "fields_get",
			[]interface{}{[]interface{}{"lost_reason_id", "lost_reason"}},
			map[string]interface{}{"attributes": []interface{}{"string", "type", "relation", "required", "readonly"}}).(map[string]interface{})
		if !ok {
			t.Fatalf("%s crm.lead.fields_get did not return an object", s.name)
		}
		if _, stale := fields["lost_reason"]; stale {
			t.Fatalf("%s still declares the old plain field name lost_reason", s.name)
		}
		field, ok := fields["lost_reason_id"].(map[string]interface{})
		if !ok {
			t.Fatalf("%s does not declare crm.lead.lost_reason_id: %#v", s.name, fields)
		}
		return map[string]interface{}{
			"type": field["type"], "relation": field["relation"], "string": field["string"],
			"required": field["required"], "readonly": field["readonly"],
		}
	}
	reasonName := func(t *testing.T, side string, value interface{}) interface{} {
		t.Helper()
		pair, ok := value.([]interface{})
		if !ok || len(pair) != 2 {
			t.Fatalf("%s read lost_reason_id back as %#v, want a [id, name] pair", side, value)
		}
		return pair[1]
	}

	type outcome struct {
		declaration map[string]interface{}
		reason      interface{}
		active      interface{}
	}
	outcomes := map[string]outcome{}
	for _, s := range sides {
		s := s
		decl := declaration(t, s)
		reason := firstID(must(t, s, "crm.lost.reason", "create",
			[]interface{}{map[string]interface{}{"name": prefix + " Reason"}}, nil))
		lead := firstID(must(t, s, "crm.lead", "create",
			[]interface{}{map[string]interface{}{"name": prefix + " Lead", "type": "lead"}}, nil))
		t.Cleanup(func() {
			_, _, _ = s.call(t, "crm.lead", "unlink", []interface{}{[]interface{}{lead}}, nil)
			_, _, _ = s.call(t, "crm.lost.reason", "unlink", []interface{}{[]interface{}{reason}}, nil)
		})
		must(t, s, "crm.lead", "write", []interface{}{[]interface{}{lead},
			map[string]interface{}{"lost_reason_id": reason, "active": false}}, nil)
		lost := firstRecord(t, s.name+" crm.lead", must(t, s, "crm.lead", "read",
			[]interface{}{[]interface{}{lead}}, map[string]interface{}{"fields": []interface{}{"lost_reason_id", "active"}}))
		outcomes[s.name] = outcome{
			declaration: decl,
			reason:      reasonName(t, s.name, lost["lost_reason_id"]),
			active:      lost["active"],
		}
	}

	for _, name := range []string{"godo", "reference"} {
		if outcomes[name].reason != prefix+" Reason" {
			t.Errorf("%s lost lead read back reason %#v, want %q", name, outcomes[name].reason, prefix+" Reason")
		}
	}
	h.compareRecordResult(t, "crm-lost-reason-field-declaration", outcomes["godo"].declaration, outcomes["reference"].declaration)
	h.compareRecordResult(t, "crm-lost-lead-read-back",
		map[string]interface{}{"lost_reason": outcomes["godo"].reason, "active": outcomes["godo"].active},
		map[string]interface{}{"lost_reason": outcomes["reference"].reason, "active": outcomes["reference"].active})
	t.Logf("this fixture still pins the field declaration and stored read-back through a direct write; crm.lead.action_set_lost itself is exercised by TestDifferentialCRMLostReasonCounts")
}

// TestDifferentialCRMLostReasonCounts pins APP-CRM-001d against the pinned
// reference. It measures, on both systems: crm.lost.reason.leads_count's
// declaration (type and store), its value before and after a lead is pointed at
// the reason, and the lead's active/probability/lost_reason_id before and after
// crm.lead.action_set_lost. The lead's probability is written to 25 first so
// the reference's predictive lead scoring (recorded as a godo gap on
// APP-CRM-001b) cannot make the before-value drift; the method itself is
// expected to zero it.
func TestDifferentialCRMLostReasonCounts(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")
	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s: %v", refURL, err)
	}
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

	prefix := fmt.Sprintf("%s-CRMLOSTCOUNT-%d", seedPrefix, time.Now().UnixNano())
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
		declaration        map[string]interface{}
		countBefore        interface{}
		countAfter         interface{}
		activeBefore       interface{}
		activeAfter        interface{}
		probBefore         interface{}
		probAfter          interface{}
		reasonLinkedBefore bool
		reasonLinkedAfter  bool
		returnedNil        bool
	}
	outcomes := map[string]outcome{}
	for _, s := range sides {
		s := s
		fields, ok := must(t, s, "crm.lost.reason", "fields_get",
			[]interface{}{[]interface{}{"leads_count"}},
			map[string]interface{}{"attributes": []interface{}{"string", "type", "store", "readonly"}}).(map[string]interface{})
		if !ok {
			t.Fatalf("%s crm.lost.reason.fields_get did not return an object", s.name)
		}
		field, ok := fields["leads_count"].(map[string]interface{})
		if !ok {
			t.Fatalf("%s does not declare crm.lost.reason.leads_count: %#v", s.name, fields)
		}
		declaration := map[string]interface{}{"type": field["type"], "store": field["store"]}

		reason := firstID(must(t, s, "crm.lost.reason", "create",
			[]interface{}{map[string]interface{}{"name": prefix + " Reason"}}, nil))
		lead := firstID(must(t, s, "crm.lead", "create",
			[]interface{}{map[string]interface{}{"name": prefix + " Lead", "type": "lead"}}, nil))
		t.Cleanup(func() {
			_, _, _ = s.call(t, "crm.lead", "unlink", []interface{}{[]interface{}{lead}}, nil)
			_, _, _ = s.call(t, "crm.lost.reason", "unlink", []interface{}{[]interface{}{reason}}, nil)
		})
		// Pin a value the scoring model cannot move, so before/after is a
		// property of action_set_lost rather than of the reference's history.
		must(t, s, "crm.lead", "write", []interface{}{[]interface{}{lead},
			map[string]interface{}{"probability": 25}}, nil)

		readLead := func() map[string]interface{} {
			return firstRecord(t, s.name+" crm.lead", must(t, s, "crm.lead", "read",
				[]interface{}{[]interface{}{lead}}, map[string]interface{}{"fields": []interface{}{"active", "probability", "lost_reason_id"}}))
		}
		readCount := func() interface{} {
			return firstRecord(t, s.name+" crm.lost.reason", must(t, s, "crm.lost.reason", "read",
				[]interface{}{[]interface{}{reason}}, map[string]interface{}{"fields": []interface{}{"leads_count"}}))["leads_count"]
		}

		before := readLead()
		countBefore := readCount()
		result, class, err := s.call(t, "crm.lead", "action_set_lost",
			[]interface{}{[]interface{}{lead}}, map[string]interface{}{"lost_reason_id": reason})
		if err != nil || class != nil {
			t.Fatalf("%s crm.lead.action_set_lost: %v %+v", s.name, err, class)
		}
		after := readLead()
		outcomes[s.name] = outcome{
			declaration:        declaration,
			countBefore:        countBefore,
			countAfter:         readCount(),
			activeBefore:       before["active"],
			activeAfter:        after["active"],
			probBefore:         before["probability"],
			probAfter:          after["probability"],
			reasonLinkedBefore: m2oIDOrZero(before["lost_reason_id"]) == reason,
			reasonLinkedAfter:  m2oIDOrZero(after["lost_reason_id"]) == reason,
			returnedNil:        result == nil,
		}
	}

	godo, ref := outcomes["godo"], outcomes["reference"]
	compare := func(scenario string, g, r interface{}) {
		t.Helper()
		h.compareRecordResult(t, scenario, g, r)
	}
	compare("crm-lost-count-declaration", godo.declaration, ref.declaration)
	compare("crm-lost-count-before", godo.countBefore, ref.countBefore)
	compare("crm-lost-count-after", godo.countAfter, ref.countAfter)
	compare("crm-lost-active-before", godo.activeBefore, ref.activeBefore)
	compare("crm-lost-active-after", godo.activeAfter, ref.activeAfter)
	compare("crm-lost-probability-before", godo.probBefore, ref.probBefore)
	compare("crm-lost-probability-after", godo.probAfter, ref.probAfter)
	compare("crm-lost-reason-before", godo.reasonLinkedBefore, ref.reasonLinkedBefore)
	compare("crm-lost-reason-after", godo.reasonLinkedAfter, ref.reasonLinkedAfter)
	compare("crm-lost-returns-none", godo.returnedNil, ref.returnedNil)
	t.Logf("recorded gap: the reference's lead scoring and crm.lost.reason.action_lost_leads/wizard are not modelled")
}

// TestDifferentialCRMSetWon pins crm.lead.action_set_won against the pinned
// reference (godo_ref_apps, which has crm + sale_crm): an empty recordset
// returns True; a fresh lead moves to the won stage at probability 100 with
// active true and date_closed stamped; re-calling it on an already-won lead
// restamps date_closed; an archived lead is restored (active true, lost_reason
// cleared) and moved to the won stage; with a second won stage at a lower
// sequence the reference picks it, and with it at a higher sequence it falls
// back to the seeded won stage; a lead already in a won stage that moves to the
// next won stage keeps its date_closed. The reference's predictive lead scoring
// (recorded on APP-CRM-001b) makes a fresh lead's probability unusable as a
// before-value, so the comparison starts after the call. Every record is
// deleted in t.Cleanup, leads before the stage they reference.
func TestDifferentialCRMSetWon(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")
	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s: %v", refURL, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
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

	prefix := fmt.Sprintf("%s-CRMWON-%d", seedPrefix, time.Now().UnixNano())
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
		declaration         map[string]interface{}
		emptyReturnedTrue   bool
		wonStageName        interface{}
		probAfter           interface{}
		activeAfter         interface{}
		dateClosedStamped   bool
		alreadyWonRestamped bool
		archiveActiveBefore interface{}
		archiveActiveAfter  interface{}
		archiveReasonBefore bool
		archiveReasonAfter  bool
		archiveStageName    interface{}
		archiveDateStamped  bool
		lowSeqPicked        bool
		lowSeqPickedName    interface{}
		highSeqSeededName   interface{}
		betweenWonPicked    bool
		betweenWonNoRestamp bool
	}
	outcomes := map[string]outcome{}
	for _, s := range sides {
		s := s
		fields, ok := must(t, s, "crm.lead", "fields_get",
			[]interface{}{[]interface{}{"stage_id", "probability", "active", "date_closed"}},
			map[string]interface{}{"attributes": []interface{}{"string", "type", "store", "readonly"}}).(map[string]interface{})
		if !ok {
			t.Fatalf("%s crm.lead.fields_get did not return an object", s.name)
		}
		declaration := map[string]interface{}{}
		for _, name := range []string{"stage_id", "probability", "active", "date_closed"} {
			field, ok := fields[name].(map[string]interface{})
			if !ok {
				t.Fatalf("%s does not declare crm.lead.%s: %#v", s.name, name, fields)
			}
			declaration[name] = map[string]interface{}{
				"string": field["string"], "type": field["type"],
				"store": field["store"], "readonly": field["readonly"],
			}
		}

		var stage, reason int64
		var leads []int64
		t.Cleanup(func() {
			for _, id := range leads {
				_, _, _ = s.call(t, "crm.lead", "unlink", []interface{}{[]interface{}{id}}, nil)
			}
			if stage != 0 {
				_, _, _ = s.call(t, "crm.stage", "unlink", []interface{}{[]interface{}{stage}}, nil)
			}
			if reason != 0 {
				_, _, _ = s.call(t, "crm.lost.reason", "unlink", []interface{}{[]interface{}{reason}}, nil)
			}
		})

		readLead := func(id int64) map[string]interface{} {
			return firstRecord(t, s.name+" crm.lead", must(t, s, "crm.lead", "read",
				[]interface{}{[]interface{}{id}},
				map[string]interface{}{"fields": []interface{}{"stage_id", "probability", "active", "date_closed", "lost_reason_id"}}))
		}
		stageName := func(record map[string]interface{}) interface{} { return m2oName(record["stage_id"]) }
		dateClosedSet := func(record map[string]interface{}) bool {
			value := record["date_closed"]
			return value != nil && value != false && value != ""
		}

		empty := must(t, s, "crm.lead", "action_set_won", []interface{}{[]interface{}{}}, nil)

		lead := firstID(must(t, s, "crm.lead", "create",
			[]interface{}{map[string]interface{}{"name": prefix + " Lead", "type": "opportunity"}}, nil))
		leads = append(leads, lead)
		must(t, s, "crm.lead", "action_set_won", []interface{}{[]interface{}{lead}}, nil)
		after := readLead(lead)

		time.Sleep(1200 * time.Millisecond)
		beforeRestamp := readLead(lead)
		must(t, s, "crm.lead", "action_set_won", []interface{}{[]interface{}{lead}}, nil)
		afterRestamp := readLead(lead)

		reason = firstID(must(t, s, "crm.lost.reason", "create",
			[]interface{}{map[string]interface{}{"name": prefix + " Reason"}}, nil))
		archived := firstID(must(t, s, "crm.lead", "create",
			[]interface{}{map[string]interface{}{"name": prefix + " Archived", "type": "opportunity"}}, nil))
		leads = append(leads, archived)
		must(t, s, "crm.lead", "write", []interface{}{[]interface{}{archived},
			map[string]interface{}{"active": false, "lost_reason_id": reason}}, nil)
		archivedBefore := readLead(archived)
		must(t, s, "crm.lead", "action_set_won", []interface{}{[]interface{}{archived}}, nil)
		archivedAfter := readLead(archived)

		stage = firstID(must(t, s, "crm.stage", "create",
			[]interface{}{map[string]interface{}{"name": prefix + " WonLow", "is_won": true, "sequence": 20}}, nil))
		lowLead := firstID(must(t, s, "crm.lead", "create",
			[]interface{}{map[string]interface{}{"name": prefix + " LowLead", "type": "opportunity"}}, nil))
		leads = append(leads, lowLead)
		must(t, s, "crm.lead", "action_set_won", []interface{}{[]interface{}{lowLead}}, nil)
		lowAfter := readLead(lowLead)

		must(t, s, "crm.stage", "write", []interface{}{[]interface{}{stage},
			map[string]interface{}{"sequence": 90}}, nil)
		highLead := firstID(must(t, s, "crm.lead", "create",
			[]interface{}{map[string]interface{}{"name": prefix + " HighLead", "type": "opportunity"}}, nil))
		leads = append(leads, highLead)
		must(t, s, "crm.lead", "action_set_won", []interface{}{[]interface{}{highLead}}, nil)
		highAfter := readLead(highLead)

		time.Sleep(1200 * time.Millisecond)
		betweenBefore := readLead(highLead)
		must(t, s, "crm.lead", "action_set_won", []interface{}{[]interface{}{highLead}}, nil)
		betweenAfter := readLead(highLead)

		outcomes[s.name] = outcome{
			declaration:         declaration,
			emptyReturnedTrue:   empty == true,
			wonStageName:        stageName(after),
			probAfter:           after["probability"],
			activeAfter:         after["active"],
			dateClosedStamped:   dateClosedSet(after),
			alreadyWonRestamped: beforeRestamp["date_closed"] != afterRestamp["date_closed"],
			archiveActiveBefore: archivedBefore["active"],
			archiveActiveAfter:  archivedAfter["active"],
			archiveReasonBefore: m2oIDOrZero(archivedBefore["lost_reason_id"]) == reason,
			archiveReasonAfter:  m2oIDOrZero(archivedAfter["lost_reason_id"]) == reason,
			archiveStageName:    stageName(archivedAfter),
			archiveDateStamped:  dateClosedSet(archivedAfter),
			lowSeqPicked:        m2oIDOrZero(lowAfter["stage_id"]) == stage,
			lowSeqPickedName:    stageName(lowAfter),
			highSeqSeededName:   stageName(highAfter),
			betweenWonPicked:    m2oIDOrZero(betweenAfter["stage_id"]) == stage,
			betweenWonNoRestamp: betweenAfter["date_closed"] == betweenBefore["date_closed"],
		}
	}

	godo, ref := outcomes["godo"], outcomes["reference"]
	compare := func(scenario string, g, r interface{}) {
		t.Helper()
		h.compareRecordResult(t, scenario, g, r)
	}
	compare("crm-won-declaration", godo.declaration, ref.declaration)
	compare("crm-won-empty-returns-true", godo.emptyReturnedTrue, ref.emptyReturnedTrue)
	compare("crm-won-stage-name", godo.wonStageName, ref.wonStageName)
	compare("crm-won-probability-after", godo.probAfter, ref.probAfter)
	compare("crm-won-active-after", godo.activeAfter, ref.activeAfter)
	compare("crm-won-date-closed-stamped", godo.dateClosedStamped, ref.dateClosedStamped)
	compare("crm-won-already-won-restamped", godo.alreadyWonRestamped, ref.alreadyWonRestamped)
	compare("crm-won-archive-active-before", godo.archiveActiveBefore, ref.archiveActiveBefore)
	compare("crm-won-archive-active-after", godo.archiveActiveAfter, ref.archiveActiveAfter)
	compare("crm-won-archive-reason-before", godo.archiveReasonBefore, ref.archiveReasonBefore)
	compare("crm-won-archive-reason-after", godo.archiveReasonAfter, ref.archiveReasonAfter)
	compare("crm-won-archive-stage-name", godo.archiveStageName, ref.archiveStageName)
	compare("crm-won-archive-date-closed-stamped", godo.archiveDateStamped, ref.archiveDateStamped)
	compare("crm-won-low-sequence-stage-picked", godo.lowSeqPicked, ref.lowSeqPicked)
	compare("crm-won-low-sequence-stage-name", godo.lowSeqPickedName, ref.lowSeqPickedName)
	compare("crm-won-high-sequence-seeded-stage", godo.highSeqSeededName, ref.highSeqSeededName)
	compare("crm-won-between-won-stage-picked", godo.betweenWonPicked, ref.betweenWonPicked)
	compare("crm-won-between-won-no-restamp", godo.betweenWonNoRestamp, ref.betweenWonNoRestamp)
	t.Logf("recorded gap: godo's crm.lead.stage_id has no default stage on create (the reference defaults to New), so a fresh godo lead reaches the won stage from no stage; the reference's predictive lead scoring still leaves a fresh probability incomparable before the call")
}
