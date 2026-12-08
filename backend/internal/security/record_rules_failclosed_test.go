package security_test

// Fail-closed record rules (security-and-base G5).
//
// A record rule whose domain_force godo cannot parse used to be logged and
// skipped, so the group it was meant to restrict saw every row. These tests
// run real searches against a real table so they measure the rows a user gets
// back, not the shape of a domain.
//
// This is an external test package: it drives the ORM (operations), which
// itself imports security, so an in-package test would be an import cycle.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
	"github.com/buya-v/godo/internal/testutil"

	// Registers ir.rule (and res.users, res.groups ...) in the global model
	// registry, so the ORM create/write below run against the real model
	// definition rather than an empty registry.
	_ "github.com/buya-v/godo/modules/base/models"
)

var failClosedCounter int64

func failClosedSuffix() string {
	return fmt.Sprintf("%d_%d_%d", os.Getpid(), time.Now().UnixNano(), atomic.AddInt64(&failClosedCounter, 1))
}

// rrFixture is one throwaway model: a table of rows with an owner column and
// the ir_model row record rules hang off.
type rrFixture struct {
	model   string
	table   string
	modelID int64
	ids     map[string][]int64 // owner -> row ids
}

func newRRModel(ctx context.Context, t *testing.T, pool *db.Pool, owners ...string) *rrFixture {
	t.Helper()
	sfx := failClosedSuffix()
	f := &rrFixture{
		model: "test.t5rr.m" + sfx,
		table: "test_t5rr_" + sfx,
		ids:   map[string][]int64{},
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf("CREATE TABLE %s (id SERIAL PRIMARY KEY, owner TEXT)", f.table)); err != nil {
		t.Fatalf("create table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", f.table))
	})
	for _, o := range owners {
		var id int64
		if err := pool.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s (owner) VALUES ($1) RETURNING id", f.table), o).Scan(&id); err != nil {
			t.Fatalf("insert row: %v", err)
		}
		f.ids[o] = append(f.ids[o], id)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO ir_model (model, name, state) VALUES ($1, $2, 'manual') RETURNING id`,
		f.model, "T5 fail-closed "+sfx).Scan(&f.modelID); err != nil {
		t.Fatalf("insert ir_model: %v", err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM ir_rule WHERE model_id = $1`, f.modelID)
		_, _ = pool.Exec(bg, `DELETE FROM ir_model WHERE id = $1`, f.modelID)
	})
	return f
}

