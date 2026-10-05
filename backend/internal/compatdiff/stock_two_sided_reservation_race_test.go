package compatdiff

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

// TestStockTwoSidedReservationRaceDifferential is the APP-STOCK-001
// concurrency leg. TestStockConcurrentAssignRespectsOnHand beside it exercises
// godo's row lock but is godo-only on purpose (its doc says so); this test adds
// the missing reference side and compares the two systems' measured outcome of
// the same race.
//
// Shape, as APP-STOCK-001f specified after measuring: a ZQ7 storable product
// with exactly one internal quant of on-hand 1 on each side; two ZQ7 outgoing
// pickings on each side, each demanding quantity 1, both confirmed BEFORE the
// stock exists so the concurrent action_assign calls are the only reserving
// step; then the two action_assign calls per side are released together from a
// start barrier so they genuinely overlap. The reference and godo are raced one
// after the other, never interleaved, so neither side's setup can perturb the
// other's timing.
//
// The point of the barrier is that a run that serialises proves nothing. Each
// call records its own start and end wall-clock time and the test asserts the
// two intervals overlap before it trusts the outcome; it also logs the two
// intervals so the overlap is visible in the run.
//
// Expected outcome: both systems admit exactly ONE reservation -- one move
// reserved, stock.quant reserved_quantity equal to quantity equal to 1, and no
// over-reservation. godo's availableQuantity reads the quant FOR UPDATE, so its
// two calls serialize on the row. The pinned reference's _get_reserve_quantity
// computes availability with an unlocked search before _update_available_quantity
// takes FOR NO KEY UPDATE SKIP LOCKED, so a genuine overlap can reserve the same
// free unit twice. If the two sides diverge here the test does not force them
// to agree: it records the measured behaviour of each as a RECORDED DIVERGENCE
// and does not touch production code.
//
// Teardown is deliberately action_cancel followed by unlink, never
// button_validate: a validated ('done') reference transfer cannot be unlinked
// ("You cannot cancel a stock move that has been set to 'Done'"), which is how
// the reference accumulated more than twelve thousand undeletable pickings
// before scripts/purge-reference-test-residue.sh existed. Reserving does not
// require validating, so this test never validates. The one internal quant is
// deleted on godo; on the reference Odoo's stock.quant ACL forbids unlink, so
// the quant is zeroed and its product archived and the residue is reported as
// the documented ZQ7 case the purge script clears.
func TestStockTwoSidedReservationRaceDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping the two-sided reservation race. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Skipf("Odoo reference database %q is not reachable or admin login failed: %v; "+
			"set ODOO_REFERENCE_APPS_DB to a database with the stock module installed", refDB, err)
	}
	var fieldInfo map[string]interface{}
	if err := h.odoo.ExecuteKW(ctx, "stock.picking", "fields_get",
		[]interface{}{[]interface{}{"state"}}, nil, &fieldInfo); err != nil {
		t.Skipf("Odoo reference database %q has no stock.picking model (%v)", refDB, err)
	}
	if !h.godoHasModel(t, "stock.picking") {
		t.Skipf("godo at %s does not expose stock.picking; skipping the two-sided reservation race", godoURL)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	productName := fmt.Sprintf("%s-Reservation-Race-%s", seedPrefix, suffix)

	// Resolve the outgoing operation types and their internal source / customer
	// destination once per side, so the quant this test seeds is exactly the one
	// each action_assign can draw from.
	gOutType := h.godoPickingType(t, "outgoing")
	gSrc := m2oIDOrZero(gOutType["default_location_src_id"])
	if gSrc == 0 {
		gSrc = h.godoLocationByUsage(t, "internal")
	}
	gDst := m2oIDOrZero(gOutType["default_location_dest_id"])
	if gDst == 0 {
		gDst = h.godoLocationByUsage(t, "customer")
	}
	oOutType := h.odooPickingType(t, "outgoing")
	oSrc := m2oIDOrZero(oOutType["default_location_src_id"])
	if oSrc == 0 {
		oSrc = h.odooLocationByUsage(t, "internal")
	}
	oDst := m2oIDOrZero(oOutType["default_location_dest_id"])
	if oDst == 0 {
		oDst = h.odooLocationByUsage(t, "customer")
	}
	if gSrc == 0 || gDst == 0 || oSrc == 0 || oDst == 0 {
		t.Fatalf("could not resolve outgoing stock locations: godo(%d->%d) reference(%d->%d)", gSrc, gDst, oSrc, oDst)
	}

	var (
		gProduct, oProduct int64
		gQuant, oQuant     int64
		gPicks, oPicks     []int64
	)

	t.Cleanup(func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		h.cleanupReservationRace(t, gProduct, oProduct, gQuant, oQuant, gPicks, oPicks)
	})

	// One ZQ7 storable product per side. Both must be storable or neither side
	// keeps a quant at all.
	gProduct, _ = h.godoCreateStorableProduct(t, productName)
	oProduct = h.odooCreateModel(t, "product.product", map[string]interface{}{"name": productName, "is_storable": true})
	oStorable := h.odooReadFields(t, "product.product", oProduct, []interface{}{"is_storable"})["is_storable"]
	if oStorable != true {
		t.Fatalf("reference product is_storable = %v, want true", oStorable)
	}

	// Two outgoing pickings each demanding one unit, confirmed before any stock
	// exists so action_confirm cannot have reserved for them.
	for i := 0; i < 2; i++ {
		name := fmt.Sprintf("%s/RACE/%s/%d", seedPrefix, suffix, i)
		gPicks = append(gPicks, h.godoCreatePickingWithMove(t, name,
			m2oIDOrZero(gOutType["id"]), gSrc, gDst, gProduct, 1.0))
		oPicks = append(oPicks, h.odooCreatePickingWithMove(t, name,
			m2oIDOrZero(oOutType["id"]), oSrc, oDst, oProduct, 1.0))
		h.godoPickingMethodRequired(t, "action_confirm", gPicks[i])
		h.referencePickingMethodRequired(t, "action_confirm", oPicks[i])
	}

	// Exactly one internal quant of on-hand 1 per side. Creating it directly
	// (rather than validating a receipt) keeps the reference free of a done
	// move it could never unlink.
	gQuant = h.godoCreateModel(t, "stock.quant", map[string]interface{}{
		"product_id": gProduct, "location_id": gSrc, "quantity": 1.0,
	})
	oQuant = h.odooCreateModel(t, "stock.quant", map[string]interface{}{
		"product_id": oProduct, "location_id": oSrc, "quantity": 1.0,
	})

	beforeG := h.godoReservationOutcome(t, gProduct, gPicks)
	beforeO := h.referenceReservationOutcome(t, oProduct, oPicks)
	if !almostEqual(beforeG.onHand, 1) || !almostEqual(beforeO.onHand, 1) {
		t.Fatalf("setup: want one unit on hand per side, got godo %.4f and reference %.4f", beforeG.onHand, beforeO.onHand)
	}
	if !almostEqual(beforeG.reserved, 0) || !almostEqual(beforeO.reserved, 0) {
		t.Fatalf("setup: want nothing reserved before the race, got godo %.4f and reference %.4f", beforeG.reserved, beforeO.reserved)
	}
	t.Logf("setup: one unit on hand and nothing reserved on both sides (godo %.1f/%.1f, reference %.1f/%.1f)",
		beforeG.onHand, beforeG.reserved, beforeO.onHand, beforeO.reserved)

	// The two sides are raced separately, each with its own start barrier.
	gCalls := h.raceActionAssign(t, "godo", gPicks)
	h.assertRaceOverlapped(t, "godo", gCalls)
	oLogCalls := h.raceActionAssign(t, "reference", oPicks)
	h.assertRaceOverlapped(t, "reference", oLogCalls)

	afterG := h.godoReservationOutcome(t, gProduct, gPicks)
	afterO := h.referenceReservationOutcome(t, oProduct, oPicks)
	t.Logf("godo     : movesReserved=%d moveQuantityTotal=%.4f onHand=%.4f reserved=%.4f",
		afterG.movesReserved, afterG.moveTotal, afterG.onHand, afterG.reserved)
	t.Logf("reference: movesReserved=%d moveQuantityTotal=%.4f onHand=%.4f reserved=%.4f",
		afterO.movesReserved, afterO.moveTotal, afterO.onHand, afterO.reserved)

	if !almostEqual(afterG.onHand, 1) || !almostEqual(afterO.onHand, 1) {
		t.Fatalf("on-hand changed during the race: godo %.4f, reference %.4f, want 1 on both", afterG.onHand, afterO.onHand)
	}

	// godo is the system under test and its contract is the hard assertion:
	// availableQuantity reads the quant FOR UPDATE, so it must admit exactly one
	// reservation and never over-reserve. A failure here names godo.
	if afterG.reserved > afterG.onHand+quantEpsilon {
		t.Fatalf("godo over-reserved: reserved_quantity %.4f exceeds on-hand %.4f", afterG.reserved, afterG.onHand)
	}
	if !afterG.exactlyOneUnit() {
		t.Fatalf("godo did not admit exactly one reservation: movesReserved=%d moveQuantityTotal=%.4f onHand=%.4f reserved=%.4f, want one move reserved and reserved_quantity == quantity == 1",
			afterG.movesReserved, afterG.moveTotal, afterG.onHand, afterG.reserved)
	}

	// The reference is the oracle, not the system under test. The criterion's
	// expected outcome is exactly one reservation on both, but the reference's
	// _get_reserve_quantity reads availability with an unlocked search before
	// _update_available_quantity takes FOR NO KEY UPDATE SKIP LOCKED, so a
	// genuine overlap lets both calls reserve the one free unit. That measured
	// divergence is recorded here rather than forced to agree, and no production
	// code is changed to match it: reconciling it is a separate owner decision.
	if afterO.exactlyOneUnit() {
		t.Logf("equivalent: both systems admitted exactly one reservation of the one-unit quant (reserved_quantity == quantity == 1)")
	} else {
		t.Logf("RECORDED DIVERGENCE: godo admitted exactly one reservation (movesReserved=%d, moveQuantityTotal=%.4f, reserved=%.4f of on-hand %.4f); the reference did not (movesReserved=%d, moveQuantityTotal=%.4f, reserved=%.4f of on-hand %.4f). The criterion expects exactly one reservation on both; recorded, not forced.",
			afterG.movesReserved, afterG.moveTotal, afterG.reserved, afterG.onHand,
			afterO.movesReserved, afterO.moveTotal, afterO.reserved, afterO.onHand)
	}
}

