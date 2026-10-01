package compatdiff

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// Differential test for godo domain/search semantics against the pinned Odoo
// reference server. Both systems are seeded with an identical, uniquely named
// set of res.partner records, an Observation is built from each side for the
// same scenario, and Compare() decides whether the two systems behaved
// equivalently.
//
// The test is gated on the pinned reference being reachable: when
// ODOO_REFERENCE_URL does not answer common.version the whole test skips with
// a clear message, so `go test ./...` stays green on machines without it. It
// never silently passes: a skip always says why, and a live run either passes
// or reports the exact divergence.
//
// Database ids are never compared between the two systems (they are
// unrelated). Results are compared on the seeded field values only, ordered
// deterministically. Comparisons only ever span the seeded population (every
// seeded value carries the unique "ZQ7Diff" marker), so unrelated rows that
// happen to exist in one dev database but not the other can never look like a
// behavioral difference.

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

const (
	partnerModel = "res.partner"
	seedPrefix   = "ZQ7Diff" // every seeded record/value carries this marker
	capability   = "ORM-003" // search/domain semantics ledger row
)

var comparedFields = []string{"name", "email", "phone", "city", "is_company"}

// seedPartner is one record created identically on both sides.
type seedPartner struct {
	Name         string
	Email        string
	Phone        string
	City         string
	Organisation bool
}

var seedSet = []seedPartner{
	{Name: "ZQ7Diff-Alpha-Corp", Email: "alpha.corp@zq7.example.test", Phone: "+1-555-0101", City: "ZQ7City-Alpha", Organisation: true},
	{Name: "ZQ7Diff-Beta-Labs", Email: "beta.labs@zq7.example.test", Phone: "+1-555-0102", City: "ZQ7City-Beta", Organisation: true},
	{Name: "ZQ7Diff-Gamma-GmbH", Email: "gamma.gmbh@zq7.example.test", Phone: "+1-555-0103", City: "ZQ7City-Alpha", Organisation: false},
	{Name: "ZQ7Diff-Delta-Co", Email: "delta.co@zq7.example.test", Phone: "+1-555-0104", City: "ZQ7City-Delta", Organisation: false},
	{Name: "ZQ7Diff-Epsilon-LLC", Email: "epsilon.llc@zq7.example.test", Phone: "+1-555-0105", City: "ZQ7City-Epsilon", Organisation: false},
	// No city: Odoo spells "this field is empty" as `field = False`, so the
	// falsy scenarios below need a seeded row that actually is empty.
	{Name: "ZQ7Diff-Zeta-NoCity", Email: "zeta.nocity@zq7.example.test", Phone: "+1-555-0106", City: "", Organisation: false},
}

// diffScenario is one differential search/domain scenario.
type diffScenario struct {
	name               string
	domain             []interface{}
	order              string
	limit              int
	offset             int
	expectInvalidField bool // both sides are expected to reject the domain
	ordered            bool // compare results in server-returned order
}

// knownDivergences documents scenarios where godo genuinely differs from the
// pinned Odoo reference. Every entry is a real, reproduced divergence found on
// a live run against the reference (pinned commit 4cadc97d, db godo_ref); the
// reason is recorded so the suite stays green while remaining honest about what
// it does not yet cover. If godo later matches the reference, Compare() returns
// nil and the scenario passes without reaching the skip.
var knownDivergences = map[string]string{}

// scopedToSeedPrefix guards a scenario's condition with the fixture prefix.
//
// Scenarios that match broadly (a `!=` against one fixture, a `<` before the
// fixture block) would otherwise return a window of unrelated partners, and on
// a shared dev database holding more than the scenario's limit ahead of the
// fixtures the ascending window contains no seeded row at all. That is not a
// behavioural difference between the systems, but it used to be reported as one
// (the 438 leaked browser-test partners pushed the window past the fixtures).
// The guard narrows the population under test to the seeded rows without
// changing which operator semantics each scenario exercises.
func scopedToSeedPrefix(condition []interface{}) []interface{} {
	return []interface{}{"&", []interface{}{"name", "ilike", seedPrefix + "-"}, condition}
}

