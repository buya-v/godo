package compatdiff

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"testing"
	"time"
)

// ACT-003's criterion asks for a typed outcome/state differential against the
// pinned Odoo reference. The reference's ir.actions.server table holds only
// state='code' actions, and godo's 'code' state runs a registered Go handler
// rather than Python, so those rows are not comparable. This suite therefore
// creates its own ZQ7-prefixed object_create, object_write and multi actions on
// both systems, runs them, and compares the typed shape of run()'s return value
// and the state of the record the runner touched.
//
// The reference's object runners (_run_action_object_create,
// _run_action_object_write, and _run_action_multi whose object_write child
// returns None) return None, so run() answers the boolean False. godo's REST
// run route instead returns the executor summary map. That return-shape
// difference is pinned as a RECORDED DIVERGENCE rather than forced into
// agreement: changing server-action return
// semantics is an owner-level decision and out of scope for this slice. Every
// created row is ZQ7-prefixed, removed again, and the test proves no residue.
const serverActionTypedPrefix = "ZQ7TypedSrv"

// serverActionTypedShape is the JSON-visible shape of a run() return value: the
// top-level kind, plus for dicts the sorted key set and each key's value kind.
// It deliberately records type information only, never record ids, because ids
// are unrelated across the two systems.
type serverActionTypedShape struct {
	Type       string            `json:"type"`
	Keys       []string          `json:"keys,omitempty"`
	ValueTypes map[string]string `json:"value_types,omitempty"`
}

func serverActionValueKind(value interface{}) string {
	switch value.(type) {
	case nil:
		return "null"
	case bool:
		return "bool"
	case float64, int64, int, int32:
		return "number"
	case string:
		return "string"
	case []interface{}:
		return "list"
	case map[string]interface{}:
		return "dict"
	default:
		return fmt.Sprintf("%T", value)
	}
}

func serverActionTypedShapeOf(value interface{}) serverActionTypedShape {
	switch typed := value.(type) {
	case nil:
		return serverActionTypedShape{Type: "null"}
	case bool:
		if typed {
			return serverActionTypedShape{Type: "true"}
		}
		return serverActionTypedShape{Type: "false"}
	case map[string]interface{}:
		keys := make([]string, 0, len(typed))
		valueTypes := make(map[string]string, len(typed))
		for key, item := range typed {
			keys = append(keys, key)
			valueTypes[key] = serverActionValueKind(item)
		}
		sort.Strings(keys)
		return serverActionTypedShape{Type: "dict", Keys: keys, ValueTypes: valueTypes}
	case []interface{}:
		return serverActionTypedShape{Type: "list"}
	default:
		return serverActionTypedShape{Type: serverActionValueKind(value)}
	}
}

// serverActionTypedRecords tracks every ZQ7 row a scenario created on one side
// so cleanup can remove it in dependency order and prove it is gone.
type serverActionTypedRecords struct {
	actions  []int64
	partners []int64
	cleaned  bool
}

func (r *serverActionTypedRecords) add(model string, id int64) {
	switch model {
	case "ir.actions.server":
		r.actions = append(r.actions, id)
	case "res.partner":
		r.partners = append(r.partners, id)
	}
}

func TestDifferentialServerActionTypedOutcome(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping server-action typed-outcome differential. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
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

	var godoRec, odooRec serverActionTypedRecords
	h.serverActionTypedRemoveLeftovers(t)
	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer ccancel()
		h.ctx = cctx
		h.serverActionTypedCleanup(t, "godo", &godoRec)
		h.serverActionTypedCleanup(t, "reference", &odooRec)
	})

	t.Run("object-create-typed-outcome", func(t *testing.T) {
		h.serverActionTypedObjectCreate(t, &godoRec, &odooRec)
	})
	t.Run("object-write-typed-outcome", func(t *testing.T) {
		h.serverActionTypedObjectWrite(t, &godoRec, &odooRec)
	})
	t.Run("multi-typed-outcome", func(t *testing.T) {
		h.serverActionTypedMulti(t, &godoRec, &odooRec)
	})

	// Remove everything this run created and prove each side is back to zero
	// ZQ7-prefixed rows. This runs before the defensive t.Cleanup, which then
	// finds nothing left to delete.
	h.serverActionTypedCleanup(t, "godo", &godoRec)
	h.serverActionTypedCleanup(t, "reference", &odooRec)
	h.serverActionTypedAssertNoResidue(t, "godo")
	h.serverActionTypedAssertNoResidue(t, "reference")
}