// reservationRaceCall is one in-flight action_assign request: its wall-clock
// interval, so the test can show the two genuinely overlapped, and its result.
type reservationRaceCall struct {
	system string
	id     int64
	start  time.Time
	end    time.Time
	class  *rpcErrorClass
	err    error
}

// raceActionAssign dispatches one action_assign per id at the same instant.
// Every call records its interval; the start channel releases them together so
// the read-then-write window overlaps rather than the calls running in sequence.
func (h *diffHarness) raceActionAssign(t *testing.T, system string, ids []int64) []reservationRaceCall {
	t.Helper()
	calls := make([]reservationRaceCall, len(ids))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func(i int, id int64) {
			defer wg.Done()
			calls[i].system = system
			calls[i].id = id
			<-start
			calls[i].start = time.Now()
			if system == "godo" {
				_, calls[i].class, calls[i].err = h.godoExecuteKW(t, "stock.picking", "action_assign", []interface{}{[]interface{}{id}}, nil)
			} else {
				_, calls[i].class, calls[i].err = h.odooExecuteKW(t, "stock.picking", "action_assign", []interface{}{[]interface{}{id}}, nil)
			}
			calls[i].end = time.Now()
		}(i, id)
	}
	close(start)
	wg.Wait()
	return calls
}

// assertRaceOverlapped fails when the two calls did not overlap in wall-clock
// time: a serialised pair proves nothing about concurrency. It logs the two
// intervals either way.
func (h *diffHarness) assertRaceOverlapped(t *testing.T, system string, calls []reservationRaceCall) {
	t.Helper()
	if len(calls) != 2 {
		t.Fatalf("%s race dispatched %d calls, want 2", system, len(calls))
	}
	for i, call := range calls {
		if call.err != nil {
			t.Fatalf("%s action_assign on picking %d transport failure: %v", system, call.id, call.err)
		}
		if call.class != nil {
			t.Fatalf("%s action_assign on picking %d failed: %s: %s", system, call.id, call.class.Name, call.class.Message)
		}
		t.Logf("%s action_assign picking %d ran %s .. %s", system, call.id,
			call.start.Format("15:04:05.000000"), call.end.Format("15:04:05.000000"))
		_ = i
	}
	first, second := calls[0], calls[1]
	if !first.start.Before(second.end) || !second.start.Before(first.end) {
		t.Fatalf("%s race serialised: [%s .. %s] and [%s .. %s] do not overlap, so the two calls did not contend",
			system,
			first.start.Format("15:04:05.000000"), first.end.Format("15:04:05.000000"),
			second.start.Format("15:04:05.000000"), second.end.Format("15:04:05.000000"))
	}
}