func searchScenarios() []diffScenario {
	return []diffScenario{
		{name: "empty-domain", domain: []interface{}{}, order: "name asc", limit: 5000},
		{name: "equal", domain: []interface{}{[]interface{}{"city", "=", "ZQ7City-Alpha"}}, order: "name asc", limit: 500},
		{name: "not-equal", domain: scopedToSeedPrefix([]interface{}{"name", "!=", "ZQ7Diff-Gamma-GmbH"}), order: "name asc", limit: 500},
		{name: "in", domain: []interface{}{[]interface{}{"city", "in", []interface{}{"ZQ7City-Alpha", "ZQ7City-Delta"}}}, order: "name asc", limit: 500},
		{name: "not-in", domain: []interface{}{[]interface{}{"city", "not in", []interface{}{"ZQ7City-Alpha", "ZQ7City-Delta"}}}, order: "name asc", limit: 500},
		{name: "ilike", domain: []interface{}{[]interface{}{"email", "ilike", "@zq7.example"}}, order: "name asc", limit: 500},
		{name: "greater-than", domain: []interface{}{[]interface{}{"name", ">", "ZQ7Diff-Epsilon"}}, order: "name asc", limit: 500},
		{name: "less-than", domain: scopedToSeedPrefix([]interface{}{"name", "<", "ZQ7Diff-Delta"}), order: "name asc", limit: 500},
		{name: "and-group", domain: []interface{}{"&", []interface{}{"is_company", "=", true}, []interface{}{"city", "=", "ZQ7City-Alpha"}}, order: "name asc", limit: 500},
		{name: "or-group", domain: []interface{}{"|", []interface{}{"name", "=", "ZQ7Diff-Gamma-GmbH"}, []interface{}{"name", "=", "ZQ7Diff-Delta-Co"}}, order: "name asc", limit: 500},
		{name: "order-asc-population", domain: []interface{}{[]interface{}{"name", "ilike", seedPrefix + "-"}}, order: "name asc", limit: 200, ordered: true},
		{name: "order-limit-offset", domain: []interface{}{[]interface{}{"name", "ilike", seedPrefix + "-"}}, order: "name desc", limit: 2, offset: 1, ordered: true},
		{name: "invalid-field-error", domain: []interface{}{[]interface{}{"definitely_not_a_field", "=", "probe"}}, order: "name asc", limit: 500, expectInvalidField: true},
		// Null/false semantics: Odoo's `field = False` means the field is empty,
		// for every column type. godo previously bound the boolean straight into
		// a text comparison and the driver rejected it with a 500.
		{name: "falsy-equals-empty", domain: []interface{}{"&", []interface{}{"name", "ilike", seedPrefix + "-"}, []interface{}{"city", "=", false}}, order: "name asc", limit: 500},
		{name: "falsy-not-equals-empty", domain: []interface{}{"&", []interface{}{"name", "ilike", seedPrefix + "-"}, []interface{}{"city", "!=", false}}, order: "name asc", limit: 500},
		// Odoo's string operators. `=like`/`=ilike` take the value as an exact
		// pattern (case-insensitive for `=ilike`); `like`/`ilike`/`not like`/
		// `not ilike` treat a bare value as a substring match. Each is guarded by
		// the fixture prefix so the assertion stays on the seeded population.
		{name: "eq-like", domain: scopedToSeedPrefix([]interface{}{"name", "=like", seedPrefix + "-%-Corp"}), order: "name asc", limit: 500},
		{name: "eq-ilike", domain: scopedToSeedPrefix([]interface{}{"name", "=ilike", strings.ToLower(seedPrefix) + "-alpha-%"}), order: "name asc", limit: 500},
		{name: "not-ilike", domain: scopedToSeedPrefix([]interface{}{"name", "not ilike", seedPrefix + "-Alpha"}), order: "name asc", limit: 500},
		// Odoo builds these in models.py _condition_to_sql: the value is always
		// wrapped as %value% (a `_` or `%` inside it stays a wildcard, it does
		// not switch wrapping off); a negative operator with a non-empty value
		// also matches NULL (`OR field IS NULL`); and an empty value makes the
		// term TRUE for like/ilike and FALSE for not like/not ilike. Zeta has no
		// city, so it is the row that separates NULL handling.
		{name: "not-ilike-includes-empty", domain: scopedToSeedPrefix([]interface{}{"city", "not ilike", "City-A"}), order: "name asc", limit: 500},
		{name: "ilike-underscore-is-wildcard", domain: scopedToSeedPrefix([]interface{}{"email", "ilike", "_labs@"}), order: "name asc", limit: 500},
		{name: "ilike-empty-value", domain: scopedToSeedPrefix([]interface{}{"city", "ilike", ""}), order: "name asc", limit: 500},
		{name: "not-ilike-empty-value", domain: scopedToSeedPrefix([]interface{}{"city", "not ilike", ""}), order: "name asc", limit: 500},
		// godo stores an empty city as "" while the reference stores NULL, so the
		// city scenarios above cannot tell NULL handling apart. No fixture sets a
		// website, so it is NULL on both systems and isolates the NULL rule.
		{name: "not-ilike-includes-null", domain: scopedToSeedPrefix([]interface{}{"website", "not ilike", "example"}), order: "name asc", limit: 500},
		{name: "ilike-empty-value-null", domain: scopedToSeedPrefix([]interface{}{"website", "ilike", ""}), order: "name asc", limit: 500},
		// LIKE-family operators on a non-text column. Odoo's _condition_to_sql
		// casts the left side to text when the field type is not char/text/html,
		// so `id ilike ...` is legal there; without the same cast godo returned
		// SQLSTATE 42883 ("operator does not exist: integer ~~* unknown") and a
		// -32000 envelope. `id` is the integer column every fixture has, and `%`
		// matches every non-null id on both systems, so the matched set stays the
		// guarded population while still exercising the cast.
		{name: "ilike-integer-field", domain: scopedToSeedPrefix([]interface{}{"id", "ilike", "%"}), order: "name asc", limit: 500},
		// An empty `in` matches nothing; an empty `not in` matches the whole
		// guarded population. Both are Odoo-defined sentinels rather than errors.
		{name: "in-empty-list", domain: scopedToSeedPrefix([]interface{}{"city", "in", []interface{}{}}), order: "name asc", limit: 500},
		{name: "not-in-empty-list", domain: scopedToSeedPrefix([]interface{}{"city", "not in", []interface{}{}}), order: "name asc", limit: 500},
		// `=?` with a falsey value is a no-op restriction: the term is TRUE.
		{name: "unset-equal-false", domain: scopedToSeedPrefix([]interface{}{"city", "=?", false}), order: "name asc", limit: 500},
		// `!` negates the leaf below it. The operand is deliberately a `!=`
		// against one fixture, so the negation resolves to a single seeded row
		// (name = Gamma) and the matched set stays bounded. Negating an `=`
		// would match almost the whole table, reintroducing exactly the window
		// fragility scopedToSeedPrefix removes; nor can the guard be folded in
		// here, because godo accepts a nested `["!", leaf]` group while Odoo
		// only accepts a bare `"!"` token, so the two shapes cannot be combined.
		{name: "negation-not-equal", domain: []interface{}{"!", []interface{}{"name", "!=", seedPrefix + "-Gamma-GmbH"}}, order: "name asc", limit: 500},
	}
}

