package operations

import (
	"context"
	"sort"
	"strings"
	"testing"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/computed"
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

func TestDomainReferencesFieldFindsNestedDisplayName(t *testing.T) {
	domain := dom.Domain{[]interface{}{
		"|",
		[]interface{}{"name", "ilike", "x"},
		[]interface{}{"display_name", "=", "Acme, John"},
	}}
	if !domainReferencesField([]interface{}(domain), "display_name") {
		t.Fatal("expected nested display_name leaf to be detected")
	}
	if domainReferencesField([]interface{}(domain), "email") {
		t.Fatal("did not expect email to be reported present")
	}
}

func TestDomainReferencesFieldHandlesNestedDomains(t *testing.T) {
	domain := dom.Domain{
		[]interface{}{"active", "=", true},
		dom.Domain{[]interface{}{"display_name", "ilike", "acme"}},
	}
	if !domainReferencesField([]interface{}(domain), "display_name") {
		t.Fatal("expected display_name inside a nested dom.Domain to be detected")
	}
}

func TestRewriteComputedNameItemsEquality(t *testing.T) {
	values := map[int64]string{1: "Acme, John", 2: "Acme, Jane", 3: "Other"}
	got := rewriteComputedNameItems(
		[]interface{}{[]interface{}{"display_name", "=", "Acme, John"}},
		values,
	)
	want := dom.Domain{[]interface{}{"id", "in", []interface{}{int64(1)}}}
	if !domainsEqual(got, []interface{}(want)) {
		t.Fatalf("equality rewrite = %#v, want %#v", got, []interface{}(want))
	}
}

func TestRewriteComputedNameItemsIlikeIsSubstringAndCaseInsensitive(t *testing.T) {
	values := map[int64]string{1: "Acme, John", 2: "Acme, Jane", 3: "Other"}
	got := rewriteComputedNameItems(
		[]interface{}{[]interface{}{"display_name", "ilike", "jane"}},
		values,
	)
	want := dom.Domain{[]interface{}{"id", "in", []interface{}{int64(2)}}}
	if !domainsEqual(got, []interface{}(want)) {
		t.Fatalf("ilike rewrite = %#v, want %#v", got, []interface{}(want))
	}
}

func TestRewriteComputedNameItemsLeadingWildcard(t *testing.T) {
	values := map[int64]string{1: "Acme, John", 2: "Other"}
	got := rewriteComputedNameItems(
		[]interface{}{[]interface{}{"display_name", "ilike", "%John"}},
		values,
	)
	want := dom.Domain{[]interface{}{"id", "in", []interface{}{int64(1)}}}
	if !domainsEqual(got, []interface{}(want)) {
		t.Fatalf("leading wildcard rewrite = %#v, want %#v", got, []interface{}(want))
	}
}

func TestRewriteComputedNameItemsNotEqual(t *testing.T) {
	values := map[int64]string{1: "Acme, John", 2: "Other"}
	got := rewriteComputedNameItems(
		[]interface{}{[]interface{}{"display_name", "!=", "Acme, John"}},
		values,
	)
	want := dom.Domain{[]interface{}{"id", "in", []interface{}{int64(2)}}}
	if !domainsEqual(got, []interface{}(want)) {
		t.Fatalf("not-equal rewrite = %#v, want %#v", got, []interface{}(want))
	}
}

func TestRewriteComputedNameItemsNoMatchIsFalseId(t *testing.T) {
	values := map[int64]string{1: "Acme, John"}
	got := rewriteComputedNameItems(
		[]interface{}{[]interface{}{"display_name", "=", "Does Not Exist"}},
		values,
	)
	want := dom.Domain{[]interface{}{"id", "=", int64(0)}}
	if !domainsEqual(got, []interface{}(want)) {
		t.Fatalf("no-match rewrite = %#v, want %#v", got, []interface{}(want))
	}
}

func TestRewriteComputedNameItemsKeepsOtherFieldsAndNesting(t *testing.T) {
	values := map[int64]string{1: "Acme, John", 2: "Other"}
	got := rewriteComputedNameItems(
		[]interface{}{
			"&",
			[]interface{}{"active", "=", true},
			[]interface{}{"display_name", "=", "Acme, John"},
		},
		values,
	)
	want := []interface{}{
		"&",
		[]interface{}{"active", "=", true},
		[]interface{}{"id", "in", []interface{}{int64(1)}},
	}
	if !domainsEqual(got, want) {
		t.Fatalf("nested rewrite = %#v, want %#v", got, want)
	}
}

func TestRewriteComputedNameItemsUnsupportedOperatorIsLeftAlone(t *testing.T) {
	values := map[int64]string{1: "Acme, John"}
	got := rewriteComputedNameItems(
		[]interface{}{[]interface{}{"display_name", "=?", "Acme, John"}},
		values,
	)
	want := []interface{}{[]interface{}{"display_name", "=?", "Acme, John"}}
	if !domainsEqual(got, want) {
		t.Fatalf("unsupported operator rewrite = %#v, want untouched %#v", got, want)
	}
}

func TestComputedNameMatchesSemantics(t *testing.T) {
	cases := []struct {
		operator string
		want     interface{}
		got      string
		match    bool
	}{
		{"=", "Acme, John", "Acme, John", true},
		{"=", "acme, john", "Acme, John", false},
		{"!=", "Other", "Acme, John", true},
		{"like", "cme", "Acme, John", true},
		{"like", "%Acme%", "Acme, John", true},
		{"not like", "zzz", "Acme, John", true},
		{"ilike", "ACME", "Acme, John", true},
		{"not ilike", "ACME", "Acme, John", false},
		{"=like", "Acme%", "Acme, John", true},
		{"=like", "cme%", "Acme, John", false},
		{"=ilike", "acme%", "Acme, John", true},
		{"in", []interface{}{"Other", "Acme, John"}, "Acme, John", true},
		{"in", []interface{}{"Other"}, "Acme, John", false},
		{"not in", []interface{}{"Other"}, "Acme, John", true},
	}
	for _, test := range cases {
		got, ok := computedNameMatches(test.operator, test.want, test.got)
		if !ok {
			t.Errorf("operator %q unexpectedly unsupported", test.operator)
			continue
		}
		if got != test.match {
			t.Errorf("operator %q want %v got %v", test.operator, test.match, got)
		}
	}
}

func TestComputedNameMatchesUnderscoreWildcard(t *testing.T) {
	got, ok := computedNameMatches("like", "Acme, J_hn", "Acme, John")
	if !ok || !got {
		t.Fatalf("underscore wildcard should match: ok=%v got=%v", ok, got)
	}
}

func TestComputedNameMatchesRejectsNonStringValue(t *testing.T) {
	if _, ok := computedNameMatches("=", int64(5), "Acme"); ok {
		t.Fatal("non-string equality value should be reported unsupported")
	}
}

// domainsEqual compares the nested []interface{} structure the domain API uses.
func domainsEqual(a, b []interface{}) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		switch av := a[i].(type) {
		case []interface{}:
			bv, ok := b[i].([]interface{})
			if !ok || !domainsEqual(av, bv) {
				return false
			}
		default:
			if a[i] != b[i] {
				return false
			}
		}
	}
	return true
}