// reservationOutcome is what one system did to the single on-hand unit.
type reservationOutcome struct {
	movesReserved int
	moveTotal     float64
	onHand        float64
	reserved      float64
}

// exactlyOneUnit reports the criterion's expected outcome: exactly one move
// reserved and reserved_quantity equal to quantity equal to 1.
func (o reservationOutcome) exactlyOneUnit() bool {
	return o.movesReserved == 1 &&
		almostEqual(o.moveTotal, 1) &&
		almostEqual(o.reserved, 1) &&
		almostEqual(o.onHand, 1)
}

func almostEqual(a, b float64) bool {
	return a-b <= quantEpsilon && b-a <= quantEpsilon
}

// godoReservationOutcome reads how many of the pickings' moves hold stock and
// the product's on-hand and reserved totals.
func (h *diffHarness) godoReservationOutcome(t *testing.T, productID int64, pickingIDs []int64) reservationOutcome {
	t.Helper()
	outcome := reservationOutcome{onHand: h.godoOnHand(t, productID), reserved: h.godoReservedFor(t, productID)}
	for _, id := range pickingIDs {
		for _, move := range h.godoSearchRecords(t, "stock.move",
			[]interface{}{[]interface{}{"picking_id", "=", id}},
			[]interface{}{"quantity"}, 100, "id asc") {
			value, ok := numericFrom(move["quantity"])
			if !ok {
				t.Fatalf("godo stock.move quantity is %T (%v), want a JSON number", move["quantity"], move["quantity"])
			}
			if value > quantEpsilon {
				outcome.movesReserved++
			}
			outcome.moveTotal += value
		}
	}
	return outcome
}