// diffHarness owns both adapters, the ids it created (for cleanup), and the
// per-test context.
type diffHarness struct {
	ctx     context.Context
	logf    func(format string, args ...interface{})
	godo    *GodoAdapter
	odoo    *OdooAdapter
	godoIDs []int64
	odooIDs []int64
	// odooModels caches, per harness, whether the reference database has a
	// model installed. The cleanup helper asks about the accounting models for
	// every partner it deletes, and some reference databases (godo_ref) do not
	// install the account module at all.
	odooModels map[string]bool
}

// pinnedReferenceVersion answers common.version from the Odoo reference.
func pinnedReferenceVersion(baseURL string) (string, error) {
	payload, err := json.Marshal(map[string]interface{}{
		"jsonrpc": "2.0", "method": "call", "id": 1,
		"params": map[string]interface{}{"service": "common", "method": "version", "args": []interface{}{}},
	})
	if err != nil {
		return "", err
	}
	client := &http.Client{Timeout: 4 * time.Second}
	resp, err := client.Post(strings.TrimRight(baseURL, "/")+"/jsonrpc", "application/json", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var envelope struct {
		Result map[string]interface{} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		return "", err
	}
	version, _ := envelope.Result["server_version"].(string)
	if version == "" {
		return "", fmt.Errorf("reference answered common.version without a server_version")
	}
	return version, nil
}

func TestDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_DB", "godo_ref")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	version, err := pinnedReferenceVersion(refURL)
	if err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}
	t.Logf("pinned Odoo reference reachable at %s (server_version=%q)", refURL, version)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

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

	// Remove leftovers from any previous interrupted run of this test.
	h.deleteSeeded(t)

	// Seed the shared population on both systems.
	for _, seed := range seedSet {
		values := map[string]interface{}{
			"name": seed.Name, "email": seed.Email, "phone": seed.Phone,
			"city": seed.City, "is_company": seed.Organisation,
		}
		godoID := h.godoCreate(t, values)
		odooID := h.odooCreate(t, values)
		h.godoIDs = append(h.godoIDs, godoID)
		h.odooIDs = append(h.odooIDs, odooID)
	}
	t.Cleanup(h.cleanup)

	for _, scenario := range searchScenarios() {
		h.runScenario(t, scenario)
	}

	h.runInactiveDivergenceScenario(t)
}