// serverActionTypedObjectCreate runs one object_create action per side against
// a fresh ZQ7 anchor record and compares both the return type and the record
// the runner created. The reference names the new record with name_create(value)
// where value is a plain string; godo creates from a JSON value map.
func (h *diffHarness) serverActionTypedObjectCreate(t *testing.T, godoRec, odooRec *serverActionTypedRecords) {
	t.Helper()
	stamp := time.Now().UnixNano()
	anchorName := fmt.Sprintf("%s-%d-oc-anchor", serverActionTypedPrefix, stamp)
	createdName := fmt.Sprintf("%s-%d-oc-created", serverActionTypedPrefix, stamp)
	actionName := fmt.Sprintf("%s-%d-oc-action", serverActionTypedPrefix, stamp)

	refAnchor := h.serverActionCreate(t, "reference", "res.partner", map[string]interface{}{"name": anchorName})
	odooRec.add("res.partner", refAnchor)
	refAction := h.serverActionCreate(t, "reference", "ir.actions.server", map[string]interface{}{
		"name": actionName, "model_id": h.serverActionModelID(t, "reference", "res.partner"),
		"state": "object_create", "crud_model_id": h.serverActionModelID(t, "reference", "res.partner"),
		"value": createdName,
	})
	odooRec.add("ir.actions.server", refAction)

	godoAnchor := h.serverActionCreate(t, "godo", "res.partner", map[string]interface{}{"name": anchorName})
	godoRec.add("res.partner", godoAnchor)
	godoModelID := h.serverActionModelID(t, "godo", "res.partner")
	godoAction := h.serverActionCreate(t, "godo", "ir.actions.server", map[string]interface{}{
		"name": actionName, "model_id": godoModelID, "crud_model_id": godoModelID,
		"state": "object_create", "value": fmt.Sprintf(`{"name": %q}`, createdName),
	})
	godoRec.add("ir.actions.server", godoAction)

	refResult, refClass := h.serverActionRun(t, "reference", refAction, refAnchor, "res.partner")
	if refClass != nil {
		t.Fatalf("reference object_create run failed: %s (%s)", refClass.Name, refClass.Message)
	}
	godoResult, _ := h.serverActionRun(t, "godo", godoAction, godoAnchor, "res.partner")

	h.serverActionTypedCompareReturn(t, "object_create", refResult, godoResult, serverActionTypedShape{
		Type: "dict", Keys: []string{"id", "model"},
		ValueTypes: map[string]string{"id": "number", "model": "string"},
	})

	refCreated := h.serverActionSearchIDs(t, "reference", "res.partner", createdName)
	godoCreated := h.serverActionSearchIDs(t, "godo", "res.partner", createdName)
	for _, id := range refCreated {
		odooRec.add("res.partner", id)
	}
	for _, id := range godoCreated {
		godoRec.add("res.partner", id)
	}
	h.serverActionTypedCompareState(t, "object_create created record", map[string]interface{}{
		"action": "object_create", "created_name": createdName, "created_count": len(refCreated),
	}, map[string]interface{}{
		"action": "object_create", "created_name": createdName, "created_count": len(godoCreated),
	})
}

