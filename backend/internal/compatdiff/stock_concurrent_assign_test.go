package compatdiff

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

// quantEpsilon absorbs the numeric(15,4) rounding of the quantities these
// assertions compare. The scenario moves whole units, so any real divergence is
// far larger than this.
const quantEpsilon = 1e-6

// concurrentAssignRounds is how many two-delivery races the test runs. One race
// is enough for the invariant; the loop exists to make the test sensitive to a
// missing lock, because two HTTP calls only overlap inside the quant's
// read-then-write window some of the time. Both deliveries of every pair are
// built and confirmed before any stock exists, so action_confirm cannot have
// taken the reservation first: the concurrent action_assign calls are the only
// thing that can reserve.
const concurrentAssignRounds = 25

// TestStockConcurrentAssignRespectsOnHand is the APP-STOCK-001 concurrency
// scenario. availableQuantity reads the quant `FOR UPDATE`, so two reservations
// against the same stock serialize inside their call transactions; this test
// exercises that lock through the same JSON-RPC surface a client uses, where
// each call is its own transaction (api/jsonrpc.executeInTransaction).
//
// The scenario is deliberately the one the criterion names: a single quant that
// can cover only one of two deliveries. Both deliveries demand one unit, the
// quant holds one unit, and both action_assign calls are dispatched together
// behind a start barrier. Exactly one delivery may win the unit, so the quant's
// reserved_quantity must never exceed its quantity. Without the lock both calls
// could read the same free unit and each reserve it, leaving reserved 2 against
// an on-hand of 1; the loop makes that likely to surface.
//
// It is godo-only on purpose. The reference serializes the same way (and
// assertReservedWithinOnHand pins the invariant that matters), but driving two
// concurrent reservations against the shared pinned reference over XML-RPC
// would leave nondeterministic done transfers that cannot be unlinked, and the
// acceptance is godo's own behaviour under concurrency. The harness is reused
// so the setup is identical to the stock differentials.
func TestStockConcurrentAssignRespectsOnHand(t *testing.T) {
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	if !h.godoHasModel(t, "stock.picking") {
		t.Skipf("godo at %s does not expose stock.picking; skipping concurrent reservation test", godoURL)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	productName := fmt.Sprintf("%s-Stock-Concurrent-%s", seedPrefix, suffix)

	// Resolve the outgoing and incoming operation types and their locations once
	// so every delivery in the loop draws from the same internal quant.
	outType := h.godoPickingType(t, "outgoing")
	outSrc := m2oIDOrZero(outType["default_location_src_id"])
	if outSrc == 0 {
		outSrc = h.godoLocationByUsage(t, "internal")
	}
	outDst := m2oIDOrZero(outType["default_location_dest_id"])
	if outDst == 0 {
		outDst = h.godoLocationByUsage(t, "customer")
	}
	inType := h.godoPickingType(t, "incoming")
	inSrc := m2oIDOrZero(inType["default_location_src_id"])
	if inSrc == 0 {
		inSrc = h.godoLocationByUsage(t, "supplier")
	}
	inDst := m2oIDOrZero(inType["default_location_dest_id"])
	if inDst == 0 {
		inDst = h.godoLocationByUsage(t, "internal")
	}
	if outSrc == 0 || outDst == 0 || inSrc == 0 || inDst == 0 {
		t.Fatalf("could not resolve stock locations: out(%d->%d) in(%d->%d)", outSrc, outDst, inSrc, inDst)
	}

	gProduct, _, _ := h.godoCreateStorableProduct(t, productName)
	gReceipt := int64(0)
	receiptDone := false
	type deliveryPair struct{ first, second int64 }
	pairs := make([]deliveryPair, concurrentAssignRounds)

	t.Cleanup(func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		for i := range pairs {
			for _, id := range []int64{pairs[i].first, pairs[i].second} {
				if id != 0 {
					h.godoDeleteModel(t, "stock.picking", id)
				}
			}
		}
		if !receiptDone && gReceipt != 0 {
			h.godoDeleteModel(t, "stock.picking", gReceipt)
		}
		if gProduct != 0 {
			h.godoArchiveModel(t, "product.product", gProduct)
		}
	})

	// Step 1: build and confirm every outgoing delivery before any stock exists.
	// With nothing on hand action_confirm reserves nothing, so each pair sits
	// confirmed and empty. The receipt below then creates the only unit those
	// calls can compete for.
	for i := range pairs {
		base := fmt.Sprintf("%s/CONC/%s/%02d", seedPrefix, suffix, i)
		first := h.godoCreatePickingWithMove(t, base+"/a", m2oIDOrZero(outType["id"]), outSrc, outDst, gProduct, 1.0)
		second := h.godoCreatePickingWithMove(t, base+"/b", m2oIDOrZero(outType["id"]), outSrc, outDst, gProduct, 1.0)
		h.godoPickingMethodRequired(t, "action_confirm", first)
		h.godoPickingMethodRequired(t, "action_confirm", second)
		pairs[i] = deliveryPair{first: first, second: second}
	}
	h.assertReservedWithinOnHand(t, "before the receipt", gProduct, 0.0, 0.0)

	// Step 2: exactly one unit on hand. The quant can cover one delivery of the
	// pair and no more.
	gReceipt = h.godoCreatePickingWithMove(t,
		fmt.Sprintf("%s/CONC/%s/IN", seedPrefix, suffix),
		m2oIDOrZero(inType["id"]), inSrc, inDst, gProduct, 1.0)
	h.godoPickingMethodRequired(t, "action_confirm", gReceipt)
	h.godoPickingMethodRequired(t, "button_validate", gReceipt)
	receiptDone = true
	onHand, reserved := h.assertReservedWithinOnHand(t, "after the receipt", gProduct, 1.0, 0.0)
	t.Logf("on-hand %.4f, reserved %.4f after the one-unit receipt", onHand, reserved)

	// Step 3: race action_assign on both deliveries of every pair.
	for i := range pairs {
		ids := []int64{pairs[i].first, pairs[i].second}
		outcomes := h.godoRaceActionAssign(t, ids)
		for j, outcome := range outcomes {
			if outcome.err != nil {
				t.Fatalf("round %d: action_assign on delivery %d transport failure: %v", i, ids[j], outcome.err)
			}
			if outcome.class != nil {
				t.Fatalf("round %d: action_assign on delivery %d failed: %s: %s", i, ids[j], outcome.class.Name, outcome.class.Message)
			}
		}

		// reserved_quantity must equal the one unit exactly: never 2 (both calls
		// saw the same free unit) and never 0 (the lock could still have lost a
		// reservation that should have been made).
		onHand, reserved = h.assertReservedWithinOnHand(t, fmt.Sprintf("round %d", i), gProduct, 1.0, 1.0)
		moveTotal := h.godoMoveQuantityTotal(t, ids)
		if moveTotal != reserved {
			t.Fatalf("round %d: the two moves hold %.4f but the quant reserved %.4f; a reservation and a move quantity disagree", i, moveTotal, reserved)
		}
		if i == 0 {
			t.Logf("round %d: on-hand %.4f, reserved %.4f, move quantity total %.4f (one delivery won the unit, the other reserved nothing)",
				i, onHand, reserved, moveTotal)
		}

		// Release the winner before the next round: unlinking a delivery frees
		// what its open moves hold, so the quant returns to fully unreserved.
		for _, id := range ids {
			h.godoPickingMethodRequired(t, "unlink", id)
		}
		pairs[i] = deliveryPair{}
		h.assertReservedWithinOnHand(t, fmt.Sprintf("round %d cleanup", i), gProduct, 1.0, 0.0)
	}

	t.Logf("all %d concurrent two-delivery reservation races stayed within the one unit on hand", concurrentAssignRounds)
}