// newNameSearchProbeModel builds an unregistered probe model whose
// display_name is non-stored and computed, for exercising the pure
// rewriteDisplayNameSearchFields translation.
func newNameSearchProbeModel(mapping ...string) *registry.Model {
	fields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"parent_id":    registry.NewField("parent_id", "many2one", "Parent", false, false, false, "probe.name.search", "", "", "", nil),
		"display_name": registry.NewField("display_name", "char", "Display Name", false, true, false, "", "", "", "_compute_display_name", []string{"name", "parent_id"}),
	}
	return registry.NewModel("probe.name.search", "probe_name_search", "Probe", "", fields).
		SetNameSearchFields(mapping...)
}

func TestRewriteDisplayNameSearchFieldsUsesStoredColumns(t *testing.T) {
	model := newNameSearchProbeModel("name", "parent_id.name")
	got := rewriteDisplayNameSearchFields(model, dom.Domain{[]interface{}{"display_name", "ilike", "acme"}})
	want := []interface{}{[]interface{}{
		"|",
		[]interface{}{"name", "ilike", "acme"},
		[]interface{}{"parent_id.name", "ilike", "acme"},
	}}
	if !domainsEqual([]interface{}(got), want) {
		t.Fatalf("rewrite = %#v, want %#v", got, want)
	}
}