// serverActionTypedObjectWrite runs one object_write action per side against a
// fresh ZQ7 record used as active_id and compares the written field and the
// return type. The reference takes the update path plus a scalar value; godo
// takes a JSON value map.
func (h *diffHarness) serverActionTypedObjectWrite(t *testing.T, godoRec, odooRec *serverActionTypedRecords) {
	t.Helper()
	stamp := time.Now().UnixNano()
	partnerName := fmt.Sprintf("%s-%d-ow-partner", serverActionTypedPrefix, stamp)
	actionName := fmt.Sprintf("%s-%d-ow-action", serverActionTypedPrefix, stamp)
	written := serverActionTypedPrefix + "-written-phone"

	refPartner := h.serverActionCreate(t, "reference", "res.partner", map[string]interface{}{
		"name": partnerName, "phone": "before"})
	odooRec.add("res.partner", refPartner)
	refAction := h.serverActionCreate(t, "reference", "ir.actions.server", map[string]interface{}{
		"name": actionName, "model_id": h.serverActionModelID(t, "reference", "res.partner"),
		"state": "object_write", "update_path": "phone", "evaluation_type": "value", "value": written,
	})
	odooRec.add("ir.actions.server", refAction)

	godoPartner := h.serverActionCreate(t, "godo", "res.partner", map[string]interface{}{
		"name": partnerName, "phone": "before"})
	godoRec.add("res.partner", godoPartner)
	godoModelID := h.serverActionModelID(t, "godo", "res.partner")
	godoAction := h.serverActionCreate(t, "godo", "ir.actions.server", map[string]interface{}{
		"name": actionName, "model_id": godoModelID, "crud_model_id": godoModelID,
		"state": "object_write", "value": fmt.Sprintf(`{"phone": %q}`, written),
	})
	godoRec.add("ir.actions.server", godoAction)

	refResult, refClass := h.serverActionRun(t, "reference", refAction, refPartner, "res.partner")
	if refClass != nil {
		t.Fatalf("reference object_write run failed: %s (%s)", refClass.Name, refClass.Message)
	}
	godoResult, _ := h.serverActionRun(t, "godo", godoAction, godoPartner, "res.partner")

	h.serverActionTypedCompareReturn(t, "object_write", refResult, godoResult, serverActionTypedShape{
		Type: "dict", Keys: []string{"model", "updated"},
		ValueTypes: map[string]string{"model": "string", "updated": "number"},
	})

	refPhone := fmt.Sprintf("%v", h.serverActionRead(t, "reference", "res.partner", refPartner, []string{"phone"})["phone"])
	godoPhone := fmt.Sprintf("%v", h.serverActionRead(t, "godo", "res.partner", godoPartner, []string{"phone"})["phone"])
	h.serverActionTypedCompareState(t, "object_write written field", map[string]interface{}{
		"action": "object_write", "phone": refPhone,
	}, map[string]interface{}{
		"action": "object_write", "phone": godoPhone,
	})
}

