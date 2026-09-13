package compatdiff

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// TestDifferentialSequences pins TECH-002's remaining acceptance leg: the
// date-range / no-gap differential. It seeds four identically configured
// ir.sequence records on both the pinned Odoo reference (godo_ref_apps) and
// godo -- standard and no_gap, each with and without use_date_range, step 2,
// padding 4 and a date-bearing prefix -- then draws from each with
// next_by_code and next_by_id and compares the interpolated strings call by
// call. The first next_by_code call on a use_date_range sequence is exactly the
// reference's "create the current period subsequence, then consume from it"
// path, so it is compared like every other call. An unknown code is included
// because next_by_code returns False (not an error) on both systems.
//
// The reference interpolates year/month from datetime.now(tz) with tz read
// from the RPC context (ir_sequence._get_prefix_suffix). godo interpolates from
// its process-local clock. Passing the host's UTC offset to the reference via
// the context pins both clocks to the same wall time, so the comparison is
// deterministic and cannot flake at a month or year boundary.
//
// Contention: the no_gap implementation serialises through
// `SELECT ... FOR UPDATE NOWAIT` (Odoo 18 _update_nogap). A stateless JSON-RPC
// call commits before it answers, so there is no way to hold a row lock across
// two calls and provoke the "could not obtain lock" path deterministically;
// that leg remains open and is recorded as such in the ledger rather than
// pinned by a timing-dependent test.
func TestDifferentialSequences(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	version, err := pinnedReferenceVersion(refURL)
	if err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}
	t.Logf("pinned Odoo reference reachable at %s (server_version=%q, db=%s)", refURL, version, refDB)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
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
	t.Cleanup(func() { h.purgeSequences(t) })
	// A crashed previous run can leave probes behind; clear them before seeding
	// so a stale row can never be mistaken for ours.
	h.purgeSequences(t)

	// The reference reads the interpolation timezone from the context; godo
	// reads the process clock. Pin the reference to the host's wall clock so
	// year/month tokens cannot differ for reasons unrelated to compatibility.
	tzName := hostTimezoneName()
	kwargs := map[string]interface{}{"context": map[string]interface{}{"tz": tzName}}
	t.Logf("pinning reference interpolation tz to %s (host offset %s)", tzName, time.Now().Format("Z07:00"))

	for _, seed := range sequenceSeeds {
		seed := seed
		t.Run(seed.key, func(t *testing.T) {
			values := map[string]interface{}{
				"name":             "ZQ7SEQ " + seed.key,
				"code":             seed.code,
				"prefix":           seed.prefix,
				"suffix":           "",
				"padding":          4,
				"number_next":      1,
				"number_increment": 2,
				"implementation":   seed.implementation,
				"use_date_range":   seed.useDateRange,
				"active":           true,
			}
			godoID := h.createSequence(t, "godo", values)
			odooID := h.createSequence(t, "reference", values)

			// First call: for use_date_range this creates the period range and
			// consumes 0001 out of it; for the plain variants it is the first
			// value off the row/postgres sequence.
			godoFirst, _, err := h.godoExecuteKW(t, "ir.sequence", "next_by_code", []interface{}{seed.code}, kwargs)
			if err != nil {
				t.Fatalf("godo first next_by_code transport failure: %v", err)
			}
			odooFirst, _, err := h.odooExecuteKW(t, "ir.sequence", "next_by_code", []interface{}{seed.code}, kwargs)
			if err != nil {
				t.Fatalf("reference first next_by_code transport failure: %v", err)
			}
			compareSequenceResult(t, seed.key+"/next_by_code#1", godoFirst, odooFirst)
			if first, ok := odooFirst.(string); ok && !strings.HasSuffix(first, "0001") {
				t.Errorf("%s: reference first value %q does not end in 0001; the date-range first-call contract changed", seed.key, first)
			}

			// Second call advances whatever counter the first call created or
			// used by number_increment (2), so it must end in 0003.
			godoSecond, _, err := h.godoExecuteKW(t, "ir.sequence", "next_by_code", []interface{}{seed.code}, kwargs)
			if err != nil {
				t.Fatalf("godo second next_by_code transport failure: %v", err)
			}
			odooSecond, _, err := h.odooExecuteKW(t, "ir.sequence", "next_by_code", []interface{}{seed.code}, kwargs)
			if err != nil {
				t.Fatalf("reference second next_by_code transport failure: %v", err)
			}
			compareSequenceResult(t, seed.key+"/next_by_code#2", godoSecond, odooSecond)

			// next_by_id must reach the same counter as the code path.
			godoByID, _, err := h.godoExecuteKW(t, "ir.sequence", "next_by_id", []interface{}{[]interface{}{godoID}}, kwargs)
			if err != nil {
				t.Fatalf("godo next_by_id transport failure: %v", err)
			}
			odooByID, _, err := h.odooExecuteKW(t, "ir.sequence", "next_by_id", []interface{}{[]interface{}{odooID}}, kwargs)
			if err != nil {
				t.Fatalf("reference next_by_id transport failure: %v", err)
			}
			compareSequenceResult(t, seed.key+"/next_by_id#3", godoByID, odooByID)
		})
	}

	t.Run("next_by_code unknown code returns False", func(t *testing.T) {
		godoResult, godoClass, err := h.godoExecuteKW(t, "ir.sequence", "next_by_code", []interface{}{unknownSequenceCode}, kwargs)
		if err != nil {
			t.Fatalf("godo unknown-code transport failure: %v", err)
		}
		odooResult, odooClass, err := h.odooExecuteKW(t, "ir.sequence", "next_by_code", []interface{}{unknownSequenceCode}, kwargs)
		if err != nil {
			t.Fatalf("reference unknown-code transport failure: %v", err)
		}
		if godoClass != nil || odooClass != nil {
			t.Fatalf("unknown code should be answered normally, got godo=%+v reference=%+v", godoClass, odooClass)
		}
		if odooResult != false {
			t.Fatalf("pinned reference no longer returns False for an unknown code: got %#v", odooResult)
		}
		if godoResult != false {
			t.Fatalf("godo does not return False for an unknown code: got %#v", godoResult)
		}
		t.Logf("equivalent: both systems return False for unknown code %q", unknownSequenceCode)
	})
}

