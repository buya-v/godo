package compatdiff

import (
	"context"
	"testing"
	"time"
)

// TestDifferentialSequenceRollback pins TECH-002's rollback leg, the part of
// the standard / no_gap split that a stateless next_by_code call cannot show.
//
// Odoo 18 draws a standard number from a PostgreSQL sequence
// (ir_sequence._select_nextval -> nextval), so the draw survives the caller's
// rollback; it draws a no_gap number with
// `SELECT number_next ... FOR UPDATE NOWAIT` plus an UPDATE in the CALLER's
// transaction (ir_sequence._update_nogap), so a rollback returns the number.
// godo used to take every number in its own committed transaction and so
// advanced no_gap counters a rolled-back caller never kept.
//
// Each subtest seeds an identically configured ZQ7RB sequence on both systems,
// points a stock.picking.type at it, then issues one stock.picking create that
// draws the sequence name and fails on a missing destination location. The
// effective counter is read before and after:
//
//   - standard advances by one on both systems (the nextval is not undone);
//   - no_gap is unchanged on both systems (the row update is rolled back).
//
// The effective counter is number_next on godo and number_next_actual on the
// reference: for a standard sequence Odoo keeps the ir_sequence row as a reset
// seed and reads nextval's prediction, while godo stores the advanced value in
// the single row counter.
//
// Contention is NOT pinned here, but not for the reason this comment first
// gave. When a second transaction reaches a held no_gap row the reference does
// not simply surface the NOWAIT error: its RPC dispatcher wraps the model call
// in service.model.retrying (MAX_TRIES_ON_CONCURRENCY_FAILURE=5,
// PG_CONCURRENCY_ERRORS_TO_RETRY includes LOCK_NOT_AVAILABLE) with a jittered
// backoff, so a lock held briefly is retried and the call usually succeeds.
// godo does the SAME: executeInTransaction retries concurrencyErrorCodes
// (55P03/40001/40P01) up to maxTriesOnConcurrencyFailure=5, added 2026-09-14
// and explicitly mirroring the reference's constant. The earlier claim here
// that godo "surfaces SQLSTATE 55P03 at once and has no such transaction-level
// retry" was stale and is corrected by audit TECH-002a.
//
// So there is no divergence to record. Because BOTH dispatchers roll back and
// replay a lock conflict, any forced contention is masked into the same
// successful retried result on both systems, leaving nothing client-visible to
// compare: the contention leg is not differentially testable over JSON-RPC at
// all, rather than an open slice. See the TECH-002 row for the measurement.
func TestDifferentialSequenceRollback(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	version, err := pinnedReferenceVersion(refURL)
	if err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}
	t.Logf("pinned Odoo reference reachable at %s (server_version=%q, db=%s)", refURL, version, refDB)

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	t.Cleanup(cancel)

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	t.Logf("godo backend reachable at %s (admin login ok)", godoURL)
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Fatalf("failed to authenticate to pinned Odoo reference: %v", err)
	}

	// A crashed previous run can leave fixtures behind; clear before seeding so
	// nothing stale can be mistaken for ours, and clean up on the way out.
	h.purgeRollbackFixtures(t)
	t.Cleanup(func() { h.purgeRollbackFixtures(t) })

	for _, impl := range []string{"standard", "no_gap"} {
		impl := impl
		t.Run(impl, func(t *testing.T) {
			// stock.picking.type.sequence_code is varchar(16) on godo.
			code := "ZQ7RB" + map[string]string{"standard": "S", "no_gap": "N"}[impl]

			godoSeq := h.createRollbackSequence(t, "godo", impl, code)
			odooSeq := h.createRollbackSequence(t, "reference", impl, code)

			godoType := h.createRollbackPickingType(t, "godo", code, godoSeq)
			odooType := h.createRollbackPickingType(t, "reference", code, odooSeq)

			godoLoc := h.findInternalLocation(t, "godo")
			odooLoc := h.findInternalLocation(t, "reference")

			godoBefore := h.readEffectiveCounter(t, "godo", godoSeq)
			odooBefore := h.readEffectiveCounter(t, "reference", odooSeq)

			// A destination that does not exist fails the create after the
			// name has been assigned from the sequence, on both systems.
			godoClass := h.attemptFailingPicking(t, "godo", godoType, godoLoc)
			odooClass := h.attemptFailingPicking(t, "reference", odooType, odooLoc)
			if godoClass == nil {
				t.Fatalf("godo create did not fail; the rollback leg cannot be observed")
			}
			if odooClass == nil {
				t.Fatalf("reference create did not fail; the rollback leg cannot be observed")
			}
			t.Logf("%s: failure surfaced as godo=%q reference=%q", impl, godoClass.Name, odooClass.Name)

			godoAfter := h.readEffectiveCounter(t, "godo", godoSeq)
			odooAfter := h.readEffectiveCounter(t, "reference", odooSeq)
			godoDelta := godoAfter - godoBefore
			odooDelta := odooAfter - odooBefore

			want := int64(1)
			if impl == "no_gap" {
				want = 0
			}
			if godoDelta != want {
				t.Errorf("%s: godo effective counter moved by %d, want %d (before=%d after=%d)", impl, godoDelta, want, godoBefore, godoAfter)
			}
			if odooDelta != want {
				t.Errorf("%s: reference effective counter moved by %d, want %d (before=%d after=%d)", impl, odooDelta, want, odooBefore, odooAfter)
			}
			t.Logf("%s: effective counter delta godo=%d reference=%d (want %d)", impl, godoDelta, odooDelta, want)
		})
	}
}