func (h *diffHarness) godoCreate(t *testing.T, values map[string]interface{}) int64 {
	t.Helper()
	var out struct {
		ID int64 `json:"id"`
	}
	if err := h.godo.ModelRequest(h.ctx, http.MethodPost, "/api/v1/"+partnerModel, values, &out); err != nil {
		t.Fatalf("godo create %v failed: %v", values["name"], err)
	}
	return out.ID
}

func (h *diffHarness) odooCreate(t *testing.T, values map[string]interface{}) int64 {
	t.Helper()
	var id int64
	if err := h.odoo.ExecuteKW(h.ctx, partnerModel, "create", []interface{}{values}, nil, &id); err != nil {
		t.Fatalf("odoo create %v failed: %v", values["name"], err)
	}
	return id
}

func (h *diffHarness) godoDelete(t *testing.T, id int64) {
	if t != nil {
		t.Helper()
	}
	if err := h.godo.ModelRequest(h.ctx, http.MethodDelete, fmt.Sprintf("/api/v1/%s/%d", partnerModel, id), map[string]interface{}{}, nil); err != nil {
		h.logf("godo delete id %d failed: %v", id, err)
	}
}

func (h *diffHarness) odooDelete(t *testing.T, id int64) {
	if t != nil {
		t.Helper()
	}
	h.odooDeletePartner(t, id)
}

// transientVacuumOnce tracks which reference databases have already had their
// transient vacuum triggered in this test binary. The trigger walks every
// model that registers an autovacuum method, so running it once per database is
// enough to keep the shared reference from accumulating residue.
var (
	transientVacuumMu   sync.Mutex
	transientVacuumDone = map[string]bool{}
)

// odooVacuumTransient runs the reference's own transient-model vacuum ("Base:
// Auto-vacuum internal data"). The job is scheduled once a day and its nextcall
// was stale (2026-09-14) on 2026-09-16, so the shared reference's transient
// tables (account.payment.register) were never shrinking on their own and every
// run's wizard rows kept the ZQ7 customers they referenced undeletable.
// account.payment.register grants no group perm_unlink, so the vacuum's sudo()
// unlink is the only deletion path; the sweep triggers the reference's own job
// instead of writing SQL against it. Rows younger than transient_age_limit (1
// hour by default) survive, which is why odooClearPartnerReferences still
// detaches the ones it needs gone.
func (h *diffHarness) odooVacuumTransient(t *testing.T) {
	if t != nil {
		t.Helper()
	}
	if h.odoo == nil {
		return
	}
	key := h.odoo.BaseURL + "\x00" + h.odoo.DB
	transientVacuumMu.Lock()
	if transientVacuumDone[key] {
		transientVacuumMu.Unlock()
		return
	}
	transientVacuumDone[key] = true
	transientVacuumMu.Unlock()

	domain := []interface{}{[]interface{}{"cron_name", "=", "Base: Auto-vacuum internal data"}}
	var crons []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "ir.cron", "search_read",
		[]interface{}{domain}, map[string]interface{}{"fields": []interface{}{"id"}, "limit": 1}, &crons); err != nil {
		h.logf("reference autovacuum lookup failed: %v", err)
		return
	}
	if len(crons) == 0 {
		h.logf("reference has no Base: Auto-vacuum internal data cron; transient rows will not be vacuumed")
		return
	}
	ids := []interface{}{asInt64(crons[0]["id"])}
	if err := h.odoo.ExecuteKW(h.ctx, "ir.cron", "method_direct_trigger", []interface{}{ids}, nil, nil); err != nil {
		h.logf("reference autovacuum trigger failed: %v", err)
	}
}

// odooDeleteStaleZQ7 removes archived ZQ7 partners that earlier runs left
// behind. Only rows that are already archived are swept: an active ZQ7 record
// still belongs to the run that created it, while an archived one is residue by
// construction (a run archives a partner only after its unlink was blocked).
// The name is matched with the ZQ7 prefix, so nothing else on the shared
// reference can be touched.
func (h *diffHarness) odooDeleteStaleZQ7(t *testing.T) {
	t.Helper()
	domain := []interface{}{
		[]interface{}{"active", "=", false},
		[]interface{}{"name", "=ilike", "ZQ7%"},
	}
	ids := h.odooSearchIDs(t, domain)
	if len(ids) == 0 {
		return
	}
	t.Logf("odoo: removing %d archived ZQ7 record(s) left by earlier runs", len(ids))
	for _, id := range ids {
		h.odooDelete(t, id)
	}
}