func (f *rrFixture) rows(owners ...string) []int64 {
	var out []int64
	for _, o := range owners {
		out = append(out, f.ids[o]...)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func newRRGroup(ctx context.Context, t *testing.T, pool *db.Pool, label string) (int64, string) {
	t.Helper()
	name := "T5 " + label + " " + failClosedSuffix()
	var id int64
	if err := pool.QueryRow(ctx, `INSERT INTO res_groups (name) VALUES ($1) RETURNING id`, name).Scan(&id); err != nil {
		t.Fatalf("insert group: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM res_groups WHERE id = $1`, id) })
	return id, name
}

func newRRUser(ctx context.Context, t *testing.T, pool *db.Pool, groupIDs ...int64) int64 {
	t.Helper()
	uid := testutil.GetTestUserID(ctx, pool, t)
	for _, gid := range groupIDs {
		if _, err := pool.Exec(ctx, `INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)`, uid, gid); err != nil {
			t.Fatalf("add user to group: %v", err)
		}
	}
	return uid
}

// insertRule writes the rule with raw SQL, the way a migration or a data file
// does: that path has no ORM validation, so the loader is the only defence.
func insertRule(ctx context.Context, t *testing.T, pool *db.Pool, f *rrFixture, domainForce string, global bool, groupIDs ...int64) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO ir_rule (name, model_id, domain_force, active, global) VALUES ($1, $2, $3, TRUE, $4) RETURNING id`,
		"T5 rule "+failClosedSuffix(), f.modelID, domainForce, global).Scan(&id); err != nil {
		t.Fatalf("insert ir_rule: %v", err)
	}
	for _, gid := range groupIDs {
		if _, err := pool.Exec(ctx, `INSERT INTO rule_group_rel (rule_id, group_id) VALUES ($1, $2)`, id, gid); err != nil {
			t.Fatalf("insert rule_group_rel: %v", err)
		}
	}
	return id
}

func loadedService(ctx context.Context, t *testing.T, pool *db.Pool) *security.Service {
	t.Helper()
	svc := security.NewService(pool)
	if err := svc.LoadRecordRules(ctx); err != nil {
		t.Fatalf("LoadRecordRules: %v", err)
	}
	return svc
}

// searchAs returns the ids userID gets back from an ORM search on f. A
// userID of 0 searches as superuser.
func searchAs(ctx context.Context, t *testing.T, pool *db.Pool, svc *security.Service, f *rrFixture, userID int64) []int64 {
	t.Helper()
	sctx := security.WithSecurityService(ctx, svc)
	if userID == 0 {
		sctx = security.WithSuperuser(sctx, true)
	} else {
		sctx = security.WithUserID(sctx, userID)
	}
	ids, err := operations.Search(sctx, pool, f.model, f.table, nil, 0, 0, "id")
	if err != nil {
		t.Fatalf("search %s as user %d: %v", f.model, userID, err)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func assertIDs(t *testing.T, who string, got, want []int64) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("%s: got rows %v, want %v", who, got, want)
	}
}

// badRuleDomains are domain_force values a typo or a bad edit produces. Each
// either fails to parse or parses into something that is not a domain.
var badRuleDomains = []struct {
	name   string
	domain string
}{
	{"missing closing bracket", `[["owner", "=", "a"]`},
	{"python tuple typo", `[('owner', '=', 'a'),`},
	{"leaf with two elements", `[["owner", "="]]`},
	{"flat leaf without outer list", `["owner", "=", "a"]`},
	{"not a list", `owner = 'a'`},
	{"json null", `null`},
	// A scalar where in / not in needs a list compiles to TRUE: the typo
	// would otherwise show the rule's groups every row.
	{"not in with a scalar", `[["owner", "not in", "b"]]`},
	{"in with a scalar", `[["owner", "in", "b"]]`},
}

// TestRecordRuleWithUnparseableDomainDeniesModel: a restricting rule with a
// typo must hide every row from the group it names (and, for a global rule,
// from everyone but the superuser), instead of being skipped.
func TestRecordRuleWithUnparseableDomainDeniesModel(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	for _, bad := range badRuleDomains {
		bad := bad
		t.Run("group rule/"+bad.name, func(t *testing.T) {
			f := newRRModel(ctx, t, pool, "a", "a", "b")
			restricted, _ := newRRGroup(ctx, t, pool, "restricted")
			other, _ := newRRGroup(ctx, t, pool, "other")
			insertRule(ctx, t, pool, f, bad.domain, false, restricted)

			uRestricted := newRRUser(ctx, t, pool, restricted)
			uOther := newRRUser(ctx, t, pool, other)
			svc := loadedService(ctx, t, pool)

			assertIDs(t, "member of the bad rule's group", searchAs(ctx, t, pool, svc, f, uRestricted), nil)
			// No rule names this group, so nothing restricts it: unchanged.
			assertIDs(t, "user outside the bad rule's groups", searchAs(ctx, t, pool, svc, f, uOther), f.rows("a", "b"))
			assertIDs(t, "superuser", searchAs(ctx, t, pool, svc, f, 0), f.rows("a", "b"))
		})

		t.Run("global rule/"+bad.name, func(t *testing.T) {
			f := newRRModel(ctx, t, pool, "a", "b")
			g, _ := newRRGroup(ctx, t, pool, "any")
			insertRule(ctx, t, pool, f, bad.domain, true)

			uInGroup := newRRUser(ctx, t, pool, g)
			uNoGroup := newRRUser(ctx, t, pool)
			svc := loadedService(ctx, t, pool)

			assertIDs(t, "group member under a bad global rule", searchAs(ctx, t, pool, svc, f, uInGroup), nil)
			assertIDs(t, "user with no groups under a bad global rule", searchAs(ctx, t, pool, svc, f, uNoGroup), nil)
			assertIDs(t, "superuser under a bad global rule", searchAs(ctx, t, pool, svc, f, 0), f.rows("a", "b"))
		})
	}
}

// TestIrRuleWriteRejectsInvalidDomain: the ORM refuses to create an ir.rule,
// or to write one, whose domain_force godo cannot parse -- even for the
// superuser -- so an admin is never told a broken rule was saved.
func TestIrRuleWriteRejectsInvalidDomain(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	if _, ok := reg.Get("ir.rule"); !ok {
		t.Fatal("ir.rule is not registered; the blank import of modules/base/models is missing")
	}
	su := security.WithSuperuser(ctx, true)
	f := newRRModel(ctx, t, pool, "a")

	ruleCount := func() int {
		var n int
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM ir_rule WHERE model_id = $1`, f.modelID).Scan(&n); err != nil {
			t.Fatalf("count rules: %v", err)
		}
		return n
	}

	for _, bad := range badRuleDomains {
		t.Run("create/"+bad.name, func(t *testing.T) {
			before := ruleCount()
			_, err := operations.Create(su, pool, reg, nil, nil, "ir.rule", "ir_rule", map[string]interface{}{
				"name":         "T5 bad create " + failClosedSuffix(),
				"model_id":     f.modelID,
				"domain_force": bad.domain,
				"active":       true,
				"global":       true,
			})
			if err == nil {
				t.Fatalf("create with domain_force %q succeeded; want a validation error", bad.domain)
			}
			if after := ruleCount(); after != before {
				t.Fatalf("a refused create still inserted a rule (%d -> %d)", before, after)
			}
		})
	}

	t.Run("create/non-string domain", func(t *testing.T) {
		_, err := operations.Create(su, pool, reg, nil, nil, "ir.rule", "ir_rule", map[string]interface{}{
			"name":         "T5 non-string " + failClosedSuffix(),
			"model_id":     f.modelID,
			"domain_force": []interface{}{[]interface{}{"owner", "=", "a"}},
			"active":       true,
			"global":       true,
		})
		if err == nil {
			t.Fatal("create with a non-string domain_force succeeded; want a validation error")
		}
	})

	// A valid rule is still accepted, and can then be written.
	const good = `[["owner", "=", "a"]]`
	ruleID, err := operations.Create(su, pool, reg, nil, nil, "ir.rule", "ir_rule", map[string]interface{}{
		"name":         "T5 good " + failClosedSuffix(),
		"model_id":     f.modelID,
		"domain_force": good,
		"active":       true,
		"global":       true,
	})
	if err != nil {
		t.Fatalf("create with a valid domain_force: %v", err)
	}

	for _, bad := range badRuleDomains {
		t.Run("write/"+bad.name, func(t *testing.T) {
			err := operations.Write(su, pool, reg, nil, nil, "ir.rule", "ir_rule", []int64{ruleID},
				map[string]interface{}{"domain_force": bad.domain})
			if err == nil {
				t.Fatalf("write with domain_force %q succeeded; want a validation error", bad.domain)
			}
			var stored string
			if err := pool.QueryRow(ctx, `SELECT domain_force FROM ir_rule WHERE id = $1`, ruleID).Scan(&stored); err != nil {
				t.Fatalf("read back: %v", err)
			}
			if stored != good {
				t.Fatalf("a refused write still changed domain_force to %q", stored)
			}
		})
	}

	if err := operations.Write(su, pool, reg, nil, nil, "ir.rule", "ir_rule", []int64{ruleID},
		map[string]interface{}{"domain_force": `[["owner", "!=", "b"]]`, "name": "T5 renamed " + failClosedSuffix()}); err != nil {
		t.Fatalf("write with a valid domain_force: %v", err)
	}
	if err := operations.Write(su, pool, reg, nil, nil, "ir.rule", "ir_rule", []int64{ruleID},
		map[string]interface{}{"active": false}); err != nil {
		t.Fatalf("write that leaves domain_force alone: %v", err)
	}
}

// TestValidRecordRulesStillApplyAfterBadRule: failing closed on one rule must
// not disable, widen or narrow any other rule, on the same model or another.
func TestValidRecordRulesStillApplyAfterBadRule(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	m := newRRModel(ctx, t, pool, "a", "a", "b", "c")
	m2 := newRRModel(ctx, t, pool, "a", "b")
	gBad, _ := newRRGroup(ctx, t, pool, "bad")
	gGood, _ := newRRGroup(ctx, t, pool, "good")

	insertRule(ctx, t, pool, m, `[["owner", "=", "a"]`, false, gBad)   // broken, group gBad
	insertRule(ctx, t, pool, m, `[["owner", "=", "b"]]`, false, gGood) // valid, group gGood
	insertRule(ctx, t, pool, m, `[["owner", "!=", "c"]]`, true)        // valid, global
	insertRule(ctx, t, pool, m2, `[["owner", "=", "a"]]`, false, gBad) // valid, other model, gBad
	insertRule(ctx, t, pool, m2, `[["owner", "!=", "zz"]]`, true)      // valid, other model, global

	uBad := newRRUser(ctx, t, pool, gBad)
	uGood := newRRUser(ctx, t, pool, gGood)
	uBoth := newRRUser(ctx, t, pool, gBad, gGood)
	uNone := newRRUser(ctx, t, pool)
	svc := loadedService(ctx, t, pool)

	// Same model: the valid group rule and the valid global rule still apply.
	assertIDs(t, "good group on the model with the bad rule", searchAs(ctx, t, pool, svc, m, uGood), m.rows("b"))
	assertIDs(t, "no group: only the valid global rule", searchAs(ctx, t, pool, svc, m, uNone), m.rows("a", "b"))
	// Group rules are a union: the broken rule grants nothing, the good
	// group's rule still grants its rows.
	assertIDs(t, "member of both groups", searchAs(ctx, t, pool, svc, m, uBoth), m.rows("b"))
	assertIDs(t, "bad group on the model with the bad rule", searchAs(ctx, t, pool, svc, m, uBad), nil)
	assertIDs(t, "superuser", searchAs(ctx, t, pool, svc, m, 0), m.rows("a", "b", "c"))

	// Other model: the bad group's valid rule there is untouched.
	assertIDs(t, "bad group on another model", searchAs(ctx, t, pool, svc, m2, uBad), m2.rows("a"))
	assertIDs(t, "good group on another model", searchAs(ctx, t, pool, svc, m2, uGood), m2.rows("a", "b"))
	assertIDs(t, "superuser on another model", searchAs(ctx, t, pool, svc, m2, 0), m2.rows("a", "b"))
}

// TestFailedReloadKeepsEnforcingRules: Reload runs after every ACL or rule
// edit. A reload that fails (a transient DB error; here a cancelled context)
// must leave the previous rules, access rights and field access in force,
// not an empty set that enforces nothing. A first load that fails, with no
// previous set to keep, must deny.
func TestFailedReloadKeepsEnforcingRules(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	f := newRRModel(ctx, t, pool, "a", "a", "b")
	g, _ := newRRGroup(ctx, t, pool, "reload restricted")
	h, _ := newRRGroup(ctx, t, pool, "reload field owners")
	insertRule(ctx, t, pool, f, `[["owner", "=", "b"]]`, false, g)
	if _, err := pool.Exec(ctx,
		`INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active)
		 VALUES ($1, $2, $3, TRUE, FALSE, FALSE, FALSE, TRUE)`,
		"T5 reload acl "+failClosedSuffix(), f.modelID, g); err != nil {
		t.Fatalf("insert ir_model_access: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO ir_model_fields_access (model_id, field_name, group_id, perm_read, perm_write, perm_create, active)
		 VALUES ($1, 'owner', $2, TRUE, TRUE, TRUE, TRUE)`, f.modelID, h); err != nil {
		t.Fatalf("insert ir_model_fields_access: %v", err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM ir_model_access WHERE model_id = $1`, f.modelID)
		_, _ = pool.Exec(bg, `DELETE FROM ir_model_fields_access WHERE model_id = $1`, f.modelID)
	})
	u := newRRUser(ctx, t, pool, g)

	cancelled, cancel := context.WithCancel(ctx)
	cancel()

	assertEnforced := func(t *testing.T, svc *security.Service, when string) {
		t.Helper()
		assertIDs(t, when+": restricted user's rows", searchAs(ctx, t, pool, svc, f, u), f.rows("b"))
		if ok, err := svc.CheckAccess(ctx, f.model, security.PermRead, u); err != nil || !ok {
			t.Errorf("%s: read access granted by the ACL = %v, %v; want true, nil", when, ok, err)
		}
		if ok, _ := svc.CheckAccess(ctx, f.model, security.PermWrite, u); ok {
			t.Errorf("%s: write access not granted by any ACL was allowed", when)
		}
		if ok, _ := svc.CheckFieldAccess(ctx, f.model, "owner", security.PermRead, u); ok {
			t.Errorf("%s: a field restricted to another group was readable", when)
		}
	}

	t.Run("failed reload keeps the previous set", func(t *testing.T) {
		svc := security.NewService(pool)
		for _, load := range []func(context.Context) error{svc.LoadAccessRights, svc.LoadFieldAccessRights, svc.LoadRecordRules} {
			if err := load(ctx); err != nil {
				t.Fatalf("initial load: %v", err)
			}
		}
		assertEnforced(t, svc, "before the failed reload")
		if err := svc.Reload(cancelled); err == nil {
			t.Fatal("Reload with a cancelled context returned nil; the test needs it to fail")
		}
		assertEnforced(t, svc, "after the failed reload")
		// A later successful reload still takes effect.
		if err := svc.Reload(ctx); err != nil {
			t.Fatalf("Reload: %v", err)
		}
		assertEnforced(t, svc, "after a good reload")
	})

	t.Run("failed first load denies", func(t *testing.T) {
		svc := security.NewService(pool)
		if err := svc.LoadRecordRules(cancelled); err == nil {
			t.Fatal("LoadRecordRules with a cancelled context returned nil")
		}
		sctx := security.WithUserID(security.WithSecurityService(ctx, svc), u)
		ids, err := operations.Search(sctx, pool, f.model, f.table, nil, 0, 0, "id")
		if err == nil && len(ids) > 0 {
			t.Errorf("with no record rules ever loaded, a non-superuser saw rows %v; want a refusal", ids)
		}
		if !svc.HasApplicableRecordRules(ctx, f.model, u) {
			t.Error("HasApplicableRecordRules = false with no rules loaded; a by-id read would skip the check")
		}

		if err := svc.LoadAccessRights(cancelled); err == nil {
			t.Fatal("LoadAccessRights with a cancelled context returned nil")
		}
		if ok, _ := svc.CheckAccess(ctx, f.model, security.PermRead, u); ok {
			t.Error("with no access rights ever loaded, read access was granted")
		}

		if err := svc.LoadFieldAccessRights(cancelled); err == nil {
			t.Fatal("LoadFieldAccessRights with a cancelled context returned nil")
		}
		if ok, _ := svc.CheckFieldAccess(ctx, "res.partner", "name", security.PermRead, u); ok {
			t.Error("with no field access ever loaded, an unrestricted field was readable")
		}
		if fields, _ := svc.GetAccessibleFields(ctx, "res.partner", security.PermRead, u, []string{"name"}); len(fields) > 0 {
			t.Errorf("with no field access ever loaded, GetAccessibleFields = %v", fields)
		}

		// Superuser still works: it never consults the rule set.
		if got := searchAs(ctx, t, pool, svc, f, 0); fmt.Sprint(got) != fmt.Sprint(f.rows("a", "b")) {
			t.Errorf("superuser rows = %v", got)
		}
	})
}

var (
	seedInsertRule  = regexp.MustCompile(`(?is)INSERT\s+INTO\s+ir_rule\s*\(.*?;`)
	seedDomainLit   = regexp.MustCompile(`'(\[[^']*)'`)
	seedUpdateRule  = regexp.MustCompile(`(?is)UPDATE\s+ir_rule\s+SET\s.*?;`)
	seedReplaceRule = regexp.MustCompile(`(?is)domain_force\s*=\s*replace\(\s*domain_force\s*,\s*'([^']*)'\s*,\s*'([^']*)'\s*\)`)
)

// TestAllSeededRecordRulesParse: every record rule godo ships must pass the
// strict ParseRuleDomain, or LoadRecordRules would deny the model it was
// written to scope.
//
// The rules are read from the migrations rather than from the test database:
// testutil recreates ir_rule empty and does not apply module migrations, so
// the test database holds no seeded rule and a check against it would pass
// vacuously. Each INSERT INTO ir_rule contributes its domain literal; an
// UPDATE ir_rule ... replace(domain_force, a, b) is applied to the rules
// collected so far, as the migration would; any other UPDATE of ir_rule, or an
// ir.rule record in a data file, fails the test until it is handled here.
func TestAllSeededRecordRulesParse(t *testing.T) {
	_, self, _, _ := runtime.Caller(0)
	backend := filepath.Join(filepath.Dir(self), "..", "..")

	var files []string
	core, _ := filepath.Glob(filepath.Join(backend, "migrations", "*.up.sql"))
	sort.Strings(core)
	files = append(files, core...)
	mods, _ := filepath.Glob(filepath.Join(backend, "modules", "*", "migrations", "*.up.sql"))
	sort.Strings(mods)
	files = append(files, mods...)
	if len(core) == 0 || len(mods) == 0 {
		t.Fatalf("found %d core and %d module migrations; the path is wrong", len(core), len(mods))
	}

	type seeded struct{ origin, domain string }
	var rules []seeded
	inserts := 0
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		// Drop SQL line comments: they quote domains in prose.
		var lines []string
		for _, line := range strings.Split(string(raw), "\n") {
			if i := strings.Index(line, "--"); i >= 0 {
				line = line[:i]
			}
			lines = append(lines, line)
		}
		sqlText := strings.Join(lines, "\n")
		rel, _ := filepath.Rel(backend, file)

		for _, stmt := range seedInsertRule.FindAllString(sqlText, -1) {
			inserts++
			lits := seedDomainLit.FindAllStringSubmatch(stmt, -1)
			if len(lits) != 1 {
				t.Errorf("%s: INSERT INTO ir_rule with %d domain literals; extend this test:\n%s", rel, len(lits), stmt)
				continue
			}
			rules = append(rules, seeded{rel, lits[0][1]})
		}
		for _, stmt := range seedUpdateRule.FindAllString(sqlText, -1) {
			if !strings.Contains(stmt, "domain_force") {
				continue
			}
			m := seedReplaceRule.FindStringSubmatch(stmt)
			if m == nil {
				t.Errorf("%s: UPDATE of ir_rule.domain_force this test cannot replay; extend it:\n%s", rel, stmt)
				continue
			}
			for i := range rules {
				if strings.Contains(rules[i].domain, m[1]) {
					rules[i].domain = strings.ReplaceAll(rules[i].domain, m[1], m[2])
					rules[i].origin += " + " + rel
				}
			}
		}
	}

	data, _ := filepath.Glob(filepath.Join(backend, "modules", "*", "data", "*"))
	for _, file := range data {
		raw, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		if strings.Contains(string(raw), `model="ir.rule"`) || strings.Contains(string(raw), `"ir.rule"`) {
			t.Errorf("%s seeds ir.rule records; extend this test to check them", file)
		}
	}

	// crm 2, project 4, sales 2 at the time of writing: a drop to zero means
	// the scan broke, not that the rules are fine.
	if len(rules) < 8 || len(rules) != inserts {
		t.Fatalf("collected %d seeded rule domains from %d INSERT INTO ir_rule statements; want them equal and at least 8", len(rules), inserts)
	}
	for _, r := range rules {
		if _, err := security.ParseRuleDomain(r.domain); err != nil {
			t.Errorf("%s: seeded rule domain %s does not parse: %v", r.origin, r.domain, err)
		}
	}
	t.Logf("%d seeded record rule domains parse", len(rules))
}
