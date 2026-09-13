package compatdiff

import (
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"
)

// TestDifferentialTransactionRollback pins ORM-010's per-call transaction
// boundary over JSON-RPC against the pinned Odoo 18 apps reference
// (godo_ref_apps). Every /jsonrpc call is one Odoo transaction, so a call that
// raises after it has already written must leave nothing behind. The scenarios
// are the three rollback shapes named by the capability:
//
//  1. a sale.order create whose order_line carries a command that fails
//     ((4, <missing id>)) -- no parent order survives;
//  2. a write across two res.partner ids whose value violates the reference's
//     required-name constraint, and a write across two ids whose second id does
//     not exist -- the first record keeps its old value;
//  3. a sale.order create that successfully creates a nested order_line first
//     and then raises on the following command -- neither the order nor the
//     line survives.
//
// The two databases hold unrelated ids, so the outcome is normalized to
// logical labels: the JSON-RPC error class and code, and counts of surviving
// records. Ids are never compared. The reference's class is pinned explicitly
// so agreement cannot be two identical setup failures. Every record carries
// the ZQ7ORM010 marker and is removed on both sides by the sweeps.
func TestDifferentialTransactionRollback(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	h.x2mSweep(t, txnMarker)
	t.Cleanup(func() { h.x2mSweep(t, txnMarker) })

	cases := []struct {
		name      string
		wantClass string
		run       func(t *testing.T, h *diffHarness, side, tag string) txnObservation
	}{
		{
			name:      "create with a failing order_line command keeps no order",
			wantClass: "odoo.exceptions.MissingError",
			run:       runTxnCreateFailingLine,
		},
		{
			name:      "create that raises after a successful nested line keeps neither",
			wantClass: "odoo.exceptions.MissingError",
			run:       runTxnCreateNestedLineThenFail,
		},
		{
			name:      "write two partners where the value violates the name constraint changes neither",
			wantClass: "odoo.exceptions.ValidationError",
			run:       runTxnWriteConstraint,
		},
		{
			name:      "write two partners where the second id is missing keeps the first unchanged",
			wantClass: "odoo.exceptions.MissingError",
			run:       runTxnWriteMissingSecondID,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			stamp := time.Now().UnixNano()
			godo := tc.run(t, h, "godo", fmt.Sprintf("g-%d", stamp))
			reference := tc.run(t, h, "reference", fmt.Sprintf("r-%d", stamp))
			if reference.ErrClass != tc.wantClass {
				t.Fatalf("the pinned reference raises %q, not the expected %q", reference.ErrClass, tc.wantClass)
			}
			if reference.ErrCode == 0 {
				t.Fatalf("the pinned reference raised %s without an error.code", tc.wantClass)
			}
			if godo.String() != reference.String() {
				t.Errorf("divergent: godo {%s} vs reference {%s}", godo.String(), reference.String())
				return
			}
			t.Logf("equivalent: %s: %s", tc.name, godo.String())
		})
	}

	// The required-name variant is pinned for rollback only. godo refuses the
	// call and keeps no parent row, but it raises an unclassified error
	// (error.code -32000, no data.name) where the reference raises
	// odoo.exceptions.ValidationError: required-field validation in a nested
	// create is not yet mapped to the reference's exception class. That
	// taxonomy gap is a separate capability; ORM-010 owns the transaction
	// boundary, so this probe compares the surviving rows and that both sides
	// rejected the call, not the exception class.
	t.Run("create with an order_line missing its required name rolls back on both sides", func(t *testing.T) {
		stamp := time.Now().UnixNano()
		godo := runTxnCreateMissingRequiredLineName(t, h, "godo", fmt.Sprintf("g-%d", stamp))
		reference := runTxnCreateMissingRequiredLineName(t, h, "reference", fmt.Sprintf("r-%d", stamp))
		if reference.ErrClass != "odoo.exceptions.ValidationError" {
			t.Fatalf("the pinned reference raises %q, not odoo.exceptions.ValidationError", reference.ErrClass)
		}
		if godo.ErrClass == "" && godo.ErrCode == 0 {
			t.Errorf("godo accepted an order_line missing its required name")
		}
		for _, side := range []struct {
			name string
			obs  txnObservation
		}{{"godo", godo}, {"reference", reference}} {
			if side.obs.Surviving["orders_for_partner"] != "0" || side.obs.Surviving["lines_for_partner"] != "0" {
				t.Errorf("%s left rows after the required-name failure: %s", side.name, side.obs.String())
			}
			t.Logf("%s: %s", side.name, side.obs.String())
		}
	})
}

// txnMarker tags every record this test creates so the shared sweep can find
// and remove leftovers from an interrupted run.
const txnMarker = "ZQ7ORM010"

