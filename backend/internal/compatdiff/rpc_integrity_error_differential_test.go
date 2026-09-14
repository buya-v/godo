package compatdiff

import (
	"testing"
)

// TestDifferentialRPCIntegrityErrors pins RPC-001's classification of the
// PostgreSQL integrity errors the reference converts in
// odoo/service/model.py _as_validation_error. Before this slice godo answered
// every one of them with the generic -32000 "Server error" envelope and leaked
// the driver's SQL text to the client; the reference answers code 200
// "Odoo Server Error" with data.name odoo.exceptions.ValidationError and a
// message built from the SQLSTATE. All four codes the reference converts are
// pinned against the pinned Odoo 18 apps reference (godo_ref_apps):
//
//  1. 23502 not_null_violation -- a stock.move create with a name but no
//     product_id. The reference's NotNullViolation branch names the model
//     ("Stock Move (stock.move)") and the mandatory field ("Product
//     (product_id)") from the failing column.
//  2. 23503 foreign_key_violation -- a stock.picking create whose
//     location_dest_id points at a missing stock.location. The reference's
//     ForeignKeyViolation branch names the model ("Transfer (stock.picking)")
//     and the constraint, not the SQL text.
//  3. 23505 unique_violation -- a res.users create reusing the admin login. The
//     reference wraps the message registered for res_users_login_key.
//  4. 23514 check_violation -- a res.partner create with an empty name. The
//     reference wraps the message registered for res_partner_check_name.
//
// The 23502 shape supplies the name only because the reference computes a
// stock.picking name from its type: a bare stock.picking create fails on a
// different column on each side, while the stock.move shape lets PostgreSQL
// flag the same mandatory product_id on both. What is compared is the
// exception class and the message, not which code path raised it.
//
// The two databases hold unrelated ids, so each side resolves its own picking
// type and location; the missing id is the same constant on both. The
// comparison is the exception class and message, never an id. No record should
// be created by any probe, but the marker makes leftovers from an interrupted
// earlier run removable.
func TestDifferentialRPCIntegrityErrors(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)

	// The probe shapes are expected to create nothing; a partial create from an
	// interrupted earlier run is removed defensively. Users before the partners
	// they may own.
	t.Cleanup(func() {
		h.deleteSeededModel(t, "res.users")
		h.deleteSeededModel(t, "res.partner")
	})

	pickingTypeID := func(t *testing.T, side string) int64 {
		return rpcFirstID(t, h, side, "stock.picking.type", []interface{}{})
	}
	internalLocationID := func(t *testing.T, side string) int64 {
		return rpcFirstID(t, h, side, "stock.location",
			[]interface{}{[]interface{}{"usage", "=", "internal"}})
	}

	cases := []struct {
		name string
		run  func(t *testing.T, side string) *rpcErrorClass
	}{
		{
			name: "missing mandatory field (23502)",
			run: func(t *testing.T, side string) *rpcErrorClass {
				_, class, err := rpcIntegrityExecute(t, h, side, "stock.move", "create",
					[]interface{}{map[string]interface{}{
						"name": rpcIntegrityMarker,
					}}, nil)
				if err != nil {
					t.Fatalf("%s stock.move create transport error: %v", side, err)
				}
				return class
			},
		},
		{
			name: "create points at a missing foreign key (23503)",
			run: func(t *testing.T, side string) *rpcErrorClass {
				_, class, err := rpcIntegrityExecute(t, h, side, "stock.picking", "create",
					[]interface{}{map[string]interface{}{
						"name":             rpcIntegrityMarker,
						"picking_type_id":  pickingTypeID(t, side),
						"location_id":      internalLocationID(t, side),
						"location_dest_id": rpcIntegrityMissingID,
					}}, nil)
				if err != nil {
					t.Fatalf("%s stock.picking create transport error: %v", side, err)
				}
				return class
			},
		},
		{
			name: "duplicate login (23505)",
			run: func(t *testing.T, side string) *rpcErrorClass {
				_, class, err := rpcIntegrityExecute(t, h, side, "res.users", "create",
					[]interface{}{map[string]interface{}{
						"login": "admin",
						"name":  rpcIntegrityMarker,
					}}, nil)
				if err != nil {
					t.Fatalf("%s res.users create transport error: %v", side, err)
				}
				return class
			},
		},
		{
			name: "empty name violates the check constraint (23514)",
			run: func(t *testing.T, side string) *rpcErrorClass {
				_, class, err := rpcIntegrityExecute(t, h, side, "res.partner", "create",
					[]interface{}{map[string]interface{}{
						"name": false,
					}}, nil)
				if err != nil {
					t.Fatalf("%s res.partner create transport error: %v", side, err)
				}
				return class
			},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			godo := tc.run(t, "godo")
			reference := tc.run(t, "reference")

			if reference == nil {
				t.Fatalf("the pinned reference raised no error for %s", tc.name)
			}
			if reference.Name != "odoo.exceptions.ValidationError" {
				t.Fatalf("the pinned reference raised %q, not odoo.exceptions.ValidationError", reference.Name)
			}
			if reference.Code != 200 {
				t.Fatalf("the pinned reference error.code is %d, not the Odoo domain envelope code 200",
					reference.Code)
			}
			// decodeRPCErrorClass replaces Message with the exception text from
			// error.data.message, so reference.Message is the text the two sides
			// must agree on below.
			if godo == nil {
				t.Errorf("godo raised no error for %s", tc.name)
				return
			}
			if godo.Code != reference.Code {
				t.Errorf("error.code mismatch: godo=%d reference=%d", godo.Code, reference.Code)
			}
			if godo.Message != reference.Message {
				t.Errorf("error.message mismatch: godo=%q reference=%q", godo.Message, reference.Message)
			}
			if godo.Name != reference.Name {
				t.Errorf("error.data.name mismatch: godo=%q reference=%q", godo.Name, reference.Name)
			}
			t.Logf("equivalent: %s", tc.name)
		})
	}
}

// rpcIntegrityMarker tags any record these probes seed so an interrupted run
// can be swept. The probes are expected to create nothing.
const rpcIntegrityMarker = "ZQ7RPC001"

// rpcIntegrityMissingID is far above any sequence either database will reach,
// so it is guaranteed not to name a real stock.location.
const rpcIntegrityMissingID int64 = 2147483000

// rpcIntegrityExecute runs one execute_kw call on the chosen side and returns
// the decoded result plus the error envelope when the endpoint reported a
// domain error. Unlike callModelRPC it does not fail the test on an RPC error,
// because the error class is the observation.
func rpcIntegrityExecute(t *testing.T, h *diffHarness, side, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass, error) {
	t.Helper()
	if side == "godo" {
		return h.godoExecuteKW(t, model, method, args, kwargs)
	}
	return h.odooExecuteKW(t, model, method, args, kwargs)
}

// rpcFirstID returns the first id matching domain on the chosen side, skipping
// the test when the model is empty so a partially installed reference does not
// report a false divergence.
func rpcFirstID(t *testing.T, h *diffHarness, side, model string, domain []interface{}) int64 {
	t.Helper()
	ids := h.searchIDsModel(t, side, model, domain)
	if len(ids) == 0 {
		t.Skipf("no %s on the %s side to seed the probe", model, side)
	}
	return ids[0]
}
