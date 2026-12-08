package security_test

// Field-access default policy (security-and-base G6).
//
// Owner decision 2026-12-08 (T1): ALLOW UNLESS RESTRICTED. A field with no
// ir.model.fields.access row is readable whenever the model ACL allows the
// model; rows restrict. The default is security.field_access_default_allow /
// FIELD_ACCESS_DEFAULT_ALLOW, true unless configured otherwise, in every mode.
// It used to be overwritten by the development flag in NewService and Reload,
// so a production deployment denied every field but id to every
// non-superuser, and the documented override was ignored.
//
// These tests drive real config.Load() runs and real ORM reads against a
// throwaway table, so they measure what a user gets back.
//
// The fixture helpers newRRGroup, newRRUser and failClosedSuffix live in
// record_rules_failclosed_test.go (same package).

import (
	"context"
	"fmt"
	"testing"

	"github.com/buya-v/godo/internal/config"
	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
	"github.com/buya-v/godo/internal/testutil"
)

// fieldAccessEnv describes one configuration: whether development mode is
// on, and the FIELD_ACCESS_DEFAULT_ALLOW value ("" = not configured).
type fieldAccessEnv struct {
	development  bool
	defaultAllow string
}

// loadFieldAccessConfig loads the global config under env. The cleanup
// registered first runs last, after t.Setenv has restored the environment, and
// reloads the ambient config so later tests do not inherit this one.
func loadFieldAccessConfig(t *testing.T, env fieldAccessEnv) *config.Config {
	t.Helper()
	t.Cleanup(func() { _, _ = config.Load() })
	if env.development {
		t.Setenv("DEVELOPMENT", "true")
		t.Setenv("GO_ENV", "development")
	} else {
		t.Setenv("DEVELOPMENT", "false")
		t.Setenv("GO_ENV", "production")
		t.Setenv("GODO_DEV", "")
		t.Setenv("GODO_TEST", "")
	}
	t.Setenv("FIELD_ACCESS_DEFAULT_ALLOW", env.defaultAllow)
	t.Setenv("ODOO_SECURITY.FIELD_ACCESS_DEFAULT_ALLOW", "")
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if cfg.Security.Development != env.development {
		t.Fatalf("config.Load: Development = %v, want %v", cfg.Security.Development, env.development)
	}
	return cfg
}

// faFixture is a throwaway model with two plain columns, an ACL granting read
// to one group, and the ir_model row field-access rows hang off.
type faFixture struct {
	model   string
	table   string
	modelID int64
	rowID   int64
	reader  int64 // group the ACL grants read to
}

func newFAModel(ctx context.Context, t *testing.T, pool *db.Pool) *faFixture {
	t.Helper()
	sfx := failClosedSuffix()
	f := &faFixture{model: "test.t6fa.m" + sfx, table: "test_t6fa_" + sfx}
	if _, err := pool.Exec(ctx, fmt.Sprintf("CREATE TABLE %s (id SERIAL PRIMARY KEY, name TEXT, secret TEXT)", f.table)); err != nil {
		t.Fatalf("create table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", f.table))
	})
	if err := pool.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s (name, secret) VALUES ('visible', 'hidden') RETURNING id", f.table)).Scan(&f.rowID); err != nil {
		t.Fatalf("insert row: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO ir_model (model, name, state) VALUES ($1, $2, 'manual') RETURNING id`,
		f.model, "T6 field access "+sfx).Scan(&f.modelID); err != nil {
		t.Fatalf("insert ir_model: %v", err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM ir_model_fields_access WHERE model_id = $1`, f.modelID)
		_, _ = pool.Exec(bg, `DELETE FROM ir_model_access WHERE model_id = $1`, f.modelID)
		_, _ = pool.Exec(bg, `DELETE FROM ir_model WHERE id = $1`, f.modelID)
	})
	f.reader, _ = newRRGroup(ctx, t, pool, "t6 readers")
	if _, err := pool.Exec(ctx,
		`INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active)
		 VALUES ($1, $2, $3, TRUE, FALSE, FALSE, FALSE, TRUE)`,
		"T6 acl "+sfx, f.modelID, f.reader); err != nil {
		t.Fatalf("insert ir_model_access: %v", err)
	}
	return f
}

// restrictField adds an ir.model.fields.access row on field. groupID 0 makes
// it a global row.
func (f *faFixture) restrictField(ctx context.Context, t *testing.T, pool *db.Pool, field string, groupID int64, read bool) {
	t.Helper()
	var gid interface{}
	if groupID != 0 {
		gid = groupID
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO ir_model_fields_access (model_id, field_name, group_id, perm_read, perm_write, perm_create, active)
		 VALUES ($1, $2, $3, $4, FALSE, FALSE, TRUE)`, f.modelID, field, gid, read); err != nil {
		t.Fatalf("insert ir_model_fields_access: %v", err)
	}
}

