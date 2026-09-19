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
// method_direct_trigger now dispatches the cron's linked ir.actions.server
// through godo's action executor (the REST route's path) instead of the
// scheduler, so the comparable parts of the contract are pinned as equivalent:
// the return value, the lastcall stamp, the untouched nextcall, the untouched
// failure bookkeeping, the caller-context replacement that turns a non-multi
// object_write runner into a no-op, and the UserError a failing action surfaces.
// One real divergence is recorded rather than imitated: godo has no Python
// engine, so a state=code action it cannot execute surfaces as UserError where
// the reference runs it. It is asserted so it cannot silently drift into a
// different shape.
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
	t.Run("legacy-no-action", func(t *testing.T) {
		h.cronTriggerLegacyNoAction(t, &godoRec, &odooRec)
	})
	t.Run("success-object-write", func(t *testing.T) {
		h.cronTriggerObjectWriteSuccess(t, &godoRec, &odooRec)
	})
	t.Run("failure-code-raises", func(t *testing.T) {
		h.cronTriggerRaising(t, &godoRec, &odooRec)
	})
	t.Run("code-state-divergence", func(t *testing.T) {
		h.cronTriggerCodeState(t, &godoRec, &odooRec)
	})
}

// cronTriggerCall runs one execute_kw call on the chosen side and returns the
// result and any domain error envelope. Transport failures are fatal.
func (h *diffHarness) cronTriggerCall(t *testing.T, side, model, method string, args []interface{}) (interface{}, *rpcErrorClass) {
	t.Helper()
	return h.cronTriggerCallCtx(t, side, model, method, args, nil)
}

// cronTriggerCallCtx is cronTriggerCall with a JSON-RPC context object, which
// method_direct_trigger reads for a manual run's active record.
func (h *diffHarness) cronTriggerCallCtx(t *testing.T, side, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
	t.Helper()
	var result interface{}
	var class *rpcErrorClass
	var err error
	if side == "godo" {
		result, class, err = h.godoExecuteKW(t, model, method, args, kwargs)
	} else {
		result, class, err = h.odooExecuteKW(t, model, method, args, kwargs)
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
	// TECH-003c decided these per field. numbercall and cron_expression are
	// deliberate godo extensions with no reference counterpart and are kept
	// because the scheduler honours them; doall was inert -- the scheduler read
	// it into its struct but no path branched on it, and there is no missed-run
	// catch-up -- so it was dropped and must now be absent on both sides.
	godoOnly := []string{"numbercall", "cron_expression"}
	dropped := []string{"doall"}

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
			t.Errorf("godo ir.cron lost deliberate extension field %q", field)
		}
		if _, ok := referenceFields[field]; ok {
			t.Errorf("reference ir.cron now exposes %q; godo's extension divergence is stale", field)
		}
	}
	for _, field := range dropped {
		if _, ok := godoFields[field]; ok {
			t.Errorf("godo ir.cron still exposes %q after TECH-003c dropped it as inert", field)
		}
		if _, ok := referenceFields[field]; ok {
			t.Errorf("reference ir.cron now exposes %q; the recorded field surface changed", field)
		}
	}
	t.Logf("equivalent: aligned fields present on both sides: %s", strings.Join(aligned, ", "))
	t.Logf("divergence: reference delegates/derives %s on ir.cron; godo keeps them on the cron", strings.Join(referenceOnly, ", "))
	t.Logf("divergence: godo keeps deliberate scheduler extensions %s; the reference cannot express them", strings.Join(godoOnly, ", "))
	t.Logf("equivalent: %s is absent on both sides after TECH-003c dropped the inert godo-only column", strings.Join(dropped, ", "))
}

