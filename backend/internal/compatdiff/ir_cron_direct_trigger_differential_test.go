package compatdiff

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// The TECH-003 slice pins the Odoo 18 ir.cron manual-trigger contract and the
// field surface godo aligned to it. The reference makes ir.cron a thin schedule
// around a linked ir.actions.server: the cron row carries failure bookkeeping
// (failure_count, first_failure_date) and the link (ir_actions_server_id), while
// name/model_id/state/code live on the action. godo keeps those fields on the
// cron row because its scheduler drives from them, but the three reference
// columns were added so the field surface matches.
//
// method_direct_trigger is exercised against both systems. What is comparable
// is pinned as equivalent; what godo cannot do yet (run the linked action,
// leave nextcall untouched, report the action's error) is asserted as the
// recorded divergence so it cannot silently drift into a different shape.
const (
	cronTriggerPrefix = "ZQ7CronTrig"
	cronTriggerRan    = cronTriggerPrefix + "-ran"
	cronTriggerFuture = "2030-01-01 00:00:00"
	cronTriggerUser   = "odoo.exceptions.UserError"
)

// cronTriggerRecords tracks the rows each side created so cleanup can remove
// them in dependency order (crons, then actions, then partners).
type cronTriggerRecords struct {
	crons, actions, partners []int64
}

func (r *cronTriggerRecords) add(target string, id int64) {
	switch target {
	case "ir.cron":
		r.crons = append(r.crons, id)
	case "ir.actions.server":
		r.actions = append(r.actions, id)
	case "res.partner":
		r.partners = append(r.partners, id)
	}
}

func TestDifferentialCronDirectTrigger(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping cron direct-trigger differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Fatalf("failed to authenticate to pinned Odoo reference: %v", err)
	}

	h.cronTriggerRemoveLeftovers(t)
	var godoRec, odooRec cronTriggerRecords
	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer ccancel()
		h.ctx = cctx
		h.cronTriggerCleanup(t, "godo", &godoRec)
		h.cronTriggerCleanup(t, "reference", &odooRec)
	})

	t.Run("field-surface", h.cronTriggerFieldSurface)
	t.Run("success-runs-linked-action", func(t *testing.T) {
		h.cronTriggerSuccess(t, &godoRec, &odooRec)
	})
	t.Run("raising-linked-action", func(t *testing.T) {
		h.cronTriggerRaising(t, &godoRec, &odooRec)
	})
}

// cronTriggerCall runs one execute_kw call on the chosen side and returns the
// result and any domain error envelope. Transport failures are fatal.
func (h *diffHarness) cronTriggerCall(t *testing.T, side, model, method string, args []interface{}) (interface{}, *rpcErrorClass) {
	t.Helper()
	var result interface{}
	var class *rpcErrorClass
	var err error
	if side == "godo" {
		result, class, err = h.godoExecuteKW(t, model, method, args, nil)
	} else {
		result, class, err = h.odooExecuteKW(t, model, method, args, nil)
	}
	if err != nil {
		t.Fatalf("%s %s.%s transport error: %v", side, model, method, err)
	}
	return result, class
}

func (h *diffHarness) cronTriggerCreate(t *testing.T, side, model string, values map[string]interface{}) int64 {
	t.Helper()
	result, class := h.cronTriggerCall(t, side, model, "create", []interface{}{values})
	if class != nil {
		t.Fatalf("%s create %s failed: %s (%s)", side, model, class.Name, class.Message)
	}
	id := asInt64(result)
	if id == 0 {
		t.Fatalf("%s create %s returned %v, want a positive id", side, model, result)
	}
	return id
}

func (h *diffHarness) cronTriggerRead(t *testing.T, side, model string, id int64, fields []string) map[string]interface{} {
	t.Helper()
	fieldArgs := make([]interface{}, len(fields))
	for i, field := range fields {
		fieldArgs[i] = field
	}
	result, class := h.cronTriggerCall(t, side, model, "read", []interface{}{[]interface{}{id}, fieldArgs})
	if class != nil {
		t.Fatalf("%s read %s %d failed: %s (%s)", side, model, id, class.Name, class.Message)
	}
	records := asRecordList(t, side+" "+model+" read", result)
	if len(records) != 1 {
		t.Fatalf("%s read %s %d returned %d rows, want 1", side, model, id, len(records))
	}
	return records[0]
}