// odooDeletePartner unlinks one reference res.partner after removing the rows
// whose foreign keys block it. Odoo refuses the unlink with
// odoo.exceptions.ValidationError ("another model requires the record being
// deleted") while account.move, account.move.line or account.payment.register
// rows still point at the partner, because those references are ON DELETE
// RESTRICT. (mail_followers.partner_id cascades and mail_message.author_id is
// set null, so neither blocks.) A partner that still cannot be unlinked is
// reported through t instead of being logged and ignored; the t.Cleanup path
// passes nil and gets the log line.
func (h *diffHarness) odooDeletePartner(t *testing.T, id int64) {
	if t != nil {
		t.Helper()
	}
	if h.odoo == nil {
		return
	}
	h.odooClearPartnerReferences(t, id)
	if err := h.odoo.ExecuteKW(h.ctx, partnerModel, "unlink", []interface{}{[]interface{}{id}}, nil, nil); err != nil {
		if !h.odooRecordExists(partnerModel, id) {
			return // already gone; a repeated sweep is not a failure
		}
		if t != nil {
			t.Errorf("odoo unlink id %d failed after clearing its references: %v", id, err)
		} else {
			h.logf("odoo unlink id %d failed after clearing its references: %v", id, err)
		}
	}
}

// odooClearPartnerReferences removes the reference rows that block a
// res.partner unlink. Journal entries go back to draft with button_draft
// before their unlink. Transient wizard rows are detached rather than deleted
// because account.payment.register grants no group perm_unlink; the vacuum
// odooVacuumTransient triggers removes them once they age past
// transient_age_limit.
func (h *diffHarness) odooClearPartnerReferences(t *testing.T, partnerID int64) {
	report := func(format string, args ...interface{}) {
		if t != nil {
			t.Errorf(format, args...)
		} else {
			h.logf(format, args...)
		}
	}

	for _, wizard := range h.odooSearchPartnerRows(t, "account.payment.register", partnerID, []interface{}{"id"}) {
		wizardID := asInt64(wizard["id"])
		if err := h.odoo.ExecuteKW(h.ctx, "account.payment.register", "unlink",
			[]interface{}{[]interface{}{wizardID}}, nil, nil); err == nil {
			continue
		}
		if err := h.odoo.ExecuteKW(h.ctx, "account.payment.register", "write",
			[]interface{}{[]interface{}{wizardID}, map[string]interface{}{"partner_id": false}}, nil, nil); err != nil {
			report("odoo detach account.payment.register id %d failed: %v", wizardID, err)
		}
	}

	for _, move := range h.odooSearchPartnerRows(t, "account.move", partnerID, []interface{}{"id", "state"}) {
		moveID := asInt64(move["id"])
		state, _ := move["state"].(string)
		if state != "draft" && state != "cancel" {
			if err := h.odoo.ExecuteKW(h.ctx, "account.move", "button_draft",
				[]interface{}{[]interface{}{moveID}}, nil, nil); err != nil {
				report("odoo button_draft account.move id %d failed: %v", moveID, err)
			}
		}
		if err := h.odoo.ExecuteKW(h.ctx, "account.move", "unlink",
			[]interface{}{[]interface{}{moveID}}, nil, nil); err != nil {
			report("odoo unlink account.move id %d failed: %v", moveID, err)
		}
	}

	for _, line := range h.odooSearchPartnerRows(t, "account.move.line", partnerID, []interface{}{"id"}) {
		lineID := asInt64(line["id"])
		if err := h.odoo.ExecuteKW(h.ctx, "account.move.line", "unlink",
			[]interface{}{[]interface{}{lineID}}, nil, nil); err != nil {
			report("odoo unlink account.move.line id %d failed: %v", lineID, err)
		}
	}
}

// odooModelInstalled reports whether the reference database has model
// installed, caching the answer per harness. A model the reference does not
// install cannot hold rows that block an unlink, so callers skip it instead of
// reporting the "does not exist" error as a cleanup failure.
func (h *diffHarness) odooModelInstalled(model string) bool {
	if h.odoo == nil {
		return false
	}
	if installed, ok := h.odooModels[model]; ok {
		return installed
	}
	if h.odooModels == nil {
		h.odooModels = map[string]bool{}
	}
	installed := false
	var count int64
	if err := h.odoo.ExecuteKW(h.ctx, "ir.model", "search_count",
		[]interface{}{[]interface{}{[]interface{}{"model", "=", model}}}, nil, &count); err == nil {
		installed = count > 0
	}
	h.odooModels[model] = installed
	return installed
}

