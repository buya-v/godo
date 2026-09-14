package models

import (
	"reflect"
	"testing"

	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
)

// TestWithoutReservedQuantitiesError pins the reference's button_validate
// refusal for a transfer with nothing in its open moves. Odoo raises
// _get_without_quantities_error_message, a UserError, once a transfer is
// confirmed and no open move holds a quantity -- for an outgoing transfer whose
// reservation came up empty and for an incoming receipt whose quantity was
// deliberately zeroed, since _sanity_check runs for every picking type. A draft
// is auto-filled by action_confirm and never reaches the check, and a partly
// received or reserved transfer (quantity above zero but below the demand) goes
// on to the backorder path instead.
func TestWithoutReservedQuantitiesError(t *testing.T) {
	const wantMessage = "You cannot validate a transfer if no quantities are reserved, or if only non-reserved moves are picked.To force the transfer, encode quantities."

	tests := []struct {
		name    string
		state   string
		moves   []pickingMove
		wantErr bool
	}{
		{
			name:    "confirmed with no stock to reserve",
			state:   "confirmed",
			moves:   []pickingMove{{quantity: 0, demand: 3, state: "confirmed"}},
			wantErr: true,
		},
		{
			name:    "confirmed receipt with its quantity zeroed",
			state:   "assigned",
			moves:   []pickingMove{{quantity: 0, demand: 5, state: "confirmed"}},
			wantErr: true,
		},
		{
			name:    "assigned transfer fully reserved",
			state:   "assigned",
			moves:   []pickingMove{{quantity: 3, demand: 3, state: "assigned"}},
			wantErr: false,
		},
		{
			name:    "partly reserved goes to the backorder path",
			state:   "assigned",
			moves:   []pickingMove{{quantity: 2, demand: 10, state: "partially_available"}},
			wantErr: false,
		},
		{
			name:    "draft is auto-filled by action_confirm",
			state:   "draft",
			moves:   []pickingMove{{quantity: 0, demand: 3, state: "draft"}},
			wantErr: false,
		},
		{
			name:    "a done move is not counted as reserved",
			state:   "confirmed",
			moves:   []pickingMove{{quantity: 5, demand: 5, state: "done"}, {quantity: 0, demand: 3, state: "confirmed"}},
			wantErr: true,
		},
		{
			name:    "only a done move remains open",
			state:   "assigned",
			moves:   []pickingMove{{quantity: 5, demand: 5, state: "done"}},
			wantErr: false,
		},
		{
			name:    "no moves at all",
			state:   "confirmed",
			moves:   nil,
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := withoutReservedQuantitiesError(tt.state, tt.moves)
			if !tt.wantErr {
				if err != nil {
					t.Fatalf("withoutReservedQuantitiesError = %+v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("withoutReservedQuantitiesError = nil, want a %s", operations.OdooUserError)
			}
			if err.Class != operations.OdooUserError {
				t.Fatalf("error class = %q, want %q", err.Class, operations.OdooUserError)
			}
			if err.Message != wantMessage {
				t.Fatalf("error message = %q, want %q", err.Message, wantMessage)
			}
		})
	}
}

// TestShouldForceDraftQuantity pins the reference's button_validate treatment of
// a draft transfer's moves: after the draft is confirmed, a move that reserved
// nothing but still carries a demand is written as fully picked. That is what
// lets a draft delivery validate to done with no stock on hand instead of
// raising the no-reserved-quantities UserError, while a partly reserved move is
// left at its reservation and takes the backorder path.
func TestShouldForceDraftQuantity(t *testing.T) {
	tests := []struct {
		name             string
		quantity, demand float64
		want             bool
	}{
		{"nothing reserved is forced to the demand", 0, 3, true},
		{"a fully reserved move is left alone", 3, 3, false},
		{"a partly reserved move is left alone", 2, 10, false},
		{"a move with no demand stays at zero", 0, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shouldForceDraftQuantity(tt.quantity, tt.demand); got != tt.want {
				t.Fatalf("shouldForceDraftQuantity(%v, %v) = %v, want %v", tt.quantity, tt.demand, got, tt.want)
			}
		})
	}
}

// TestReturnPickingLocations pins the reference's stock.return.picking
// location rule: the return leaves from the original transfer's destination,
// and only an incoming (stock-returning) return type sends it to that type's
// default destination; every other case goes back to the original source.
func TestReturnPickingLocations(t *testing.T) {
	const customer, stock, supplier, otherStock = int64(11), int64(22), int64(33), int64(44)

	tests := []struct {
		name           string
		returnTypeCode string
		returnTypeDest int64
		origSrc        int64
		origDst        int64
		wantSrc        int64
		wantDst        int64
	}{
		// A delivery is stock -> customer, so its return is customer -> stock.
		{"delivery returns to stock", "incoming", stock, stock, customer, customer, stock},
		// A receipt is supplier -> stock, so its return is stock -> supplier.
		{"receipt returns to supplier", "outgoing", 0, supplier, stock, stock, supplier},
		// An incoming type with no default destination returns from the
		// original destination back to the original source.
		{"incoming type without default dest falls back to source", "incoming", 0, stock, customer, customer, stock},
		// A non-incoming return ignores the default destination and reverses
		// the original transfer.
		{"non-incoming return ignores the default destination", "internal", otherStock, stock, otherStock, otherStock, stock},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src, dst := returnPickingLocations(tt.returnTypeCode, tt.returnTypeDest, tt.origSrc, tt.origDst)
			if src != tt.wantSrc || dst != tt.wantDst {
				t.Fatalf("returnPickingLocations(%q, %d, %d, %d) = (%d, %d), want (%d, %d)",
					tt.returnTypeCode, tt.returnTypeDest, tt.origSrc, tt.origDst, src, dst, tt.wantSrc, tt.wantDst)
			}
		})
	}
}