// serverActionTypedMulti runs one multi action per side whose single child is an
// object_write, and compares the written field and the return type. The
// reference stores child_ids as a many2many; godo stores it as a JSON id array
// in a TEXT column.
func (h *diffHarness) serverActionTypedMulti(t *testing.T, godoRec, odooRec *serverActionTypedRecords) {
	t.Helper()
	stamp := time.Now().UnixNano()
	partnerName := fmt.Sprintf("%s-%d-multi-partner", serverActionTypedPrefix, stamp)
	childName := fmt.Sprintf("%s-%d-multi-child", serverActionTypedPrefix, stamp)
	actionName := fmt.Sprintf("%s-%d-multi-action", serverActionTypedPrefix, stamp)
	written := serverActionTypedPrefix + "-multi-phone"

	refPartner := h.serverActionCreate(t, "reference", "res.partner", map[string]interface{}{
		"name": partnerName, "phone": "before"})
	odooRec.add("res.partner", refPartner)
	refChild := h.serverActionCreate(t, "reference", "ir.actions.server", map[string]interface{}{
		"name": childName, "model_id": h.serverActionModelID(t, "reference", "res.partner"),
		"state": "object_write", "update_path": "phone", "evaluation_type": "value", "value": written,
	})
	odooRec.add("ir.actions.server", refChild)
	refAction := h.serverActionCreate(t, "reference", "ir.actions.server", map[string]interface{}{
		"name": actionName, "model_id": h.serverActionModelID(t, "reference", "res.partner"),
		"state": "multi", "child_ids": []interface{}{[]interface{}{6, 0, []interface{}{refChild}}},
	})
	odooRec.add("ir.actions.server", refAction)

	godoPartner := h.serverActionCreate(t, "godo", "res.partner", map[string]interface{}{
		"name": partnerName, "phone": "before"})
	godoRec.add("res.partner", godoPartner)
	godoModelID := h.serverActionModelID(t, "godo", "res.partner")
	godoChild := h.serverActionCreate(t, "godo", "ir.actions.server", map[string]interface{}{
		"name": childName, "model_id": godoModelID, "crud_model_id": godoModelID,
		"state": "object_write", "value": fmt.Sprintf(`{"phone": %q}`, written),
	})
	godoRec.add("ir.actions.server", godoChild)
	godoAction := h.serverActionCreate(t, "godo", "ir.actions.server", map[string]interface{}{
		"name": actionName, "model_id": godoModelID, "state": "multi",
		"child_ids": fmt.Sprintf("[%d]", godoChild),
	})
	godoRec.add("ir.actions.server", godoAction)

	refResult, refClass := h.serverActionRun(t, "reference", refAction, refPartner, "res.partner")
	if refClass != nil {
		t.Fatalf("reference multi run failed: %s (%s)", refClass.Name, refClass.Message)
	}
	godoResult, _ := h.serverActionRun(t, "godo", godoAction, godoPartner, "res.partner")

	h.serverActionTypedCompareReturn(t, "multi", refResult, godoResult, serverActionTypedShape{
		Type: "dict", Keys: []string{"children"},
		ValueTypes: map[string]string{"children": "list"},
	})

	refPhone := fmt.Sprintf("%v", h.serverActionRead(t, "reference", "res.partner", refPartner, []string{"phone"})["phone"])
	godoPhone := fmt.Sprintf("%v", h.serverActionRead(t, "godo", "res.partner", godoPartner, []string{"phone"})["phone"])
	h.serverActionTypedCompareState(t, "multi child written field", map[string]interface{}{
		"action": "multi", "child_state": "object_write", "phone": refPhone,
	}, map[string]interface{}{
		"action": "multi", "child_state": "object_write", "phone": godoPhone,
	})
}

func serverActionDivergenceReason(state string) string {
	switch state {
	case "object_create":
		return "the reference's non-multi _run_action_object_create returns None, so run() answers False"
	case "object_write":
		return "the reference's non-multi _run_action_object_write returns None, so run() answers False"
	case "multi":
		return "the reference's _run_action_multi returns its children's result, and the object_write child returns None, so run() answers False"
	default:
		return "the reference's runner returns None, so run() answers False"
	}
}

// serverActionTypedCompareReturn compares the typed shape of each side's run()
// return with the repository's equivalence helper (Compare). An exact match is
// an equivalence. The one known divergence -- the reference answers the boolean
// False where godo answers the executor summary dict -- is checked against the
// expected godo shape and recorded; any other difference is reported as a
// failure rather than absorbed.
func (h *diffHarness) serverActionTypedCompareReturn(t *testing.T, state string, refResult, godoResult interface{}, expectedGodo serverActionTypedShape) {
	t.Helper()
	refShape := serverActionTypedShapeOf(refResult)
	godoShape := serverActionTypedShapeOf(godoResult)
	refObs := Observation{Scenario: "server_action_return_" + state, Capability: "ACT-003", Operation: "run", Result: refShape}
	godoObs := Observation{Scenario: "server_action_return_" + state, Capability: "ACT-003", Operation: "run", Result: godoShape}
	if err := Compare(refObs, godoObs, Options{}); err == nil {
		t.Logf("equivalent: %s run() returned typed shape %+v on both sides", state, refShape)
		return
	}
	if refShape.Type == "false" && reflect.DeepEqual(godoShape, expectedGodo) {
		t.Logf("RECORDED DIVERGENCE: %s run() return type -- reference answered %+v (a boolean False); "+
			"godo answered %+v (the REST executor summary map). Reason: %s. godo's REST run route returns the "+
			"executor summary instead; changing server-action return semantics is an owner-level decision and out of scope",
			state, refShape, godoShape, serverActionDivergenceReason(state))
		return
	}
	t.Errorf("unrecorded %s run() return divergence: reference=%+v godo=%+v (expected godo dict %+v for the recorded divergence)",
		state, refShape, godoShape, expectedGodo)
}

