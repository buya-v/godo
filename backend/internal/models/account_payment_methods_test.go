package models

import "testing"

// TestAccountPaymentLineSides pins the balanced shape of a payment's journal
// entry: an inbound payment debits the outstanding receipts (liquidity) side
// and credits the receivable counterpart; an outbound payment is the reverse.
// TestAccountPaymentDifferential exercises the same invariant end to end
// against the pinned reference.
func TestAccountPaymentLineSides(t *testing.T) {
	cases := []struct {
		name          string
		paymentType   string
		wantLiquidity [2]float64
		wantCounter   [2]float64
	}{
		{"inbound", "inbound", [2]float64{100, 0}, [2]float64{0, 100}},
		{"outbound", "outbound", [2]float64{0, 100}, [2]float64{100, 0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := liquiditySide(tc.paymentType, 100); got != tc.wantLiquidity {
				t.Errorf("liquiditySide(%q) = %v, want %v", tc.paymentType, got, tc.wantLiquidity)
			}
			if got := counterpartSide(tc.paymentType, 100); got != tc.wantCounter {
				t.Errorf("counterpartSide(%q) = %v, want %v", tc.paymentType, got, tc.wantCounter)
			}
		})
	}
}

// TestAccountPaymentSequenceName pins the reference's P<journal code>/<number>
// journal-entry name form, including the fallback when the journal has no code.
func TestAccountPaymentSequenceName(t *testing.T) {
	if got := paymentSequenceName("BNK1", "2026/00001"); got != "PBNK1/2026/00001" {
		t.Errorf("paymentSequenceName(BNK1) = %q, want PBNK1/2026/00001", got)
	}
	if got := paymentSequenceName("", "2026/00001"); got != "P2026/00001" {
		t.Errorf("paymentSequenceName(no code) = %q, want P2026/00001", got)
	}
}