// cronTriggerLegacyNoAction pins godo's legacy manual-trigger path: a godo cron
// with no linked ir.actions.server (the reference requires ir_actions_server_id,
// so this row cannot be represented there). That path used to reschedule the
// cron and decrement numbercall; the reference's method_direct_trigger only
// stamps lastcall, so nextcall must stay at its previous value. The reference
// side is an equivalent cron linked to a succeeding action and pins the same
// unchanged nextcall, so a regression in the legacy path shows up as a godo
// difference.
func (h *diffHarness) cronTriggerLegacyNoAction(t *testing.T, godoRec, odooRec *cronTriggerRecords) {
	t.Helper()
	stamp := time.Now().UnixNano()
	partnerName := fmt.Sprintf("%s-%d-partner", cronTriggerPrefix, stamp)
	cronName := fmt.Sprintf("%s-%d-legacycron", cronTriggerPrefix, stamp)

	// The reference cannot create a cron without an action, so its side uses a
	// linked object_write action that no-ops when run without an active record.
	refPartner := h.cronTriggerCreate(t, "reference", "res.partner", map[string]interface{}{
		"name": partnerName, "phone": "before"})
	odooRec.add("res.partner", refPartner)
	refAction := h.cronTriggerCreate(t, "reference", "ir.actions.server", map[string]interface{}{
		"name": cronName + "-action", "model_id": h.cronTriggerModelID(t, "reference", "res.partner"),
		"state": "object_write", "update_path": "phone", "evaluation_type": "value", "value": cronTriggerRan})
	odooRec.add("ir.actions.server", refAction)
	refCron := h.cronTriggerCreate(t, "reference", "ir.cron", map[string]interface{}{
		"name": cronName, "ir_actions_server_id": refAction, "interval_number": 1,
		"interval_type": "days", "priority": 5, "nextcall": cronTriggerFuture})
	odooRec.add("ir.cron", refCron)

	// godo's legacy row: no ir_actions_server_id, so method_direct_trigger takes
	// the scheduler path. A bounded numbercall makes a decrement visible.
	godoCron := h.cronTriggerCreate(t, "godo", "ir.cron", map[string]interface{}{
		"name": cronName, "model_name": "res.partner", "code": cronTriggerPrefix + "-legacy",
		"interval_number": 1, "interval_type": "days", "priority": 5,
		"nextcall": cronTriggerFuture, "numbercall": 3})
	godoRec.add("ir.cron", godoCron)

	refResult, refClass := h.cronTriggerCall(t, "reference", "ir.cron", "method_direct_trigger", []interface{}{[]interface{}{refCron}})
	if refClass != nil || refResult != true {
		t.Fatalf("reference method_direct_trigger failed: result=%v class=%+v", refResult, refClass)
	}
	godoResult, godoClass := h.cronTriggerCall(t, "godo", "ir.cron", "method_direct_trigger", []interface{}{[]interface{}{godoCron}})
	if godoClass != nil || godoResult != true {
		t.Fatalf("godo legacy method_direct_trigger failed: result=%v class=%+v", godoResult, godoClass)
	}

	refAfter := h.cronTriggerRead(t, "reference", "ir.cron", refCron, []string{"lastcall", "nextcall"})
	godoAfter := h.cronTriggerRead(t, "godo", "ir.cron", godoCron, []string{"lastcall", "nextcall", "numbercall"})

	if cronTriggerUnset(refAfter["lastcall"]) || cronTriggerUnset(godoAfter["lastcall"]) {
		t.Errorf("lastcall was not stamped on a manual trigger: reference=%v godo=%v",
			refAfter["lastcall"], godoAfter["lastcall"])
	} else {
		t.Logf("equivalent: lastcall advanced on both sides")
	}
	if fmt.Sprintf("%v", refAfter["nextcall"]) != cronTriggerFuture || fmt.Sprintf("%v", godoAfter["nextcall"]) != cronTriggerFuture {
		t.Errorf("nextcall changed on a manual trigger: reference=%v godo=%v, want %q",
			refAfter["nextcall"], godoAfter["nextcall"], cronTriggerFuture)
	} else {
		t.Logf("equivalent: nextcall stayed %q on both sides, including godo's legacy no-action path", cronTriggerFuture)
	}
	if asInt64(godoAfter["numbercall"]) != 3 {
		t.Errorf("godo numbercall = %v, want 3 unchanged (a manual run is not a scheduled call)",
			godoAfter["numbercall"])
	} else {
		t.Logf("equivalent: godo numbercall stayed 3 on the legacy path")
	}
	t.Logf("divergence: the reference requires ir_actions_server_id, so godo's no-action legacy row is godo-only; both sides still leave nextcall alone")
}