func (h *diffHarness) cronTriggerFields(t *testing.T, side string) map[string]interface{} {
	t.Helper()
	result, class := h.cronTriggerCall(t, side, "ir.cron", "fields_get", []interface{}{})
	if class != nil {
		t.Fatalf("%s ir.cron fields_get failed: %s (%s)", side, class.Name, class.Message)
	}
	definitions, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("%s ir.cron fields_get returned %T, want an object", side, result)
	}
	return definitions
}

func (h *diffHarness) cronTriggerModelID(t *testing.T, side, model string) int64 {
	t.Helper()
	result, class := h.cronTriggerCall(t, side, "ir.model", "search_read", []interface{}{
		[]interface{}{[]interface{}{"model", "=", model}}, []interface{}{"id"}})
	if class != nil {
		t.Fatalf("%s ir.model search_read failed: %s (%s)", side, class.Name, class.Message)
	}
	records := asRecordList(t, side+" ir.model search_read", result)
	if len(records) != 1 {
		t.Fatalf("%s ir.model lookup for %s returned %d rows, want 1", side, model, len(records))
	}
	return asInt64(records[0]["id"])
}

// cronTriggerFieldSurface pins the migration's aligned columns on both sides
// and re-checks the recorded field divergences.
func (h *diffHarness) cronTriggerFieldSurface(t *testing.T) {
	t.Helper()
	godoFields := h.cronTriggerFields(t, "godo")
	referenceFields := h.cronTriggerFields(t, "reference")

	aligned := []string{"failure_count", "first_failure_date", "ir_actions_server_id"}
	shared := []string{"active", "name", "nextcall", "lastcall", "priority",
		"interval_number", "interval_type", "user_id", "model_id", "code", "model_name"}
	// The reference delegates name/model_id/state/code to the linked action, so
	// ir.cron still answers state and derives cron_name; godo does not.
	referenceOnly := []string{"state", "cron_name"}
	// godo's scheduler still reads these legacy columns; the reference removed
	// them in Odoo 17/18.
	godoOnly := []string{"numbercall", "doall", "cron_expression"}

	for _, field := range append(append([]string{}, aligned...), shared...) {
		if _, ok := referenceFields[field]; !ok {
			t.Errorf("reference ir.cron lost field %q", field)
		}
		if _, ok := godoFields[field]; !ok {
			t.Errorf("godo ir.cron is missing aligned field %q", field)
		}
	}
	for _, field := range referenceOnly {
		if _, ok := referenceFields[field]; !ok {
			t.Errorf("reference ir.cron lost field %q", field)
		}
		if _, ok := godoFields[field]; ok {
			t.Errorf("godo ir.cron now exposes %q; the recorded ir.actions.server delegation divergence may have changed", field)
		}
	}
	for _, field := range godoOnly {
		if _, ok := godoFields[field]; !ok {
			t.Errorf("godo ir.cron lost legacy field %q", field)
		}
		if _, ok := referenceFields[field]; ok {
			t.Errorf("reference ir.cron now exposes %q; godo's legacy-extension divergence is stale", field)
		}
	}
	t.Logf("equivalent: aligned fields present on both sides: %s", strings.Join(aligned, ", "))
	t.Logf("divergence: reference delegates/derives %s on ir.cron; godo keeps them on the cron", strings.Join(referenceOnly, ", "))
	t.Logf("divergence: godo keeps legacy scheduler columns %s; the reference removed them", strings.Join(godoOnly, ", "))
}