func TestRewriteDisplayNameSearchFieldsSingleColumnNoDisjunction(t *testing.T) {
	model := newNameSearchProbeModel("name")
	got := rewriteDisplayNameSearchFields(model, dom.Domain{[]interface{}{"display_name", "ilike", "acme"}})
	want := []interface{}{[]interface{}{"name", "ilike", "acme"}}
	if !domainsEqual([]interface{}(got), want) {
		t.Fatalf("rewrite = %#v, want %#v", got, want)
	}
}

func TestRewriteDisplayNameSearchFieldsWithoutMappingLeftAlone(t *testing.T) {
	model := newNameSearchProbeModel()
	domain := dom.Domain{[]interface{}{"display_name", "ilike", "acme"}}
	got := rewriteDisplayNameSearchFields(model, domain)
	if !domainsEqual([]interface{}(got), []interface{}(domain)) {
		t.Fatalf("rewrite with no mapping = %#v, want untouched %#v", got, domain)
	}
}

func TestRewriteDisplayNameSearchFieldsDropsUnknownColumns(t *testing.T) {
	// A mapping naming a field the model does not declare cannot be compiled to
	// SQL; the leaf must fall back to resolveComputedNameDomain unchanged.
	model := newNameSearchProbeModel("not_a_field")
	domain := dom.Domain{[]interface{}{"display_name", "ilike", "acme"}}
	got := rewriteDisplayNameSearchFields(model, domain)
	if !domainsEqual([]interface{}(got), []interface{}(domain)) {
		t.Fatalf("rewrite with unknown column = %#v, want untouched %#v", got, domain)
	}
}

func TestRewriteDisplayNameSearchFieldsTranslatesExactAndListOperators(t *testing.T) {
	// The reference applies the leaf's operator to every _rec_names_search
	// column: a positive operator is a disjunction, a negation a conjunction.
	model := newNameSearchProbeModel("name", "parent_id.name")
	cases := []struct {
		leaf []interface{}
		want []interface{}
	}{
		{
			[]interface{}{"display_name", "=", "Acme, John"},
			[]interface{}{[]interface{}{
				"|", []interface{}{"name", "=", "Acme, John"}, []interface{}{"parent_id.name", "=", "Acme, John"},
			}},
		},
		{
			// A negated exact leaf keeps the reference's NULL branch per
			// column: `(col != v OR col IS NULL)`. Without it godo's bare
			// `!=` would drop a row whose mapped column is NULL.
			[]interface{}{"display_name", "!=", "Acme, John"},
			[]interface{}{[]interface{}{
				"&",
				[]interface{}{"|", []interface{}{"name", "!=", "Acme, John"}, []interface{}{"name", "=", nil}},
				[]interface{}{"|", []interface{}{"parent_id.name", "!=", "Acme, John"}, []interface{}{"parent_id.name", "=", nil}},
			}},
		},
		{
			[]interface{}{"display_name", "in", []interface{}{"Acme, John"}},
			[]interface{}{[]interface{}{
				"|", []interface{}{"name", "in", []interface{}{"Acme, John"}}, []interface{}{"parent_id.name", "in", []interface{}{"Acme, John"}},
			}},
		},
		{
			// `not in` is a negation too, so each column keeps its NULL branch
			// (`(col NOT IN (v) OR col IS NULL)`).
			[]interface{}{"display_name", "not in", []interface{}{"Other"}},
			[]interface{}{[]interface{}{
				"&",
				[]interface{}{"|", []interface{}{"name", "not in", []interface{}{"Other"}}, []interface{}{"name", "=", nil}},
				[]interface{}{"|", []interface{}{"parent_id.name", "not in", []interface{}{"Other"}}, []interface{}{"parent_id.name", "=", nil}},
			}},
		},
	}
	for _, test := range cases {
		got := rewriteDisplayNameSearchFields(model, dom.Domain{test.leaf})
		if !domainsEqual([]interface{}(got), test.want) {
			t.Errorf("rewrite of %v = %#v, want %#v", test.leaf, got, test.want)
		}
	}
}