// sequenceSeed is one ir.sequence configuration seeded identically on both
// systems. Prefixes deliberately cover the three tokens TECH-002 names:
// %(year)s / %(month)s on the plain variants and %(range_year)s on the
// date-range variants.
type sequenceSeed struct {
	key            string
	code           string
	prefix         string
	implementation string
	useDateRange   bool
}

const unknownSequenceCode = "ZQ7SEQ-UNKNOWN"

var sequenceSeeds = []sequenceSeed{
	{key: "standard-plain", code: "ZQ7SEQ-STANDARD", prefix: "ZQ7-STD/%(year)s-%(month)s/", implementation: "standard"},
	{key: "standard-date-range", code: "ZQ7SEQ-STANDARD-DR", prefix: "ZQ7-STDDR/%(range_year)s/%(month)s/", implementation: "standard", useDateRange: true},
	{key: "no-gap-plain", code: "ZQ7SEQ-NOGAP", prefix: "ZQ7-NG/%(year)s/", implementation: "no_gap"},
	{key: "no-gap-date-range", code: "ZQ7SEQ-NOGAP-DR", prefix: "ZQ7-NGDR/%(range_year)s/", implementation: "no_gap", useDateRange: true},
}

func (h *diffHarness) createSequence(t *testing.T, side string, values map[string]interface{}) int64 {
	t.Helper()
	var result interface{}
	var class *rpcErrorClass
	var err error
	if side == "godo" {
		result, class, err = h.godoExecuteKW(t, "ir.sequence", "create", []interface{}{values}, nil)
	} else {
		result, class, err = h.odooExecuteKW(t, "ir.sequence", "create", []interface{}{values}, nil)
	}
	if err != nil {
		t.Fatalf("%s create ir.sequence transport failure: %v", side, err)
	}
	if class != nil {
		t.Fatalf("%s create ir.sequence raised %s: %s", side, class.Name, class.Message)
	}
	value, ok := result.(float64)
	if !ok {
		t.Fatalf("%s create ir.sequence returned %T (%v), want numeric id", side, result, result)
	}
	return int64(value)
}