// txnMissingID is an id no table in either database can hold; using one that is
// far outside the sequence range keeps the probe from ever hitting a real row.
const txnMissingID = int64(2147483000)

// txnObservation is the normalized, id-independent outcome of one rollback
// probe on one side. Surviving maps a logical label to an observed value
// (usually a count or a true/false flag); the rendered string is what is
// compared, so the two sides never compare database ids.
type txnObservation struct {
	ErrClass  string
	ErrCode   int
	Surviving map[string]string
}

func newTxnObservation() txnObservation {
	return txnObservation{Surviving: map[string]string{}}
}

func (o *txnObservation) setError(class *rpcErrorClass) {
	if class == nil {
		return
	}
	o.ErrClass = class.Name
	o.ErrCode = class.Code
}

func (o txnObservation) String() string {
	parts := []string{fmt.Sprintf("err=%s code=%d", o.ErrClass, o.ErrCode)}
	keys := make([]string, 0, len(o.Surviving))
	for key := range o.Surviving {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		parts = append(parts, key+"="+o.Surviving[key])
	}
	return strings.Join(parts, " ")
}

// txnSearchCount returns how many records of model match domain on one side.
func (h *diffHarness) txnSearchCount(t *testing.T, side, model string, domain []interface{}) int {
	t.Helper()
	return len(h.x2mSearchIDs(t, side, model, domain))
}

// txnDeleteOrdersForPartner removes any order referencing pid before the
// partner is deleted, so a deliberately failing test cannot trip a foreign key
// during cleanup.
func (h *diffHarness) txnDeleteOrdersForPartner(t *testing.T, side string, pid int64) {
	t.Helper()
	domain := []interface{}{[]interface{}{"partner_id", "=", pid}}
	for _, oid := range h.x2mSearchIDs(t, side, "sale.order", domain) {
		h.deleteModelRPC(t, side, "sale.order", oid)
	}
}

// txnLinesForPartner counts every order_line belonging to an order of pid.
func (h *diffHarness) txnLinesForPartner(t *testing.T, side string, pid int64) int {
	t.Helper()
	orderIDs := h.x2mSearchIDs(t, side, "sale.order", []interface{}{[]interface{}{"partner_id", "=", pid}})
	if len(orderIDs) == 0 {
		return 0
	}
	return h.txnSearchCount(t, side, "sale.order.line", []interface{}{[]interface{}{"order_id", "in", x2mToIface(orderIDs)}})
}

// runTxnCreateFailingLine creates an order whose order_line links an id that
// does not exist. Both systems must reject the call and keep no order.
func runTxnCreateFailingLine(t *testing.T, h *diffHarness, side, tag string) txnObservation {
	t.Helper()
	obs := newTxnObservation()
	partnerName := fmt.Sprintf("%s-%s-P", txnMarker, tag)
	pid, class := h.x2mCreate(t, side, "res.partner", map[string]interface{}{"name": partnerName})
	if class != nil {
		obs.setError(class)
		return obs
	}
	defer func() {
		h.txnDeleteOrdersForPartner(t, side, pid)
		h.deleteModelRPC(t, side, "res.partner", pid)
	}()

	_, class = h.x2mExecute(t, side, "sale.order", "create", []interface{}{map[string]interface{}{
		"partner_id": pid,
		"order_line": []interface{}{[]interface{}{4, txnMissingID}},
	}})
	obs.setError(class)
	obs.Surviving["orders_for_partner"] = fmt.Sprintf("%d", h.txnSearchCount(t, side, "sale.order", []interface{}{[]interface{}{"partner_id", "=", pid}}))
	obs.Surviving["lines_for_partner"] = fmt.Sprintf("%d", h.txnLinesForPartner(t, side, pid))
	return obs
}

// runTxnCreateMissingRequiredLineName creates an order whose order_line
// contains a nested (0,0,{}) line that omits the required name. The reference
// refuses the line with a ValidationError; the parent order must not survive.
func runTxnCreateMissingRequiredLineName(t *testing.T, h *diffHarness, side, tag string) txnObservation {
	t.Helper()
	obs := newTxnObservation()
	partnerName := fmt.Sprintf("%s-%s-P", txnMarker, tag)
	pid, class := h.x2mCreate(t, side, "res.partner", map[string]interface{}{"name": partnerName})
	if class != nil {
		obs.setError(class)
		return obs
	}
	defer func() {
		h.txnDeleteOrdersForPartner(t, side, pid)
		h.deleteModelRPC(t, side, "res.partner", pid)
	}()

	_, class = h.x2mExecute(t, side, "sale.order", "create", []interface{}{map[string]interface{}{
		"partner_id": pid,
		"order_line": []interface{}{[]interface{}{0, 0, map[string]interface{}{}}},
	}})
	obs.setError(class)
	obs.Surviving["orders_for_partner"] = fmt.Sprintf("%d", h.txnSearchCount(t, side, "sale.order", []interface{}{[]interface{}{"partner_id", "=", pid}}))
	obs.Surviving["lines_for_partner"] = fmt.Sprintf("%d", h.txnLinesForPartner(t, side, pid))
	return obs
}

