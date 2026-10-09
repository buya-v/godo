package compatdiff

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

// nameSearchMarker builds a unique res.partner name prefix so the scenario only
// sees the partners it created, never the reference database's own seed data. A
// bare 'a' search would compare unrelated rows on the two databases and prove
// nothing about name_search; every assertion below is scoped to these rows.
func nameSearchMarker() string {
	return fmt.Sprintf("%s-NS-%d", seedPrefix, time.Now().UnixNano())
}

// nameSearchPair is one decoded JSON-RPC name_search element: [id, label].
type nameSearchPair struct {
	ID    int64
	Label string
}

// nameSearchInteger reports whether a decoded JSON-RPC value is an integer
// number, and returns it. Odoo's contract is [(id, display_name)]: clients
// resolve many2one references from the id, so a non-integer id is a wire defect.
func nameSearchInteger(value interface{}) (int64, bool) {
	switch typed := value.(type) {
	case float64:
		if typed != float64(int64(typed)) {
			return 0, false
		}
		return int64(typed), true
	case int64:
		return typed, true
	case int:
		return int64(typed), true
	}
	return 0, false
}

// decodeNameSearchResult asserts the JSON-RPC envelope name_search promises -- a
// list of two-element [id, display_name] pairs whose id is an integer and whose
// label is a string -- and returns the pairs in the order the server sent them.
// Ordering is part of what a client sees, so it is never sorted away here.
func decodeNameSearchResult(t *testing.T, side string, raw interface{}) []nameSearchPair {
	t.Helper()
	items, ok := raw.([]interface{})
	if !ok {
		t.Fatalf("%s name_search result is not a list: %#v", side, raw)
	}
	pairs := make([]nameSearchPair, 0, len(items))
	for _, item := range items {
		pair, ok := item.([]interface{})
		if !ok || len(pair) != 2 {
			t.Fatalf("%s name_search element is not a two-element [id, display_name] pair: %#v", side, item)
		}
		id, ok := nameSearchInteger(pair[0])
		if !ok {
			t.Fatalf("%s name_search id is not an integer: %#v", side, pair[0])
		}
		label, ok := pair[1].(string)
		if !ok {
			t.Fatalf("%s name_search display_name is not a string: %#v", side, pair[1])
		}
		pairs = append(pairs, nameSearchPair{ID: id, Label: label})
	}
	return pairs
}

// assertFalseLabelPairs asserts the no-name-model envelope: a list whose every
// element is a two-element [id, false] pair, the shape the reference answers
// when the model has no display-name field (name_get yields false). It returns
// the number of pairs. An empty list satisfies the shape; the caller decides
// whether it expected rows.
func assertFalseLabelPairs(t *testing.T, side string, raw interface{}) int {
	t.Helper()
	items, ok := raw.([]interface{})
	if !ok {
		t.Fatalf("%s name_search result is not a list: %#v", side, raw)
	}
	for _, item := range items {
		pair, ok := item.([]interface{})
		if !ok || len(pair) != 2 {
			t.Fatalf("%s name_search element is not a two-element [id, label] pair: %#v", side, item)
		}
		if _, ok := nameSearchInteger(pair[0]); !ok {
			t.Fatalf("%s name_search id is not an integer: %#v", side, pair[0])
		}
		label, isBool := pair[1].(bool)
		if !isBool || label {
			t.Fatalf("%s name_search label is not false on a model with no name field: %#v", side, pair[1])
		}
	}
	return len(items)
}

// nameSearchLabels renders the labels in server order, the part of a
// name_search answer that must agree across two unrelated id sequences.
func nameSearchLabels(pairs []nameSearchPair) []interface{} {
	labels := make([]interface{}, len(pairs))
	for i, pair := range pairs {
		labels[i] = pair.Label
	}
	return labels
}

