package compatdiff

import (
	"sort"
	"testing"
)

// I18N-001 driver: res.lang, the language table behind Odoo's locale and
// formatting defaults. godo had no res.lang model or table at all, so the
// reference's active language (en_US) and its date/number separators could not
// be looked up on godo; the language subtest in
// context_differential_test.go recorded the scenario as not comparable for
// exactly that reason. The core migration 000048_res_lang seeds en_US active
// with the reference's values and the ten other locales godo's i18n layer
// supports inactive with the reference's values for the same codes. This file
// compares the resulting rows over the JSON-RPC transport.
const resLangModel = "res.lang"

// resLangFields are the stored fields both systems expose identically. The
// reference's computed fields (display_name, short_time_format, flag_image)
// and the audit columns are deliberately excluded.
var resLangFields = []string{
	"name", "code", "iso_code", "url_code", "direction", "date_format",
	"time_format", "week_start", "grouping", "decimal_point", "thousands_sep", "active",
}

// TestDifferentialResLang pins res.lang against the reference database. It only
// reads, so it leaves no probe records behind on the shared reference.
func TestDifferentialResLang(t *testing.T) {
	h := setupContextHarness(t)

	t.Run("search_read en_US matches the reference", func(t *testing.T) {
		domain := []interface{}{[]interface{}{"code", "=", "en_US"}}
		godoResult, odooResult := h.searchReadLang(t, domain)
		h.compareLang(t, "res-lang-search-read-en-us", "search_read",
			projectResLangRecords(godoResult), projectResLangRecords(odooResult))
	})

	t.Run("default search_read hides the inactive fr_FR row", func(t *testing.T) {
		domain := []interface{}{[]interface{}{"code", "=", "fr_FR"}}
		kwargs := map[string]interface{}{"fields": resLangFieldList()}
		godoResult, err := h.rpc(t, "godo", resLangModel, "search_read", []interface{}{domain}, kwargs)
		if err != nil {
			t.Fatalf("godo search_read: %v", err)
		}
		odooResult, err := h.rpc(t, "odoo", resLangModel, "search_read", []interface{}{domain}, kwargs)
		if err != nil {
			t.Fatalf("reference search_read: %v", err)
		}
		h.compareLang(t, "res-lang-default-hides-inactive", "search_read",
			projectResLangRecords(godoResult), projectResLangRecords(odooResult))
	})

	t.Run("search_read inactive fr_FR with active_test False", func(t *testing.T) {
		domain := []interface{}{[]interface{}{"code", "=", "fr_FR"}}
		godoResult, odooResult := h.searchReadLang(t, domain,
			map[string]interface{}{"context": map[string]interface{}{"active_test": false}})
		h.compareLang(t, "res-lang-search-read-inactive-fr-fr", "search_read",
			projectResLangRecords(godoResult), projectResLangRecords(odooResult))
	})

	t.Run("read en_US by id", func(t *testing.T) {
		h.compareLangRead(t, "res-lang-read-en-us", "en_US")
	})

	t.Run("read inactive fr_FR by id with active_test False", func(t *testing.T) {
		h.compareLangRead(t, "res-lang-read-inactive-fr-fr", "fr_FR")
	})

	t.Run("active language set matches the reference", func(t *testing.T) {
		godoLangs, err := h.activeLanguages(t, "godo")
		if err != nil {
			t.Fatalf("godo active languages: %v", err)
		}
		odooLangs, err := h.activeLanguages(t, "odoo")
		if err != nil {
			t.Fatalf("reference active languages: %v", err)
		}
		h.compareLang(t, "res-lang-active-set", "search_read", godoLangs, odooLangs)
	})
}