// odooSearchPartnerRows returns the search_read rows of model whose partner_id
// points at partnerID. A model the reference does not install is skipped;
// other failures are reported without aborting the sweep.
func (h *diffHarness) odooSearchPartnerRows(t *testing.T, model string, partnerID int64, fields []interface{}) []map[string]interface{} {
	if t != nil {
		t.Helper()
	}
	if !h.odooModelInstalled(model) {
		return nil
	}
	var rows []map[string]interface{}
	domain := []interface{}{[]interface{}{"partner_id", "=", partnerID}}
	if err := h.odoo.ExecuteKW(h.ctx, model, "search_read", []interface{}{domain}, map[string]interface{}{
		"fields": fields, "limit": 500,
	}, &rows); err != nil {
		if t != nil {
			t.Errorf("odoo search_read %s for partner %d failed: %v", model, partnerID, err)
		} else {
			h.logf("odoo search_read %s for partner %d failed: %v", model, partnerID, err)
		}
		return nil
	}
	return rows
}

// odooRecordExists reports whether a reference record still exists, ignoring
// Odoo's implicit active_test filter so archived residue is still seen.
func (h *diffHarness) odooRecordExists(model string, id int64) bool {
	var count int64
	kwargs := map[string]interface{}{"context": map[string]interface{}{"active_test": false}}
	if err := h.odoo.ExecuteKW(h.ctx, model, "search_count",
		[]interface{}{[]interface{}{[]interface{}{"id", "=", id}}}, kwargs, &count); err != nil {
		return false
	}
	return count > 0
}

// reportReferenceCleanup surfaces a reference-side cleanup failure. When the
// harness has a *testing.T the failure fails the test, so a leak is visible at
// the point it happens instead of being logged and forgotten; background sweeps
// (t == nil) log it. The stock differentials validate the pickings they seed
// and Odoo then refuses to unlink a 'done' transfer, so that one case is the
// documented, immutable residue and is logged rather than reported -- every
// other surviving row is an unexpected leak.
func (h *diffHarness) reportReferenceCleanup(t *testing.T, format string, args ...interface{}) {
	if t != nil {
		t.Helper()
		t.Errorf(format, args...)
	} else {
		h.logf(format, args...)
	}
}

// odooPickingState reads a stock.picking state, returning "" when the stock
// model is not installed or the pick is already gone.
func (h *diffHarness) odooPickingState(id int64) string {
	if !h.odooModelInstalled("stock.picking") {
		return ""
	}
	var rows []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "stock.picking", "read",
		[]interface{}{[]interface{}{id}, []interface{}{"state"}}, nil, &rows); err != nil || len(rows) == 0 {
		return ""
	}
	state, _ := rows[0]["state"].(string)
	return state
}

// godoSearchIDs runs a search_read that only returns ids.
func (h *diffHarness) godoSearchIDs(t *testing.T, domain []interface{}) []int64 {
	t.Helper()
	var envelope struct {
		Records []map[string]interface{} `json:"records"`
	}
	body := map[string]interface{}{"domain": domain, "fields": []string{"id"}, "limit": 1000}
	if err := h.godo.ModelRequest(h.ctx, http.MethodPost, "/api/v1/"+partnerModel+"/search_read", body, &envelope); err != nil {
		t.Fatalf("godo search failed: %v", err)
	}
	var ids []int64
	for _, record := range envelope.Records {
		ids = append(ids, asInt64(record["id"]))
	}
	return ids
}

func (h *diffHarness) odooSearchIDs(t *testing.T, domain []interface{}) []int64 {
	t.Helper()
	var records []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, partnerModel, "search_read", []interface{}{domain}, map[string]interface{}{
		"fields": []string{"id"}, "limit": 1000,
	}, &records); err != nil {
		t.Fatalf("odoo search failed: %v", err)
	}
	var ids []int64
	for _, record := range records {
		ids = append(ids, asInt64(record["id"]))
	}
	return ids
}

func (h *diffHarness) godoSearch(t *testing.T, scenario diffScenario) ([]map[string]interface{}, error) {
	var envelope struct {
		Records []map[string]interface{} `json:"records"`
	}
	body := map[string]interface{}{
		"domain": scenario.domain, "fields": comparedFields,
		"limit": scenario.limit, "offset": scenario.offset, "order": scenario.order,
	}
	if err := h.godo.ModelRequest(h.ctx, http.MethodPost, "/api/v1/"+partnerModel+"/search_read", body, &envelope); err != nil {
		return nil, err
	}
	return envelope.Records, nil
}

