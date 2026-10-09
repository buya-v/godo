package compatdiff

import (
	"fmt"
	"reflect"
	"testing"
	"time"
)

// TestDifferentialSavepointIsolation closes ORM-010's savepoint leg through the
// one surface both systems expose it on: the per-row import loop. godo opens a
// nested BeginTx (a savepoint) per CSV row inside one outer transaction
// (api/rest/router.go import handler); the reference's res.partner.load() does
// the same with a savepoint per row. A savepoint isolates ONE failing unit of
// work inside a larger one, so the observable questions are:
//
//  1. mixed_valid_and_invalid: with one valid and one invalid row, which of the
//     two rows exist afterwards on each side? The ABSENCE of both is asserted
//     explicitly on each side -- see MEASURED below: neither system keeps the
//     valid row -- so a system that kept everything, and one that kept only the
//     invalid row, both fail.
//  2. later_rows_still_checked: with an invalid row FIRST and another invalid row
//     after a valid one, does the first failure abort the unit of work? A
//     missing savepoint would stop at the first error; isolation means every
//     failing row is reported. Counted per side, ids never compared.
//
// MEASURED: both systems are all-or-nothing at the import boundary -- the
// savepoints isolate row failures from each other while the outer transaction
// is still rolled back when any row failed -- so the valid row does NOT survive
// on either side. That agreement is pinned as measured behaviour. Every record
// carries a ZQ7SPT prefix and is swept on both sides.
func TestDifferentialSavepointIsolation(t *testing.T) {
	h := setupRecordAPIHarness(t)

	prefix := fmt.Sprintf("ZQ7SPT%d", time.Now().UnixNano())
	t.Cleanup(func() { h.removeImportRecords(t, prefix) })

	t.Run("mixed_valid_and_invalid", func(t *testing.T) {
		valid := prefix + "-GOOD"
		invalid := prefix + "-BAD"
		names := []string{valid, invalid}
		rows := [][]string{{valid, ""}, {invalid, "ZZZSPTNOPE"}}

		refResult := h.odooLoadPartners(t, [][]interface{}{{valid, ""}, {invalid, "ZZZSPTNOPE"}})
		godoResult := h.godoImportCSV(t, partnerModel, buildImportCSV(rows))

		refObserved := h.odooObservedNames(t, names)
		godoObserved := h.godoObservedNames(t, names)

		if !refResult.errorsReported() {
			t.Fatalf("the reference reported no error for an unresolvable country_id; the invalid row is not invalid there")
		}
		if !godoResult.errorsReported() {
			t.Errorf("godo reported no error for an unparseable/unresolvable country_id (HTTP %d, body %q)", godoResult.StatusCode, godoResult.Raw)
		}
		for _, side := range []struct {
			name     string
			observed []string
		}{{"godo", godoObserved}, {"reference", refObserved}} {
			// The negative first: the invalid row must never be present.
			if containsName(side.observed, invalid) {
				t.Errorf("%s persisted the invalid row %q: %v", side.name, invalid, side.observed)
			}
			// Measured: the valid row is rolled back with the failed import.
			if containsName(side.observed, valid) {
				t.Errorf("%s kept the valid row %q; this test pinned an all-or-nothing import (observed %v)", side.name, valid, side.observed)
			}
		}
		if !reflect.DeepEqual(godoObserved, refObserved) {
			t.Errorf("divergent: godo kept %v, reference kept %v", godoObserved, refObserved)
			return
		}
		t.Logf("equivalent: both sides kept %v of %v after a mixed import (reference ids=%v, godo imported=%d failed=%d HTTP %d)",
			godoObserved, names, refResult.IDs, godoResult.Imported, godoResult.Failed, godoResult.StatusCode)
	})

	t.Run("later_rows_still_checked", func(t *testing.T) {
		bad1 := prefix + "-L1"
		good := prefix + "-L2"
		bad2 := prefix + "-L3"
		names := []string{bad1, good, bad2}

		refResult := h.odooLoadPartners(t, [][]interface{}{{bad1, "ZZZSPTNOPE"}, {good, ""}, {bad2, "ZZZSPTNOPE"}})
		godoResult := h.godoImportCSV(t, partnerModel, buildImportCSV([][]string{
			{bad1, "ZZZSPTNOPE"}, {good, ""}, {bad2, "ZZZSPTNOPE"},
		}))

		if len(refResult.Messages) < 2 {
			t.Fatalf("the reference reported %d message(s) for two invalid rows; want one per failing row: %v", len(refResult.Messages), refResult.Messages)
		}
		godoReported := len(godoResult.ParseErrors) + len(godoResult.Errors)
		if godoResult.Error != "" {
			godoReported++
		}
		if godoReported < 2 {
			t.Errorf("godo reported %d error(s) for two invalid rows, so the first failure hid the second (body %q)", godoReported, godoResult.Raw)
		}
		for _, side := range []struct {
			name     string
			observed []string
		}{{"godo", h.godoObservedNames(t, names)}, {"reference", h.odooObservedNames(t, names)}} {
			if len(side.observed) != 0 {
				t.Errorf("%s kept %v of an import with two failing rows", side.name, side.observed)
			}
		}
		t.Logf("equivalent: both sides surfaced both failing rows (reference %d messages, godo %d errors) and kept nothing", len(refResult.Messages), godoReported)
	})
}

func containsName(names []string, want string) bool {
	for _, n := range names {
		if n == want {
			return true
		}
	}
	return false
}