// searchReadLang runs one res.lang search_read per side and returns the raw
// results. extra kwargs are merged over the fields projection.
func (h *contextHarness) searchReadLang(t *testing.T, domain []interface{}, extra ...map[string]interface{}) (interface{}, interface{}) {
	t.Helper()
	kwargs := map[string]interface{}{"fields": resLangFieldList()}
	for _, merge := range extra {
		for key, value := range merge {
			kwargs[key] = value
		}
	}
	godoResult, err := h.rpc(t, "godo", resLangModel, "search_read", []interface{}{domain}, kwargs)
	if err != nil {
		t.Fatalf("godo search_read: %v", err)
	}
	odooResult, err := h.rpc(t, "odoo", resLangModel, "search_read", []interface{}{domain}, kwargs)
	if err != nil {
		t.Fatalf("reference search_read: %v", err)
	}
	return godoResult, odooResult
}

// compareLangRead looks the code up on each side (active_test=False so an
// inactive locale is reachable) and compares its read projection.
func (h *contextHarness) compareLangRead(t *testing.T, scenario, code string) {
	t.Helper()
	godoID := h.resLangID(t, "godo", code)
	odooID := h.resLangID(t, "odoo", code)
	kwargs := map[string]interface{}{
		"fields":  resLangFieldList(),
		"context": map[string]interface{}{"active_test": false},
	}
	godoResult, err := h.rpc(t, "godo", resLangModel, "read", []interface{}{[]interface{}{godoID}}, kwargs)
	if err != nil {
		t.Fatalf("godo read %s: %v", code, err)
	}
	odooResult, err := h.rpc(t, "odoo", resLangModel, "read", []interface{}{[]interface{}{odooID}}, kwargs)
	if err != nil {
		t.Fatalf("reference read %s: %v", code, err)
	}
	h.compareLang(t, scenario, "read", projectResLangRecords(godoResult), projectResLangRecords(odooResult))
}

// resLangID finds one locale's id on a side. active_test=False is required for
// the inactive locales, which the default search would hide.
func (h *contextHarness) resLangID(t *testing.T, side, code string) int64 {
	t.Helper()
	domain := []interface{}{[]interface{}{"code", "=", code}}
	kwargs := map[string]interface{}{"context": map[string]interface{}{"active_test": false}}
	result, err := h.rpc(t, side, resLangModel, "search", []interface{}{domain}, kwargs)
	if err != nil {
		t.Fatalf("%s res.lang search for %s: %v", side, code, err)
	}
	ids, ok := result.([]interface{})
	if !ok || len(ids) != 1 {
		t.Fatalf("%s res.lang search for %s returned %#v, want exactly one id", side, code, result)
	}
	return asInt64(ids[0])
}

// compareLang is compare with the I18N-001 capability attached.
func (h *contextHarness) compareLang(t *testing.T, scenario, operation string, godoResult, odooResult interface{}) {
	t.Helper()
	reference := Observation{Scenario: scenario, Capability: "I18N-001", Operation: operation, Result: odooResult}
	candidate := Observation{Scenario: scenario, Capability: "I18N-001", Operation: operation, Result: godoResult}
	if err := Compare(reference, candidate, Options{}); err != nil {
		t.Fatalf("%s diverges from the pinned reference:\n%v", scenario, err)
	}
	t.Logf("equivalent: godo matches the pinned Odoo reference for %q", scenario)
}

func resLangFieldList() []interface{} {
	fields := make([]interface{}, len(resLangFields))
	for i, field := range resLangFields {
		fields[i] = field
	}
	return fields
}

// projectResLangRecords keeps only the compared fields and sorts by code so
// row order is not treated as behaviour.
func projectResLangRecords(result interface{}) []interface{} {
	list, _ := result.([]interface{})
	out := []interface{}{}
	for _, item := range list {
		record, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		projected := map[string]interface{}{}
		for _, field := range resLangFields {
			projected[field] = record[field]
		}
		out = append(out, projected)
	}
	sort.SliceStable(out, func(i, j int) bool {
		left, _ := out[i].(map[string]interface{})["code"].(string)
		right, _ := out[j].(map[string]interface{})["code"].(string)
		return left < right
	})
	return out
}