// createRollbackSequence creates one ZQ7RB ir.sequence on a side and returns
// its id. number_next starts at 1 with step 1 so the effective-counter delta is
// unambiguous.
func (h *diffHarness) createRollbackSequence(t *testing.T, side, impl, code string) int64 {
	t.Helper()
	values := map[string]interface{}{
		"name":             "ZQ7RB " + impl,
		"code":             code,
		"padding":          0,
		"number_next":      1,
		"number_increment": 1,
		"implementation":   impl,
		"active":           true,
	}
	result, class := h.rollbackExec(t, side, "ir.sequence", "create", []interface{}{values})
	if class != nil {
		t.Fatalf("%s create ir.sequence raised %s: %s", side, class.Name, class.Message)
	}
	return asInt64(result)
}

// createRollbackPickingType creates a stock.picking.type that draws its name
// from seqID, and verifies no second sequence with the same code appeared (the
// reference would otherwise be ambiguous about which counter next_by_code
// advanced).
func (h *diffHarness) createRollbackPickingType(t *testing.T, side, code string, seqID int64) int64 {
	t.Helper()
	values := map[string]interface{}{
		"name":          "ZQ7RB " + code,
		"code":          "internal",
		"sequence_code": code,
		"sequence_id":   seqID,
	}
	result, class := h.rollbackExec(t, side, "stock.picking.type", "create", []interface{}{values})
	if class != nil {
		t.Fatalf("%s create stock.picking.type raised %s: %s", side, class.Name, class.Message)
	}
	ids := h.rollbackSearchIDs(t, side, "ir.sequence", "code", code)
	if len(ids) != 1 || ids[0] != seqID {
		t.Fatalf("%s: expected exactly the seeded sequence %d for code %s, got %v", side, seqID, code, ids)
	}
	return asInt64(result)
}

// findInternalLocation returns any internal stock.location, used only as the
// valid source of the failing picking create.
func (h *diffHarness) findInternalLocation(t *testing.T, side string) int64 {
	t.Helper()
	domain := []interface{}{[]interface{}{"usage", "=", "internal"}}
	result, class := h.rollbackExec(t, side, "stock.location", "search", []interface{}{domain})
	if class != nil {
		t.Fatalf("%s search stock.location raised %s: %s", side, class.Name, class.Message)
	}
	rows, ok := result.([]interface{})
	if !ok || len(rows) == 0 {
		t.Skipf("%s has no internal stock.location; cannot build the failing picking create", side)
	}
	return asInt64(rows[0])
}

// attemptFailingPicking issues one stock.picking create that draws its name
// from the picking type's sequence and then fails because the destination
// location does not exist. It returns the RPC error class (nil only if the
// create unexpectedly succeeded, which the caller treats as a test failure).
func (h *diffHarness) attemptFailingPicking(t *testing.T, side string, pickingTypeID, locationID int64) *rpcErrorClass {
	t.Helper()
	values := map[string]interface{}{
		"picking_type_id":  pickingTypeID,
		"location_id":      locationID,
		"location_dest_id": int64(999999999),
	}
	_, class := h.rollbackExec(t, side, "stock.picking", "create", []interface{}{values})
	return class
}