// cronTriggerSuccess creates one cron per side linked to a code action that
// writes a partner phone, triggers it directly, and compares the observable
// state changes.
func (h *diffHarness) cronTriggerSuccess(t *testing.T, godoRec, odooRec *cronTriggerRecords) {
	t.Helper()
	stamp := time.Now().UnixNano()
	partnerName := fmt.Sprintf("%s-%d-partner", cronTriggerPrefix, stamp)
	cronName := fmt.Sprintf("%s-%d-cron", cronTriggerPrefix, stamp)

	refPartner := h.cronTriggerCreate(t, "reference", "res.partner", map[string]interface{}{
		"name": partnerName, "phone": "before"})
	odooRec.add("res.partner", refPartner)
	refAction := h.cronTriggerCreate(t, "reference", "ir.actions.server", map[string]interface{}{
		"name": cronName + "-action", "model_id": h.cronTriggerModelID(t, "reference", "res.partner"),
		"state": "code", "code": cronTriggerWritePhone(refPartner)})
	odooRec.add("ir.actions.server", refAction)
	refCron := h.cronTriggerCreate(t, "reference", "ir.cron", map[string]interface{}{
		"name": cronName, "ir_actions_server_id": refAction, "interval_number": 1,
		"interval_type": "days", "priority": 5, "nextcall": cronTriggerFuture})
	odooRec.add("ir.cron", refCron)

	godoPartner := h.cronTriggerCreate(t, "godo", "res.partner", map[string]interface{}{
		"name": partnerName, "phone": "before"})
	godoRec.add("res.partner", godoPartner)
	godoAction := h.cronTriggerCreate(t, "godo", "ir.actions.server", map[string]interface{}{
		"name": cronName + "-action", "model_id": h.cronTriggerModelID(t, "godo", "res.partner"),
		"state": "code", "code": cronTriggerWritePhone(godoPartner)})
	godoRec.add("ir.actions.server", godoAction)
	// godo's scheduler dispatches on model_name + code, not the linked action,
	// so the cron is shaped the way godo's own runtime consumes it.
	godoCron := h.cronTriggerCreate(t, "godo", "ir.cron", map[string]interface{}{
		"name": cronName, "ir_actions_server_id": godoAction, "model_name": "res.partner",
		"code": cronTriggerPrefix + "-no-handler", "interval_number": 1, "interval_type": "days",
		"priority": 5, "nextcall": cronTriggerFuture, "numbercall": -1})
	godoRec.add("ir.cron", godoCron)

	refResult, refClass := h.cronTriggerCall(t, "reference", "ir.cron", "method_direct_trigger", []interface{}{[]interface{}{refCron}})
	if refClass != nil {
		t.Fatalf("reference method_direct_trigger failed: %s (%s)", refClass.Name, refClass.Message)
	}
	godoResult, godoClass := h.cronTriggerCall(t, "godo", "ir.cron", "method_direct_trigger", []interface{}{[]interface{}{godoCron}})
	if godoClass != nil {
		t.Fatalf("godo method_direct_trigger failed: %s (%s)", godoClass.Name, godoClass.Message)
	}
	if refResult != true || godoResult != true {
		t.Errorf("method_direct_trigger result differs: reference=%v godo=%v, want both true", refResult, godoResult)
	} else {
		t.Logf("equivalent: method_direct_trigger returned true on both sides")
	}

	readFields := []string{"lastcall", "nextcall", "failure_count", "first_failure_date"}
	refAfter := h.cronTriggerRead(t, "reference", "ir.cron", refCron, readFields)
	godoAfter := h.cronTriggerRead(t, "godo", "ir.cron", godoCron, readFields)

	if cronTriggerUnset(refAfter["lastcall"]) {
		t.Errorf("reference lastcall was not set after trigger: %v", refAfter["lastcall"])
	}
	if cronTriggerUnset(godoAfter["lastcall"]) {
		t.Errorf("godo lastcall was not set after trigger: %v", godoAfter["lastcall"])
	}
	if !cronTriggerUnset(refAfter["lastcall"]) && !cronTriggerUnset(godoAfter["lastcall"]) {
		t.Logf("equivalent: lastcall advanced on both sides")
	}

	if asInt64(refAfter["failure_count"]) != 0 || asInt64(godoAfter["failure_count"]) != 0 {
		t.Errorf("failure_count changed on a successful direct trigger: reference=%v godo=%v",
			refAfter["failure_count"], godoAfter["failure_count"])
	}
	if !cronTriggerFalse(refAfter["first_failure_date"]) || !cronTriggerFalse(godoAfter["first_failure_date"]) {
		t.Errorf("first_failure_date set on a successful direct trigger: reference=%v godo=%v",
			refAfter["first_failure_date"], godoAfter["first_failure_date"])
	}
	if asInt64(refAfter["failure_count"]) == 0 && asInt64(godoAfter["failure_count"]) == 0 &&
		cronTriggerFalse(refAfter["first_failure_date"]) && cronTriggerFalse(godoAfter["first_failure_date"]) {
		t.Logf("equivalent: failure_count stayed 0 and first_failure_date stayed unset on both sides")
	}

	refPhone := fmt.Sprintf("%v", h.cronTriggerRead(t, "reference", "res.partner", refPartner, []string{"phone"})["phone"])
	godoPhone := fmt.Sprintf("%v", h.cronTriggerRead(t, "godo", "res.partner", godoPartner, []string{"phone"})["phone"])
	if refPhone != cronTriggerRan {
		t.Errorf("reference did not run the linked action code: phone=%q want %q", refPhone, cronTriggerRan)
	}
	if godoPhone != "before" {
		t.Errorf("godo ran the linked action code (phone=%q); the recorded ir.actions.server delegation divergence is stale", godoPhone)
	} else {
		t.Logf("divergence: reference ran the linked action and set phone=%q; godo left phone=%q (no ir.actions.server dispatch in its scheduler)",
			cronTriggerRan, godoPhone)
	}

	if fmt.Sprintf("%v", refAfter["nextcall"]) != cronTriggerFuture {
		t.Errorf("reference nextcall changed on a direct trigger: %v want %q", refAfter["nextcall"], cronTriggerFuture)
	}
	if fmt.Sprintf("%v", godoAfter["nextcall"]) == cronTriggerFuture || cronTriggerUnset(godoAfter["nextcall"]) {
		t.Errorf("godo nextcall was not recomputed on a direct trigger: %v", godoAfter["nextcall"])
	} else {
		t.Logf("divergence: reference kept nextcall=%s; godo recomputed nextcall=%v from interval_number/interval_type",
			cronTriggerFuture, godoAfter["nextcall"])
	}
}