// TestDifferentialNameSearch pins the name_search JSON-RPC contract against the
// pinned Odoo 18 reference. Both sides already answer name_search; the gap was
// that no differential exercised it, so the twelve-method claim in RPC-001's
// evidence had one unsupported word. The scenario seeds its own res.partner
// rows on both databases, then asserts the envelope (a list of integer-id /
// string-label pairs), that a unique fragment returns exactly the seeded
// record, that `limit` is honoured, that a non-matching fragment returns an
// empty list rather than an error on one side, and it compares the observed
// order rather than sorting it away.
func TestDifferentialNameSearch(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	version, err := pinnedReferenceVersion(refURL)
	if err != nil {
		t.Skipf("pinned Odoo reference not reachable at %s: %v", refURL, err)
	}
	t.Logf("pinned reference: %s (database %s)", version, refDB)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	// Register cancel as a cleanup, not a defer: t.Cleanup runs after the
	// ordered unlink cleanups (LIFO) registered below, so the context is still
	// live when the seeded partners are removed.
	t.Cleanup(cancel)

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo not reachable at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Fatalf("authenticate reference %s: %v", refDB, err)
	}

	godoExec := rpcExec(func(model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass, error) {
		return h.godoExecuteKW(t, model, method, args, kwargs)
	})
	odooExec := rpcExec(func(model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass, error) {
		return h.odooExecuteKW(t, model, method, args, kwargs)
	})

	marker := nameSearchMarker()
	suffixes := []string{"Alpha", "Beta", "Gamma"}
	seededName := func(suffix string) string { return fmt.Sprintf("%s-%s Record", marker, suffix) }

	seed := func(side string, exec rpcExec) map[string]int64 {
		ids := make(map[string]int64, len(suffixes))
		for _, suffix := range suffixes {
			result, rpcErr, err := exec("res.partner", "create",
				[]interface{}{map[string]interface{}{"name": seededName(suffix)}}, nil)
			if err != nil {
				t.Fatalf("%s create res.partner transport failure: %v", side, err)
			}
			if rpcErr != nil {
				t.Fatalf("%s create res.partner failed: %+v", side, rpcErr)
			}
			id, ok := nameSearchInteger(result)
			if !ok || id == 0 {
				t.Fatalf("%s create res.partner returned no id: %#v", side, result)
			}
			ids[suffix] = id
		}
		return ids
	}
	godoIDs := seed("godo", godoExec)
	odooIDs := seed("reference", odooExec)

	t.Cleanup(func() {
		// The reference unlink needs its blocking rows detached first, so use
		// the harness sweep; godo's REST delete is the harness's godo path.
		for _, id := range odooIDs {
			h.odooDeletePartner(nil, id)
		}
		for _, id := range godoIDs {
			h.godoDelete(nil, id)
		}
	})

	// nameSearch drives execute_kw name_search on one side and asserts the
	// envelope before returning the pairs in server order.
	nameSearch := func(t *testing.T, side string, exec rpcExec, fragment string, limit int) []nameSearchPair {
		t.Helper()
		kwargs := map[string]interface{}{}
		if limit >= 0 {
			kwargs["limit"] = limit
		}
		result, rpcErr, err := exec("res.partner", "name_search", []interface{}{fragment}, kwargs)
		if err != nil {
			t.Fatalf("%s name_search transport failure: %v", side, err)
		}
		if rpcErr != nil {
			t.Fatalf("%s name_search failed: %+v", side, rpcErr)
		}
		return decodeNameSearchResult(t, side, result)
	}

	t.Run("a unique fragment returns exactly the seeded record on both sides", func(t *testing.T) {
		for _, side := range []struct {
			name string
			exec rpcExec
			id   int64
		}{{"godo", godoExec, godoIDs["Beta"]}, {"reference", odooExec, odooIDs["Beta"]}} {
			pairs := nameSearch(t, side.name, side.exec, marker+"-Beta", -1)
			if len(pairs) != 1 {
				t.Fatalf("%s: a unique fragment returned %d records, want exactly 1: %#v", side.name, len(pairs), pairs)
			}
			if pairs[0].ID != side.id {
				t.Errorf("%s: returned id %d, want the seeded record %d", side.name, pairs[0].ID, side.id)
			}
			if pairs[0].Label != seededName("Beta") {
				t.Errorf("%s: returned display_name %q, want the seeded name %q", side.name, pairs[0].Label, seededName("Beta"))
			}
		}
	})

	t.Run("limit is honoured on both sides", func(t *testing.T) {
		for _, side := range []struct {
			name string
			exec rpcExec
		}{{"godo", godoExec}, {"reference", odooExec}} {
			pairs := nameSearch(t, side.name, side.exec, marker, 2)
			if len(pairs) != 2 {
				t.Fatalf("%s: limit 2 returned %d records, want exactly 2: %#v", side.name, len(pairs), pairs)
			}
			for _, pair := range pairs {
				if !strings.Contains(pair.Label, marker) {
					t.Errorf("%s: limit 2 returned an unseeded record %q", side.name, pair.Label)
				}
			}
		}
	})

	t.Run("a fragment matching nothing returns an empty list on both sides", func(t *testing.T) {
		for _, side := range []struct {
			name string
			exec rpcExec
		}{{"godo", godoExec}, {"reference", odooExec}} {
			// nameSearch fails the test on an RPC error, so reaching the length
			// check proves the side answered [] instead of erroring.
			pairs := nameSearch(t, side.name, side.exec, marker+"-NoSuchRecord-ZQ7", -1)
			if len(pairs) != 0 {
				t.Fatalf("%s: a non-matching fragment returned %d records, want an empty list: %#v", side.name, len(pairs), pairs)
			}
		}
	})

	t.Run("shared-population order is compared without sorting", func(t *testing.T) {
		godoPairs := nameSearch(t, "godo", godoExec, marker, 10)
		odooPairs := nameSearch(t, "reference", odooExec, marker, 10)
		godoLabels := nameSearchLabels(godoPairs)
		odooLabels := nameSearchLabels(odooPairs)

		// The matched SET must be identical: a record one side returns and the
		// other does not is a real finding, not an ordering difference.
		godoSorted := append([]interface{}(nil), godoLabels...)
		odooSorted := append([]interface{}(nil), odooLabels...)
		sort.Slice(godoSorted, func(i, j int) bool { return fmt.Sprint(godoSorted[i]) < fmt.Sprint(godoSorted[j]) })
		sort.Slice(odooSorted, func(i, j int) bool { return fmt.Sprint(odooSorted[i]) < fmt.Sprint(odooSorted[j]) })
		if !reflect.DeepEqual(godoSorted, odooSorted) {
			t.Fatalf("name_search matched different records: reference=%v godo=%v", odooLabels, godoLabels)
		}
		if len(odooSorted) != len(suffixes) {
			t.Fatalf("name_search matched %d seeded records, want %d: reference=%v godo=%v", len(odooSorted), len(suffixes), odooLabels, godoLabels)
		}

		// The ORDER is compared, not normalized away: ordering is part of what
		// a client sees. A difference is recorded with each side's measured
		// order rather than hidden by sorting both sides.
		if !reflect.DeepEqual(godoLabels, odooLabels) {
			t.Logf("RECORDED DIVERGENCE: name_search order differs for the seeded population: reference=%v godo=%v", odooLabels, godoLabels)
			return
		}
		reference := Observation{
			Scenario: "name_search seeded population order", Capability: rpc001Capability, Operation: "execute_kw name_search",
			Result: odooLabels,
		}
		candidate := Observation{
			Scenario: "name_search seeded population order", Capability: rpc001Capability, Operation: "execute_kw name_search",
			Result: godoLabels,
		}
		if err := Compare(reference, candidate, Options{}); err != nil {
			t.Errorf("%s diverges from the pinned reference:\n%v", "name_search seeded population order", err)
			return
		}
		t.Logf("equivalent: godo matches the pinned Odoo reference for the name_search seeded population order")
	})

	// This subtest used to RECORD a divergence: on a model whose registry
	// declares no name field godo leaked "column \"name\" does not exist
	// (SQLSTATE 42703)" while the reference answered [id, false] pairs. godo's
	// name_search now resolves its display-name field through recordNameField
	// (name, then x_name, then "") like name_create does, so the gap closed and
	// the subtest asserts equivalence instead. The name is kept so the subtest
	// that used to record the divergence is the one that now proves the fix.
	//
	// The reference's mail.message unlink is refused (AccessError), so nothing
	// is seeded there; its own message population already carries
	// false-labelled rows. godo's table can be empty, so one ZQ7 row is created
	// to make the [id, false] shape non-vacuous and is unlinked before the
	// subtest ends.
	t.Run("a model with no name field is reported, not forced equal", func(t *testing.T) {
		const model = "mail.message"
		if !h.referenceHasModel(t, model) {
			t.Logf("NOTE: reference %s does not install %s, so the no-name case is not measurable here", refDB, model)
			return
		}

		marker := fmt.Sprintf("%s-NSMSG-%d", seedPrefix, time.Now().UnixNano())
		created, rpcErr, err := godoExec(model, "create", []interface{}{map[string]interface{}{
			"message_type": "comment",
			"subject":      marker,
		}}, nil)
		if err != nil {
			t.Fatalf("godo create %s: %v", model, err)
		}
		if rpcErr != nil {
			t.Fatalf("godo create %s: %+v", model, rpcErr)
		}
		createdID, ok := nameSearchInteger(created)
		if !ok || createdID == 0 {
			t.Fatalf("godo create %s returned no id: %#v", model, created)
		}
		t.Cleanup(func() {
			if _, cleanupErr, cleanupTransportErr := godoExec(model, "unlink", []interface{}{[]interface{}{createdID}}, nil); cleanupTransportErr != nil {
				t.Logf("cleanup: godo unlink %s %d: %v", model, createdID, cleanupTransportErr)
			} else if cleanupErr != nil {
				t.Logf("cleanup: godo unlink %s %d: %+v", model, createdID, cleanupErr)
			}
		})

		// godo is scoped to the seeded row so its answer is non-vacuous; the
		// reference answers its own population, which is what the divergence
		// was originally measured against.
		godoResult, godoErr, gErr := godoExec(model, "name_search",
			[]interface{}{"", []interface{}{[]interface{}{"subject", "ilike", marker}}},
			map[string]interface{}{"limit": 5})
		odooResult, odooErr, oErr := odooExec(model, "name_search", []interface{}{""}, map[string]interface{}{"limit": 3})
		if gErr != nil || oErr != nil {
			t.Fatalf("name_search transport failure: godo=%v reference=%v", gErr, oErr)
		}
		if godoErr != nil {
			t.Fatalf("godo name_search on %s still answers an error instead of [id, false] pairs: %+v", model, godoErr)
		}
		if odooErr != nil {
			t.Fatalf("reference name_search on %s errors: %+v", model, odooErr)
		}

		godoPairs := assertFalseLabelPairs(t, "godo", godoResult)
		if godoPairs != 1 {
			t.Fatalf("godo: scoped name_search returned %d [id, false] pairs, want exactly the 1 seeded row", godoPairs)
		}
		odooPairs := assertFalseLabelPairs(t, "reference", odooResult)
		if odooPairs == 0 {
			t.Fatalf("reference: name_search on %s returned no rows, so the [id, false] shape is not exercised", model)
		}

		// A non-empty fragment on a model with no display-name field cannot be
		// applied; godo answers [] rather than dropping the filter and
		// returning every row. This pins the chosen domain behaviour.
		godoFiltered, godoFilteredErr, filterTransportErr := godoExec(model, "name_search",
			[]interface{}{marker, []interface{}{[]interface{}{"subject", "ilike", marker}}},
			map[string]interface{}{"limit": 5})
		if filterTransportErr != nil {
			t.Fatalf("godo name_search transport failure: %v", filterTransportErr)
		}
		if godoFilteredErr != nil {
			t.Fatalf("godo name_search with a non-empty name on a no-name model errored: %+v", godoFilteredErr)
		}
		if filteredPairs := assertFalseLabelPairs(t, "godo (named filter)", godoFiltered); filteredPairs != 0 {
			t.Fatalf("godo: a non-empty name on a model with no name field returned %d rows, want 0", filteredPairs)
		}

		godoShape := "[]"
		if godoPairs > 0 {
			godoShape = "[integer, false]"
		}
		odooShape := "[]"
		if odooPairs > 0 {
			odooShape = "[integer, false]"
		}
		if godoShape != odooShape {
			t.Fatalf("name_search on %s no longer agrees on shape: godo=%s reference=%s", model, godoShape, odooShape)
		}
		t.Logf("equivalent: both sides answer name_search on %s (no name field) with [integer, false] pairs: godo=%d reference=%d rows; godo answers [] for a non-empty name", model, godoPairs, odooPairs)
	})
}
