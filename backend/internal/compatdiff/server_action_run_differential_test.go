package compatdiff

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"
)

// The ACT-003 slice pins the reference's server-action run() contract for the
// object_write and object_create runners, and compares it with godo's REST run
// route (/api/v1/actions/server/:id), which is the only godo entry point that
// runs a server action with an active-record context.
//
// Odoo 18's run() dispatches the non-multi runners object_write/object_create
// once per active_id taken from the action's context; with no active_id (and no
// active_ids) the loop body never runs, so neither runner writes and run()
// answers False. godo used to raise "no active records to update" for
// object_write, so this pins the no-op for both runner states. The two sides
// share the observable effect; the one recorded divergence is the success
// return shape: the reference's runners return None and run() answers False
// after a successful write/create, while godo's REST route returns the
// executor's summary map.
const serverActionRunPrefix = "ZQ7SrvAction"

// serverActionRunPhone is the value the object_write actions set.
const serverActionRunPhone = serverActionRunPrefix + "-ran"

// serverActionRunRecords tracks the rows each side created so cleanup can remove
// them in dependency order (actions, then partners).
type serverActionRunRecords struct {
	actions  []int64
	partners []int64
}

func (r *serverActionRunRecords) add(model string, id int64) {
	switch model {
	case "ir.actions.server":
		r.actions = append(r.actions, id)
	case "res.partner":
		r.partners = append(r.partners, id)
	}
}

func TestDifferentialServerActionRun(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping server-action run differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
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

	h.serverActionRemoveLeftovers(t)
	var godoRec, odooRec serverActionRunRecords
	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer ccancel()
		h.ctx = cctx
		h.serverActionCleanup(t, "godo", &godoRec)
		h.serverActionCleanup(t, "reference", &odooRec)
	})

	t.Run("object-write-without-active-record", func(t *testing.T) {
		h.serverActionObjectWrite(t, false, &godoRec, &odooRec)
	})
	t.Run("object-write-with-active-record", func(t *testing.T) {
		h.serverActionObjectWrite(t, true, &godoRec, &odooRec)
	})
	t.Run("object-create-without-active-record", func(t *testing.T) {
		h.serverActionObjectCreate(t, false, &godoRec, &odooRec)
	})
	t.Run("object-create-with-active-record", func(t *testing.T) {
		h.serverActionObjectCreate(t, true, &godoRec, &odooRec)
	})
}

