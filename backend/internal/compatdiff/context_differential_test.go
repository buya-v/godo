package compatdiff

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"
)

// ORM-009 driver: the JSON-RPC environment/context surface. Odoo threads the
// per-call context object (active_test, lang, tz, ...) into the ORM
// environment; godo used to drop it, so context.active_test=False did not
// suspend the implicit archive filter over the JSON-RPC transport. These
// scenarios drive both systems through execute_kw and compare the outcomes.
//
// The reference database is the apps database (ODOO_REFERENCE_APPS_DB), where
// the planned translatable-field check lives; the active_test and identity
// scenarios are model-agnostic and work there too. Every record this file
// creates is named with the ZQ7Env marker and removed on both sides.
const ctxSeedPrefix = "ZQ7Env"

type contextHarness struct {
	*diffHarness
	godoUID int64
	odooUID int64
}

// setupContextHarness connects both systems and returns a harness that cleans
// up whatever the scenarios create. The reachability checks match the other
// differential suites so the same environment skips apply.
func setupContextHarness(t *testing.T) *contextHarness {
	t.Helper()
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping environment/context differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)

	h := &contextHarness{diffHarness: &diffHarness{ctx: ctx, logf: t.Logf}}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	login, err := h.godo.Login(ctx, "admin", "admin")
	if err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	h.godoUID = login.UserID
	t.Logf("godo backend reachable at %s (admin uid %d)", godoURL, h.godoUID)
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Fatalf("failed to authenticate to pinned Odoo reference: %v", err)
	}
	h.odooUID = h.odoo.UID
	t.Logf("pinned Odoo reference reachable at %s (admin uid %d, db %s)", refURL, h.odooUID, refDB)
	t.Cleanup(h.cleanup)
	return h
}

// rpc runs one execute_kw on a side over the JSON-RPC transport, collapsing a
// domain-level error into a Go error because these scenarios expect success.
func (h *contextHarness) rpc(t *testing.T, side, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
	t.Helper()
	var (
		result interface{}
		class  *rpcErrorClass
		err    error
	)
	if side == "godo" {
		result, class, err = h.godoExecuteKW(t, model, method, args, kwargs)
	} else {
		result, class, err = h.odooExecuteKW(t, model, method, args, kwargs)
	}
	if err != nil {
		return nil, fmt.Errorf("%s %s.%s transport failure: %w", side, model, method, err)
	}
	if class != nil {
		return nil, fmt.Errorf("%s %s.%s raised %s: %s", side, model, method, class.Name, class.Message)
	}
	return result, nil
}

func (h *contextHarness) createModelID(t *testing.T, side, model string, values map[string]interface{}) int64 {
	t.Helper()
	result, err := h.rpc(t, side, model, "create", []interface{}{values}, nil)
	if err != nil {
		t.Fatalf("create %s on %s: %v", model, side, err)
	}
	id := asInt64(result)
	if id == 0 {
		t.Fatalf("create %s on %s returned no id: %#v", model, side, result)
	}
	return id
}

func (h *contextHarness) unlink(t *testing.T, side, model string, id int64) {
	t.Helper()
	if id == 0 {
		return
	}
	// active_test=False keeps the cleanup from being tripped by the archive
	// filter that the archived probe record deliberately sits behind.
	if _, err := h.rpc(t, side, model, "unlink", []interface{}{[]interface{}{id}},
		map[string]interface{}{"context": map[string]interface{}{"active_test": false}}); err != nil {
		h.logf("cleanup: unlink %s %s id %d failed: %v", side, model, id, err)
	}
}

