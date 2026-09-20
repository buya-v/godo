package compatdiff

import (
	"context"
	"net/http"
	"sort"
	"testing"
	"time"
)

// MOD-001b: the declared-dependency divergence map.
//
// MOD-001a split MOD-001's last leg in two. Clean install is NOT differentially
// testable under the read-only-reference rule (installing an addon would drift
// the pinned reference and break the other differentials). Declared dependency
// metadata IS readable on both sides without installing anything: the reference
// exposes ir.module.module.dependencies_id (ir.module.module.dependency) over
// JSON-RPC, and godo exposes `depends` from its manifests over
// GET /api/v1/modules. This fixture pins that map.
//
// The map below records STRUCTURAL COARSENESS, not a dependency-resolution
// defect. godo ships nine coarse modules that declare only `base`, while the
// reference's manifests name the finer addons (base_setup, mail, uom, ...) that
// godo does not ship at all. It is therefore a RECORDED DIVERGENCE MAP pinned
// exactly -- not an equality assertion between the two sides, and not a
// statement that godo is wrong. Aligning godo's module granularity with Odoo's
// is an owner-level decision and is explicitly out of scope.
//
// Only modules BOTH sides ship under the same technical name are covered:
// base, product, mail, crm, project. godo's accounting, sales, inventory and
// cooperative are EXCLUDED because the reference has no counterpart under those
// technical names -- it calls them account, sale and stock -- so a comparison
// would be against a different module rather than a divergence. They are logged
// below, not silently dropped.
//
// A failure names the module that moved. Re-measure against the pinned
// reference (read-only RPC) and the isolated server, confirm the change is
// intended, and update recordedModuleDependencies in the same commit.
func TestDifferentialModuleDependencyMetadata(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping declared-dependency differential. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Skipf("Odoo reference database %q is not reachable or admin login failed: %v", refDB, err)
	}

	// Shared technical names: both sides ship a module with exactly this name.
	sharedModules := []string{"base", "product", "mail", "crm", "project"}

	// godo-only modules with no same-name reference counterpart. Logged so the
	// exclusions are visible instead of the modules being silently dropped.
	type excludedModule struct {
		godo      string
		reference string // "" when the reference ships no counterpart under any name
	}
	excludedGodoModules := []excludedModule{
		{godo: "accounting", reference: "account"},
		{godo: "sales", reference: "sale"},
		{godo: "inventory", reference: "stock"},
		{godo: "cooperative", reference: ""},
	}

	type declaredDependencies struct {
		godo      []string
		reference []string
	}
	// Exact recorded map, re-measured 2026-09-20 against godo_ref_apps (81
	// installed) and the isolated godo server. Every slice is sorted.
	recordedModuleDependencies := map[string]declaredDependencies{
		"base":    {godo: []string{}, reference: []string{}},
		"product": {godo: []string{"base"}, reference: []string{"base", "mail", "uom"}},
		"mail":    {godo: []string{"base"}, reference: []string{"base", "base_setup", "bus", "html_editor", "web_tour"}},
		"crm":     {godo: []string{"base"}, reference: []string{"base_setup", "calendar", "contacts", "digest", "mail", "phone_validation", "resource", "sales_team", "utm", "web_tour"}},
		"project": {godo: []string{"base"}, reference: []string{"analytic", "base_setup", "digest", "mail", "portal", "rating", "resource", "web", "web_tour"}},
	}

	// godo: read `depends` from the manifests over the supported REST API.
	var godoModules struct {
		Modules []struct {
			Name    string   `json:"name"`
			Depends []string `json:"depends"`
		} `json:"modules"`
	}
	if err := h.godo.ModelRequest(ctx, http.MethodGet, "/api/v1/modules", nil, &godoModules); err != nil {
		t.Fatalf("godo GET /api/v1/modules failed: %v", err)
	}
	godoDepends := map[string][]string{}
	for _, module := range godoModules.Modules {
		godoDepends[module.Name] = module.Depends
	}

	// reference: read dependencies_id, then resolve the names through
	// ir.module.module.dependency. Read-only: nothing is installed, nothing is
	// written, no record is created.
	nameValues := make([]interface{}, len(sharedModules))
	for i, name := range sharedModules {
		nameValues[i] = name
	}
	var refRows []struct {
		Name           string  `json:"name"`
		DependenciesID []int64 `json:"dependencies_id"`
	}
	refDomain := []interface{}{[]interface{}{"name", "in", nameValues}}
	refKwargs := map[string]interface{}{"fields": []interface{}{"name", "dependencies_id"}}
	if err := h.odoo.ExecuteKW(ctx, "ir.module.module", "search_read", []interface{}{refDomain}, refKwargs, &refRows); err != nil {
		t.Fatalf("reference search_read(ir.module.module) failed: %v", err)
	}
	refDepends := map[string][]string{}
	for _, row := range refRows {
		idValues := make([]interface{}, len(row.DependenciesID))
		for i, id := range row.DependenciesID {
			idValues[i] = id
		}
		var depRows []struct {
			Name string `json:"name"`
		}
		depDomain := []interface{}{[]interface{}{"id", "in", idValues}}
		depKwargs := map[string]interface{}{"fields": []interface{}{"name"}}
		if err := h.odoo.ExecuteKW(ctx, "ir.module.module.dependency", "search_read", []interface{}{depDomain}, depKwargs, &depRows); err != nil {
			t.Fatalf("reference search_read(ir.module.module.dependency) for %q failed: %v", row.Name, err)
		}
		deps := make([]string, 0, len(depRows))
		for _, dep := range depRows {
			deps = append(deps, dep.Name)
		}
		sort.Strings(deps)
		refDepends[row.Name] = deps
	}

	for _, excluded := range excludedGodoModules {
		if excluded.reference != "" {
			t.Logf("excluded godo module %q: the reference ships %q, not %q, so there is no same-name counterpart to compare", excluded.godo, excluded.reference, excluded.godo)
		} else {
			t.Logf("excluded godo module %q: the reference ships no counterpart under any name, so no comparison is possible", excluded.godo)
		}
	}

	for _, name := range sharedModules {
		godoObserved, godoPresent := godoDepends[name]
		refObserved, refPresent := refDepends[name]
		if !godoPresent {
			t.Errorf("godo does not ship shared-name module %q; it is in the pinned map, so the shared-name module set moved. Re-measure against the isolated server and update recordedModuleDependencies in the same commit", name)
			continue
		}
		if !refPresent {
			t.Errorf("the reference does not ship shared-name module %q; it is in the pinned map, so the shared-name module set moved. Re-measure against the pinned reference and update recordedModuleDependencies in the same commit", name)
			continue
		}
		godoObserved = append([]string(nil), godoObserved...)
		refObserved = append([]string(nil), refObserved...)
		sort.Strings(godoObserved)
		sort.Strings(refObserved)
		want := recordedModuleDependencies[name]
		if !equalStrings(godoObserved, want.godo) {
			t.Errorf("module %q godo declared dependencies = %v, want recorded baseline %v; the declared-dependency map moved. Re-measure against the pinned reference (read-only RPC) and the isolated server, confirm the change is intended, and update recordedModuleDependencies in the same commit", name, godoObserved, want.godo)
			continue
		}
		if !equalStrings(refObserved, want.reference) {
			t.Errorf("module %q reference declared dependencies = %v, want recorded baseline %v; the declared-dependency map moved. Re-measure against the pinned reference (read-only RPC) and the isolated server, confirm the change is intended, and update recordedModuleDependencies in the same commit", name, refObserved, want.reference)
			continue
		}
		t.Logf("recorded divergence: module %q godo=%v reference=%v (structural coarseness, not a resolution defect)", name, godoObserved, refObserved)
	}
}