// cronTriggerRaising pins what each side does when the action code raises.
func (h *diffHarness) cronTriggerRaising(t *testing.T, godoRec, odooRec *cronTriggerRecords) {
	t.Helper()
	stamp := time.Now().UnixNano()
	partnerName := fmt.Sprintf("%s-%d-partner", cronTriggerPrefix, stamp)
	cronName := fmt.Sprintf("%s-%d-badcron", cronTriggerPrefix, stamp)
	badCode := `raise UserError("ZQ7 boom")`

	refPartner := h.cronTriggerCreate(t, "reference", "res.partner", map[string]interface{}{"name": partnerName})
	odooRec.add("res.partner", refPartner)
	refAction := h.cronTriggerCreate(t, "reference", "ir.actions.server", map[string]interface{}{
		"name": cronName + "-action", "model_id": h.cronTriggerModelID(t, "reference", "res.partner"),
		"state": "code", "code": badCode})
	odooRec.add("ir.actions.server", refAction)
	refCron := h.cronTriggerCreate(t, "reference", "ir.cron", map[string]interface{}{
		"name": cronName, "ir_actions_server_id": refAction, "interval_number": 1,
		"interval_type": "days", "priority": 5, "nextcall": cronTriggerFuture})
	odooRec.add("ir.cron", refCron)

	godoPartner := h.cronTriggerCreate(t, "godo", "res.partner", map[string]interface{}{"name": partnerName})
	godoRec.add("res.partner", godoPartner)
	godoAction := h.cronTriggerCreate(t, "godo", "ir.actions.server", map[string]interface{}{
		"name": cronName + "-action", "model_id": h.cronTriggerModelID(t, "godo", "res.partner"),
		"state": "code", "code": badCode})
	godoRec.add("ir.actions.server", godoAction)
	godoCron := h.cronTriggerCreate(t, "godo", "ir.cron", map[string]interface{}{
		"name": cronName, "ir_actions_server_id": godoAction, "model_name": "res.partner",
		"code": cronTriggerPrefix + "-no-handler", "interval_number": 1, "interval_type": "days",
		"priority": 5, "nextcall": cronTriggerFuture, "numbercall": -1})
	godoRec.add("ir.cron", godoCron)

	refResult, refClass := h.cronTriggerCall(t, "reference", "ir.cron", "method_direct_trigger", []interface{}{[]interface{}{refCron}})
	if refClass == nil || refClass.Name != cronTriggerUser {
		t.Errorf("reference method_direct_trigger did not raise %s: result=%v class=%+v", cronTriggerUser, refResult, refClass)
	} else {
		t.Logf("reference behavior: method_direct_trigger raised %s for a failing action", cronTriggerUser)
	}

	godoResult, godoClass := h.cronTriggerCall(t, "godo", "ir.cron", "method_direct_trigger", []interface{}{[]interface{}{godoCron}})
	if godoClass != nil {
		t.Errorf("godo method_direct_trigger raised %s (%s); the recorded no-handler divergence is stale",
			godoClass.Name, godoClass.Message)
	} else if godoResult != true {
		t.Errorf("godo method_direct_trigger returned %v, want true", godoResult)
	} else {
		t.Logf("divergence: godo returned true for a cron whose linked action would raise (no handler registered)")
	}

	readFields := []string{"lastcall", "nextcall", "failure_count", "first_failure_date"}
	refAfter := h.cronTriggerRead(t, "reference", "ir.cron", refCron, readFields)
	godoAfter := h.cronTriggerRead(t, "godo", "ir.cron", godoCron, readFields)

	// The reference aborts before recording anything: no lastcall, unchanged
	// nextcall, no failure bookkeeping.
	if !cronTriggerUnset(refAfter["lastcall"]) || fmt.Sprintf("%v", refAfter["nextcall"]) != cronTriggerFuture ||
		asInt64(refAfter["failure_count"]) != 0 || !cronTriggerFalse(refAfter["first_failure_date"]) {
		t.Errorf("reference cron row changed after a raising direct trigger: %v", refAfter)
	} else {
		t.Logf("reference behavior: a raising direct trigger leaves lastcall/nextcall/failure_count/first_failure_date untouched")
	}
	// godo's scheduler has no failing handler to surface, so it records the run.
	if cronTriggerUnset(godoAfter["lastcall"]) {
		t.Errorf("godo lastcall was not set after triggering a cron with no handler: %v", godoAfter["lastcall"])
	} else {
		t.Logf("divergence: godo recorded lastcall=%v even though nothing ran", godoAfter["lastcall"])
	}
}

