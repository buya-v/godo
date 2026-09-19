package compatdiff

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/orm/registry"

	// The declared many2one ondelete policy lives only in godo's registry, so
	// this test registers the two modules that declare the probed relations and
	// reads Field.OnDelete directly. A blank import runs their init().
	_ "github.com/buya-v/godo/modules/base/models"
	_ "github.com/buya-v/godo/modules/sales"
)

// TestDifferentialMany2oneOnDeleteParentUnlink is ORM-005a, the half of
// ORM-005's "complete command/cascade matrix" criterion whose evidence records
// it as still open. TestDifferentialX2manyCommands covers what happens to a
// child when it is removed from a parent's one2many (commands 3/5/6); this test
// covers the other direction: what becomes of the child records when the parent
// is unlinked.
//
// Two relations with different reference policies are probed:
//
//   - sale.order.line.order_id, declared ondelete='cascade' by the reference:
//     unlinking the sale.order must delete its line;
//   - res.partner.parent_id, declared ondelete='set null': unlinking the parent
//     partner must keep the child with its link cleared.
//
// On the godo side the test also reads the declared policy from the registry
// (registry.Field.OnDelete, which models ir_model_fields.on_delete) and records
// declared-vs-observed. The two systems' observed outcomes are compared with
// the harness Compare helper, so any difference is reported rather than
// absorbed. A divergence is recorded, not hidden.
func TestDifferentialMany2oneOnDeleteParentUnlink(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	h.orm005aSweep(t, orm005aMarker)
	t.Cleanup(func() { h.orm005aSweep(t, orm005aMarker) })

	t.Run("sale.order.line.order_id cascade", func(t *testing.T) {
		godoDeclared := godoDeclaredOnDelete(t, "sale.order.line", "order_id")
		if godoDeclared != "cascade" {
			t.Errorf("godo registry declares sale.order.line.order_id ondelete=%q, want cascade", godoDeclared)
		}
		refDeclared := h.referenceDeclaredOnDelete(t, "sale.order.line", "order_id")
		if refDeclared != "cascade" {
			t.Errorf("pinned reference declares sale.order.line.order_id ondelete=%q, want cascade", refDeclared)
		}

		godo := h.orm005aUnlinkSaleOrderParent(t, "godo")
		ref := h.orm005aUnlinkSaleOrderParent(t, "reference")
		assertOnDeleteOutcome(t, "sale.order.line.order_id cascade", godoDeclared,
			godo, wantCascadeGodo, ref, wantCascadeRef, "")
	})

	t.Run("res.partner.parent_id set null", func(t *testing.T) {
		godoDeclared := godoDeclaredOnDelete(t, "res.partner", "parent_id")
		if godoDeclared != "set null" {
			t.Errorf("godo registry declares res.partner.parent_id ondelete=%q, want set null", godoDeclared)
		}
		refDeclared := h.referenceDeclaredOnDelete(t, "res.partner", "parent_id")
		if refDeclared != "set null" {
			t.Errorf("pinned reference declares res.partner.parent_id ondelete=%q, want set null", refDeclared)
		}

		godo := h.orm005aUnlinkPartnerParent(t, "godo")
		ref := h.orm005aUnlinkPartnerParent(t, "reference")
		assertOnDeleteOutcome(t, "res.partner.parent_id set null", godoDeclared,
			godo, wantSetNullGodo, ref, wantSetNullRef, "")
	})
}

// orm005aMarker tags every record this test creates so an interrupted run's
// leftovers can be swept on both sides. It is distinct from the other ORM-005
// markers (ZQ7ORM005, ZQ7ORM005X2M).
const orm005aMarker = "ZQ7ORM005A"

// Pinned per-side outcomes, measured against the pinned reference. They are
// compared as strings so the same logical scenario can run with each database's
// own ids. A change here means a measured behaviour moved.
const (
	wantCascadeGodo = "parent=deleted child=deleted"
	wantCascadeRef  = "parent=deleted child=deleted"
	wantSetNullGodo = "parent=deleted child=kept link=cleared"
	wantSetNullRef  = "parent=deleted child=kept link=cleared"
)

// godoDeclaredOnDelete reads the declared many2one ondelete policy out of
// godo's own registry, the Go counterpart of ir_model_fields.on_delete.
func godoDeclaredOnDelete(t *testing.T, model, field string) string {
	t.Helper()
	modelDef, ok := registry.GetRegistry().Get(model)
	if !ok {
		t.Fatalf("godo registry has no model %s (the module that declares it is not registered in this test binary)", model)
	}
	fieldDef, ok := modelDef.Fields()[field]
	if !ok {
		t.Fatalf("godo registry has no field %s.%s", model, field)
	}
	return fieldDef.OnDelete()
}