// referenceReservationOutcome mirrors godoReservationOutcome on the reference.
func (h *diffHarness) referenceReservationOutcome(t *testing.T, productID int64, pickingIDs []int64) reservationOutcome {
	t.Helper()
	outcome := reservationOutcome{onHand: h.odooOnHand(t, productID), reserved: h.odooReservedFor(t, productID)}
	for _, id := range pickingIDs {
		for _, move := range h.odooSearchMoves(t, id, []interface{}{"quantity", "state"}) {
			value, ok := numericFrom(move["quantity"])
			if !ok {
				t.Fatalf("reference stock.move quantity is %T (%v), want a JSON number", move["quantity"], move["quantity"])
			}
			if value > quantEpsilon {
				outcome.movesReserved++
			}
			outcome.moveTotal += value
		}
	}
	return outcome
}

// referencePickingMethodRequired runs a workflow method on one reference
// picking and fails on a transport error or a server-side error class.
func (h *diffHarness) referencePickingMethodRequired(t *testing.T, method string, id int64) {
	t.Helper()
	if _, class, err := h.odooExecuteKW(t, "stock.picking", method, []interface{}{[]interface{}{id}}, nil); err != nil {
		t.Fatalf("reference %s %d transport failure: %v", method, id, err)
	} else if class != nil {
		t.Fatalf("reference %s %d failed: %s: %s", method, id, class.Name, class.Message)
	}
}

// odooLocationByUsage finds a reference location with the given usage.
func (h *diffHarness) odooLocationByUsage(t *testing.T, usage string) int64 {
	t.Helper()
	var rows []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "stock.location", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"usage", "=", usage}}},
		map[string]interface{}{"fields": []interface{}{"id", "usage"}, "limit": 1}, &rows); err != nil {
		t.Fatalf("reference search_read stock.location failed: %v", err)
	}
	if len(rows) == 0 {
		return 0
	}
	return asInt64(rows[0]["id"])
}