func TestRewriteDisplayNameSearchFieldsTranslatesBareNegatedSubstrings(t *testing.T) {
	model := newNameSearchProbeModel("name", "parent_id.name")
	domain := dom.Domain{[]interface{}{"display_name", "not ilike", "acme"}}
	got := rewriteDisplayNameSearchFields(model, domain)
	want := []interface{}{[]interface{}{"&", []interface{}{"name", "not ilike", "acme"}, []interface{}{"parent_id.name", "not ilike", "acme"}}}
	if !domainsEqual([]interface{}(got), want) {
		t.Fatalf("rewrite of 'not ilike' = %#v, want %#v", got, want)
	}
}

func TestRewriteDisplayNameSearchFieldsLeavesWildcardPatternsAlone(t *testing.T) {
	// A wrapped substring value holding a separator or wildcard can span the
	// columns display_name is assembled from, so it stays on the exact
	// fallback. Anchored '=like'/'=ilike' values are the pattern itself and do
	// not fall back (see the translated-anchored test).
	model := newNameSearchProbeModel("name", "parent_id.name")
	for _, leaf := range [][]interface{}{
		{"display_name", "not like", "Ac%me"},
		{"display_name", "not ilike", "Ac_me"},
		{"display_name", "ilike", "Acme, Jo"},
		{"display_name", "like", "[CODE] Na"},
	} {
		domain := dom.Domain{leaf}
		got := rewriteDisplayNameSearchFields(model, domain)
		if !domainsEqual([]interface{}(got), []interface{}(domain)) {
			t.Errorf("rewrite of %v = %#v, want untouched %#v", leaf, got, domain)
		}
	}
}

func TestRewriteDisplayNameSearchFieldsTranslatesAnchoredOperators(t *testing.T) {
	// '=like'/'=ilike' carry the pattern verbatim and the reference applies it
	// to every _rec_names_search column, so the rewrite expresses them in SQL
	// even when the pattern holds a wildcard or a component separator.
	model := newNameSearchProbeModel("name", "parent_id.name")
	cases := []struct {
		leaf []interface{}
		want []interface{}
	}{
		{
			[]interface{}{"display_name", "=like", "Acme%"},
			[]interface{}{[]interface{}{
				"|", []interface{}{"name", "=like", "Acme%"}, []interface{}{"parent_id.name", "=like", "Acme%"},
			}},
		},
		{
			[]interface{}{"display_name", "=ilike", "acme, jo%"},
			[]interface{}{[]interface{}{
				"|", []interface{}{"name", "=ilike", "acme, jo%"}, []interface{}{"parent_id.name", "=ilike", "acme, jo%"},
			}},
		},
	}
	for _, test := range cases {
		got := rewriteDisplayNameSearchFields(model, dom.Domain{test.leaf})
		if !domainsEqual([]interface{}(got), test.want) {
			t.Errorf("rewrite of %v = %#v, want %#v", test.leaf, got, test.want)
		}
	}
}

func TestRewriteDisplayNameSearchFieldsLeavesMixedListsAlone(t *testing.T) {
	// The reference's list handling changes the NULL branch when the list
	// carries '' or False, so this rewrite leaves such a list to the fallback
	// rather than emitting SQL whose NULL handling would not match.
	model := newNameSearchProbeModel("name", "parent_id.name")
	for _, leaf := range [][]interface{}{
		{"display_name", "in", []interface{}{"Acme", ""}},
		{"display_name", "not in", []interface{}{"Acme", nil}},
		{"display_name", "in", []interface{}{false}},
	} {
		domain := dom.Domain{leaf}
		got := rewriteDisplayNameSearchFields(model, domain)
		if !domainsEqual([]interface{}(got), []interface{}(domain)) {
			t.Errorf("rewrite of %v = %#v, want untouched %#v", leaf, got, domain)
		}
	}
}

