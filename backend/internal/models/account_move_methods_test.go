package models

import (
	"errors"
	"fmt"
	"testing"

	"github.com/buya-v/godo/internal/orm/operations"
)

// TestAccountMoveBalanceError covers the balance check action_post runs before
// it writes state 'posted'. The reference's _check_balanced raises
// "The entry is not balanced." as a UserError when a move's debits and credits
// differ; equal totals pass through to the posting write.
func TestAccountMoveBalanceError(t *testing.T) {
	tests := []struct {
		name           string
		debits         float64
		credits        float64
		wantUnbalanced bool
	}{
		{"balanced zero", 0, 0, false},
		{"balanced invoice", 20, 20, false},
		{"balanced with sub-cent noise", 20.001, 20.0, false},
		{"debits exceed credits", 20, 10, true},
		{"credits exceed debits", 10, 20, true},
		{"one cent apart", 20.01, 20.02, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := accountMoveBalanceError(tt.debits, tt.credits)
			if !tt.wantUnbalanced {
				if err != nil {
					t.Fatalf("accountMoveBalanceError(%v, %v) = %v, want nil", tt.debits, tt.credits, err)
				}
				return
			}
			var classified *operations.ClassifiedError
			if !errors.As(err, &classified) {
				t.Fatalf("accountMoveBalanceError(%v, %v) error = %T, want *operations.ClassifiedError", tt.debits, tt.credits, err)
			}
			if classified.Class != operations.OdooUserError {
				t.Errorf("error class = %q, want %q", classified.Class, operations.OdooUserError)
			}
			if classified.Message != entryNotBalancedMessage {
				t.Errorf("error message = %q, want %q", classified.Message, entryNotBalancedMessage)
			}
		})
	}
}

// TestAccountMoveEntryMustBeDraftMessage pins the reference's _post wording for
// a move that is not a draft, including its name and id. A move that has never
// been posted carries '/', exactly as the draft invoice create_invoices builds.
func TestAccountMoveEntryMustBeDraftMessage(t *testing.T) {
	got := fmt.Sprintf(entryMustBeDraftMessage, "INV/2026/00001", 42)
	want := "The entry INV/2026/00001 (id 42) must be in draft."
	if got != want {
		t.Errorf("posted-move message = %q, want %q", got, want)
	}
	got = fmt.Sprintf(entryMustBeDraftMessage, "/", 7)
	want = "The entry / (id 7) must be in draft."
	if got != want {
		t.Errorf("unnamed posted-move message = %q, want %q", got, want)
	}
}

// TestAccountMoveSequenceName covers the journal-sequence form action_post
// writes: the journal's code, a slash and the sequence number.
func TestAccountMoveSequenceName(t *testing.T) {
	tests := []struct {
		journalCode string
		number      string
		want        string
	}{
		{"INV", "2026/00001", "INV/2026/00001"},
		{"Z1234", "2026/00007", "Z1234/2026/00007"},
		{"", "2026/00001", "2026/00001"},
	}
	for _, tt := range tests {
		if got := accountMoveSequenceName(tt.journalCode, tt.number); got != tt.want {
			t.Errorf("accountMoveSequenceName(%q, %q) = %q, want %q", tt.journalCode, tt.number, got, tt.want)
		}
	}
}

// TestIsInvoiceMoveType covers which moves action_post stamps invoice_date for.
func TestIsInvoiceMoveType(t *testing.T) {
	invoices := []string{"out_invoice", "in_invoice", "out_refund", "in_refund"}
	for _, moveType := range invoices {
		if !isInvoiceMoveType(moveType) {
			t.Errorf("isInvoiceMoveType(%q) = false, want true", moveType)
		}
	}
	for _, moveType := range []string{"entry", "", "out_receipt"} {
		if isInvoiceMoveType(moveType) {
			t.Errorf("isInvoiceMoveType(%q) = true, want false", moveType)
		}
	}
}