// serverActionCall runs one execute_kw call on the chosen side and returns the
// result and any domain error envelope. Transport failures are fatal.
func (h *diffHarness) serverActionCall(t *testing.T, side, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
	t.Helper()
	var (
		result interface{}
		class  *rpcErrorClass
		err    error
	)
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

func (h *diffHarness) serverActionCreate(t *testing.T, side, model string, values map[string]interface{}) int64 {
	t.Helper()
	result, class := h.serverActionCall(t, side, model, "create", []interface{}{values}, nil)
	if class != nil {
		t.Fatalf("%s create %s failed: %s (%s)", side, model, class.Name, class.Message)
	}
	id := asInt64(result)
	if id == 0 {
		t.Fatalf("%s create %s returned %v, want a positive id", side, model, result)
	}
	return id
}

func (h *diffHarness) serverActionRead(t *testing.T, side, model string, id int64, fields []string) map[string]interface{} {
	t.Helper()
	fieldArgs := make([]interface{}, len(fields))
	for i, field := range fields {
		fieldArgs[i] = field
	}
	result, class := h.serverActionCall(t, side, model, "read", []interface{}{[]interface{}{id}, fieldArgs}, nil)
	if class != nil {
		t.Fatalf("%s read %s %d failed: %s (%s)", side, model, id, class.Name, class.Message)
	}
	records := asRecordList(t, side+" "+model+" read", result)
	if len(records) != 1 {
		t.Fatalf("%s read %s %d returned %d rows, want 1", side, model, id, len(records))
	}
	return records[0]
}

func (h *diffHarness) serverActionModelID(t *testing.T, side, model string) int64 {
	t.Helper()
	result, class := h.serverActionCall(t, side, "ir.model", "search_read", []interface{}{
		[]interface{}{[]interface{}{"model", "=", model}}, []interface{}{"id"}}, nil)
	if class != nil {
		t.Fatalf("%s ir.model search_read failed: %s (%s)", side, class.Name, class.Message)
	}
	records := asRecordList(t, side+" ir.model search_read", result)
	if len(records) != 1 {
		t.Fatalf("%s ir.model lookup for %s returned %d rows, want 1", side, model, len(records))
	}
	return asInt64(records[0]["id"])
}

func (h *diffHarness) serverActionSearchIDs(t *testing.T, side, model, name string) []int64 {
	t.Helper()
	result, class := h.serverActionCall(t, side, model, "search", []interface{}{
		[]interface{}{[]interface{}{"name", "=", name}}}, nil)
	if class != nil {
		t.Fatalf("%s search %s failed: %s (%s)", side, model, class.Name, class.Message)
	}
	return serverActionIDs(result)
}

// serverActionRun drives the run path for one action. godo has no run method on
// ir.actions.server, so its side goes through the REST route with query
// parameters; the reference goes through execute_kw with a context, which is
// the JSON-RPC shape godo's route mirrors.
func (h *diffHarness) serverActionRun(t *testing.T, side string, actionID, activeID int64, activeModel string) (interface{}, *rpcErrorClass) {
	t.Helper()
	if side == "godo" {
		return h.serverActionRunREST(t, actionID, activeID, activeModel), nil
	}
	var kwargs map[string]interface{}
	if activeID > 0 {
		kwargs = map[string]interface{}{"context": map[string]interface{}{
			"active_id": activeID, "active_model": activeModel}}
	}
	return h.serverActionCall(t, side, "ir.actions.server", "run", []interface{}{[]interface{}{actionID}}, kwargs)
}

func (h *diffHarness) serverActionRunREST(t *testing.T, actionID, activeID int64, activeModel string) interface{} {
	t.Helper()
	path := fmt.Sprintf("/api/v1/actions/server/%d", actionID)
	query := url.Values{}
	if activeID > 0 {
		query.Set("active_id", strconv.FormatInt(activeID, 10))
		query.Set("active_model", activeModel)
	}
	if encoded := query.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var response map[string]interface{}
	if err := h.godo.ModelRequest(h.ctx, http.MethodGet, path, nil, &response); err != nil {
		t.Fatalf("godo REST run of server action %d failed: %v", actionID, err)
	}
	return response["result"]
}

// serverActionObjectWrite creates one object_write action per side against a
// fresh ZQ7 partner and runs it, with or without an active record. The
// reference resolves the target from its update_path, godo from a JSON value on
// the active context; both mutate the same partner phone field.
func (h *diffHarness) serverActionObjectWrite(t *testing.T, withActive bool, godoRec, odooRec *serverActionRunRecords) {
	t.Helper()
	stamp := time.Now().UnixNano()
	partnerName := fmt.Sprintf("%s-%d-ow-partner", serverActionRunPrefix, stamp)
	actionName := fmt.Sprintf("%s-%d-ow-action", serverActionRunPrefix, stamp)

	refPartner := h.serverActionCreate(t, "reference", "res.partner", map[string]interface{}{
		"name": partnerName, "phone": "before"})
	odooRec.add("res.partner", refPartner)
	refAction := h.serverActionCreate(t, "reference", "ir.actions.server", map[string]interface{}{
		"name": actionName, "model_id": h.serverActionModelID(t, "reference", "res.partner"),
		"state": "object_write", "update_path": "phone", "evaluation_type": "value",
		"value": serverActionRunPhone})
	odooRec.add("ir.actions.server", refAction)

	godoPartner := h.serverActionCreate(t, "godo", "res.partner", map[string]interface{}{
		"name": partnerName, "phone": "before"})
	godoRec.add("res.partner", godoPartner)
	godoModelID := h.serverActionModelID(t, "godo", "res.partner")
	godoAction := h.serverActionCreate(t, "godo", "ir.actions.server", map[string]interface{}{
		"name": actionName, "model_id": godoModelID, "crud_model_id": godoModelID,
		"state": "object_write", "value": fmt.Sprintf(`{"phone": %q}`, serverActionRunPhone)})
	godoRec.add("ir.actions.server", godoAction)

	refActive, godoActive := int64(0), int64(0)
	if withActive {
		refActive, godoActive = refPartner, godoPartner
	}

	refResult, refClass := h.serverActionRun(t, "reference", refAction, refActive, "res.partner")
	if refClass != nil {
		t.Fatalf("reference ir.actions.server.run failed: %s (%s)", refClass.Name, refClass.Message)
	}
	godoResult, _ := h.serverActionRun(t, "godo", godoAction, godoActive, "res.partner")

	refPhone := fmt.Sprintf("%v", h.serverActionRead(t, "reference", "res.partner", refPartner, []string{"phone"})["phone"])
	godoPhone := fmt.Sprintf("%v", h.serverActionRead(t, "godo", "res.partner", godoPartner, []string{"phone"})["phone"])
	if withActive {
		if refPhone != serverActionRunPhone || godoPhone != serverActionRunPhone {
			t.Errorf("run with an active record did not write on both sides: reference=%q godo=%q, want %q",
				refPhone, godoPhone, serverActionRunPhone)
		} else {
			t.Logf("equivalent: with an active record both sides ran the non-multi object_write runner and wrote phone=%q", serverActionRunPhone)
		}
	} else {
		if refPhone != "before" || godoPhone != "before" {
			t.Errorf("run without an active record modified the target: reference=%q godo=%q, want both %q",
				refPhone, godoPhone, "before")
		} else {
			t.Logf("equivalent: without an active record both sides skipped the non-multi object_write runner and left phone=%q", "before")
		}
	}

	h.serverActionCompareRunResult(t, withActive, "object_write", refResult, godoResult)
}

// serverActionObjectCreate does the same for object_create. The reference's
// runner names the record with name_create(value); godo's creates from a JSON
// value map.
func (h *diffHarness) serverActionObjectCreate(t *testing.T, withActive bool, godoRec, odooRec *serverActionRunRecords) {
	t.Helper()
	stamp := time.Now().UnixNano()
	anchorName := fmt.Sprintf("%s-%d-oc-anchor", serverActionRunPrefix, stamp)
	createdName := fmt.Sprintf("%s-%d-oc-created", serverActionRunPrefix, stamp)
	actionName := fmt.Sprintf("%s-%d-oc-action", serverActionRunPrefix, stamp)

	refPartner := h.serverActionCreate(t, "reference", "res.partner", map[string]interface{}{"name": anchorName})
	odooRec.add("res.partner", refPartner)
	refAction := h.serverActionCreate(t, "reference", "ir.actions.server", map[string]interface{}{
		"name": actionName, "model_id": h.serverActionModelID(t, "reference", "res.partner"),
		"state": "object_create", "crud_model_id": h.serverActionModelID(t, "reference", "res.partner"),
		"value": createdName})
	odooRec.add("ir.actions.server", refAction)

	godoPartner := h.serverActionCreate(t, "godo", "res.partner", map[string]interface{}{"name": anchorName})
	godoRec.add("res.partner", godoPartner)
	godoModelID := h.serverActionModelID(t, "godo", "res.partner")
	godoAction := h.serverActionCreate(t, "godo", "ir.actions.server", map[string]interface{}{
		"name": actionName, "model_id": godoModelID, "crud_model_id": godoModelID,
		"state": "object_create", "value": fmt.Sprintf(`{"name": %q}`, createdName)})
	godoRec.add("ir.actions.server", godoAction)

	refActive, godoActive := int64(0), int64(0)
	if withActive {
		refActive, godoActive = refPartner, godoPartner
	}

	refResult, refClass := h.serverActionRun(t, "reference", refAction, refActive, "res.partner")
	if refClass != nil {
		t.Fatalf("reference ir.actions.server.run failed: %s (%s)", refClass.Name, refClass.Message)
	}
	godoResult, _ := h.serverActionRun(t, "godo", godoAction, godoActive, "res.partner")

	refCreated := h.serverActionSearchIDs(t, "reference", "res.partner", createdName)
	godoCreated := h.serverActionSearchIDs(t, "godo", "res.partner", createdName)
	for _, id := range refCreated {
		odooRec.add("res.partner", id)
	}
	for _, id := range godoCreated {
		godoRec.add("res.partner", id)
	}

	if withActive {
		if len(refCreated) != 1 || len(godoCreated) != 1 {
			t.Errorf("run with an active record created the wrong number of records: reference=%d godo=%d, want 1 each",
				len(refCreated), len(godoCreated))
		} else {
			t.Logf("equivalent: with an active record both sides ran the non-multi object_create runner and created one record")
		}
	} else {
		if len(refCreated) != 0 || len(godoCreated) != 0 {
			t.Errorf("run without an active record created records: reference=%d godo=%d, want 0 each",
				len(refCreated), len(godoCreated))
		} else {
			t.Logf("equivalent: without an active record both sides skipped the non-multi object_create runner and created nothing")
		}
	}

	h.serverActionCompareRunResult(t, withActive, "object_create", refResult, godoResult)
}

// serverActionCompareRunResult pins the return values. The no-active path is a
// full equivalence (both answer False). The success path records the shape
// divergence: the reference's runner returns None, so run() answers False, while
// godo's REST route returns the executor's summary map.
func (h *diffHarness) serverActionCompareRunResult(t *testing.T, withActive bool, state string, refResult, godoResult interface{}) {
	t.Helper()
	if refResult != false {
		t.Errorf("%s: reference run() result = %#v, want false", state, refResult)
	}
	if !withActive {
		if godoResult != false {
			t.Errorf("%s: godo run() without an active record result = %#v, want false", state, godoResult)
		} else {
			t.Logf("equivalent: %s without an active record answered false on both sides", state)
		}
		return
	}
	if _, ok := godoResult.(map[string]interface{}); !ok {
		t.Errorf("%s: godo run() with an active record result = %#v, want the executor summary map (recorded divergence)", state, godoResult)
	} else {
		t.Logf("divergence (recorded): after a successful %s the reference's run() answers false; godo's REST route returns the executor summary %v", state, godoResult)
	}
}

func serverActionIDs(raw interface{}) []int64 {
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

// serverActionRemoveLeftovers clears rows an interrupted previous run left in the
// shared reference database. Only this test's ZQ7 marker is matched, and the
// order is actions, then partners.
func (h *diffHarness) serverActionRemoveLeftovers(t *testing.T) {
	t.Helper()
	for _, side := range []string{"godo", "reference"} {
		for _, model := range []string{"ir.actions.server", "res.partner"} {
			result, class := h.serverActionCall(t, side, model, "search", []interface{}{
				[]interface{}{[]interface{}{"name", "like", serverActionRunPrefix}}}, nil)
			if class != nil {
				t.Fatalf("%s search %s failed: %s (%s)", side, model, class.Name, class.Message)
			}
			ids := serverActionIDs(result)
			if len(ids) == 0 {
				continue
			}
			t.Logf("%s: removing %d leftover %s record(s) from an interrupted run", side, len(ids), model)
			for _, id := range ids {
				if _, class := h.serverActionCall(t, side, model, "unlink", []interface{}{[]interface{}{id}}, nil); class != nil {
					t.Fatalf("%s unlink %s %d failed: %s (%s)", side, model, id, class.Name, class.Message)
				}
			}
		}
	}
}

// serverActionCleanup removes the rows a scenario created, in dependency order.
// It logs rather than fails because it runs after the test body.
func (h *diffHarness) serverActionCleanup(t *testing.T, side string, rec *serverActionRunRecords) {
	t.Helper()
	groups := []struct {
		model string
		ids   []int64
	}{
		{"ir.actions.server", rec.actions},
		{"res.partner", rec.partners},
	}
	for _, group := range groups {
		for _, id := range group.ids {
			_, class := h.serverActionCall(t, side, group.model, "unlink", []interface{}{[]interface{}{id}}, nil)
			if class != nil {
				t.Logf("cleanup: %s unlink %s %d returned %s: %s", side, group.model, id, class.Name, class.Message)
			}
		}
	}
}
