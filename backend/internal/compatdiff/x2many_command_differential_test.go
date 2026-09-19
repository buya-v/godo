package compatdiff

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"
)

// TestDifferentialX2manyCommands extends ORM-005's x2many command coverage
// beyond the array-stored res.groups -> ir.ui.menu.groups_id field.
//
// It drives every Odoo x2many command -- (0,0,vals) create, (1,id,vals) update,
// (2,id) delete, (3,id) unlink, (4,id) link, (5,) clear and (6,0,ids) replace --
// through JSON-RPC on both godo and the pinned Odoo 18 apps reference
// (godo_ref_apps) for two fields both systems carry:
//
//   - sale.order.order_line, a one2many whose inverse sale.order.line.order_id
//     is required ondelete='cascade';
//   - project.task.depend_on_ids, a many2many over godo's declared junction
//     project_task_dependency_rel(task_id, depend_on_id).
//
// The two databases have unrelated record ids, so each side runs the same
// logical scenario with its own ids and the outcome is normalized to logical
// labels: which targets remain linked, whether each target record survived,
// whether an update took effect, and the error class (if any). The normalized
// strings are compared; any difference is reported as a divergence.
//
// Database ids are never compared. Every record created here carries the ZQ7
// marker and is deleted on both sides (orders/tasks before the partners and
// projects they reference) by the per-runner defers and the sweep at the end.
func TestDifferentialX2manyCommands(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	h.x2mSweep(t, x2mMarker)
	t.Cleanup(func() { h.x2mSweep(t, x2mMarker) })

	commands := []string{"create0", "update1", "delete2", "unlink3", "link4", "clear5", "replace6"}

	t.Run("one2many sale.order.order_line", func(t *testing.T) {
		for _, label := range commands {
			godo := runO2MCommand(t, h, "godo", label)
			odoo := runO2MCommand(t, h, "reference", label)
			compareX2mObservation(t, "one2many "+label, godo, odoo)
			if label == "unlink3" || label == "clear5" {
				// sale.order.line.order_id is required ondelete='cascade', so
				// the reference deletes the child on (3,id) and (5,) rather than
				// nulling a NOT NULL column or orphaning the row. Pin the fate,
				// not just the godo/reference agreement.
				for name, obs := range map[string]x2mObservation{"godo": godo, "reference": odoo} {
					if obs.Fates["A"] != "deleted" {
						t.Errorf("one2many %s: %s line A fate = %q, want deleted (required inverse cascades)", label, name, obs.Fates["A"])
					}
					if label == "clear5" {
						// Command 5 must empty the relation outright, not just
						// agree with the reference; pin the emptiness so a
						// shared bug cannot pass as equivalence.
						if len(obs.Links) != 0 {
							t.Errorf("one2many clear5: %s relation not empty after CLEAR: links=%v", name, obs.Links)
						}
						if obs.Fates["B"] != "deleted" {
							t.Errorf("one2many clear5: %s line B fate = %q, want deleted (required inverse cascades)", name, obs.Fates["B"])
						}
					}
				}
				t.Logf("one2many %s: both systems deleted the child of the required inverse and kept no orphan", label)
			}
		}
	})

	t.Run("many2many project.task.depend_on_ids", func(t *testing.T) {
		for _, label := range commands {
			godo := runM2MCommand(t, h, "godo", label)
			odoo := runM2MCommand(t, h, "reference", label)
			compareX2mObservation(t, "many2many "+label, godo, odoo)
			if label == "unlink3" || label == "clear5" || label == "replace6" {
				// A many2many detach must never delete the target; the reference
				// only removes the junction rows.
				for name, obs := range map[string]x2mObservation{"godo": godo, "reference": odoo} {
					if obs.Fates["T1"] != "kept" {
						t.Errorf("many2many %s: %s target T1 fate = %q, want kept", label, name, obs.Fates["T1"])
					}
					if label == "clear5" {
						// Command 5 must empty the relation outright and keep
						// every target row; pin both facts per side.
						if len(obs.Links) != 0 {
							t.Errorf("many2many clear5: %s relation not empty after CLEAR: links=%v", name, obs.Links)
						}
						if obs.Fates["T2"] != "kept" {
							t.Errorf("many2many clear5: %s target T2 fate = %q, want kept", name, obs.Fates["T2"])
						}
					}
				}
				t.Logf("many2many %s: both systems unlinked without deleting the target", label)
			}
		}
	})

	t.Run("errors on a missing target", func(t *testing.T) {
		runX2mErrorScenarios(t, h)
	})
}