func cronTriggerWritePhone(partnerID int64) string {
	return fmt.Sprintf(`env["res.partner"].browse(%d).write({"phone": "%s"})`, partnerID, cronTriggerRan)
}

// cronTriggerUnset reports whether a datetime read came back as an unset value
// (JSON false or null). Odoo and godo both serialize an empty datetime that way.
func cronTriggerUnset(value interface{}) bool {
	switch typed := value.(type) {
	case nil:
		return true
	case bool:
		return !typed
	case string:
		return typed == "" || typed == "false" || typed == "False"
	}
	return false
}

func cronTriggerFalse(value interface{}) bool {
	switch typed := value.(type) {
	case nil:
		return true
	case bool:
		return !typed
	}
	return false
}

func cronTriggerIDs(raw interface{}) []int64 {
	values, ok := raw.([]interface{})
	if !ok {
		return nil
	}
	ids := make([]int64, 0, len(values))
	for _, value := range values {
		ids = append(ids, asInt64(value))
	}
	return ids
}

// cronTriggerRemoveLeftovers clears rows an interrupted previous run left in the
// shared reference database. Only this test's ZQ7 marker is matched, and the
// order is crons, then actions, then partners.
func (h *diffHarness) cronTriggerRemoveLeftovers(t *testing.T) {
	t.Helper()
	for _, side := range []string{"godo", "reference"} {
		for _, model := range []string{"ir.cron", "ir.actions.server", "res.partner"} {
			result, class := h.cronTriggerCall(t, side, model, "search", []interface{}{
				[]interface{}{[]interface{}{"name", "like", cronTriggerPrefix}}})
			if class != nil {
				t.Fatalf("%s search %s failed: %s (%s)", side, model, class.Name, class.Message)
			}
			ids := cronTriggerIDs(result)
			if len(ids) == 0 {
				continue
			}
			t.Logf("%s: removing %d leftover %s record(s) from an interrupted run", side, len(ids), model)
			for _, id := range ids {
				if _, class := h.cronTriggerCall(t, side, model, "unlink", []interface{}{[]interface{}{id}}); class != nil {
					t.Fatalf("%s unlink %s %d failed: %s (%s)", side, model, id, class.Name, class.Message)
				}
			}
		}
	}
}

// cronTriggerCleanup removes the rows a test created, in dependency order. It
// logs rather than fails because it runs after the test body.
func (h *diffHarness) cronTriggerCleanup(t *testing.T, side string, rec *cronTriggerRecords) {
	t.Helper()
	groups := []struct {
		model string
		ids   []int64
	}{
		{"ir.cron", rec.crons},
		{"ir.actions.server", rec.actions},
		{"res.partner", rec.partners},
	}
	for _, group := range groups {
		for _, id := range group.ids {
			var class *rpcErrorClass
			var err error
			if side == "godo" {
				_, class, err = h.godoExecuteKW(t, group.model, "unlink", []interface{}{[]interface{}{id}}, nil)
			} else {
				_, class, err = h.odooExecuteKW(t, group.model, "unlink", []interface{}{[]interface{}{id}}, nil)
			}
			if err != nil {
				t.Logf("cleanup: %s unlink %s %d transport error: %v", side, group.model, id, err)
			} else if class != nil {
				t.Logf("cleanup: %s unlink %s %d returned %s: %s", side, group.model, id, class.Name, class.Message)
			}
		}
	}
}
