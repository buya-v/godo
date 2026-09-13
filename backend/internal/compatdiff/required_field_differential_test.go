package compatdiff

import (
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"
)

// TestDifferentialRequiredFieldErrors pins ORM-002's missing-required-field
// failure against the pinned Odoo 18 apps reference (godo_ref_apps). The
// reference records a create or write that leaves a required field unset as
// odoo.exceptions.ValidationError with error.code 200 and a specific message;
// godo used to answer an unclassified -32000. It used to be recorded as a
// leftover gap in the ORM-010 row, whose required-name variant only compared
// rollback because the taxonomy did not exist yet.
//
// Three shapes are compared on both systems, each over /jsonrpc execute_kw:
//
//  1. a sale.order create whose order_line carries (0,0,{}) -- the nested line
//     omits its required name, so the reference raises the generic
//     "mandatory field is not set" ValidationError naming
//     sale.order.line.name;
//  2. a top-level res.partner create with no name -- the reference's own
//     check_name raises "Contacts require a name";
//  3. a write setting res.partner.name to False -- the same check_name.
//
// The comparison is the exception class (data.name), error.code and
// error.data.message, all of which are part of the wire contract an Odoo
// client branches on. The two databases hold unrelated ids, so no id is
// compared. The reference's class and code are asserted explicitly so
// agreement cannot be two identical setup failures. Every record carries the
// ZQ7ORM002 marker and is removed on both sides by the sweeps.
func TestDifferentialRequiredFieldErrors(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	h.x2mSweep(t, requiredFieldMarker)
	t.Cleanup(func() { h.x2mSweep(t, requiredFieldMarker) })

	cases := []struct {
		name string
		run  func(t *testing.T, h *diffHarness, side, tag string) requiredFieldObservation
	}{
		{"nested sale.order line omits its required name", runRequiredNestedLineName},
		{"top-level partner create omits its required name", runRequiredPartnerCreateName},
		{"partner write clears its required name", runRequiredPartnerWriteName},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			stamp := time.Now().UnixNano()
			godo := tc.run(t, h, "godo", fmt.Sprintf("g-%d", stamp))
			reference := tc.run(t, h, "reference", fmt.Sprintf("r-%d", stamp))
			if reference.Class != "odoo.exceptions.ValidationError" {
				t.Fatalf("the pinned reference raises %q, not odoo.exceptions.ValidationError", reference.Class)
			}
			if reference.Code != 200 {
				t.Fatalf("the pinned reference answers error.code %d, not 200", reference.Code)
			}
			if godo.Class != reference.Class {
				t.Errorf("class diverges: godo %q vs reference %q", godo.Class, reference.Class)
			}
			if godo.Code != reference.Code {
				t.Errorf("error.code diverges: godo %d vs reference %d", godo.Code, reference.Code)
			}
			if godo.Message != reference.Message {
				t.Errorf("message diverges:\ngodo      %q\nreference %q", godo.Message, reference.Message)
			}
			if godo.String() != reference.String() {
				t.Errorf("outcome diverges: godo {%s} vs reference {%s}", godo.String(), reference.String())
				return
			}
			t.Logf("equivalent: %s: %s", tc.name, godo.String())
		})
	}
}

// requiredFieldMarker tags every record this test creates so the shared sweep
// can find and remove leftovers from an interrupted run.
const requiredFieldMarker = "ZQ7ORM002"

// requiredFieldObservation is the normalized, id-independent outcome of one
// required-field probe on one side: the JSON-RPC error class, code and message,
// plus the logical labels that show the rejected call left nothing behind.
type requiredFieldObservation struct {
	Class     string
	Code      int
	Message   string
	Surviving map[string]string
}

func newRequiredFieldObservation() requiredFieldObservation {
	return requiredFieldObservation{Surviving: map[string]string{}}
}

func (o *requiredFieldObservation) setError(class *rpcErrorClass) {
	if class == nil {
		return
	}
	o.Class = class.Name
	o.Code = class.Code
	o.Message = class.Message
}

func (o requiredFieldObservation) String() string {
	parts := []string{fmt.Sprintf("err=%s code=%d msg=%q", o.Class, o.Code, o.Message)}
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

// runRequiredNestedLineName creates an order whose order_line contains a nested
// (0,0,{}) line with no name. The reference refuses the line and keeps no
// order; the surviving counts prove the parent did not persist either.
func runRequiredNestedLineName(t *testing.T, h *diffHarness, side, tag string) requiredFieldObservation {
	t.Helper()
	obs := newRequiredFieldObservation()
	pid, class := h.x2mCreate(t, side, "res.partner", map[string]interface{}{
		"name": fmt.Sprintf("%s-%s-P", requiredFieldMarker, tag)})
	if class != nil {
		obs.setError(class)
		return obs
	}
	defer func() {
		for _, oid := range h.x2mSearchIDs(t, side, "sale.order", []interface{}{[]interface{}{"partner_id", "=", pid}}) {
			h.deleteModelRPC(t, side, "sale.order", oid)
		}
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

// runRequiredPartnerCreateName creates a res.partner with no name, which the
// reference's check_name refuses. Nothing should be created.
func runRequiredPartnerCreateName(t *testing.T, h *diffHarness, side, tag string) requiredFieldObservation {
	t.Helper()
	obs := newRequiredFieldObservation()
	// A unique, non-name field so a side that wrongly accepts the create can be
	// found and removed by the defer.
	email := fmt.Sprintf("%s-%s-noname@example.test", requiredFieldMarker, tag)
	_, class := h.x2mCreate(t, side, "res.partner", map[string]interface{}{"email": email})
	obs.setError(class)
	defer func() {
		for _, pid := range h.x2mSearchIDs(t, side, "res.partner", []interface{}{[]interface{}{"email", "=", email}}) {
			h.deleteModelRPC(t, side, "res.partner", pid)
		}
	}()
	obs.Surviving["partners_created"] = fmt.Sprintf("%d", len(h.x2mSearchIDs(t, side, "res.partner", []interface{}{[]interface{}{"email", "=", email}})))
	return obs
}

// runRequiredPartnerWriteName creates a named partner and clears its name. The
// reference refuses the write; the name must be unchanged and the partner
// removed afterwards.
func runRequiredPartnerWriteName(t *testing.T, h *diffHarness, side, tag string) requiredFieldObservation {
	t.Helper()
	obs := newRequiredFieldObservation()
	name := fmt.Sprintf("%s-%s-W", requiredFieldMarker, tag)
	pid, class := h.x2mCreate(t, side, "res.partner", map[string]interface{}{"name": name})
	if class != nil {
		obs.setError(class)
		return obs
	}
	defer h.deleteModelRPC(t, side, "res.partner", pid)

	_, class = h.x2mExecute(t, side, "res.partner", "write", []interface{}{
		[]interface{}{pid},
		map[string]interface{}{"name": false},
	})
	obs.setError(class)
	obs.Surviving["name_unchanged"] = fmt.Sprintf("%t", h.x2mReadName(t, side, "res.partner", pid) == name)
	return obs
}