// concurrentAssignOutcome is one goroutine's result from the race.
type concurrentAssignOutcome struct {
	class *rpcErrorClass
	err   error
}

// godoRaceActionAssign dispatches one action_assign RPC per id at the same
// instant. Each call becomes its own transaction server-side, so this is the
// concurrency the criterion asks for; the start channel releases every request
// together to keep the quant's read-then-write window overlapping.
func (h *diffHarness) godoRaceActionAssign(t *testing.T, ids []int64) []concurrentAssignOutcome {
	t.Helper()
	outcomes := make([]concurrentAssignOutcome, len(ids))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func(i int, id int64) {
			defer wg.Done()
			<-start
			_, class, err := h.godoExecuteKW(t, "stock.picking", "action_assign", []interface{}{[]interface{}{id}}, nil)
			outcomes[i] = concurrentAssignOutcome{class: class, err: err}
		}(i, id)
	}
	close(start)
	wg.Wait()
	return outcomes
}

// godoPickingMethodRequired runs a workflow method on one picking and fails on a
// transport error or a server-side error class.
func (h *diffHarness) godoPickingMethodRequired(t *testing.T, method string, id int64) {
	t.Helper()
	if method == "unlink" {
		if _, class, err := h.godoExecuteKW(t, "stock.picking", "unlink", []interface{}{[]interface{}{id}}, nil); err != nil {
			t.Fatalf("godo unlink %d transport failure: %v", id, err)
		} else if class != nil {
			t.Fatalf("godo unlink %d failed: %s: %s", id, class.Name, class.Message)
		}
		return
	}
	if _, class, err := h.godoExecuteKW(t, "stock.picking", method, []interface{}{[]interface{}{id}}, nil); err != nil {
		t.Fatalf("godo %s %d transport failure: %v", method, id, err)
	} else if class != nil {
		t.Fatalf("godo %s %d failed: %s: %s", method, id, class.Name, class.Message)
	}
}