func TestRewriteDisplayNameSearchFieldsLeavesUnsupportedOperatorAlone(t *testing.T) {
	model := newNameSearchProbeModel("name", "parent_id.name")
	domain := dom.Domain{[]interface{}{"display_name", ">", "Acme"}}
	got := rewriteDisplayNameSearchFields(model, domain)
	if !domainsEqual([]interface{}(got), []interface{}(domain)) {
		t.Fatalf("rewrite of '>' = %#v, want untouched %#v", got, domain)
	}
}

func TestRewriteDisplayNameSearchFieldsIgnoresStoredDisplayName(t *testing.T) {
	fields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"display_name": registry.NewField("display_name", "char", "Display Name", false, true, true, "", "", "", "", nil),
	}
	model := registry.NewModel("probe.stored.display", "probe_stored_display", "Probe", "", fields).
		SetNameSearchFields("name")
	domain := dom.Domain{[]interface{}{"display_name", "ilike", "acme"}}
	got := rewriteDisplayNameSearchFields(model, domain)
	if !domainsEqual([]interface{}(got), []interface{}(domain)) {
		t.Fatalf("stored display_name rewrite = %#v, want untouched %#v", got, domain)
	}
}

const nameSearchProbeTable = "zq7_name_search_probe"

// nameSearchProbePool backs the probe model's compute closure. Tests set it
// before calling Search; the compute registry keys closures by model+field and
// threads no pool through to them.
var nameSearchProbePool *db.Pool

// nameSearchProbeDisplayName renders "<parent name>, <name>" when the record
// has a parent, else "<name>" -- the "Company, Contact" shape whose multi-field
// computation the fallback path has to reproduce.
func nameSearchProbeDisplayName(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
	name, _ := record["name"].(string)
	if parentID := toInt64(record["parent_id"]); parentID > 0 {
		var parentName string
		if err := nameSearchProbePool.QueryRow(ctx, "SELECT name FROM "+nameSearchProbeTable+" WHERE id = $1", parentID).Scan(&parentName); err != nil {
			return nil, err
		}
		return parentName + ", " + name, nil
	}
	return name, nil
}

func registerNameSearchProbeModel(t *testing.T) *registry.Model {
	t.Helper()
	reg := registry.GetRegistry()
	if model, ok := reg.Get("probe.name.search"); ok {
		return model
	}
	fields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"parent_id":    registry.NewField("parent_id", "many2one", "Parent", false, false, false, "probe.name.search", "", "", "", nil),
		"display_name": registry.NewField("display_name", "char", "Display Name", false, true, false, "", "", "", "_compute_display_name", []string{"name", "parent_id"}),
	}
	model := registry.NewModel("probe.name.search", nameSearchProbeTable, "Probe", "", fields)
	if err := reg.Register(model); err != nil {
		t.Fatalf("register probe model: %v", err)
	}
	return model
}