func (h *diffHarness) odooSearch(t *testing.T, scenario diffScenario) ([]map[string]interface{}, error) {
	var records []map[string]interface{}
	kwargs := map[string]interface{}{
		"fields": comparedFields, "limit": scenario.limit,
		"offset": scenario.offset, "order": scenario.order,
	}
	if err := h.odoo.ExecuteKW(h.ctx, partnerModel, "search_read", []interface{}{scenario.domain}, kwargs, &records); err != nil {
		return nil, err
	}
	return records, nil
}

func scenarioMetadata(scenario diffScenario) map[string]interface{} {
	return map[string]interface{}{
		"domain": fmt.Sprintf("%v", scenario.domain),
		"order":  scenario.order,
		"limit":  scenario.limit,
		"offset": scenario.offset,
	}
}

// projectToSeedSet keeps exactly the fields that both systems agree on, for
// records that belong to the seeded population. This is what makes the
// comparison deterministic and immune to the unrelated rows that each dev
// database happens to hold.
//
// When keepOrder is false (the default for domain-semantics scenarios) the
// matched set is sorted by name so the comparison isolates "which records
// match" from "what order they came back in". When keepOrder is true (the
// dedicated ordering scenarios) the server-returned order is preserved so an
// ordering divergence is attributed to that scenario instead of polluting every
// domain scenario.
func projectToSeedSet(records []map[string]interface{}, keepOrder bool) []interface{} {
	out := []interface{}{}
	for _, record := range records {
		name, _ := record["name"].(string)
		if !strings.HasPrefix(name, seedPrefix) {
			continue
		}
		projected := map[string]interface{}{}
		for _, field := range comparedFields {
			if value, ok := record[field]; ok {
				projected[field] = value
			}
		}
		out = append(out, projected)
	}
	if !keepOrder {
		sort.SliceStable(out, func(i, j int) bool {
			left, _ := out[i].(map[string]interface{})["name"].(string)
			right, _ := out[j].(map[string]interface{})["name"].(string)
			return left < right
		})
	}
	return out
}

func asInt64(value interface{}) int64 {
	switch typed := value.(type) {
	case float64:
		return int64(typed)
	case int64:
		return typed
	case int:
		return int64(typed)
	case json.Number:
		n, _ := typed.Int64()
		return n
	}
	return 0
}

// runScenario executes one differential scenario on both sides and compares
// the resulting Observations.
func (h *diffHarness) runScenario(t *testing.T, scenario diffScenario) {
	t.Run(scenario.name, func(t *testing.T) {
		reference := Observation{
			Scenario: scenario.name, Capability: capability, Operation: "search_read",
			Metadata: scenarioMetadata(scenario),
		}
		candidate := Observation{
			Scenario: scenario.name, Capability: capability, Operation: "search_read",
			Metadata: scenarioMetadata(scenario),
		}

		odooRecords, odooErr := h.odooSearch(t, scenario)
		if odooErr != nil {
			reference.Error = classifyError(scenario, odooErr)
		} else {
			reference.Result = projectToSeedSet(odooRecords, scenario.ordered)
		}

		godoRecords, godoErr := h.godoSearch(t, scenario)
		if godoErr != nil {
			candidate.Error = classifyError(scenario, godoErr)
		} else {
			candidate.Result = projectToSeedSet(godoRecords, scenario.ordered)
		}

		opts := Options{}
		if scenario.expectInvalidField {
			opts.IgnoreErrorMessage = true
		}
		if err := Compare(reference, candidate, opts); err != nil {
			if reason, documented := knownDivergences[scenario.name]; documented {
				t.Logf("DOCUMENTED KNOWN DIVERGENCE for %q:\nreason: %s\n%s", scenario.name, reason, err)
				t.Skipf("known divergence: %s", reason)
			}
			t.Fatalf("unexpected differential divergence:\n%s", err)
		}
		if scenario.expectInvalidField {
			t.Logf("equivalent: both systems rejected the invalid field the same way")
		} else {
			t.Logf("equivalent: godo matches the pinned Odoo reference for %q (%d seeded record(s))", scenario.name, resultLen(reference.Result))
		}
	})
}

func resultLen(result interface{}) int {
	if list, ok := result.([]interface{}); ok {
		return len(list)
	}
	return -1
}