// TestBackorderWizardAction pins the action button_validate returns for a
// partly reserved outgoing transfer: an act_window for the
// stock.backorder.confirmation wizard carrying the transfer in its context,
// mirroring the reference's _action_generate_backorder_wizard.
func TestBackorderWizardAction(t *testing.T) {
	const pickingID = int64(42)
	action := backorderWizardAction(pickingID)
	if action["res_model"] != "stock.backorder.confirmation" {
		t.Fatalf("res_model = %v, want stock.backorder.confirmation", action["res_model"])
	}
	if action["type"] != "ir.actions.act_window" {
		t.Fatalf("type = %v, want ir.actions.act_window", action["type"])
	}
	if action["target"] != "new" {
		t.Fatalf("target = %v, want new", action["target"])
	}
	ctx, ok := action["context"].(map[string]interface{})
	if !ok {
		t.Fatalf("context = %T, want map[string]interface{}", action["context"])
	}
	ids, ok := ctx["button_validate_picking_ids"].([]interface{})
	if !ok || len(ids) != 1 || ids[0] != pickingID {
		t.Fatalf("button_validate_picking_ids = %v, want [%d]", ctx["button_validate_picking_ids"], pickingID)
	}
}

// TestReturnPickingAction pins the action stock.return.picking.
// action_create_returns returns for the transfer it built, mirroring the
// reference's literal dict: a form view of the new stock.picking whose context
// is the wizard environment's context -- the call context -- echoed back.
func TestReturnPickingAction(t *testing.T) {
	const returnID = int64(77)
	callContext := map[string]interface{}{"lang": "en_US", "tz": "UTC"}
	action := returnPickingAction(returnID, map[string]interface{}{"context": callContext})
	want := map[string]interface{}{
		"name":      "Returned Picking",
		"type":      "ir.actions.act_window",
		"res_model": "stock.picking",
		"view_mode": "form",
		"res_id":    returnID,
	}
	for field, value := range want {
		if action[field] != value {
			t.Fatalf("returnPickingAction %s = %v, want %v", field, action[field], value)
		}
	}
	gotContext, ok := action["context"].(map[string]interface{})
	if !ok {
		t.Fatalf("returnPickingAction context = %T, want map[string]interface{}", action["context"])
	}
	if !reflect.DeepEqual(gotContext, callContext) {
		t.Fatalf("returnPickingAction context = %v, want the call context %v echoed back", gotContext, callContext)
	}

	// With no call context the reference's env.context is empty; godo must
	// return an empty mapping rather than nil so the JSON action keeps a
	// context key.
	empty := returnPickingAction(returnID, nil)
	emptyContext, ok := empty["context"].(map[string]interface{})
	if !ok || len(emptyContext) != 0 {
		t.Fatalf("returnPickingAction context without a call context = %v (%T), want an empty mapping", empty["context"], empty["context"])
	}
}

// TestContextPickingIDs pins where the backorder wizard's process finds its
// transfers when the wizard itself names none: button_validate_picking_ids in
// the call context, as JSON numbers.
func TestContextPickingIDs(t *testing.T) {
	kwargs := map[string]interface{}{"context": map[string]interface{}{
		"button_validate_picking_ids": []interface{}{float64(7), float64(9)},
	}}
	if got := contextPickingIDs(kwargs); len(got) != 2 || got[0] != 7 || got[1] != 9 {
		t.Fatalf("contextPickingIDs = %v, want [7 9]", got)
	}
	if got := contextPickingIDs(nil); len(got) != 0 {
		t.Fatalf("contextPickingIDs(nil) = %v, want none", got)
	}
	if got := contextPickingIDs(map[string]interface{}{"context": map[string]interface{}{}}); len(got) != 0 {
		t.Fatalf("contextPickingIDs without the key = %v, want none", got)
	}
}

// TestRegisterBackorderCancelMethod pins that both choices of the backorder
// wizard are wired into godo's method registry. Because they share the model,
// registering only process would silently leave process_cancel_backorder
// unimplemented, the divergence recorded in 26cc4f0.
func TestRegisterBackorderCancelMethod(t *testing.T) {
	// A fresh registry: stub models registered into the global one would be
	// seen by every later test in the package.
	reg := registry.NewRegistry()
	for _, model := range []*registry.Model{
		registry.NewModel("stock.picking", "stock_picking", "Transfer", "inventory",
			map[string]*registry.Field{"id": registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil)}),
		registry.NewModel("stock.backorder.confirmation", "stock_backorder_confirmation", "Backorder Confirmation", "inventory",
			map[string]*registry.Field{"id": registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil)}),
	} {
		if err := reg.Register(model); err != nil {
			t.Fatalf("register %s: %v", model.Name(), err)
		}
	}
	if err := RegisterMethods(nil, reg); err != nil {
		t.Fatalf("RegisterMethods() error = %v", err)
	}
	mr := registry.GetMethodRegistry()
	for _, method := range []string{"process", "process_cancel_backorder"} {
		if !mr.Has("stock.backorder.confirmation", method) {
			t.Errorf("stock.backorder.confirmation.%s is not registered", method)
		}
	}
}