// referenceDeclaredOnDelete reads the pinned reference's declared policy from
// ir.model.fields.on_delete. It tolerates a read failure by returning
// "unknown:<class>" so this declaration check cannot hide the behavioural
// comparison; the caller asserts the expected value.
func (h *diffHarness) referenceDeclaredOnDelete(t *testing.T, model, field string) string {
	t.Helper()
	result, class := h.x2mExecute(t, "reference", "ir.model.fields", "search_read", []interface{}{
		[]interface{}{[]interface{}{"model", "=", model}, []interface{}{"name", "=", field}},
		[]interface{}{"on_delete"},
	})
	if class != nil {
		return "unknown:" + class.Name
	}
	records, ok := result.([]interface{})
	if !ok || len(records) == 0 {
		return "unknown"
	}
	record, _ := records[0].(map[string]interface{})
	return fmt.Sprint(record["on_delete"])
}

// onDeleteOutcome is the normalized, id-independent result of unlinking a
// parent on one side. Strings carry the comparison so unrelated id sequences do
// not leak into it.
type onDeleteOutcome struct {
	SetupErr  string // non-empty when the scenario could not be built or unlinked
	Parent    string // "kept" or "deleted"
	Child     string // "deleted", "kept link=cleared", "kept link=linked", ...
	UnlinkErr string
}

func (o onDeleteOutcome) String() string {
	if o.SetupErr != "" {
		return "setup-error=" + o.SetupErr
	}
	if o.UnlinkErr != "" {
		return "unlink-error=" + o.UnlinkErr
	}
	return "parent=" + o.Parent + " child=" + o.Child
}

func (o onDeleteOutcome) observation(scenario string) Observation {
	return Observation{Scenario: scenario, Capability: "ORM-005", Operation: "unlink", Result: o.String()}
}

// m2oLinkState reduces a read many2one value to whether the link is cleared or
// still points at a record. Both sides answer False for an empty many2one
// (false, null, 0, [] or {id: 0} depending on the serializer).
func m2oLinkState(value interface{}) string {
	switch typed := value.(type) {
	case nil:
		return "cleared"
	case bool:
		if !typed {
			return "cleared"
		}
		return "linked"
	case float64:
		if typed == 0 {
			return "cleared"
		}
		return "linked"
	case int:
		if typed == 0 {
			return "cleared"
		}
		return "linked"
	case int64:
		if typed == 0 {
			return "cleared"
		}
		return "linked"
	case []interface{}:
		if len(typed) == 0 || asInt64(typed[0]) == 0 {
			return "cleared"
		}
		return "linked"
	case map[string]interface{}:
		if asInt64(typed["id"]) == 0 {
			return "cleared"
		}
		return "linked"
	default:
		return fmt.Sprintf("unknown:%T", value)
	}
}

// orm005aChildFate reports whether a child survived a parent unlink and, if it
// did, the state of its many2one link to the now-deleted parent.
func (h *diffHarness) orm005aChildFate(t *testing.T, side, model string, childID int64, linkField string) string {
	t.Helper()
	if !h.x2mExists(t, side, model, childID) {
		return "deleted"
	}
	result, class := h.x2mExecute(t, side, model, "read", []interface{}{
		[]interface{}{childID}, []interface{}{linkField},
	})
	if class != nil {
		return "kept read-error=" + class.Name
	}
	records, ok := result.([]interface{})
	if !ok || len(records) != 1 {
		return "kept read-shape-error"
	}
	record, _ := records[0].(map[string]interface{})
	return "kept link=" + m2oLinkState(record[linkField])
}

// orm005aUnlinkSaleOrderParent builds a draft sale.order with one line, unlinks
// the order, and reports the fate of both. The reference declares
// sale.order.line.order_id ondelete='cascade'.
func (h *diffHarness) orm005aUnlinkSaleOrderParent(t *testing.T, side string) onDeleteOutcome {
	t.Helper()
	out := onDeleteOutcome{}
	stamp := time.Now().UnixNano()

	pid, class := h.x2mCreate(t, side, "res.partner", map[string]interface{}{
		"name": fmt.Sprintf("%s-CASCADE-P-%d", orm005aMarker, stamp), "is_company": true,
	})
	if class != nil {
		out.SetupErr = "partner:" + class.Name
		return out
	}
	defer h.deleteModelRPC(t, side, "res.partner", pid)

	lineName := fmt.Sprintf("%s-CASCADE-L-%d", orm005aMarker, stamp)
	oid, class := h.x2mCreate(t, side, "sale.order", map[string]interface{}{
		"partner_id": pid,
		"order_line": []interface{}{[]interface{}{0, 0, map[string]interface{}{"name": lineName}}},
	})
	if class != nil {
		out.SetupErr = "sale.order:" + class.Name
		return out
	}
	parentDeleted := false
	defer func() {
		if !parentDeleted {
			h.deleteModelRPC(t, side, "sale.order", oid)
		}
	}()

	lineIDs, class := h.x2mReadFieldIDs(t, side, "sale.order", oid, "order_line")
	if class != nil || len(lineIDs) == 0 {
		out.SetupErr = fmt.Sprintf("order_line read: class=%v ids=%v", class, lineIDs)
		return out
	}
	lineID := lineIDs[0]
	if !h.x2mExists(t, side, "sale.order.line", lineID) {
		out.SetupErr = "line missing before unlink"
		return out
	}

	if _, class := h.x2mExecute(t, side, "sale.order", "unlink", []interface{}{[]interface{}{oid}}); class != nil {
		out.UnlinkErr = class.Name
		return out
	}
	parentDeleted = true
	out.Parent = x2mFate(h.x2mExists(t, side, "sale.order", oid))
	out.Child = h.orm005aChildFate(t, side, "sale.order.line", lineID, "order_id")
	return out
}