// classifyError turns an adapter error into a portable ObservedError. For the
// invalid-field scenario both systems are expected to reject the request; the
// category is derived from the scenario's contract and message wording is
// ignored, because the two systems phrase their errors differently.
func classifyError(scenario diffScenario, err error) *ObservedError {
	category := "request_failed"
	if scenario.expectInvalidField {
		category = "invalid_field"
	}
	return &ObservedError{Category: category, Message: err.Error()}
}

// runInactiveDivergenceScenario seeds one inactive partner on both sides and
// shows that Odoo hides it from a default search while godo (which does not
// implement Odoo's active_test context default) still returns it.
func (h *diffHarness) runInactiveDivergenceScenario(t *testing.T) {
	const inactiveName = "ZQ7DiffZ-Inactive-Probe"
	t.Run("inactive-hidden-by-default", func(t *testing.T) {
		values := map[string]interface{}{
			"name": inactiveName, "email": "inactive.probe@zq7.example.test",
			"phone": "+1-555-0199", "city": "ZQ7City-Inactive", "is_company": false, "active": false,
		}
		godoID := h.godoCreate(t, values)
		odooID := h.odooCreate(t, values)
		t.Cleanup(func() {
			h.godoDelete(t, godoID)
			h.odooDelete(t, odooID)
		})

		scenario := diffScenario{name: "inactive-hidden-by-default", domain: []interface{}{[]interface{}{"name", "=", inactiveName}}, order: "name asc", limit: 100}
		reference := Observation{Scenario: scenario.name, Capability: capability, Operation: "search_read", Metadata: scenarioMetadata(scenario)}
		candidate := Observation{Scenario: scenario.name, Capability: capability, Operation: "search_read", Metadata: scenarioMetadata(scenario)}

		odooRecords, odooErr := h.odooSearch(t, scenario)
		if odooErr != nil {
			reference.Error = classifyError(scenario, odooErr)
		} else {
			reference.Result = projectToSeedSet(odooRecords, scenario.ordered)
		}
		godoRecords, godoErr := h.godoSearch(t, scenario)
		if godoErr != nil {
			candidate.Error = classifyError(scenario, godoErr)
		} else {
			candidate.Result = projectToSeedSet(godoRecords, scenario.ordered)
		}

		if err := Compare(reference, candidate, Options{}); err != nil {
			if reason, documented := knownDivergences[scenario.name]; documented {
				t.Logf("DOCUMENTED KNOWN DIVERGENCE for %q:\nreason: %s\n%s", scenario.name, reason, err)
				t.Skipf("known divergence: %s", reason)
			}
			t.Fatalf("unexpected differential divergence:\n%s", err)
		}
		t.Logf("equivalent: both systems returned the inactive partner the same way")
	})
}

// deleteSeeded removes any leftover records whose name contains the seed
// marker from both systems (idempotent re-run safety). The domain names the
// active field explicitly so Odoo's implicit active_test filter does not hide
// the inactive probe record a previous interrupted run may have left behind.
func (h *diffHarness) deleteSeeded(t *testing.T) {
	t.Helper()
	// The reference runs no cron worker, so its transient tables never shrink on
	// their own. Trigger Odoo's own vacuum first, then sweep the archived ZQ7
	// partners earlier runs left behind; both go through the shared helper so an
	// unlink that still fails is reported instead of logged and ignored.
	h.odooVacuumTransient(t)
	h.odooDeleteStaleZQ7(t)
	domain := []interface{}{
		[]interface{}{"active", "in", []interface{}{true, false}},
		[]interface{}{"name", "ilike", seedPrefix},
	}
	if ids := h.godoSearchIDs(t, domain); len(ids) > 0 {
		t.Logf("godo: removing %d leftover seeded record(s) from a previous run", len(ids))
		for _, id := range ids {
			h.godoDelete(t, id)
		}
	}
	if ids := h.odooSearchIDs(t, domain); len(ids) > 0 {
		t.Logf("odoo: removing %d leftover seeded record(s) from a previous run", len(ids))
		for _, id := range ids {
			h.odooDelete(t, id)
		}
	}
}

// cleanup removes every record this test created on both systems, even on
// failure. It uses a fresh context because the main request context may have
// already been cancelled by the time the test framework runs Cleanup.
func (h *diffHarness) cleanup() {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	h.ctx = ctx
	for _, id := range h.godoIDs {
		h.godoDelete(nil, id)
	}
	for _, id := range h.odooIDs {
		h.odooDelete(nil, id)
	}
}
