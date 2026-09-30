package operations

import (
	"context"
	"strconv"
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// TestCreateAndWriteRefuseOutOfRangeSelectionValue exercises the two production
// call sites of validateSelectionValues -- Create and Write -- rather than the
// IsValidSelectionValue predicate the 13 testutil.AssertSelectionValues call
// sites cover. Removing either call makes the matching leg below fail, so this
// test can actually detect the regression the predicate-level helper cannot.
//
// Every leg goes through the real ORM/DB path and res.partner.type, whose
// declared options are contact/invoice/delivery/other, the same list the pinned
// Odoo 18 reference declares. Deleting the created row in cleanup keeps the
// test database free of probe records.
func TestCreateAndWriteRefuseOutOfRangeSelectionValue(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// godo's own refusal. The sentence matches the pinned reference's
	// ValueError("Wrong value for res.partner.type: ...") but the offending
	// value is rendered with Go's %q, not Python's %r, and that difference is
	// deliberate rather than an oversight: %r is repr(), which switches to
	// double quotes for a value containing an apostrophe ("it's") and escapes a
	// newline, so a bare '%s' would match it only for identifier-like values
	// and would silently lose %q's escaping for everything else. Measured on
	// the reference: 'plain_bad' -> 'plain_bad', "it's" -> "it's",
	// 'has"double' -> 'has"double', "new\nline" -> escaped. Odoo wire
	// compatibility is not a godo requirement, so the message is idiomatic Go.
	wantErr := "Wrong value for res.partner.type: " + strconv.Quote(testutil.SelectionOutOfRangeValue)

	// A declared value is still accepted on create. Without this leg a check
	// that refused every value would still satisfy the refusal assertions.
	declared := "invoice"
	id, err := Create(ctx, pool, reg, nil, nil, "res.partner", "res_partner", map[string]interface{}{
		"name": "ZQ7 ORM-006g selection create/write",
		"type": declared,
	})
	if err != nil {
		t.Fatalf("Create with the declared selection value %q was refused: %v", declared, err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, `DELETE FROM res_partner WHERE id = $1`, id); err != nil {
			t.Errorf("cleanup: delete res_partner %d: %v", id, err)
		}
	})

	var gotType string
	if err := pool.QueryRow(ctx, `SELECT type FROM res_partner WHERE id = $1`, id).Scan(&gotType); err != nil {
		t.Fatalf("read back created res_partner %d: %v", id, err)
	}
	if gotType != declared {
		t.Errorf("created res.partner.type = %q, want %q", gotType, declared)
	}

	// Create must refuse an out-of-range value.
	_, err = Create(ctx, pool, reg, nil, nil, "res.partner", "res_partner", map[string]interface{}{
		"name": "ZQ7 ORM-006g selection create (bad)",
		"type": testutil.SelectionOutOfRangeValue,
	})
	if err == nil {
		t.Fatalf("Create with the out-of-range selection value %q was accepted", testutil.SelectionOutOfRangeValue)
	}
	if err.Error() != wantErr {
		t.Errorf("Create error = %q, want %q", err.Error(), wantErr)
	}

	// A declared value is still accepted on write.
	written := "delivery"
	if err := Write(ctx, pool, reg, nil, nil, "res.partner", "res_partner", []int64{id}, map[string]interface{}{
		"type": written,
	}); err != nil {
		t.Fatalf("Write with the declared selection value %q was refused: %v", written, err)
	}
	if err := pool.QueryRow(ctx, `SELECT type FROM res_partner WHERE id = $1`, id).Scan(&gotType); err != nil {
		t.Fatalf("read back written res_partner %d: %v", id, err)
	}
	if gotType != written {
		t.Errorf("written res.partner.type = %q, want %q", gotType, written)
	}

	// Write must refuse an out-of-range value and leave the stored value as it
	// was.
	err = Write(ctx, pool, reg, nil, nil, "res.partner", "res_partner", []int64{id}, map[string]interface{}{
		"type": testutil.SelectionOutOfRangeValue,
	})
	if err == nil {
		t.Fatalf("Write with the out-of-range selection value %q was accepted", testutil.SelectionOutOfRangeValue)
	}
	if err.Error() != wantErr {
		t.Errorf("Write error = %q, want %q", err.Error(), wantErr)
	}
	if err := pool.QueryRow(ctx, `SELECT type FROM res_partner WHERE id = $1`, id).Scan(&gotType); err != nil {
		t.Fatalf("read back res_partner %d after the refused write: %v", id, err)
	}
	if gotType != written {
		t.Errorf("res.partner.type after the refused write = %q, want %q", gotType, written)
	}
}