// orm005aUnlinkPartnerParent builds a parent partner and a child contact linked
// to it via res.partner.parent_id, unlinks the parent, and reports the fate of
// both. The reference declares res.partner.parent_id ondelete='set null'.
func (h *diffHarness) orm005aUnlinkPartnerParent(t *testing.T, side string) onDeleteOutcome {
	t.Helper()
	out := onDeleteOutcome{}
	stamp := time.Now().UnixNano()

	parentID, class := h.x2mCreate(t, side, "res.partner", map[string]interface{}{
		"name": fmt.Sprintf("%s-SETNULL-P-%d", orm005aMarker, stamp), "is_company": true,
	})
	if class != nil {
		out.SetupErr = "parent:" + class.Name
		return out
	}
	parentDeleted := false
	defer func() {
		if !parentDeleted {
			h.deleteModelRPC(t, side, "res.partner", parentID)
		}
	}()

	childID, class := h.x2mCreate(t, side, "res.partner", map[string]interface{}{
		"name": fmt.Sprintf("%s-SETNULL-C-%d", orm005aMarker, stamp), "parent_id": parentID,
	})
	if class != nil {
		out.SetupErr = "child:" + class.Name
		return out
	}
	defer h.deleteModelRPC(t, side, "res.partner", childID)
	if !h.x2mExists(t, side, "res.partner", childID) {
		out.SetupErr = "child missing before unlink"
		return out
	}

	if _, class := h.x2mExecute(t, side, "res.partner", "unlink", []interface{}{[]interface{}{parentID}}); class != nil {
		out.UnlinkErr = class.Name
		return out
	}
	parentDeleted = true
	out.Parent = x2mFate(h.x2mExists(t, side, "res.partner", parentID))
	out.Child = h.orm005aChildFate(t, side, "res.partner", childID, "parent_id")
	return out
}

// assertOnDeleteOutcome pins each side's measured outcome, then compares the
// two with the harness's Compare so a difference is surfaced. When the pins
// agree it asserts equivalence; when they deliberately differ it records the
// divergence with its reason instead of failing.
func assertOnDeleteOutcome(t *testing.T, scenario, godoDeclared string, godo onDeleteOutcome, wantGodo string, ref onDeleteOutcome, wantRef, divergenceReason string) {
	t.Helper()
	t.Logf("%s: godo declares ondelete=%q; godo observed {%s}; reference observed {%s}",
		scenario, godoDeclared, godo.String(), ref.String())
	if got := godo.String(); got != wantGodo {
		t.Errorf("%s: godo observed %q, want %q", scenario, got, wantGodo)
	}
	if got := ref.String(); got != wantRef {
		t.Errorf("%s: pinned reference observed %q, want %q", scenario, got, wantRef)
	}

	err := Compare(ref.observation(scenario), godo.observation(scenario), Options{IgnoreErrorMessage: true})
	if wantGodo == wantRef {
		if err != nil {
			t.Errorf("%s: both sides pinned equal but Compare reports a difference:\n%v", scenario, err)
			return
		}
		t.Logf("equivalent: %s", scenario)
		return
	}
	if err == nil {
		t.Errorf("%s: both sides pinned as a divergence but Compare found them equal", scenario)
		return
	}
	t.Logf("RECORDED DIVERGENCE %s: godo {%s} vs pinned reference {%s}: %s",
		scenario, godo.String(), ref.String(), divergenceReason)
}

// orm005aSweep removes every ZQ7ORM005A record on both sides, so an interrupted
// run cannot leave a parent or child behind. Deletion order respects the
// foreign keys: orders (and their cascaded lines) first, then stray lines, then
// partners.
func (h *diffHarness) orm005aSweep(t *testing.T, marker string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	saved := h.ctx
	h.ctx = ctx
	defer func() { h.ctx = saved }()

	for _, side := range []string{"godo", "reference"} {
		partnerIDs := h.x2mSearchIDs(t, side, "res.partner", []interface{}{[]interface{}{"name", "ilike", marker}})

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
		for _, pid := range partnerIDs {
			h.deleteModelRPC(t, side, "res.partner", pid)
		}
	}
}