// readAs reads name and secret of the fixture row as userID through the ORM
// and returns the fields that came back (id excluded).
func (f *faFixture) readAs(ctx context.Context, t *testing.T, pool *db.Pool, svc *security.Service, userID int64) map[string]interface{} {
	t.Helper()
	sctx := security.WithUserID(security.WithSecurityService(ctx, svc), userID)
	recs, err := operations.Read(sctx, pool, registry.GetRegistry(), f.model, f.table, []int64{f.rowID}, []string{"name", "secret"})
	if err != nil {
		t.Fatalf("read %s as user %d: %v", f.model, userID, err)
	}
	if len(recs) != 1 {
		t.Fatalf("read %s as user %d: got %d records, want 1", f.model, userID, len(recs))
	}
	out := map[string]interface{}{}
	for k, v := range recs[0] {
		if k != "id" {
			out[k] = v
		}
	}
	return out
}

func assertFields(t *testing.T, who string, got map[string]interface{}, want map[string]interface{}) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("%s: read returned %v, want %v", who, got, want)
	}
}

// newLoadedService builds a service and loads its sets, either one by one
// (the server's startup path) or through Reload (the path after any ACL edit).
func newLoadedService(ctx context.Context, t *testing.T, pool *db.Pool, viaReload bool) *security.Service {
	t.Helper()
	svc := security.NewService(pool)
	if viaReload {
		if err := svc.Reload(ctx); err != nil {
			t.Fatalf("Reload: %v", err)
		}
		return svc
	}
	for _, load := range []func(context.Context) error{svc.LoadAccessRights, svc.LoadFieldAccessRights, svc.LoadRecordRules} {
		if err := load(ctx); err != nil {
			t.Fatalf("load: %v", err)
		}
	}
	return svc
}

var loadPaths = []struct {
	name      string
	viaReload bool
}{{"loaded at startup", false}, {"after Reload", true}}

// TestFieldAccessDefaultHonoursConfiguration: the configured default, and
// only it, decides a field without rows -- in NewService, after the startup
// loads and after Reload. Development mode no longer changes it.
func TestFieldAccessDefaultHonoursConfiguration(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	cases := []struct {
		name string
		env  fieldAccessEnv
		want bool
	}{
		{"production, not configured: owner default allows", fieldAccessEnv{false, ""}, true},
		{"production, configured true", fieldAccessEnv{false, "true"}, true},
		{"production, configured false", fieldAccessEnv{false, "false"}, false},
		{"development, configured false", fieldAccessEnv{true, "false"}, false},
		{"development, configured true", fieldAccessEnv{true, "true"}, true},
		{"development, not configured", fieldAccessEnv{true, ""}, true},
		// An unparseable value cannot be trusted to mean "allow": deny.
		{"production, unparseable value fails closed", fieldAccessEnv{false, "maybe"}, false},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			cfg := loadFieldAccessConfig(t, tc.env)
			if cfg.Security.FieldAccessDefaultAllow != tc.want {
				t.Errorf("config FieldAccessDefaultAllow = %v, want %v", cfg.Security.FieldAccessDefaultAllow, tc.want)
			}
			f := newFAModel(ctx, t, pool)
			u := newRRUser(ctx, t, pool, f.reader)

			fresh := security.NewService(pool)
			if got, err := fresh.CheckFieldAccess(ctx, f.model, "name", security.PermRead, u); err != nil || got != tc.want {
				t.Errorf("NewService: CheckFieldAccess = %v, %v; want %v, nil", got, err, tc.want)
			}
			for _, p := range loadPaths {
				svc := newLoadedService(ctx, t, pool, p.viaReload)
				if got, err := svc.CheckFieldAccess(ctx, f.model, "name", security.PermRead, u); err != nil || got != tc.want {
					t.Errorf("%s: CheckFieldAccess = %v, %v; want %v, nil", p.name, got, err, tc.want)
				}
				acc, err := svc.GetAccessibleFields(ctx, f.model, security.PermRead, u, []string{"name", "secret"})
				if err != nil {
					t.Fatalf("%s: GetAccessibleFields: %v", p.name, err)
				}
				if (len(acc) == 2) != tc.want {
					t.Errorf("%s: GetAccessibleFields = %v, want all fields: %v", p.name, acc, tc.want)
				}
			}
		})
	}
}

