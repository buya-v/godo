package compatdiff

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// Differential check for ORM-002: an empty char/text/html value must read back
// as false, matching the Odoo 18 reference. godo's REST layer stores a JSON
// null as SQL NULL, and godo's JSON-RPC read already normalises NULL to false.
// A literal "" is a real empty string on both systems and also reads as "".
//
// This pins the contract the React form now relies on: buildSubmitValues sends
// null (not "") for an empty char/text widget, so the column stays NULL and the
// JSON-RPC read reports false instead of "". The reference behaves the same way
// whether the empty field is omitted, sent as false, or left to the column
// default, so this test sends the values each client actually uses (godo REST
// null, reference False).
func TestEmptyCharTextReadDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping empty-text differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Skipf("Odoo reference database %q is not reachable or admin login failed: %v; "+
			"set ODOO_REFERENCE_APPS_DB to a database with the sales module installed", refDB, err)
	}
	var fieldInfo map[string]interface{}
	if err := h.odoo.ExecuteKW(ctx, "sale.order", "fields_get",
		[]interface{}{[]interface{}{"note", "origin"}}, nil, &fieldInfo); err != nil {
		t.Skipf("Odoo reference database %q has no sale.order model (%v); "+
			"set ODOO_REFERENCE_APPS_DB to a database with the sales module installed", refDB, err)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	customer := "ZQ7ORM002-Customer-" + suffix

	var gPartner, oPartner, gNullOrder, oNullOrder, gEmptyOrder, oEmptyOrder int64
	t.Cleanup(func() {
		// The test context is canceled by the time cleanups run, so use a fresh
		// one to actually remove the seeded records.
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx

		// Orders before the partner they point at.
		for _, record := range []struct {
			model string
			id    int64
		}{
			{"sale.order", gNullOrder}, {"sale.order", gEmptyOrder}, {"res.partner", gPartner},
		} {
			if record.id != 0 {
				h.godoDeleteModel(t, record.model, record.id)
			}
		}
		for _, record := range []struct {
			model string
			id    int64
		}{
			{"sale.order", oNullOrder}, {"sale.order", oEmptyOrder}, {"res.partner", oPartner},
		} {
			if record.id != 0 {
				h.odooUnlinkModel(t, record.model, record.id)
			}
		}
	})

	gPartner = h.godoCreate(t, map[string]interface{}{"name": customer})
	oPartner = h.odooCreate(t, map[string]interface{}{"name": customer})

	// Case 1: the client leaves the widgets untouched. The Odoo web client
	// sends False; godo's REST form now sends null. Both must store NULL and
	// read False, for an html field (note) and a char field (origin).
	gNullOrder = h.godoCreateModel(t, "sale.order", map[string]interface{}{
		"name": "ZQ7ORM002-SO-NULL-" + suffix, "partner_id": gPartner,
		"note": nil, "origin": nil,
	})
	oNullOrder = h.odooCreateModel(t, "sale.order", map[string]interface{}{
		"partner_id": oPartner, "note": false, "origin": false,
	})

	for _, field := range []string{"note", "origin"} {
		godoValue := h.jsonrpcRead(t, "godo", "sale.order", gNullOrder, field)
		odooValue := h.jsonrpcRead(t, "odoo", "sale.order", oNullOrder, field)
		if godoValue != false {
			t.Errorf("godo %s (null on write) = %#v, want false: NULL must read as False like the reference", field, godoValue)
		}
		if odooValue != false {
			t.Errorf("reference %s (False on write) = %#v, want false", field, odooValue)
		}
	}

	// Case 2: a literal empty string is a real value and both systems preserve
	// it. We deliberately do not fold "" into NULL on write, so the two sides
	// stay identical for a client that genuinely sends "".
	gEmptyOrder = h.godoCreateModel(t, "sale.order", map[string]interface{}{
		"name": "ZQ7ORM002-SO-EMPTY-" + suffix, "partner_id": gPartner, "note": "",
	})
	oEmptyOrder = h.odooCreateModel(t, "sale.order", map[string]interface{}{
		"partner_id": oPartner, "note": "",
	})

	godoEmpty := h.jsonrpcRead(t, "godo", "sale.order", gEmptyOrder, "note")
	odooEmpty := h.jsonrpcRead(t, "odoo", "sale.order", oEmptyOrder, "note")
	if godoEmpty != "" {
		t.Errorf("godo note (empty string on write) = %#v, want \"\": a literal empty string is not NULL", godoEmpty)
	}
	if odooEmpty != "" {
		t.Errorf("reference note (empty string on write) = %#v, want \"\"", odooEmpty)
	}
}

// jsonrpcRead reads a single field through the object execute_kw wire and
// returns the raw decoded value, so a bool false can be told apart from nil or
// an empty string.
func (h *diffHarness) jsonrpcRead(t *testing.T, side, model string, id int64, field string) interface{} {
	t.Helper()
	args := []interface{}{[]interface{}{id}, []interface{}{field}}

	var (
		raw   interface{}
		class *rpcErrorClass
		err   error
	)
	if side == "godo" {
		raw, class, err = h.godoExecuteKW(t, model, "read", args, nil)
	} else {
		raw, class, err = h.odooExecuteKW(t, model, "read", args, nil)
	}
	if err != nil {
		t.Fatalf("%s read %s %d failed: %v", side, model, id, err)
	}
	if class != nil {
		t.Fatalf("%s read %s %d returned JSON-RPC error %s", side, model, id, class.Name)
	}

	rows, ok := raw.([]interface{})
	if !ok || len(rows) != 1 {
		t.Fatalf("%s read %s %d returned %T, want one row", side, model, id, raw)
	}
	row, ok := rows[0].(map[string]interface{})
	if !ok {
		t.Fatalf("%s read %s %d row is %T, want object", side, model, id, rows[0])
	}
	return row[field]
}