// deleteContextSeed removes leftovers from an interrupted run of this test on
// both sides. The domain names the active field explicitly so the archived
// probe record cannot hide from the cleanup search.
func (h *contextHarness) deleteContextSeed(t *testing.T) {
	t.Helper()
	domain := []interface{}{
		[]interface{}{"active", "in", []interface{}{true, false}},
		[]interface{}{"name", "ilike", ctxSeedPrefix},
	}
	kwargs := map[string]interface{}{"fields": []interface{}{"id"}, "context": map[string]interface{}{"active_test": false}}
	for _, side := range []string{"godo", "odoo"} {
		result, err := h.rpc(t, side, partnerModel, "search_read", []interface{}{domain}, kwargs)
		if err != nil {
			h.logf("cleanup: %s leftover search failed: %v", side, err)
			continue
		}
		list, _ := result.([]interface{})
		for _, item := range list {
			record, _ := item.(map[string]interface{})
			if id := asInt64(record["id"]); id != 0 {
				h.unlink(t, side, partnerModel, id)
			}
		}
	}
}

// compare asserts the two sides produced the same projected result.
func (h *contextHarness) compare(t *testing.T, scenario, operation string, godoResult, odooResult interface{}) {
	t.Helper()
	reference := Observation{Scenario: scenario, Capability: "ORM-009", Operation: operation, Result: odooResult}
	candidate := Observation{Scenario: scenario, Capability: "ORM-009", Operation: operation, Result: godoResult}
	if err := Compare(reference, candidate, Options{}); err != nil {
		t.Fatalf("%s diverges from the pinned reference:\n%v", scenario, err)
	}
	t.Logf("equivalent: godo matches the pinned Odoo reference for %q", scenario)
}

// projectContextRecords keeps only this suite's records and only the fields
// both systems expose identically, so unrelated rows and unrelated ids never
// look like a behavioural difference.
func projectContextRecords(result interface{}) []interface{} {
	list, _ := result.([]interface{})
	out := []interface{}{}
	for _, item := range list {
		record, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := record["name"].(string)
		if !strings.HasPrefix(name, ctxSeedPrefix) {
			continue
		}
		projected := map[string]interface{}{"name": name}
		for _, field := range []string{"email", "active"} {
			if value, ok := record[field]; ok {
				projected[field] = value
			}
		}
		out = append(out, projected)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].(map[string]interface{})["name"].(string) < out[j].(map[string]interface{})["name"].(string)
	})
	return out
}

func firstContextRecord(result interface{}) map[string]interface{} {
	list, _ := result.([]interface{})
	if len(list) == 0 {
		return nil
	}
	record, _ := list[0].(map[string]interface{})
	return record
}

// contextRelationID reads a many2one value, which the two systems may render either
// as a bare id or as an [id, display_name] pair.
func contextRelationID(value interface{}) int64 {
	if pair, ok := value.([]interface{}); ok {
		if len(pair) == 0 {
			return 0
		}
		return asInt64(pair[0])
	}
	return asInt64(value)
}

