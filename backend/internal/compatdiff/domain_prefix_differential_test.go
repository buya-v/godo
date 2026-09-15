package compatdiff

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// Differential for ORM-003c: Odoo reads a domain as a flat sequence of prefix
// expressions where "&" and "|" take exactly two operands, "!" one, and any
// term left over after a complete expression is a further term of an implicit
// AND. godo used to apply a leading "|"/"&" to every following operand
// (n-ary), so ["|", a, b, c] meant a OR b OR c instead of (a OR b) AND c and a
// search could return rows the reference never matches.
//
// The fixtures below are the same ZQ7-prefixed partners on both systems,
// varying is_company, email and city, and each flat prefix domain is compared
// by search_count. Every predicate either names a fixture value or is guarded
// by the fixture name prefix, so the count is over the seeded population and
// unrelated rows in the shared databases cannot turn into a false divergence.
const prefixSeedPrefix = "ZQ7Prefix"

var prefixSeedSet = []map[string]interface{}{
	{"name": "ZQ7Prefix-A", "email": "a@zq7prefix.test", "city": "ZQ7Prefix-CityA", "is_company": false},
	{"name": "ZQ7Prefix-B", "email": "b@zq7prefix.test", "city": "ZQ7Prefix-CityB", "is_company": false},
	{"name": "ZQ7Prefix-C", "email": "c@zq7prefix.test", "city": "ZQ7Prefix-CityA", "is_company": true},
	{"name": "ZQ7Prefix-D", "email": "", "city": "", "is_company": true},
}

type domainPrefixScenario struct {
	name   string
	domain []interface{}
}

func prefixLeaf(field, value string) []interface{} {
	return []interface{}{field, "=", value}
}

func domainPrefixScenarios() []domainPrefixScenario {
	guard := []interface{}{"name", "ilike", prefixSeedPrefix + "-"}
	return []domainPrefixScenario{
		{
			// ["|", a, b, c] is (a OR b) AND c: the third operand restricts
			// instead of widening the union (A is in CityA, B is not).
			name:   "three-operand-or-is-binary",
			domain: []interface{}{"|", prefixLeaf("name", "ZQ7Prefix-A"), prefixLeaf("name", "ZQ7Prefix-B"), prefixLeaf("city", "ZQ7Prefix-CityA")},
		},
		{
			// A leading "&" nested after "|" groups with the following two
			// operands only, then the remaining term is ORed in.
			name:   "mixed-or-and",
			domain: []interface{}{"|", "&", prefixLeaf("name", "ZQ7Prefix-A"), []interface{}{"is_company", "=", false}, prefixLeaf("name", "ZQ7Prefix-C")},
		},
		{
			name:   "not-leaf",
			domain: []interface{}{"&", guard, "!", prefixLeaf("name", "ZQ7Prefix-A")},
		},
		{
			name:   "not-group",
			domain: []interface{}{"&", guard, "!", "|", prefixLeaf("name", "ZQ7Prefix-A"), prefixLeaf("name", "ZQ7Prefix-B")},
		},
		{
			// A complete "&" expression followed by a bare term is an
			// implicit AND of the remaining term.
			name:   "trailing-implicit-and",
			domain: []interface{}{"&", []interface{}{"is_company", "=", false}, prefixLeaf("city", "ZQ7Prefix-CityA"), prefixLeaf("name", "ZQ7Prefix-A")},
		},
		{
			// "&" then a fully nested "|" under "!" on the right: the second
			// operand of "&" is NOT (B OR C), and D is ORed at the end.
			name:   "deeper-nesting",
			domain: []interface{}{"|", "&", prefixLeaf("name", "ZQ7Prefix-A"), "!", "|", prefixLeaf("name", "ZQ7Prefix-B"), prefixLeaf("name", "ZQ7Prefix-C"), prefixLeaf("name", "ZQ7Prefix-D")},
		},
		{
			name:   "email-and-city-mix",
			domain: []interface{}{"|", prefixLeaf("email", "a@zq7prefix.test"), prefixLeaf("email", "c@zq7prefix.test"), prefixLeaf("city", "ZQ7Prefix-CityA")},
		},
	}
}

// domainPrefixHarness runs execute_kw on both sides through the shared
// diffHarness transport helpers.
type domainPrefixHarness struct {
	*diffHarness
}

func (h *domainPrefixHarness) searchCount(t *testing.T, side string, domain []interface{}) (int64, error) {
	t.Helper()
	var (
		result interface{}
		class  *rpcErrorClass
		err    error
	)
	if side == "godo" {
		result, class, err = h.godoExecuteKW(t, partnerModel, "search_count", []interface{}{domain}, nil)
	} else {
		result, class, err = h.odooExecuteKW(t, partnerModel, "search_count", []interface{}{domain}, nil)
	}
	if err != nil {
		return 0, fmt.Errorf("%s search_count transport failure: %w", side, err)
	}
	if class != nil {
		return 0, fmt.Errorf("%s search_count raised %s: %s", side, class.Name, class.Message)
	}
	return asInt64(result), nil
}

// deleteDomainPrefixSeed removes leftovers from an interrupted run on both
// sides before seeding.
func (h *domainPrefixHarness) deleteDomainPrefixSeed(t *testing.T) {
	t.Helper()
	domain := []interface{}{
		[]interface{}{"active", "in", []interface{}{true, false}},
		[]interface{}{"name", "ilike", prefixSeedPrefix},
	}
	if ids := h.godoSearchIDs(t, domain); len(ids) > 0 {
		t.Logf("godo: removing %d leftover %s record(s)", len(ids), prefixSeedPrefix)
		for _, id := range ids {
			h.godoDelete(t, id)
		}
	}
	if ids := h.odooSearchIDs(t, domain); len(ids) > 0 {
		t.Logf("odoo: removing %d leftover %s record(s)", len(ids), prefixSeedPrefix)
		for _, id := range ids {
			h.odooDelete(t, id)
		}
	}
}

func TestDomainPrefixDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_DB", "godo_ref")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping domain prefix differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	h := &domainPrefixHarness{diffHarness: &diffHarness{ctx: ctx, logf: t.Logf}}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Fatalf("failed to authenticate to pinned Odoo reference: %v", err)
	}

	h.deleteDomainPrefixSeed(t)

	for _, values := range prefixSeedSet {
		h.godoIDs = append(h.godoIDs, h.godoCreate(t, values))
		h.odooIDs = append(h.odooIDs, h.odooCreate(t, values))
	}
	t.Cleanup(h.cleanup)

	for _, scenario := range domainPrefixScenarios() {
		t.Run(scenario.name, func(t *testing.T) {
			godoCount, err := h.searchCount(t, "godo", scenario.domain)
			if err != nil {
				t.Fatalf("godo: %v", err)
			}
			odooCount, err := h.searchCount(t, "odoo", scenario.domain)
			if err != nil {
				t.Fatalf("reference: %v", err)
			}
			if godoCount != odooCount {
				t.Errorf("domain %v: godo search_count = %d, reference = %d", scenario.domain, godoCount, odooCount)
			}
			t.Logf("equivalent: %v -> %d on both systems", scenario.domain, godoCount)
		})
	}
}