// purgeSequences removes every ZQ7SEQ probe from both systems. Sequences
// created for a date-range seed cascade to their ir.sequence.date_range rows
// (and, on the reference, to the per-range postgres sequences) on unlink.
func (h *diffHarness) purgeSequences(t *testing.T) {
	t.Helper()
	domain := []interface{}{[]interface{}{"code", "like", "ZQ7SEQ"}}
	for _, side := range []string{"godo", "reference"} {
		ids := h.sequenceSearchIDs(t, side, domain)
		if len(ids) == 0 {
			continue
		}
		var class *rpcErrorClass
		var err error
		if side == "godo" {
			_, class, err = h.godoExecuteKW(t, "ir.sequence", "unlink", []interface{}{ids}, nil)
		} else {
			_, class, err = h.odooExecuteKW(t, "ir.sequence", "unlink", []interface{}{ids}, nil)
		}
		if err != nil {
			t.Errorf("%s purge ir.sequence transport failure for %v: %v", side, ids, err)
		} else if class != nil {
			t.Errorf("%s purge ir.sequence raised %s: %s (ids %v)", side, class.Name, class.Message, ids)
		}
	}
}

func (h *diffHarness) sequenceSearchIDs(t *testing.T, side string, domain []interface{}) []int64 {
	t.Helper()
	var result interface{}
	var class *rpcErrorClass
	var err error
	if side == "godo" {
		result, class, err = h.godoExecuteKW(t, "ir.sequence", "search", []interface{}{domain}, nil)
	} else {
		result, class, err = h.odooExecuteKW(t, "ir.sequence", "search", []interface{}{domain}, nil)
	}
	if err != nil {
		t.Fatalf("%s search ir.sequence transport failure: %v", side, err)
	}
	if class != nil {
		t.Fatalf("%s search ir.sequence raised %s: %s", side, class.Name, class.Message)
	}
	rows, ok := result.([]interface{})
	if !ok {
		t.Fatalf("%s search ir.sequence returned %T (%v), want a list", side, result, result)
	}
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		value, ok := row.(float64)
		if !ok {
			t.Fatalf("%s search ir.sequence returned a non-numeric id %T (%v)", side, row, row)
		}
		ids = append(ids, int64(value))
	}
	return ids
}

func compareSequenceResult(t *testing.T, scenario string, godoValue, odooValue interface{}) {
	t.Helper()
	reference := Observation{Scenario: scenario, Capability: "TECH-002", Operation: "execute_kw", Result: odooValue}
	candidate := Observation{Scenario: scenario, Capability: "TECH-002", Operation: "execute_kw", Result: godoValue}
	if err := Compare(reference, candidate, Options{}); err != nil {
		t.Errorf("%s diverges from the pinned reference:\n%v", scenario, err)
		return
	}
	t.Logf("equivalent: godo matches the pinned Odoo reference for %q", scenario)
}

// hostTimezoneName renders the host's current UTC offset as the fixed-offset
// pytz zone the reference understands, so datetime.now(tz) equals godo's
// time.Now(). Offsets that are not whole hours fall back to UTC rather than
// fabricating a zone name the reference would reject.
func hostTimezoneName() string {
	_, offset := time.Now().Zone()
	if offset == 0 || offset%3600 != 0 {
		return "UTC"
	}
	if offset > 0 {
		return fmt.Sprintf("Etc/GMT-%d", offset/3600)
	}
	return fmt.Sprintf("Etc/GMT+%d", -offset/3600)
}