func TestDifferentialEnvironmentContext(t *testing.T) {
	h := setupContextHarness(t)
	h.deleteContextSeed(t)

	archivedName := ctxSeedPrefix + "-Archived"
	archivedValues := map[string]interface{}{
		"name": archivedName, "email": "ctx.archived@zq7.example.test", "active": false,
	}
	godoArchived := h.createModelID(t, "godo", partnerModel, archivedValues)
	odooArchived := h.createModelID(t, "odoo", partnerModel, archivedValues)
	t.Cleanup(func() {
		h.unlink(t, "godo", partnerModel, godoArchived)
		h.unlink(t, "odoo", partnerModel, odooArchived)
	})

	fields := []interface{}{"name", "email", "active", "create_uid"}
	byName := []interface{}{[]interface{}{"name", "=", archivedName}}

	t.Run("default search_read hides the archived partner", func(t *testing.T) {
		godoResult, err := h.rpc(t, "godo", partnerModel, "search_read", []interface{}{byName}, map[string]interface{}{"fields": fields})
		if err != nil {
			t.Fatalf("godo search_read: %v", err)
		}
		odooResult, err := h.rpc(t, "odoo", partnerModel, "search_read", []interface{}{byName}, map[string]interface{}{"fields": fields})
		if err != nil {
			t.Fatalf("reference search_read: %v", err)
		}
		h.compare(t, "context-default-search-read-hides-archived", "search_read",
			projectContextRecords(godoResult), projectContextRecords(odooResult))
	})

	t.Run("active_test False search_read returns the archived partner", func(t *testing.T) {
		kwargs := map[string]interface{}{"fields": fields, "context": map[string]interface{}{"active_test": false}}
		godoResult, err := h.rpc(t, "godo", partnerModel, "search_read", []interface{}{byName}, kwargs)
		if err != nil {
			t.Fatalf("godo search_read: %v", err)
		}
		odooResult, err := h.rpc(t, "odoo", partnerModel, "search_read", []interface{}{byName}, map[string]interface{}{"fields": fields, "context": map[string]interface{}{"active_test": false}})
		if err != nil {
			t.Fatalf("reference search_read: %v", err)
		}
		h.compare(t, "context-active-test-false-search-read", "search_read",
			projectContextRecords(godoResult), projectContextRecords(odooResult))
	})

	t.Run("active_test False search_count counts the archived partner", func(t *testing.T) {
		godoResult, err := h.rpc(t, "godo", partnerModel, "search_count", []interface{}{byName},
			map[string]interface{}{"context": map[string]interface{}{"active_test": false}})
		if err != nil {
			t.Fatalf("godo search_count: %v", err)
		}
		odooResult, err := h.rpc(t, "odoo", partnerModel, "search_count", []interface{}{byName},
			map[string]interface{}{"context": map[string]interface{}{"active_test": false}})
		if err != nil {
			t.Fatalf("reference search_count: %v", err)
		}
		h.compare(t, "context-active-test-false-search-count", "search_count", godoResult, odooResult)
	})

	t.Run("a domain naming active returns the archived partner", func(t *testing.T) {
		domain := []interface{}{[]interface{}{"name", "=", archivedName}, []interface{}{"active", "=", false}}
		godoResult, err := h.rpc(t, "godo", partnerModel, "search_read", []interface{}{domain}, map[string]interface{}{"fields": fields})
		if err != nil {
			t.Fatalf("godo search_read: %v", err)
		}
		odooResult, err := h.rpc(t, "odoo", partnerModel, "search_read", []interface{}{domain}, map[string]interface{}{"fields": fields})
		if err != nil {
			t.Fatalf("reference search_read: %v", err)
		}
		h.compare(t, "context-domain-names-active", "search_read",
			projectContextRecords(godoResult), projectContextRecords(odooResult))
	})

	t.Run("read by id returns the archived partner", func(t *testing.T) {
		godoResult, err := h.rpc(t, "godo", partnerModel, "read", []interface{}{[]interface{}{godoArchived}}, map[string]interface{}{"fields": fields})
		if err != nil {
			t.Fatalf("godo read: %v", err)
		}
		odooResult, err := h.rpc(t, "odoo", partnerModel, "read", []interface{}{[]interface{}{odooArchived}}, map[string]interface{}{"fields": fields})
		if err != nil {
			t.Fatalf("reference read: %v", err)
		}
		h.compare(t, "context-read-archived-by-id", "read",
			projectContextRecords(godoResult), projectContextRecords(odooResult))
	})

	t.Run("create_uid is the calling user over JSON-RPC", func(t *testing.T) {
		godoCreateUID := h.readCreateUID(t, "godo", godoArchived)
		odooCreateUID := h.readCreateUID(t, "odoo", odooArchived)
		godoProjected := map[string]interface{}{
			"create_uid_set":       godoCreateUID != 0,
			"create_uid_is_caller": godoCreateUID == h.godoUID,
		}
		odooProjected := map[string]interface{}{
			"create_uid_set":       odooCreateUID != 0,
			"create_uid_is_caller": odooCreateUID == h.odooUID,
		}
		h.compare(t, "context-create-uid-is-caller", "read", godoProjected, odooProjected)
	})

	t.Run("lang context on a translatable field", func(t *testing.T) {
		h.languageComparison(t)
	})
}