// cleanupReservationRace removes everything this test created without ever
// validating a transfer: action_cancel then unlink on both sides, then the
// quants and products. It re-queries the created ids and reports anything that
// survives instead of assuming the delete worked.
func (h *diffHarness) cleanupReservationRace(t *testing.T, gProduct, oProduct, gQuant, oQuant int64, gPicks, oPicks []int64) {
	t.Helper()

	for _, id := range gPicks {
		// Cancelling a non-done picking releases whatever it reserved; unlink
		// then deletes it and its moves.
		h.godoReservationCleanupMethod(t, "action_cancel", id)
		h.godoReservationCleanupMethod(t, "unlink", id)
	}
	for _, id := range oPicks {
		h.referenceCleanupMethod(t, "action_cancel", id)
		h.odooUnlinkModel(t, "stock.picking", id)
	}

	// godo's quant and product are ordinary rows; delete the quant first so the
	// product has no foreign key holding it.
	if gQuant != 0 {
		h.godoDeleteModel(t, "stock.quant", gQuant)
	}
	if gProduct != 0 {
		h.godoDeleteModel(t, "product.product", gProduct)
	}

	// The reference's stock.quant ACL forbids unlink and the product's FK then
	// pins the product, so zero the quant and archive the product: the
	// documented ZQ7 residue scripts/purge-reference-test-residue.sh removes.
	if oQuant != 0 {
		if err := h.odoo.ExecuteKW(h.ctx, "stock.quant", "write",
			[]interface{}{[]interface{}{oQuant}, map[string]interface{}{"quantity": 0.0}}, nil, nil); err != nil {
			h.reportReferenceCleanup(t, "reference zero stock.quant %d failed: %v", oQuant, err)
		}
		h.odooResidueUnlink(t, "stock.quant", oQuant)
	}
	if oProduct != 0 {
		h.odooArchiveModel(t, "product.product", oProduct)
		h.odooResidueUnlink(t, "product.product", oProduct)
	}

	// Re-query: the transfers must be gone on both sides.
	for _, id := range gPicks {
		if h.godoRecordExists(t, "stock.picking", id) {
			h.reportReferenceCleanup(t, "godo stock.picking %d survived cleanup", id)
		}
	}
	for _, id := range oPicks {
		if h.odooRecordExists("stock.picking", id) {
			h.reportReferenceCleanup(t, "reference stock.picking %d survived cleanup", id)
		}
	}
	if gProduct != 0 && h.godoRecordExists(t, "product.product", gProduct) {
		h.reportReferenceCleanup(t, "godo product.product %d survived cleanup", gProduct)
	}
	if oProduct != 0 && h.odooRecordExists("product.product", oProduct) {
		h.logf("reference product.product %d is archived and its zeroed quant remains; "+
			"scripts/purge-reference-test-residue.sh removes the documented ZQ7 residue", oProduct)
	}
}

// godoReservationCleanupMethod runs a teardown method on one godo picking and
// logs (rather than fails the whole test on) a failure, so one stuck row does
// not hide the state of the others.
func (h *diffHarness) godoReservationCleanupMethod(t *testing.T, method string, id int64) {
	t.Helper()
	var (
		class *rpcErrorClass
		err   error
	)
	if method == "unlink" {
		_, class, err = h.godoExecuteKW(t, "stock.picking", "unlink", []interface{}{[]interface{}{id}}, nil)
	} else {
		_, class, err = h.godoExecuteKW(t, "stock.picking", method, []interface{}{[]interface{}{id}}, nil)
	}
	if err != nil {
		h.logf("godo %s %d transport failure: %v", method, id, err)
	} else if class != nil {
		h.logf("godo %s %d failed: %s: %s", method, id, class.Name, class.Message)
	}
}

// referenceCleanupMethod is godoReservationCleanupMethod for the reference.
func (h *diffHarness) referenceCleanupMethod(t *testing.T, method string, id int64) {
	t.Helper()
	if _, class, err := h.odooExecuteKW(t, "stock.picking", method, []interface{}{[]interface{}{id}}, nil); err != nil {
		h.logf("reference %s %d transport failure: %v", method, id, err)
	} else if class != nil {
		h.logf("reference %s %d failed: %s: %s", method, id, class.Name, class.Message)
	}
}

// odooResidueUnlink attempts an unlink whose refusal is the documented ZQ7
// residue -- a quant the stock ACL forbids deleting and the product its FK then
// pins -- and logs the refusal instead of failing the test, which would make
// every run red for a reference limitation the task says to record rather than
// force. scripts/purge-reference-test-residue.sh deletes both.
func (h *diffHarness) odooResidueUnlink(t *testing.T, model string, id int64) {
	t.Helper()
	if err := h.odoo.ExecuteKW(h.ctx, model, "unlink", []interface{}{[]interface{}{id}}, nil, nil); err != nil {
		if !h.odooRecordExists(model, id) {
			return
		}
		h.logf("reference unlink %s id %d refused (%v); left as documented ZQ7 residue for scripts/purge-reference-test-residue.sh", model, id, err)
	}
}

// godoRecordExists reports whether a godo row still exists.
func (h *diffHarness) godoRecordExists(t *testing.T, model string, id int64) bool {
	t.Helper()
	records := h.godoSearchRecords(t, model,
		[]interface{}{[]interface{}{"id", "=", id}}, []interface{}{"id"}, 1, "id asc")
	return len(records) > 0
}