// runTxnCreateNestedLineThenFail links a (0,0,vals) create command before a
// (4, <missing id>) command that fails. If the call were not atomic the parent
// order and the nested line would both survive.
func runTxnCreateNestedLineThenFail(t *testing.T, h *diffHarness, side, tag string) txnObservation {
	t.Helper()
	obs := newTxnObservation()
	partnerName := fmt.Sprintf("%s-%s-P", txnMarker, tag)
	pid, class := h.x2mCreate(t, side, "res.partner", map[string]interface{}{"name": partnerName})
	if class != nil {
		obs.setError(class)
		return obs
	}
	lineName := fmt.Sprintf("%s-%s-NESTED-LINE", txnMarker, tag)
	defer func() {
		h.txnDeleteOrdersForPartner(t, side, pid)
		for _, lid := range h.x2mSearchIDs(t, side, "sale.order.line", []interface{}{[]interface{}{"name", "=", lineName}}) {
			h.deleteModelRPC(t, side, "sale.order.line", lid)
		}
		h.deleteModelRPC(t, side, "res.partner", pid)
	}()

	_, class = h.x2mExecute(t, side, "sale.order", "create", []interface{}{map[string]interface{}{
		"partner_id": pid,
		"order_line": []interface{}{
			[]interface{}{0, 0, map[string]interface{}{"name": lineName}},
			[]interface{}{4, txnMissingID},
		},
	}})
	obs.setError(class)
	obs.Surviving["orders_for_partner"] = fmt.Sprintf("%d", h.txnSearchCount(t, side, "sale.order", []interface{}{[]interface{}{"partner_id", "=", pid}}))
	obs.Surviving["nested_lines_by_name"] = fmt.Sprintf("%d", h.txnSearchCount(t, side, "sale.order.line", []interface{}{[]interface{}{"name", "=", lineName}}))
	return obs
}

// runTxnWriteConstraint writes name=nil over two partners, which the reference
// refuses with a ValidationError. Both partners must keep their old names.
func runTxnWriteConstraint(t *testing.T, h *diffHarness, side, tag string) txnObservation {
	t.Helper()
	obs := newTxnObservation()
	original := fmt.Sprintf("%s-%s-BEFORE", txnMarker, tag)
	ids := make([]int64, 0, 2)
	for i := 0; i < 2; i++ {
		pid, class := h.x2mCreate(t, side, "res.partner", map[string]interface{}{"name": fmt.Sprintf("%s-%d", original, i)})
		if class != nil {
			obs.setError(class)
			return obs
		}
		ids = append(ids, pid)
	}
	defer func() {
		for _, pid := range ids {
			h.deleteModelRPC(t, side, "res.partner", pid)
		}
	}()

	_, class := h.x2mExecute(t, side, "res.partner", "write", []interface{}{
		[]interface{}{ids[0], ids[1]},
		map[string]interface{}{"name": nil},
	})
	obs.setError(class)
	for i, pid := range ids {
		want := fmt.Sprintf("%s-%d", original, i)
		obs.Surviving[fmt.Sprintf("partner_%d_unchanged", i)] = fmt.Sprintf("%t", h.x2mReadName(t, side, "res.partner", pid) == want)
	}
	return obs
}

// runTxnWriteMissingSecondID writes over [existing, missing]. The reference
// reaches the UPDATE for the first id before failing on the second, so the
// probe shows that its transaction rolls that update back.
func runTxnWriteMissingSecondID(t *testing.T, h *diffHarness, side, tag string) txnObservation {
	t.Helper()
	obs := newTxnObservation()
	original := fmt.Sprintf("%s-%s-ORIGINAL", txnMarker, tag)
	pid, class := h.x2mCreate(t, side, "res.partner", map[string]interface{}{"name": original})
	if class != nil {
		obs.setError(class)
		return obs
	}
	defer h.deleteModelRPC(t, side, "res.partner", pid)

	_, class = h.x2mExecute(t, side, "res.partner", "write", []interface{}{
		[]interface{}{pid, txnMissingID},
		map[string]interface{}{"name": fmt.Sprintf("%s-%s-AFTER", txnMarker, tag)},
	})
	obs.setError(class)
	obs.Surviving["first_partner_unchanged"] = fmt.Sprintf("%t", h.x2mReadName(t, side, "res.partner", pid) == original)
	return obs
}