// cronTriggerObjectWriteSuccess creates one cron per side linked to an
// object_write action on a ZQ7 partner, triggers it directly with the active
// record context a manual run carries, and compares the observable state
// changes. Both systems share the success lifecycle contract; the reference's
// context replacement is recorded as the reason it does not run the write.
func (h *diffHarness) cronTriggerObjectWriteSuccess(t *testing.T, godoRec, odooRec *cronTriggerRecords) {
	t.Helper()
	stamp := time.Now().UnixNano()
	partnerName := fmt.Sprintf("%s-%d-partner", cronTriggerPrefix, stamp)
	cronName := fmt.Sprintf("%s-%d-owcron", cronTriggerPrefix, stamp)

	refPartner := h.cronTriggerCreate(t, "reference", "res.partner", map[string]interface{}{
		"name": partnerName, "phone": "before"})
	odooRec.add("res.partner", refPartner)
	refAction := h.cronTriggerCreate(t, "reference", "ir.actions.server", map[string]interface{}{
		"name": cronName + "-action", "model_id": h.cronTriggerModelID(t, "reference", "res.partner"),
		"state": "object_write", "update_path": "phone", "evaluation_type": "value", "value": cronTriggerRan})
	odooRec.add("ir.actions.server", refAction)
	refCron := h.cronTriggerCreate(t, "reference", "ir.cron", map[string]interface{}{
		"name": cronName, "ir_actions_server_id": refAction, "interval_number": 1,
		"interval_type": "days", "priority": 5, "nextcall": cronTriggerFuture})
	odooRec.add("ir.cron", refCron)

	godoPartner := h.cronTriggerCreate(t, "godo", "res.partner", map[string]interface{}{
		"name": partnerName, "phone": "before"})
	godoRec.add("res.partner", godoPartner)
	godoModelID := h.cronTriggerModelID(t, "godo", "res.partner")
	// godo's object_write runner reads the target from the active context and
	// the values from a JSON `value`; it has no update_path column.
	godoAction := h.cronTriggerCreate(t, "godo", "ir.actions.server", map[string]interface{}{
		"name": cronName + "-action", "model_id": godoModelID, "crud_model_id": godoModelID,
		"state": "object_write", "value": fmt.Sprintf(`{"phone": %q}`, cronTriggerRan)})
	godoRec.add("ir.actions.server", godoAction)
	godoCron := h.cronTriggerCreate(t, "godo", "ir.cron", map[string]interface{}{
		"name": cronName, "ir_actions_server_id": godoAction, "model_name": "res.partner",
		"code": cronTriggerPrefix + "-ow", "interval_number": 1, "interval_type": "days",
		"priority": 5, "nextcall": cronTriggerFuture, "numbercall": -1})
	godoRec.add("ir.cron", godoCron)

	refContext := map[string]interface{}{"context": map[string]interface{}{
		"active_id": refPartner, "active_model": "res.partner"}}
	godoContext := map[string]interface{}{"context": map[string]interface{}{
		"active_id": godoPartner, "active_model": "res.partner"}}

	refResult, refClass := h.cronTriggerCallCtx(t, "reference", "ir.cron", "method_direct_trigger",
		[]interface{}{[]interface{}{refCron}}, refContext)
	if refClass != nil {
		t.Fatalf("reference method_direct_trigger failed: %s (%s)", refClass.Name, refClass.Message)
	}
	godoResult, godoClass := h.cronTriggerCallCtx(t, "godo", "ir.cron", "method_direct_trigger",
		[]interface{}{[]interface{}{godoCron}}, godoContext)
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

	if cronTriggerUnset(refAfter["lastcall"]) || cronTriggerUnset(godoAfter["lastcall"]) {
		t.Errorf("lastcall was not stamped on a successful direct trigger: reference=%v godo=%v",
			refAfter["lastcall"], godoAfter["lastcall"])
	} else {
		t.Logf("equivalent: lastcall advanced on both sides")
	}
	if fmt.Sprintf("%v", refAfter["nextcall"]) != cronTriggerFuture || fmt.Sprintf("%v", godoAfter["nextcall"]) != cronTriggerFuture {
		t.Errorf("nextcall changed on a direct trigger: reference=%v godo=%v, want %q",
			refAfter["nextcall"], godoAfter["nextcall"], cronTriggerFuture)
	} else {
		t.Logf("equivalent: nextcall stayed %q on both sides", cronTriggerFuture)
	}
	if asInt64(refAfter["failure_count"]) != 0 || asInt64(godoAfter["failure_count"]) != 0 ||
		!cronTriggerFalse(refAfter["first_failure_date"]) || !cronTriggerFalse(godoAfter["first_failure_date"]) {
		t.Errorf("failure bookkeeping changed on a successful direct trigger: reference=%v godo=%v", refAfter, godoAfter)
	} else {
		t.Logf("equivalent: failure_count stayed 0 and first_failure_date stayed unset on both sides")
	}

	refPhone := fmt.Sprintf("%v", h.cronTriggerRead(t, "reference", "res.partner", refPartner, []string{"phone"})["phone"])
	godoPhone := fmt.Sprintf("%v", h.cronTriggerRead(t, "godo", "res.partner", godoPartner, []string{"phone"})["phone"])
	if refPhone != "before" || godoPhone != "before" {
		t.Errorf("a direct trigger of an object_write action modified the target: reference=%q godo=%q, want both %q",
			refPhone, godoPhone, "before")
	} else {
		t.Logf("equivalent: both sides replaced the caller context before run(), so the non-multi object_write runner saw no active record and left phone=%q", "before")
	}
}