// readEffectiveCounter reads the counter that actually feeds the next number:
// number_next on godo, number_next_actual on the reference (which for standard
// sequences predicts nextval without consuming it).
func (h *diffHarness) readEffectiveCounter(t *testing.T, side string, id int64) int64 {
	t.Helper()
	fields := []interface{}{"number_next"}
	if side == "reference" {
		fields = []interface{}{"number_next", "number_next_actual"}
	}
	result, class := h.rollbackExec(t, side, "ir.sequence", "read", []interface{}{[]interface{}{id}, fields})
	if class != nil {
		t.Fatalf("%s read ir.sequence raised %s: %s", side, class.Name, class.Message)
	}
	rows, ok := result.([]interface{})
	if !ok || len(rows) != 1 {
		t.Fatalf("%s read ir.sequence returned %T (%v), want one row", side, result, result)
	}
	row, ok := rows[0].(map[string]interface{})
	if !ok {
		t.Fatalf("%s read ir.sequence returned a non-object row %T", side, rows[0])
	}
	field := "number_next"
	if side == "reference" {
		field = "number_next_actual"
	}
	value, ok := row[field]
	if !ok {
		t.Fatalf("%s read ir.sequence row has no %s: %v", side, field, row)
	}
	return asInt64(value)
}

// rollbackExec dispatches one execute_kw without kwargs to the given side.
func (h *diffHarness) rollbackExec(t *testing.T, side, model, method string, args []interface{}) (interface{}, *rpcErrorClass) {
	t.Helper()
	var result interface{}
	var class *rpcErrorClass
	var err error
	if side == "godo" {
		result, class, err = h.godoExecuteKW(t, model, method, args, nil)
	} else {
		result, class, err = h.odooExecuteKW(t, model, method, args, nil)
	}
	if err != nil {
		t.Fatalf("%s %s.%s transport failure: %v", side, model, method, err)
	}
	return result, class
}

// rollbackSearchIDs returns the ids matching a single equality domain on both
// systems.
func (h *diffHarness) rollbackSearchIDs(t *testing.T, side, model, field, value string) []int64 {
	t.Helper()
	domain := []interface{}{[]interface{}{field, "=", value}}
	result, class := h.rollbackExec(t, side, model, "search", []interface{}{domain})
	if class != nil {
		t.Fatalf("%s search %s raised %s: %s", side, model, class.Name, class.Message)
	}
	rows, ok := result.([]interface{})
	if !ok {
		t.Fatalf("%s search %s returned %T, want a list", side, model, result)
	}
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, asInt64(row))
	}
	return ids
}

// purgeRollbackFixtures removes every ZQ7RB picking type and sequence from both
// systems, picking types first so the sequence_id foreign key is clear. It is
// best-effort and safe to call when nothing exists.
func (h *diffHarness) purgeRollbackFixtures(t *testing.T) {
	t.Helper()
	// stock.picking.type.name and ir.sequence.code are prefix-matched, so use
	// an explicit like domain.
	for _, side := range []string{"godo", "reference"} {
		typeIDs := h.rollbackSearch(t, side, "stock.picking.type", "name", "like", "ZQ7RB%")
		if len(typeIDs) > 0 {
			if _, class := h.rollbackExec(t, side, "stock.picking.type", "unlink", []interface{}{typeIDs}); class != nil {
				t.Errorf("%s purge stock.picking.type raised %s: %s", side, class.Name, class.Message)
			}
		}
		seqIDs := h.rollbackSearch(t, side, "ir.sequence", "code", "like", "ZQ7RB%")
		if len(seqIDs) > 0 {
			if _, class := h.rollbackExec(t, side, "ir.sequence", "unlink", []interface{}{seqIDs}); class != nil {
				t.Errorf("%s purge ir.sequence raised %s: %s", side, class.Name, class.Message)
			}
		}
	}
}

// rollbackSearch is rollbackSearchIDs with an operator, used by the purge
// helper for prefix matches.
func (h *diffHarness) rollbackSearch(t *testing.T, side, model, field, op, value string) []int64 {
	t.Helper()
	domain := []interface{}{[]interface{}{field, op, value}}
	result, class := h.rollbackExec(t, side, model, "search", []interface{}{domain})
	if class != nil {
		t.Fatalf("%s search %s raised %s: %s", side, model, class.Name, class.Message)
	}
	rows, ok := result.([]interface{})
	if !ok {
		t.Fatalf("%s search %s returned %T, want a list", side, model, result)
	}
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, asInt64(row))
	}
	return ids
}