// serverActionTypedCompareState compares the observable record state each side
// left behind. It uses the same equivalence helper, so a real state difference
// is reported instead of absorbed. Ids are never compared.
func (h *diffHarness) serverActionTypedCompareState(t *testing.T, scenario string, refState, godoState map[string]interface{}) {
	t.Helper()
	refObs := Observation{Scenario: scenario, Capability: "ACT-003", Operation: "run-state", Result: refState}
	godoObs := Observation{Scenario: scenario, Capability: "ACT-003", Operation: "run-state", Result: godoState}
	if err := Compare(refObs, godoObs, Options{}); err != nil {
		t.Errorf("state divergence for %s: %v", scenario, err)
		return
	}
	t.Logf("equivalent: %s state %v on both sides", scenario, refState)
}

// serverActionTypedCleanup unlinks the rows a scenario created, in dependency
// order (actions, then partners). It is idempotent and logs rather than fails
// because it also runs after the test body; serverActionTypedAssertNoResidue is
// what proves the deletion actually happened.
func (h *diffHarness) serverActionTypedCleanup(t *testing.T, side string, rec *serverActionTypedRecords) {
	t.Helper()
	if rec.cleaned {
		return
	}
	for _, group := range []struct {
		model string
		ids   []int64
	}{
		{"ir.actions.server", rec.actions},
		{"res.partner", rec.partners},
	} {
		for _, id := range group.ids {
			_, class := h.serverActionCall(t, side, group.model, "unlink", []interface{}{[]interface{}{id}}, nil)
			if class != nil {
				t.Logf("cleanup: %s unlink %s %d returned %s: %s", side, group.model, id, class.Name, class.Message)
				continue
			}
			t.Logf("cleanup: %s removed %s %d", side, group.model, id)
		}
	}
	rec.cleaned = true
}

// serverActionTypedAssertNoResidue searches both sides for any ZQ7-prefixed row
// this suite could have created and fails if one is still present.
func (h *diffHarness) serverActionTypedAssertNoResidue(t *testing.T, side string) {
	t.Helper()
	for _, model := range []string{"ir.actions.server", "res.partner"} {
		ids := h.serverActionTypedSearchPrefix(t, side, model)
		if len(ids) != 0 {
			t.Errorf("residue: %s still has %d ZQ7-prefixed %s row(s) after cleanup: %v", side, len(ids), model, ids)
			continue
		}
		t.Logf("verified: 0 ZQ7-prefixed %s records remain on %s", model, side)
	}
}

// serverActionTypedRemoveLeftovers clears rows an interrupted previous run left
// in the shared reference database. Only this suite's ZQ7 marker is matched.
func (h *diffHarness) serverActionTypedRemoveLeftovers(t *testing.T) {
	t.Helper()
	for _, side := range []string{"godo", "reference"} {
		for _, model := range []string{"ir.actions.server", "res.partner"} {
			for _, id := range h.serverActionTypedSearchPrefix(t, side, model) {
				t.Logf("%s: removing leftover %s %d from an interrupted run", side, model, id)
				if _, class := h.serverActionCall(t, side, model, "unlink", []interface{}{[]interface{}{id}}, nil); class != nil {
					t.Fatalf("%s unlink %s %d failed: %s (%s)", side, model, id, class.Name, class.Message)
				}
			}
		}
	}
}

func (h *diffHarness) serverActionTypedSearchPrefix(t *testing.T, side, model string) []int64 {
	t.Helper()
	result, class := h.serverActionCall(t, side, model, "search", []interface{}{
		[]interface{}{[]interface{}{"name", "like", serverActionTypedPrefix}}}, nil)
	if class != nil {
		t.Fatalf("%s search %s failed: %s (%s)", side, model, class.Name, class.Message)
	}
	return serverActionIDs(result)
}