// cronTriggerRaising pins the failure path. godo cannot execute Python, so its
// failure comes from the missing handler rather than the code itself; what the
// contract pins is that both surface UserError and leave the cron row untouched,
// exactly as the reference aborts before stamping anything.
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
	}
	godoResult, godoClass := h.cronTriggerCall(t, "godo", "ir.cron", "method_direct_trigger", []interface{}{[]interface{}{godoCron}})
	if godoClass == nil || godoClass.Name != cronTriggerUser {
		t.Errorf("godo method_direct_trigger did not raise %s: result=%v class=%+v", cronTriggerUser, godoResult, godoClass)
	}
	if refClass != nil && godoClass != nil && refClass.Name == cronTriggerUser && godoClass.Name == cronTriggerUser {
		t.Logf("equivalent: both sides surfaced %s and neither returned a value", cronTriggerUser)
	}

	readFields := []string{"lastcall", "nextcall", "failure_count", "first_failure_date"}
	refAfter := h.cronTriggerRead(t, "reference", "ir.cron", refCron, readFields)
	godoAfter := h.cronTriggerRead(t, "godo", "ir.cron", godoCron, readFields)

	// Both sides abort before recording anything: no lastcall, unchanged
	// nextcall, no failure bookkeeping.
	if !cronTriggerUnset(refAfter["lastcall"]) || !cronTriggerUnset(godoAfter["lastcall"]) ||
		fmt.Sprintf("%v", refAfter["nextcall"]) != cronTriggerFuture || fmt.Sprintf("%v", godoAfter["nextcall"]) != cronTriggerFuture ||
		asInt64(refAfter["failure_count"]) != 0 || asInt64(godoAfter["failure_count"]) != 0 ||
		!cronTriggerFalse(refAfter["first_failure_date"]) || !cronTriggerFalse(godoAfter["first_failure_date"]) {
		t.Errorf("a failing direct trigger changed the cron row: reference=%v godo=%v", refAfter, godoAfter)
	} else {
		t.Logf("equivalent: both sides left lastcall/nextcall/failure_count/first_failure_date untouched")
	}

	if refClass != nil && godoClass != nil {
		t.Logf("divergence: the reference executed the Python code and raised on it (%q); godo has no Python engine, so its executor reports %q as %s",
			refClass.Message, godoClass.Message, cronTriggerUser)
	}
}

// cronTriggerCodeState records the state godo cannot execute. The reference's
// executor is a Python interpreter: it runs the linked code and writes the
// partner phone. godo has no engine, so the same action is an unregistered
// handler and surfaces as UserError. This is the recorded divergence the task
// leaves open, kept honest by failing if either side's shape changes.
func (h *diffHarness) cronTriggerCodeState(t *testing.T, godoRec, odooRec *cronTriggerRecords) {
	t.Helper()
	stamp := time.Now().UnixNano()
	partnerName := fmt.Sprintf("%s-%d-partner", cronTriggerPrefix, stamp)
	cronName := fmt.Sprintf("%s-%d-codecron", cronTriggerPrefix, stamp)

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
	godoCron := h.cronTriggerCreate(t, "godo", "ir.cron", map[string]interface{}{
		"name": cronName, "ir_actions_server_id": godoAction, "model_name": "res.partner",
		"code": cronTriggerPrefix + "-no-handler", "interval_number": 1, "interval_type": "days",
		"priority": 5, "nextcall": cronTriggerFuture, "numbercall": -1})
	godoRec.add("ir.cron", godoCron)

	refResult, refClass := h.cronTriggerCall(t, "reference", "ir.cron", "method_direct_trigger", []interface{}{[]interface{}{refCron}})
	if refClass != nil || refResult != true {
		t.Fatalf("reference method_direct_trigger did not run the code action: result=%v class=%+v", refResult, refClass)
	}
	godoResult, godoClass := h.cronTriggerCall(t, "godo", "ir.cron", "method_direct_trigger", []interface{}{[]interface{}{godoCron}})
	if godoClass == nil || godoClass.Name != cronTriggerUser {
		t.Errorf("godo method_direct_trigger did not surface %s for a code action: result=%v class=%+v",
			cronTriggerUser, godoResult, godoClass)
	}

	refPhone := fmt.Sprintf("%v", h.cronTriggerRead(t, "reference", "res.partner", refPartner, []string{"phone"})["phone"])
	godoPhone := fmt.Sprintf("%v", h.cronTriggerRead(t, "godo", "res.partner", godoPartner, []string{"phone"})["phone"])
	if refPhone != cronTriggerRan {
		t.Errorf("reference did not run the linked code action: phone=%q want %q", refPhone, cronTriggerRan)
	}
	if godoPhone != "before" {
		t.Errorf("godo ran a state=code action (phone=%q); the recorded no-Python-engine divergence is stale", godoPhone)
	}
	if refPhone == cronTriggerRan && godoPhone == "before" {
		t.Logf("divergence: the reference ran the linked code action and set phone=%q; godo has no Python engine, so the same action is an unregistered handler and method_direct_trigger answers %s",
			cronTriggerRan, cronTriggerUser)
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