// TestComputedNameSearchSQLPathMatchesFallback pins that translating a
// display_name substring search into SQL over the declared stored columns
// returns the same ids as computing display_name for every row, and that the
// SQL path issues no full-table sweep.
func TestComputedNameSearchSQLPathMatchesFallback(t *testing.T) {
	ctx := context.Background()
	model := registerNameSearchProbeModel(t)

	sweepSQL := "SELECT id FROM " + nameSearchProbeTable
	sweeps := 0
	pool := testutil.SharedTestDBWithQueryObserver(t, func(sql string) {
		if strings.TrimSpace(sql) == sweepSQL {
			sweeps++
		}
	})
	nameSearchProbePool = pool

	if _, err := pool.Exec(ctx, "DROP TABLE IF EXISTS "+nameSearchProbeTable+" CASCADE"); err != nil {
		t.Fatalf("drop probe table: %v", err)
	}
	if _, err := pool.Exec(ctx, `CREATE TABLE `+nameSearchProbeTable+` (
		id bigserial PRIMARY KEY,
		name text NOT NULL DEFAULT '',
		parent_id bigint REFERENCES `+nameSearchProbeTable+`(id))`); err != nil {
		t.Fatalf("create probe table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DROP TABLE IF EXISTS "+nameSearchProbeTable+" CASCADE")
	})

	if err := computed.RegisterComputedField(model, "display_name", "_compute_display_name", []string{"name", "parent_id"}, nameSearchProbeDisplayName); err != nil {
		t.Fatalf("register probe compute: %v", err)
	}

	var parentID, childID int64
	if err := pool.QueryRow(ctx, "INSERT INTO "+nameSearchProbeTable+" (name) VALUES ('ZQ7NAME Parent') RETURNING id").Scan(&parentID); err != nil {
		t.Fatalf("insert parent: %v", err)
	}
	if err := pool.QueryRow(ctx, "INSERT INTO "+nameSearchProbeTable+" (name, parent_id) VALUES ('zz-child-no-needle', $1) RETURNING id", parentID).Scan(&childID); err != nil {
		t.Fatalf("insert child: %v", err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO "+nameSearchProbeTable+" (name) VALUES ('unrelated')"); err != nil {
		t.Fatalf("insert unrelated: %v", err)
	}

	original := model.NameSearchFields()
	t.Cleanup(func() { model.SetNameSearchFields(original...) })
	domain := dom.Domain{[]interface{}{"display_name", "ilike", "ZQ7NAME"}}

	model.SetNameSearchFields("name", "parent_id.name")
	sqlIDs, err := Search(ctx, pool, "probe.name.search", nameSearchProbeTable, domain, 0, 0, "id")
	if err != nil {
		t.Fatalf("SQL-path search: %v", err)
	}
	if sweeps != 0 {
		t.Errorf("SQL path issued %d full-table display_name sweeps, want 0", sweeps)
	}

	model.SetNameSearchFields()
	fallbackIDs, err := Search(ctx, pool, "probe.name.search", nameSearchProbeTable, domain, 0, 0, "id")
	if err != nil {
		t.Fatalf("fallback search: %v", err)
	}
	if sweeps == 0 {
		t.Errorf("fallback path issued no full-table display_name sweep")
	}

	sortIDs := func(ids []int64) []int64 {
		out := append([]int64(nil), ids...)
		sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
		return out
	}
	sqlSorted, fallbackSorted := sortIDs(sqlIDs), sortIDs(fallbackIDs)
	if len(sqlSorted) != len(fallbackSorted) {
		t.Fatalf("SQL path ids %v != fallback ids %v", sqlSorted, fallbackSorted)
	}
	for i := range sqlSorted {
		if sqlSorted[i] != fallbackSorted[i] {
			t.Fatalf("SQL path ids %v != fallback ids %v", sqlSorted, fallbackSorted)
		}
	}
	if !namesearchContains(sqlIDs, parentID) || !namesearchContains(sqlIDs, childID) {
		t.Fatalf("SQL path ids %v should include parent %d (name match) and child %d (parent traversal)", sqlIDs, parentID, childID)
	}
}

func namesearchContains(ids []int64, want int64) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

// TestDisplayNameColumnSearchLeavesSpanningPatternsAlone pins the guard that
// keeps the SQL translation exact: a pattern that can cross a display_name
// component boundary, or that carries a LIKE wildcard, stays on the fallback.
func TestDisplayNameColumnSearchLeavesSpanningPatternsAlone(t *testing.T) {
	columns := []string{"name", "parent_id.name"}
	for _, pattern := range []string{"Acme, Jo", "[CODE] Na", "CODE]", "Ac%me", "Ac_me"} {
		if _, ok := displayNameColumnSearch([]interface{}{"display_name", "ilike", pattern}, columns); ok {
			t.Errorf("pattern %q was translated to column matches, but it can span display_name's components", pattern)
		}
	}
	if _, ok := displayNameColumnSearch([]interface{}{"display_name", "ilike", "Acme"}, columns); !ok {
		t.Error("a pattern inside one component was not translated")
	}
}