// x2mMarker tags every record this test creates so the sweep can find and
// remove leftovers from an interrupted run. It deliberately does not share the
// plain "ZQ7ORM005" prefix used by the array-stored many2many test, whose
// cleanup searches menus and groups by name.
const x2mMarker = "ZQ7ORM005X2M"

const x2mValidationErrorClass = "odoo.exceptions.ValidationError"

// x2mObservation is the normalized, id-independent outcome of one command on
// one side. Strings carry the comparison so the two databases can hold
// unrelated ids.
type x2mObservation struct {
	ErrClass string            // "" when the command succeeded
	Links    []string          // sorted logical labels of the remaining linked targets
	Fates    map[string]string // logical label -> "kept" or "deleted"
	Updated  string            // "" when not applicable, else "true"/"false"
}

func (o x2mObservation) String() string {
	keys := make([]string, 0, len(o.Fates))
	for key := range o.Fates {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	fates := make([]string, 0, len(keys))
	for _, key := range keys {
		fates = append(fates, key+"="+o.Fates[key])
	}
	parts := []string{
		"err=" + o.ErrClass,
		"links=" + strings.Join(o.Links, ","),
		"fates=" + strings.Join(fates, ","),
	}
	if o.Updated != "" {
		parts = append(parts, "updated="+o.Updated)
	}
	return strings.Join(parts, " ")
}

func compareX2mObservation(t *testing.T, scenario string, godo, odoo x2mObservation) {
	t.Helper()
	if godo.String() != odoo.String() {
		t.Errorf("%s: divergent: godo {%s} vs reference {%s}", scenario, godo.String(), odoo.String())
		return
	}
	t.Logf("equivalent: %s: %s", scenario, godo.String())
}

// runO2MCommand seeds a partner and a draft sale order with two lines on one
// side, applies exactly one x2many command, and reports the normalized outcome.
// Everything it creates is deleted before it returns (the other order in the
// link scenario first, then this order, then the partner).
func runO2MCommand(t *testing.T, h *diffHarness, side, label string) x2mObservation {
	t.Helper()
	obs := x2mObservation{Fates: map[string]string{}}
	stamp := time.Now().UnixNano()
	tag := fmt.Sprintf("%s-%s-%d", side, label, stamp)

	pid, class := h.x2mCreate(t, side, "res.partner", map[string]interface{}{
		"name": fmt.Sprintf("%s-P-%s", x2mMarker, tag), "is_company": true,
	})
	if class != nil {
		obs.ErrClass = class.Name
		return obs
	}
	defer h.deleteModelRPC(t, side, "res.partner", pid)

	aName := fmt.Sprintf("%s-A-%s", x2mMarker, tag)
	bName := fmt.Sprintf("%s-B-%s", x2mMarker, tag)
	oid, class := h.x2mCreate(t, side, "sale.order", map[string]interface{}{
		"partner_id": pid,
		"order_line": []interface{}{
			[]interface{}{0, 0, map[string]interface{}{"name": aName}},
			[]interface{}{0, 0, map[string]interface{}{"name": bName}},
		},
	})
	if class != nil {
		obs.ErrClass = class.Name
		return obs
	}
	defer h.deleteModelRPC(t, side, "sale.order", oid)

	aID, bID, class := h.x2mLineIDsByName(t, side, oid, aName, bName)
	if class != nil {
		obs.ErrClass = class.Name
		return obs
	}

	var xID int64
	if label == "link4" {
		xName := fmt.Sprintf("%s-X-%s", x2mMarker, tag)
		otherOID, class := h.x2mCreate(t, side, "sale.order", map[string]interface{}{
			"partner_id": pid,
			"order_line": []interface{}{
				[]interface{}{0, 0, map[string]interface{}{"name": xName}},
			},
		})
		if class != nil {
			obs.ErrClass = class.Name
			return obs
		}
		defer h.deleteModelRPC(t, side, "sale.order", otherOID)
		resolved, _, class := h.x2mLineIDsByName(t, side, otherOID, xName, xName)
		if class != nil {
			obs.ErrClass = class.Name
			return obs
		}
		xID = resolved
	}

	var cmd []interface{}
	switch label {
	case "create0":
		cmd = []interface{}{0, 0, map[string]interface{}{"name": fmt.Sprintf("%s-NEW-%s", x2mMarker, tag)}}
	case "update1":
		cmd = []interface{}{1, aID, map[string]interface{}{"name": aName + "-UPDATED"}}
	case "delete2":
		cmd = []interface{}{2, aID}
	case "unlink3":
		cmd = []interface{}{3, aID}
	case "link4":
		cmd = []interface{}{4, xID}
	case "clear5":
		cmd = []interface{}{5}
	case "replace6":
		cmd = []interface{}{6, 0, []interface{}{aID}}
	default:
		obs.ErrClass = "test-setup-error: unknown command " + label
		return obs
	}

	if _, class := h.x2mExecute(t, side, "sale.order", "write", []interface{}{
		[]interface{}{oid}, map[string]interface{}{"order_line": []interface{}{cmd}},
	}); class != nil {
		obs.ErrClass = class.Name
		return obs
	}

	linked, class := h.x2mReadFieldIDs(t, side, "sale.order", oid, "order_line")
	if class != nil {
		obs.ErrClass = class.Name
		return obs
	}
	labels := make([]string, 0, len(linked))
	for _, id := range linked {
		switch id {
		case aID:
			labels = append(labels, "A")
		case bID:
			labels = append(labels, "B")
		case xID:
			labels = append(labels, "X")
		default:
			labels = append(labels, "NEW")
		}
	}
	sort.Strings(labels)
	obs.Links = labels

	obs.Fates["A"] = x2mFate(h.x2mExists(t, side, "sale.order.line", aID))
	obs.Fates["B"] = x2mFate(h.x2mExists(t, side, "sale.order.line", bID))
	if label == "link4" {
		obs.Fates["X"] = x2mFate(h.x2mExists(t, side, "sale.order.line", xID))
	}
	if label == "update1" {
		obs.Updated = fmt.Sprintf("%v", h.x2mReadName(t, side, "sale.order.line", aID) == aName+"-UPDATED")
	}
	return obs
}

// runM2MCommand seeds a project and a fresh pair of dependency targets plus an
// origin task linked to both, applies exactly one x2many command, and reports
// the normalized outcome. Tasks are deleted before the project they belong to.
func runM2MCommand(t *testing.T, h *diffHarness, side, label string) x2mObservation {
	t.Helper()
	obs := x2mObservation{Fates: map[string]string{}}
	stamp := time.Now().UnixNano()
	tag := fmt.Sprintf("%s-%s-%d", side, label, stamp)

	projID, class := h.x2mCreate(t, side, "project.project", map[string]interface{}{
		"name": fmt.Sprintf("%s-PROJ-%s", x2mMarker, tag),
	})
	if class != nil {
		obs.ErrClass = class.Name
		return obs
	}
	defer h.deleteModelRPC(t, side, "project.project", projID)

	createTask := func(suffix string) (int64, *rpcErrorClass) {
		return h.x2mCreate(t, side, "project.task", map[string]interface{}{
			"name": fmt.Sprintf("%s-%s-%s", x2mMarker, suffix, tag), "project_id": projID,
		})
	}

	t1, class := createTask("T1")
	if class != nil {
		obs.ErrClass = class.Name
		return obs
	}
	// (2,id) already deletes T1; deleting it again would log a spurious
	// MissingError into the shared harness log.
	defer func() {
		if label != "delete2" {
			h.deleteModelRPC(t, side, "project.task", t1)
		}
	}()

	t2, class := createTask("T2")
	if class != nil {
		obs.ErrClass = class.Name
		return obs
	}
	defer h.deleteModelRPC(t, side, "project.task", t2)

	var xID int64
	if label == "link4" {
		xID, class = createTask("X")
		if class != nil {
			obs.ErrClass = class.Name
			return obs
		}
		defer h.deleteModelRPC(t, side, "project.task", xID)
	}

	origin, class := h.x2mCreate(t, side, "project.task", map[string]interface{}{
		"name":          fmt.Sprintf("%s-O-%s", x2mMarker, tag),
		"project_id":    projID,
		"depend_on_ids": []interface{}{[]interface{}{6, 0, []interface{}{t1, t2}}},
	})
	if class != nil {
		obs.ErrClass = class.Name
		return obs
	}
	defer h.deleteModelRPC(t, side, "project.task", origin)

	var cmd []interface{}
	switch label {
	case "create0":
		cmd = []interface{}{0, 0, map[string]interface{}{
			"name": fmt.Sprintf("%s-NEW-%s", x2mMarker, tag), "project_id": projID,
		}}
	case "update1":
		cmd = []interface{}{1, t1, map[string]interface{}{"name": fmt.Sprintf("%s-T1-UPDATED-%s", x2mMarker, tag)}}
	case "delete2":
		cmd = []interface{}{2, t1}
	case "unlink3":
		cmd = []interface{}{3, t1}
	case "link4":
		cmd = []interface{}{4, xID}
	case "clear5":
		cmd = []interface{}{5}
	case "replace6":
		cmd = []interface{}{6, 0, []interface{}{t1}}
	default:
		obs.ErrClass = "test-setup-error: unknown command " + label
		return obs
	}

	if _, class := h.x2mExecute(t, side, "project.task", "write", []interface{}{
		[]interface{}{origin}, map[string]interface{}{"depend_on_ids": []interface{}{cmd}},
	}); class != nil {
		obs.ErrClass = class.Name
		return obs
	}

	linked, class := h.x2mReadFieldIDs(t, side, "project.task", origin, "depend_on_ids")
	if class != nil {
		obs.ErrClass = class.Name
		return obs
	}
	labels := make([]string, 0, len(linked))
	for _, id := range linked {
		switch id {
		case t1:
			labels = append(labels, "T1")
		case t2:
			labels = append(labels, "T2")
		case xID:
			labels = append(labels, "X")
		default:
			labels = append(labels, "NEW")
		}
	}
	sort.Strings(labels)
	obs.Links = labels

	obs.Fates["T1"] = x2mFate(h.x2mExists(t, side, "project.task", t1))
	obs.Fates["T2"] = x2mFate(h.x2mExists(t, side, "project.task", t2))
	if label == "link4" {
		obs.Fates["X"] = x2mFate(h.x2mExists(t, side, "project.task", xID))
	}
	if label == "update1" {
		want := fmt.Sprintf("%s-T1-UPDATED-%s", x2mMarker, tag)
		obs.Updated = fmt.Sprintf("%v", h.x2mReadName(t, side, "project.task", t1) == want)
	}
	return obs
}

// runX2mErrorScenarios pins what each side does when a command names a target
// id that does not exist. Both systems must agree on whether the call succeeds
// and, when it fails, on the Odoo exception class; the message text is not a
// compatibility contract.
func runX2mErrorScenarios(t *testing.T, h *diffHarness) {
	t.Helper()

	type errorCase struct {
		name string
		cmd  []interface{}
		want string // exception class, or "" when the call must succeed
	}

	o2mCases := []errorCase{
		{"(1,id,vals) update", []interface{}{1, missingRecordID, map[string]interface{}{"name": "x"}}, missingErrorClass},
		{"(2,id) delete", []interface{}{2, missingRecordID}, missingErrorClass},
		{"(3,id) unlink", []interface{}{3, missingRecordID}, missingErrorClass},
		{"(4,id) link", []interface{}{4, missingRecordID}, missingErrorClass},
		{"(6,0,ids) replace", []interface{}{6, 0, []interface{}{missingRecordID}}, missingErrorClass},
	}
	m2mCases := []errorCase{
		{"(1,id,vals) update", []interface{}{1, missingRecordID, map[string]interface{}{"name": "x"}}, missingErrorClass},
		{"(2,id) delete", []interface{}{2, missingRecordID}, missingErrorClass},
		{"(3,id) unlink", []interface{}{3, missingRecordID}, ""},
		{"(4,id) link", []interface{}{4, missingRecordID}, x2mValidationErrorClass},
		{"(6,0,ids) replace", []interface{}{6, 0, []interface{}{missingRecordID}}, x2mValidationErrorClass},
	}

	// One real parent per side per model so the write reaches the command
	// handler instead of failing on a missing parent.
	godoOrder, odooOrder := x2mErrorOrder(t, h, "godo"), x2mErrorOrder(t, h, "reference")
	godoTask, odooTask := x2mErrorTask(t, h, "godo"), x2mErrorTask(t, h, "reference")

	o2mClasses := map[string]map[string]*rpcErrorClass{"godo": {}, "reference": {}}
	for _, side := range []string{"godo", "reference"} {
		parent := godoOrder
		if side == "reference" {
			parent = odooOrder
		}
		for _, tc := range o2mCases {
			_, class := h.x2mExecute(t, side, "sale.order", "write", []interface{}{
				[]interface{}{parent}, map[string]interface{}{"order_line": []interface{}{tc.cmd}},
			})
			o2mClasses[side][tc.name] = class
		}
	}
	for _, tc := range o2mCases {
		compareX2mErrorClass(t, "one2many "+tc.name, o2mClasses["godo"][tc.name], o2mClasses["reference"][tc.name], tc.want)
	}

	m2mClasses := map[string]map[string]*rpcErrorClass{"godo": {}, "reference": {}}
	for _, side := range []string{"godo", "reference"} {
		parent := godoTask
		if side == "reference" {
			parent = odooTask
		}
		for _, tc := range m2mCases {
			_, class := h.x2mExecute(t, side, "project.task", "write", []interface{}{
				[]interface{}{parent}, map[string]interface{}{"depend_on_ids": []interface{}{tc.cmd}},
			})
			m2mClasses[side][tc.name] = class
		}
	}
	for _, tc := range m2mCases {
		compareX2mErrorClass(t, "many2many "+tc.name, m2mClasses["godo"][tc.name], m2mClasses["reference"][tc.name], tc.want)
	}
}

// x2mErrorOrder creates a partner and a one-line draft order on one side and
// registers their cleanup, returning the order id.
func x2mErrorOrder(t *testing.T, h *diffHarness, side string) int64 {
	t.Helper()
	stamp := time.Now().UnixNano()
	pid, class := h.x2mCreate(t, side, "res.partner", map[string]interface{}{
		"name": fmt.Sprintf("%s-ERRP-%s-%d", x2mMarker, side, stamp), "is_company": true,
	})
	if class != nil {
		t.Fatalf("error-scenario setup: %s res.partner create failed: %+v", side, class)
	}
	t.Cleanup(func() { h.deleteModelRPC(t, side, "res.partner", pid) })
	oid, class := h.x2mCreate(t, side, "sale.order", map[string]interface{}{
		"partner_id": pid,
		"order_line": []interface{}{
			[]interface{}{0, 0, map[string]interface{}{"name": fmt.Sprintf("%s-ERRL-%s-%d", x2mMarker, side, stamp)}},
		},
	})
	if class != nil {
		t.Fatalf("error-scenario setup: %s sale.order create failed: %+v", side, class)
	}
	t.Cleanup(func() { h.deleteModelRPC(t, side, "sale.order", oid) })
	return oid
}

// x2mErrorTask creates a project and a task on one side and registers their
// cleanup, returning the task id.
func x2mErrorTask(t *testing.T, h *diffHarness, side string) int64 {
	t.Helper()
	stamp := time.Now().UnixNano()
	projID, class := h.x2mCreate(t, side, "project.project", map[string]interface{}{
		"name": fmt.Sprintf("%s-ERRPROJ-%s-%d", x2mMarker, side, stamp),
	})
	if class != nil {
		t.Fatalf("error-scenario setup: %s project.project create failed: %+v", side, class)
	}
	t.Cleanup(func() { h.deleteModelRPC(t, side, "project.project", projID) })
	tid, class := h.x2mCreate(t, side, "project.task", map[string]interface{}{
		"name": fmt.Sprintf("%s-ERRTASK-%s-%d", x2mMarker, side, stamp), "project_id": projID,
	})
	if class != nil {
		t.Fatalf("error-scenario setup: %s project.task create failed: %+v", side, class)
	}
	t.Cleanup(func() { h.deleteModelRPC(t, side, "project.task", tid) })
	return tid
}

// compareX2mErrorClass asserts both sides either succeeded or raised the same
// Odoo exception class. Message wording is ignored; the class and the JSON-RPC
// error code are not.
func compareX2mErrorClass(t *testing.T, scenario string, godo, odoo *rpcErrorClass, want string) {
	t.Helper()
	if want == "" {
		if godo != nil || odoo != nil {
			t.Errorf("%s: divergent: godo=%+v reference=%+v, both must succeed", scenario, godo, odoo)
			return
		}
		t.Logf("equivalent: %s: both systems succeeded (no-op)", scenario)
		return
	}
	if godo == nil || odoo == nil {
		t.Fatalf("%s: expected both sides to raise %s, got godo=%+v reference=%+v", scenario, want, godo, odoo)
	}
	if odoo.Name != want {
		t.Fatalf("%s: the pinned reference raises %q, not the expected %q", scenario, odoo.Name, want)
	}
	if godo.Name != odoo.Name {
		t.Errorf("%s: divergent exception class: godo %q vs reference %q", scenario, godo.Name, odoo.Name)
		return
	}
	if godo.Code != odoo.Code {
		t.Errorf("%s: diverging error.code: godo=%d reference=%d", scenario, godo.Code, odoo.Code)
		return
	}
	t.Logf("equivalent: %s: both systems raise %s (error.code %d)", scenario, godo.Name, godo.Code)
}

// --- RPC helpers -----------------------------------------------------------

// x2mExecute runs one execute_kw call on the chosen side without failing the
// test on a domain error; the returned class carries the JSON-RPC error
// envelope, or nil when the call succeeded. A transport failure is reported as
// a synthetic class so it can never masquerade as agreement.
func (h *diffHarness) x2mExecute(t *testing.T, side, model, method string, args []interface{}) (interface{}, *rpcErrorClass) {
	t.Helper()
	var (
		result interface{}
		class  *rpcErrorClass
		err    error
	)
	if side == "godo" {
		result, class, err = h.godoExecuteKW(t, model, method, args, nil)
	} else {
		result, class, err = h.odooExecuteKW(t, model, method, args, nil)
	}
	if err != nil {
		return nil, &rpcErrorClass{Code: -1, Name: "transport_error", Message: err.Error()}
	}
	return result, class
}

func (h *diffHarness) x2mCreate(t *testing.T, side, model string, values map[string]interface{}) (int64, *rpcErrorClass) {
	t.Helper()
	result, class := h.x2mExecute(t, side, model, "create", []interface{}{values})
	if class != nil {
		return 0, class
	}
	return asInt64(result), nil
}

func (h *diffHarness) x2mReadFieldIDs(t *testing.T, side, model string, id int64, field string) ([]int64, *rpcErrorClass) {
	t.Helper()
	result, class := h.x2mExecute(t, side, model, "read", []interface{}{[]interface{}{id}, []interface{}{field}})
	if class != nil {
		return nil, class
	}
	records, ok := result.([]interface{})
	if !ok || len(records) != 1 {
		return nil, &rpcErrorClass{Code: -1, Name: "test-setup-error", Message: fmt.Sprintf("read returned %#v", result)}
	}
	record, ok := records[0].(map[string]interface{})
	if !ok {
		return nil, &rpcErrorClass{Code: -1, Name: "test-setup-error", Message: fmt.Sprintf("read record shape %#v", records[0])}
	}
	return x2mToIDs(record[field]), nil
}

func (h *diffHarness) x2mReadName(t *testing.T, side, model string, id int64) string {
	t.Helper()
	result, class := h.x2mExecute(t, side, model, "read", []interface{}{[]interface{}{id}, []interface{}{"name"}})
	if class != nil {
		return ""
	}
	records, ok := result.([]interface{})
	if !ok || len(records) != 1 {
		return ""
	}
	record, _ := records[0].(map[string]interface{})
	name, _ := record["name"].(string)
	return name
}

func (h *diffHarness) x2mExists(t *testing.T, side, model string, id int64) bool {
	t.Helper()
	result, class := h.x2mExecute(t, side, model, "search", []interface{}{[]interface{}{[]interface{}{"id", "=", id}}})
	if class != nil {
		return false
	}
	return len(x2mToIDs(result)) > 0
}

// x2mLineIDsByName reads a parent's order_line and maps the two named lines to
// their ids. It returns (aID, bID, nil) on success.
func (h *diffHarness) x2mLineIDsByName(t *testing.T, side string, orderID int64, aName, bName string) (int64, int64, *rpcErrorClass) {
	t.Helper()
	ids, class := h.x2mReadFieldIDs(t, side, "sale.order", orderID, "order_line")
	if class != nil {
		return 0, 0, class
	}
	if len(ids) == 0 {
		return 0, 0, &rpcErrorClass{Code: -1, Name: "test-setup-error", Message: "order has no lines"}
	}
	result, class := h.x2mExecute(t, side, "sale.order.line", "read", []interface{}{x2mToIface(ids), []interface{}{"name"}})
	if class != nil {
		return 0, 0, class
	}
	records, ok := result.([]interface{})
	if !ok {
		return 0, 0, &rpcErrorClass{Code: -1, Name: "test-setup-error", Message: "line read is not a list"}
	}
	byName := map[string]int64{}
	for _, raw := range records {
		record, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := record["name"].(string)
		byName[name] = asInt64(record["id"])
	}
	aID, aOK := byName[aName]
	bID, bOK := byName[bName]
	if !aOK || !bOK {
		return 0, 0, &rpcErrorClass{Code: -1, Name: "test-setup-error", Message: fmt.Sprintf("could not resolve lines %q/%q in %v", aName, bName, byName)}
	}
	return aID, bID, nil
}

func x2mFate(exists bool) string {
	if exists {
		return "kept"
	}
	return "deleted"
}

// x2mToIDs normalizes a JSON x2many value to ids. Both systems may answer bare
// ids, [id, display_name] pairs or {id: ...} objects; only the ids are used.
func x2mToIDs(value interface{}) []int64 {
	list, ok := value.([]interface{})
	if !ok {
		return nil
	}
	ids := make([]int64, 0, len(list))
	for _, item := range list {
		switch typed := item.(type) {
		case []interface{}:
			if len(typed) > 0 {
				ids = append(ids, asInt64(typed[0]))
			}
		case map[string]interface{}:
			ids = append(ids, asInt64(typed["id"]))
		default:
			ids = append(ids, asInt64(item))
		}
	}
	return ids
}

func x2mToIface(ids []int64) []interface{} {
	out := make([]interface{}, len(ids))
	for i, id := range ids {
		out[i] = id
	}
	return out
}

// --- cleanup ---------------------------------------------------------------

// x2mSweep removes every ZQ7ORM005X2M record on both sides from an earlier
// interrupted run. It runs before the test and again at the end. Deletion order
// respects the foreign keys: orders and tasks first, then projects, then
// partners. Searches are best-effort so a cleanup failure cannot abort the run.
func (h *diffHarness) x2mSweep(t *testing.T, marker string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	saved := h.ctx
	h.ctx = ctx
	defer func() { h.ctx = saved }()

	for _, side := range []string{"godo", "reference"} {
		partnerIDs := h.x2mSearchIDs(t, side, "res.partner", []interface{}{[]interface{}{"name", "ilike", marker}})
		projectIDs := h.x2mSearchIDs(t, side, "project.project", []interface{}{[]interface{}{"name", "ilike", marker}})

		orderDomain := []interface{}{[]interface{}{"name", "ilike", marker}}
		if len(partnerIDs) > 0 {
			orderDomain = []interface{}{"|", orderDomain, []interface{}{"partner_id", "in", x2mToIface(partnerIDs)}}
		}
		for _, oid := range h.x2mSearchIDs(t, side, "sale.order", orderDomain) {
			h.deleteModelRPC(t, side, "sale.order", oid)
		}
		for _, lid := range h.x2mSearchIDs(t, side, "sale.order.line", []interface{}{[]interface{}{"name", "ilike", marker}}) {
			h.deleteModelRPC(t, side, "sale.order.line", lid)
		}

		taskDomain := []interface{}{[]interface{}{"name", "ilike", marker}}
		if len(projectIDs) > 0 {
			taskDomain = []interface{}{"|", taskDomain, []interface{}{"project_id", "in", x2mToIface(projectIDs)}}
		}
		for _, tid := range h.x2mSearchIDs(t, side, "project.task", taskDomain) {
			h.deleteModelRPC(t, side, "project.task", tid)
		}
		for _, pid := range projectIDs {
			h.deleteModelRPC(t, side, "project.project", pid)
		}
		for _, pid := range partnerIDs {
			h.deleteModelRPC(t, side, "res.partner", pid)
		}
	}
}

func (h *diffHarness) x2mSearchIDs(t *testing.T, side, model string, domain []interface{}) []int64 {
	t.Helper()
	if side == "godo" {
		result, err := h.godoRPC(t, model, "search", []interface{}{domain}, nil)
		if err != nil {
			h.logf("x2m sweep: godo search %s failed: %v", model, err)
			return nil
		}
		return x2mToIDs(result)
	}
	var ids []int64
	if err := h.odoo.ExecuteKW(h.ctx, model, "search", []interface{}{domain}, nil, &ids); err != nil {
		h.logf("x2m sweep: reference search %s failed: %v", model, err)
		return nil
	}
	return ids
}