// readCreateUID reads one auth column from a record and renders it as an id.
func (h *contextHarness) readCreateUID(t *testing.T, side string, id int64) int64 {
	t.Helper()
	result, err := h.rpc(t, side, partnerModel, "read", []interface{}{[]interface{}{id}},
		map[string]interface{}{"fields": []interface{}{"create_uid"}})
	if err != nil {
		t.Fatalf("read create_uid on %s: %v", side, err)
	}
	record := firstContextRecord(result)
	if record == nil {
		t.Fatalf("read create_uid on %s returned no record", side)
	}
	return contextRelationID(record["create_uid"])
}

// activeLanguages lists the active res.lang codes on a side. A side that has no
// res.lang model (or cannot answer) returns an error and the language scenario
// is recorded as not comparable.
func (h *contextHarness) activeLanguages(t *testing.T, side string) ([]string, error) {
	t.Helper()
	result, err := h.rpc(t, side, "res.lang", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"active", "=", true}}},
		map[string]interface{}{"fields": []interface{}{"code"}})
	if err != nil {
		return nil, err
	}
	list, ok := result.([]interface{})
	if !ok {
		return nil, fmt.Errorf("unexpected res.lang result %#v", result)
	}
	codes := []string{}
	for _, item := range list {
		record, _ := item.(map[string]interface{})
		if code, ok := record["code"].(string); ok && code != "" {
			codes = append(codes, code)
		}
	}
	sort.Strings(codes)
	return codes, nil
}

// languageComparison reproduces the reference's translatable-field behaviour
// under context.lang only when a second language is already active on both
// sides. godo now has a res.lang table, so the active-language set itself is
// comparable even though there is still no second active language to select:
// the reference keeps its other 91 locales inactive and godo seeds the ten other
// locales its i18n layer supports inactive too. It records that as the reason
// instead of inventing a context.lang switch that neither side can demonstrate.
func (h *contextHarness) languageComparison(t *testing.T) {
	t.Helper()
	godoLangs, godoErr := h.activeLanguages(t, "godo")
	odooLangs, odooErr := h.activeLanguages(t, "odoo")
	if godoErr != nil || odooErr != nil {
		t.Logf("lang context not comparable: active-language lookup failed (godo=%v reference=%v)", godoErr, odooErr)
		return
	}
	// Both sides expose res.lang now, so the active set is a real comparison
	// even when it cannot drive a context.lang switch.
	h.compare(t, "context-active-language-set", "search_read", godoLangs, odooLangs)
	if len(godoLangs) < 2 || len(odooLangs) < 2 {
		t.Logf("lang context not comparable: no second active language on either side "+
			"(godo=%v reference=%v); the reference keeps its other 91 locales inactive and "+
			"godo seeds its ten other supported locales inactive, so there is nothing to "+
			"switch context.lang to and a context.lang read would only re-exercise the "+
			"default active language. See TestDifferentialResLang for the res.lang row comparison.",
			godoLangs, odooLangs)
		return
	}
	shared := []string{}
	for _, lang := range godoLangs {
		if lang == "en_US" {
			continue
		}
		for _, candidate := range odooLangs {
			if candidate == lang {
				shared = append(shared, lang)
			}
		}
	}
	if len(shared) == 0 {
		t.Logf("lang context not comparable: no shared second language (godo=%v reference=%v)", godoLangs, odooLangs)
		return
	}
	// A second language is active on both sides. godo registers no
	// translatable field (no registry field sets translate), so there is no
	// value-level translation to compare; record that as the reason instead of
	// claiming equivalence.
	t.Logf("lang context not comparable: shared second language %q is active on both sides, but godo registers no translatable field", shared[0])
}