// godoMoveQuantityTotal sums the `quantity` the pickings' moves hold, which is
// the reservation recorded on each move.
func (h *diffHarness) godoMoveQuantityTotal(t *testing.T, pickingIDs []int64) float64 {
	t.Helper()
	var total float64
	for _, id := range pickingIDs {
		for _, move := range h.godoSearchRecords(t, "stock.move",
			[]interface{}{[]interface{}{"picking_id", "=", id}},
			[]interface{}{"quantity", "state"}, 100, "id asc") {
			value, ok := numericFrom(move["quantity"])
			if !ok {
				t.Fatalf("stock.move quantity is %T (%v), want a JSON number", move["quantity"], move["quantity"])
			}
			total += value
		}
	}
	return total
}

// assertReservedWithinOnHand reads the product's reservable quants and asserts
// the invariant the acceptance criterion is about: reserved_quantity never
// exceeds the on-hand quantity, at any quant and in total. It also pins the
// expected on-hand and reserved totals so a round cannot pass merely by
// reserving nothing. Reservable locations mirror availableQuantity: internal
// and transit.
func (h *diffHarness) assertReservedWithinOnHand(t *testing.T, step string, productID int64, wantOnHand, wantReserved float64) (float64, float64) {
	t.Helper()
	reservable := map[int64]bool{}
	for _, loc := range h.godoSearchRecords(t, "stock.location",
		[]interface{}{}, []interface{}{"id", "usage"}, 1000, "id asc") {
		usage, _ := loc["usage"].(string)
		if usage == "internal" || usage == "transit" {
			reservable[asInt64(loc["id"])] = true
		}
	}

	var onHand, reserved float64
	var violations []string
	for _, quant := range h.godoSearchRecords(t, "stock.quant",
		[]interface{}{[]interface{}{"product_id", "=", productID}},
		[]interface{}{"id", "quantity", "reserved_quantity", "location_id"}, 1000, "id asc") {
		if !reservable[m2oIDOrZero(quant["location_id"])] {
			continue
		}
		quantity, ok := numericFrom(quant["quantity"])
		if !ok {
			t.Fatalf("%s: stock.quant quantity is %T (%v), want a JSON number", step, quant["quantity"], quant["quantity"])
		}
		reservation, ok := numericFrom(quant["reserved_quantity"])
		if !ok {
			t.Fatalf("%s: stock.quant reserved_quantity is %T (%v), want a JSON number", step, quant["reserved_quantity"], quant["reserved_quantity"])
		}
		onHand += quantity
		reserved += reservation
		if reservation > quantity+quantEpsilon {
			violations = append(violations, fmt.Sprintf("quant %v reserves %.4f against %.4f on hand", quant["id"], reservation, quantity))
		}
	}
	if len(violations) > 0 {
		t.Fatalf("%s: reserved_quantity exceeds the on-hand quantity: %v", step, violations)
	}
	if reserved > onHand+quantEpsilon {
		t.Fatalf("%s: total reserved_quantity %.4f exceeds on-hand %.4f", step, reserved, onHand)
	}
	if diff := onHand - wantOnHand; diff > quantEpsilon || diff < -quantEpsilon {
		t.Fatalf("%s: on-hand = %.4f, want %.4f", step, onHand, wantOnHand)
	}
	if diff := reserved - wantReserved; diff > quantEpsilon || diff < -quantEpsilon {
		t.Fatalf("%s: reserved_quantity = %.4f, want %.4f (the race must not over- or under-reserve)", step, reserved, wantReserved)
	}
	return onHand, reserved
}
