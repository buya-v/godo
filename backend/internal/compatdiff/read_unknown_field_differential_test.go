package compatdiff

import (
	"fmt"
	"testing"
	"time"
)

// TestDifferentialReadUnknownFieldErrors closes ORM-002's read x errors cell.
//
// A read whose projection names a field the model does not declare is a caller
// error: the pinned Odoo 18 reference raises builtins.ValueError
// ("Invalid field '<field>' on model '<model>'") and error.code 200. godo used
// to drop the unknown field silently and return the same record as a read of
// the known fields alone, so a client that mistyped a field name could not
// tell "does not exist" from "is empty".
//
// The two databases hold unrelated ids, so the test creates one ZQ7-marked
// res.partner on each side and reads that side's own id. A control read of
// only the declared name field must succeed on both sides, so the test cannot
// pass by refusing every read. The comparison is the error class and code, not
// the message text: the reference formats the field and model into the string
// and Go's %q quoting is deliberately its own (ORM-006g).
func TestDifferentialReadUnknownFieldErrors(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	sweep := func() { h.sweepReadUnknownFieldPartners(t) }
	sweep()
	t.Cleanup(sweep)

	stamp := time.Now().UnixNano()
	run := func(t *testing.T, side string) *rpcErrorClass {
		t.Helper()
		marker := fmt.Sprintf("%s%s-%d", readUnknownFieldMarker, side, stamp)
		id := h.createModelRPC(t, side, partnerModel, map[string]interface{}{"name": marker})

		control, _, err := h.executeReadUnknownField(t, side, "read",
			[]interface{}{[]interface{}{id}, []interface{}{"name"}})
		if err != nil {
			t.Fatalf("%s control read transport error: %v", side, err)
		}
		records := asRecordList(t, side+" control read", control)
		if len(records) != 1 || records[0]["name"] != marker {
			t.Fatalf("%s control read of a declared field returned %v, want one record named %q", side, records, marker)
		}

		_, class, err := h.executeReadUnknownField(t, side, "read",
			[]interface{}{[]interface{}{id}, []interface{}{"name", readUnknownFieldName}})
		if err != nil {
			t.Fatalf("%s unknown-field read transport error: %v", side, err)
		}
		t.Logf("%s read with undeclared field %q: class=%v code=%v message=%q",
			side, readUnknownFieldName, nameOf(class), codeOf(class), messageOf(class))
		return class
	}

	godo := run(t, "godo")
	reference := run(t, "reference")

	if reference == nil {
		t.Fatalf("the pinned reference accepted a read naming undeclared field %q", readUnknownFieldName)
	}
	if reference.Name != "builtins.ValueError" {
		t.Fatalf("the pinned reference raises %q, not builtins.ValueError", reference.Name)
	}
	if reference.Code != 200 {
		t.Fatalf("the pinned reference answers error.code %d, not 200", reference.Code)
	}
	if godo == nil {
		t.Fatalf("godo accepted a read naming undeclared field %q; the reference refuses it with %s",
			readUnknownFieldName, reference.Name)
	}
	if godo.Name != reference.Name {
		t.Errorf("error class diverges: godo %q vs reference %q", godo.Name, reference.Name)
	}
	if godo.Code != reference.Code {
		t.Errorf("error.code diverges: godo %d vs reference %d", godo.Code, reference.Code)
	}
	if godo.Name == reference.Name && godo.Code == reference.Code {
		t.Logf("equivalent: both sides refuse an undeclared read field with %s (error.code %d)", godo.Name, godo.Code)
	}
}

// readUnknownFieldName is a field no godo model declares.
const readUnknownFieldName = "definitely_not_a_field"

// readUnknownFieldMarker tags every record this test creates so the sweep can
// remove leftovers from an interrupted run.
const readUnknownFieldMarker = "ZQ7ORM002D"

// executeReadUnknownField runs one execute_kw call on the chosen side without
// collapsing a domain error into a Go error, so the error class is comparable.
func (h *diffHarness) executeReadUnknownField(t *testing.T, side, method string, args []interface{}) (interface{}, *rpcErrorClass, error) {
	t.Helper()
	if side == "godo" {
		return h.godoExecuteKW(t, partnerModel, method, args, nil)
	}
	return h.odooExecuteKW(t, partnerModel, method, args, nil)
}

// sweepReadUnknownFieldPartners removes every ZQ7ORM002D partner this test may
// have left on either side.
func (h *diffHarness) sweepReadUnknownFieldPartners(t *testing.T) {
	t.Helper()
	domain := []interface{}{[]interface{}{"name", "ilike", readUnknownFieldMarker + "%"}}
	for _, side := range []string{"godo", "reference"} {
		ids := h.searchIDsModel(t, side, partnerModel, domain)
		for _, id := range ids {
			h.deleteModelRPC(t, side, partnerModel, id)
		}
	}
}

func nameOf(c *rpcErrorClass) string {
	if c == nil {
		return "<none>"
	}
	return c.Name
}

func codeOf(c *rpcErrorClass) int {
	if c == nil {
		return 0
	}
	return c.Code
}

func messageOf(c *rpcErrorClass) string {
	if c == nil {
		return ""
	}
	return c.Message
}