// TestFieldAccessDefaultSurvivesReload: Reload (which runs after every ACL
// edit) and a later LoadFieldAccessRights keep the configured default rather
// than flipping it to the development flag.
func TestFieldAccessDefaultSurvivesReload(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	cases := []struct {
		name string
		env  fieldAccessEnv
		want bool
	}{
		{"production, configured allow", fieldAccessEnv{false, "true"}, true},
		{"production, owner default", fieldAccessEnv{false, ""}, true},
		{"development, configured deny", fieldAccessEnv{true, "false"}, false},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			loadFieldAccessConfig(t, tc.env)
			f := newFAModel(ctx, t, pool)
			u := newRRUser(ctx, t, pool, f.reader)

			svc := newLoadedService(ctx, t, pool, false)
			check := func(when string) {
				t.Helper()
				if got, err := svc.CheckFieldAccess(ctx, f.model, "name", security.PermRead, u); err != nil || got != tc.want {
					t.Errorf("%s: CheckFieldAccess = %v, %v; want %v, nil", when, got, err, tc.want)
				}
			}
			check("before Reload")
			for i := 1; i <= 2; i++ {
				if err := svc.Reload(ctx); err != nil {
					t.Fatalf("Reload %d: %v", i, err)
				}
				check(fmt.Sprintf("after Reload %d", i))
			}
			if err := svc.LoadFieldAccessRights(ctx); err != nil {
				t.Fatalf("LoadFieldAccessRights: %v", err)
			}
			check("after Reload then LoadFieldAccessRights")
		})
	}
}

// TestNonSuperuserReadsUnrestrictedFieldsInProductionMode: with production
// configuration, the owner's default and no field-access rows, a user whose
// group the model ACL grants read gets every field back, not just id.
func TestNonSuperuserReadsUnrestrictedFieldsInProductionMode(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	loadFieldAccessConfig(t, fieldAccessEnv{development: false})

	f := newFAModel(ctx, t, pool)
	u := newRRUser(ctx, t, pool, f.reader)
	outsider := newRRUser(ctx, t, pool)

	for _, p := range loadPaths {
		p := p
		t.Run(p.name, func(t *testing.T) {
			svc := newLoadedService(ctx, t, pool, p.viaReload)
			if ok, err := svc.CheckAccess(ctx, f.model, security.PermRead, u); err != nil || !ok {
				t.Fatalf("model ACL read for the reader group = %v, %v; want true, nil", ok, err)
			}
			// The ACL still gates the model: field default does not open it.
			if ok, _ := svc.CheckAccess(ctx, f.model, security.PermRead, outsider); ok {
				t.Errorf("user outside the ACL's group was granted model read")
			}
			assertFields(t, "ACL reader", f.readAs(ctx, t, pool, svc, u),
				map[string]interface{}{"name": "visible", "secret": "hidden"})
		})
	}
}

// TestFieldAccessRowStillRestrictsInProductionMode: under the allow default,
// an ir.model.fields.access row still decides its field -- a group row hides
// the field from users outside the group, and a global row with perm_read off
// hides it from everyone but the superuser.
func TestFieldAccessRowStillRestrictsInProductionMode(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	loadFieldAccessConfig(t, fieldAccessEnv{development: false})

	t.Run("group row", func(t *testing.T) {
		f := newFAModel(ctx, t, pool)
		owners, _ := newRRGroup(ctx, t, pool, "t6 secret owners")
		f.restrictField(ctx, t, pool, "secret", owners, true)
		plain := newRRUser(ctx, t, pool, f.reader)
		owner := newRRUser(ctx, t, pool, f.reader, owners)

		for _, p := range loadPaths {
			svc := newLoadedService(ctx, t, pool, p.viaReload)
			assertFields(t, p.name+": reader outside the row's group", f.readAs(ctx, t, pool, svc, plain),
				map[string]interface{}{"name": "visible"})
			assertFields(t, p.name+": member of the row's group", f.readAs(ctx, t, pool, svc, owner),
				map[string]interface{}{"name": "visible", "secret": "hidden"})
			if ok, _ := svc.CheckFieldAccess(ctx, f.model, "secret", security.PermRead, plain); ok {
				t.Errorf("%s: CheckFieldAccess allowed a field restricted to another group", p.name)
			}
		}
	})

	t.Run("global row denying read", func(t *testing.T) {
		f := newFAModel(ctx, t, pool)
		f.restrictField(ctx, t, pool, "secret", 0, false)
		u := newRRUser(ctx, t, pool, f.reader)

		for _, p := range loadPaths {
			svc := newLoadedService(ctx, t, pool, p.viaReload)
			assertFields(t, p.name+": reader under a global deny row", f.readAs(ctx, t, pool, svc, u),
				map[string]interface{}{"name": "visible"})
			su := security.WithSuperuser(security.WithSecurityService(ctx, svc), true)
			recs, err := operations.Read(su, pool, registry.GetRegistry(), f.model, f.table, []int64{f.rowID}, []string{"secret"})
			if err != nil || len(recs) != 1 || recs[0]["secret"] != "hidden" {
				t.Errorf("%s: superuser read = %v, %v; want the secret", p.name, recs, err)
			}
		}
	})
}
