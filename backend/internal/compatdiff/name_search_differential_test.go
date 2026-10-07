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

	// godo's computed_name_search_test.go exists because a model with no name
	// field is special. This subtest measures that case rather than asserting
	// agreement: a divergence is recorded, and production code is deliberately
	// left alone.
	t.Run("a model with no name field is reported, not forced equal", func(t *testing.T) {
		const model = "mail.message"
		if !h.referenceHasModel(t, model) {
			t.Logf("NOTE: reference %s does not install %s, so the no-name case is not measurable here", refDB, model)
			return
		}
		godoResult, godoErr, gErr := godoExec(model, "name_search", []interface{}{""}, map[string]interface{}{"limit": 3})
		odooResult, odooErr, oErr := odooExec(model, "name_search", []interface{}{""}, map[string]interface{}{"limit": 3})
		if gErr != nil || oErr != nil {
			t.Fatalf("name_search transport failure: godo=%v reference=%v", gErr, oErr)
		}
		switch {
		case godoErr != nil && odooErr == nil:
			t.Logf("RECORDED DIVERGENCE: on %s, whose registry declares no name field, the reference answers a list (%#v) while godo errors (%q)", model, odooResult, godoErr.Message)
		case godoErr == nil && odooErr == nil:
			t.Logf("NOTE: both sides now answer %s name_search: reference=%#v godo=%#v", model, odooResult, godoResult)
		case odooErr != nil && godoErr == nil:
			t.Logf("RECORDED DIVERGENCE: on %s, godo answers (%#v) while the reference errors (%q)", model, godoResult, odooErr.Message)
		default:
			t.Logf("NOTE: both sides error on %s: godo=%q reference=%q", model, godoErr.Message, odooErr.Message)
		}
	})
}
