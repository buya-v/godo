package models

import (
	"testing"

	"github.com/buya-v/godo/internal/orm/operations"
)

// TestWithoutReservedQuantitiesError pins the reference's button_validate
// refusal for an outgoing transfer with nothing reserved. Odoo raises
// _get_without_quantities_error_message, a UserError, once a transfer is
// confirmed and no open move holds a quantity; a draft is auto-filled by
// action_confirm and never reaches the check, and a partly reserved transfer
// goes on to the backorder path instead.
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
