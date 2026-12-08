package models

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	_ "github.com/buya-v/godo/modules/base/models" // registers res.users (with active) like the server does
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"github.com/buya-v/godo/internal/auth"
	"github.com/buya-v/godo/internal/config"
	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/testutil"
)

// TestBootstrapDefaultUserAlreadyExists checks that bootstrap does not create
// a second admin and, in development mode, leaves the existing one as it is.
// (Outside development mode an existing admin is changed only when its
// password is still 'admin': see the dev-seeded admin tests, which use their
// own login so the shared admin's credential is never rotated.)
func TestBootstrapDefaultUserAlreadyExists(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	var before, after struct {
		password string
		active   bool
	}
	if err := pool.QueryRow(ctx, "SELECT COALESCE(password, ''), active FROM res_users WHERE login = 'admin'").Scan(&before.password, &before.active); err != nil {
		t.Fatalf("Failed to read admin user: %v", err)
	}

	if err := BootstrapDefaultUser(ctx, pool, true); err != nil {
		t.Errorf("BootstrapDefaultUser should succeed when admin exists: %v", err)
	}

	var count int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE login = 'admin'").Scan(&count); err != nil {
		t.Fatalf("Failed to count admin users: %v", err)
	}
	if count != 1 {
		t.Errorf("Expected exactly 1 admin user, got %d", count)
	}

	if err := pool.QueryRow(ctx, "SELECT COALESCE(password, ''), active FROM res_users WHERE login = 'admin'").Scan(&after.password, &after.active); err != nil {
		t.Fatalf("Failed to read admin user: %v", err)
	}
	if after != before {
		t.Errorf("existing admin was modified by bootstrap (active %v -> %v, password changed: %v)", before.active, after.active, before.password != after.password)
	}
}

// TestDebugSecurityState tests debug security output
func TestDebugSecurityState(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// DebugSecurityState should run without error (outputs to stdout)
	err := DebugSecurityState(ctx, pool)
	if err != nil {
		t.Errorf("DebugSecurityState failed: %v", err)
	}
}

// TestDebugSecurityStateWithTestUser tests when test user exists
func TestDebugSecurityStateWithTestUser(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create a test user
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (login) DO NOTHING
	`, "Test User", "test", "test@test.com", true)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// DebugSecurityState should run without error
	err = DebugSecurityState(ctx, pool)
	if err != nil {
		t.Errorf("DebugSecurityState failed: %v", err)
	}
}

// --- helpers for the bootstrap-admin threat tests ---

// uniqueAdminLogin returns a login no other row uses, so a test can exercise
// the "no admin exists yet" path against the shared database without touching
// the real admin.
func uniqueAdminLogin(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf("t3_bootstrap_admin_%d", time.Now().UnixNano())
}

// removeUserOnCleanup deletes the row created for login when the test ends.
func removeUserOnCleanup(t *testing.T, pool *db.Pool, login string) {
	t.Helper()
	t.Cleanup(func() {
		ctx := context.Background()
		if _, err := pool.Exec(ctx, `DELETE FROM res_users WHERE login = $1`, login); err != nil {
			t.Logf("cleanup: failed to delete %s: %v", login, err)
		}
	})
}

// unsetAdminPasswordEnv makes GODO_ADMIN_PASSWORD unset for the test and
// restores it afterwards.
func unsetAdminPasswordEnv(t *testing.T) {
	t.Helper()
	t.Setenv(AdminPasswordEnv, "")
	if err := os.Unsetenv(AdminPasswordEnv); err != nil {
		t.Fatalf("unset %s: %v", AdminPasswordEnv, err)
	}
}

// captureLog routes the global zerolog logger into a buffer for the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	orig := log.Logger
	log.Logger = zerolog.New(&buf)
	t.Cleanup(func() { log.Logger = orig })
	return &buf
}

// logEntries decodes the JSON lines written to buf.
func logEntries(t *testing.T, buf *bytes.Buffer) []map[string]interface{} {
	t.Helper()
	var entries []map[string]interface{}
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		var entry map[string]interface{}
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("log line is not JSON: %q: %v", line, err)
		}
		entries = append(entries, entry)
	}
	return entries
}

func storedPassword(t *testing.T, pool *db.Pool, login string) string {
	t.Helper()
	var password string
	if err := pool.QueryRow(context.Background(), `SELECT COALESCE(password, '') FROM res_users WHERE login = $1`, login).Scan(&password); err != nil {
		t.Fatalf("bootstrap admin %s not found: %v", login, err)
	}
	return password
}

func verifies(t *testing.T, plain, stored string) bool {
	t.Helper()
	if !strings.HasPrefix(stored, "$argon2id$") {
		return false
	}
	ok, err := auth.VerifyPassword(plain, stored)
	if err != nil {
		t.Fatalf("VerifyPassword: %v", err)
	}
	return ok
}

// generatedPasswordFromLog returns the password of the single warn-level
// "change it" entry; it fails unless there is exactly one such entry.
func generatedPasswordFromLog(t *testing.T, buf *bytes.Buffer) string {
	t.Helper()
	var found []string
	for _, entry := range logEntries(t, buf) {
		if pw, ok := entry["password"].(string); ok {
			if entry["level"] != "warn" {
				t.Errorf("generated password logged at level %v, want warn", entry["level"])
			}
			msg, _ := entry["message"].(string)
			if !strings.Contains(strings.ToLower(msg), "change it") {
				t.Errorf("generated-password log message lacks a 'change it' instruction: %q", msg)
			}
			found = append(found, pw)
		}
	}
	if len(found) != 1 {
		t.Fatalf("expected the generated password to be logged exactly once, got %d entries; log:\n%s", len(found), buf.String())
	}
	return found[0]
}

// TestBootstrapAdminPasswordIsNotDefaultOutsideDevelopment: a production first
// run must not create admin/admin. Its initial password is GODO_ADMIN_PASSWORD
// when set (never echoed to the log), otherwise a random password of 20+
// characters logged once at warn level.
func TestBootstrapAdminPasswordIsNotDefaultOutsideDevelopment(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	t.Run("generated when env unset", func(t *testing.T) {
		unsetAdminPasswordEnv(t)
		buf := captureLog(t)
		login := uniqueAdminLogin(t)
		removeUserOnCleanup(t, pool, login)

		if err := bootstrapAdmin(ctx, pool, login, false); err != nil {
			t.Fatalf("bootstrapAdmin: %v", err)
		}
		stored := storedPassword(t, pool, login)
		if stored == "admin" || verifies(t, "admin", stored) {
			t.Fatalf("production bootstrap admin has the default password 'admin'")
		}
		generated := generatedPasswordFromLog(t, buf)
		if len(generated) < 20 {
			t.Errorf("generated password is %d characters, want at least 20", len(generated))
		}
		if !verifies(t, generated, stored) {
			t.Errorf("the logged generated password does not match the stored credential")
		}
	})

	t.Run("generated passwords differ between runs", func(t *testing.T) {
		unsetAdminPasswordEnv(t)
		var passwords []string
		for i := 0; i < 2; i++ {
			buf := captureLog(t)
			login := uniqueAdminLogin(t)
			removeUserOnCleanup(t, pool, login)
			if err := bootstrapAdmin(ctx, pool, login, false); err != nil {
				t.Fatalf("bootstrapAdmin: %v", err)
			}
			passwords = append(passwords, generatedPasswordFromLog(t, buf))
		}
		if passwords[0] == passwords[1] {
			t.Errorf("two first runs generated the same password")
		}
	})

	t.Run("taken from env and never logged", func(t *testing.T) {
		const envPassword = "operator-supplied-initial-pw-7Q"
		t.Setenv(AdminPasswordEnv, envPassword)
		buf := captureLog(t)
		login := uniqueAdminLogin(t)
		removeUserOnCleanup(t, pool, login)

		if err := bootstrapAdmin(ctx, pool, login, false); err != nil {
			t.Fatalf("bootstrapAdmin: %v", err)
		}
		stored := storedPassword(t, pool, login)
		if verifies(t, "admin", stored) {
			t.Fatalf("production bootstrap admin has the default password 'admin'")
		}
		if !verifies(t, envPassword, stored) {
			t.Errorf("stored credential does not match %s", AdminPasswordEnv)
		}
		if strings.Contains(buf.String(), envPassword) {
			t.Errorf("the password from %s was written to the log", AdminPasswordEnv)
		}
	})

	t.Run("env value 'admin' is refused", func(t *testing.T) {
		t.Setenv(AdminPasswordEnv, "admin")
		captureLog(t)
		login := uniqueAdminLogin(t)
		removeUserOnCleanup(t, pool, login)

		if err := bootstrapAdmin(ctx, pool, login, false); err == nil {
			t.Errorf("expected an error for %s=admin", AdminPasswordEnv)
		}
		var count int
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM res_users WHERE login = $1`, login).Scan(&count); err != nil {
			t.Fatalf("count: %v", err)
		}
		if count != 0 {
			t.Errorf("an admin was created with a refused password")
		}
	})

	t.Run("development keeps admin/admin", func(t *testing.T) {
		t.Setenv(AdminPasswordEnv, "operator-supplied-initial-pw-7Q")
		captureLog(t)
		login := uniqueAdminLogin(t)
		removeUserOnCleanup(t, pool, login)

		if err := bootstrapAdmin(ctx, pool, login, true); err != nil {
			t.Fatalf("bootstrapAdmin: %v", err)
		}
		if !verifies(t, "admin", storedPassword(t, pool, login)) {
			t.Errorf("development bootstrap admin should keep the password 'admin'")
		}
	})
}

// TestBootstrapAdminPasswordIsHashed: the seeded admin's stored password is an
// argon2id hash the auth package verifies, never the plaintext.
func TestBootstrapAdminPasswordIsHashed(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	cases := []struct {
		name        string
		development bool
		envPassword string
	}{
		{name: "production with env password", development: false, envPassword: "operator-supplied-initial-pw-7Q"},
		{name: "production with generated password", development: false},
		{name: "development", development: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.envPassword == "" {
				unsetAdminPasswordEnv(t)
			} else {
				t.Setenv(AdminPasswordEnv, tc.envPassword)
			}
			buf := captureLog(t)
			login := uniqueAdminLogin(t)
			removeUserOnCleanup(t, pool, login)

			if err := bootstrapAdmin(ctx, pool, login, tc.development); err != nil {
				t.Fatalf("bootstrapAdmin: %v", err)
			}
			stored := storedPassword(t, pool, login)
			if !strings.HasPrefix(stored, "$argon2id$") {
				t.Fatalf("stored admin password is not an argon2id hash")
			}

			var plain string
			switch {
			case tc.development:
				plain = "admin"
			case tc.envPassword != "":
				plain = tc.envPassword
			default:
				plain = generatedPasswordFromLog(t, buf)
			}
			if stored == plain {
				t.Fatalf("stored admin password is plaintext")
			}
			if !verifies(t, plain, stored) {
				t.Errorf("auth.VerifyPassword does not accept the initial password against the stored hash")
			}
		})
	}
}

// TestProductionAdminCanLogIn: removing development mode must not lock every
// user out. A bootstrap admin created outside development mode logs in
// through auth.Authenticate, which outside development mode refuses
// plaintext (the control below proves the mode).
func TestProductionAdminCanLogIn(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	if c := config.GetOrNil(); c != nil && c.Security.Development {
		t.Fatalf("this test must run outside development mode, where plaintext passwords are refused")
	}

	// Control: a plaintext-stored credential is refused in this mode.
	plainLogin := uniqueAdminLogin(t)
	removeUserOnCleanup(t, pool, plainLogin)
	if _, err := pool.Exec(ctx, `INSERT INTO res_users (name, login, password, active) VALUES ('Plain', $1, 'plain-text-pw', true)`, plainLogin); err != nil {
		t.Fatalf("insert control user: %v", err)
	}
	if _, err := auth.Authenticate(ctx, pool, plainLogin, "plain-text-pw"); err == nil {
		t.Fatalf("plaintext password accepted: the test is not running in production mode")
	}

	t.Run("env password", func(t *testing.T) {
		const envPassword = "operator-supplied-initial-pw-7Q"
		t.Setenv(AdminPasswordEnv, envPassword)
		captureLog(t)
		login := uniqueAdminLogin(t)
		removeUserOnCleanup(t, pool, login)

		if err := bootstrapAdmin(ctx, pool, login, false); err != nil {
			t.Fatalf("bootstrapAdmin: %v", err)
		}
		resp, err := auth.Authenticate(ctx, pool, login, envPassword)
		if err != nil {
			t.Fatalf("production bootstrap admin cannot log in: %v", err)
		}
		if resp.Token == "" {
			t.Errorf("login returned no token")
		}
		if _, err := auth.Authenticate(ctx, pool, login, "admin"); err == nil {
			t.Errorf("production bootstrap admin logs in with 'admin'")
		}
	})

	t.Run("generated password", func(t *testing.T) {
		unsetAdminPasswordEnv(t)
		buf := captureLog(t)
		login := uniqueAdminLogin(t)
		removeUserOnCleanup(t, pool, login)

		if err := bootstrapAdmin(ctx, pool, login, false); err != nil {
			t.Fatalf("bootstrapAdmin: %v", err)
		}
		generated := generatedPasswordFromLog(t, buf)
		if _, err := auth.Authenticate(ctx, pool, login, generated); err != nil {
			t.Fatalf("production bootstrap admin cannot log in with the logged password: %v", err)
		}
	})
}

// TestTestUserNotProvisionedOutsideDevelopment: outside development mode the
// test/test user is never created, reset or reactivated; in development mode
// it still is (the dev stack and browser specs log in as test/test).
func TestTestUserNotProvisionedOutsideDevelopment(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Make sure a test user exists, and restore its state afterwards.
	if err := CreateTestUser(ctx, pool); err != nil {
		t.Fatalf("CreateTestUser: %v", err)
	}
	var testID int64
	var origPassword string
	var origActive bool
	if err := pool.QueryRow(ctx, `SELECT id, COALESCE(password, ''), active FROM res_users WHERE login = 'test'`).Scan(&testID, &origPassword, &origActive); err != nil {
		t.Fatalf("read test user: %v", err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `UPDATE res_users SET password = $1, active = $2 WHERE id = $3`, origPassword, origActive, testID); err != nil {
			t.Logf("cleanup: restore test user: %v", err)
		}
	})

	t.Run("existing test user is not reset or reactivated", func(t *testing.T) {
		const marker = "$argon2id$t3-marker-not-a-real-hash"
		if _, err := pool.Exec(ctx, `UPDATE res_users SET password = $1, active = false WHERE id = $2`, marker, testID); err != nil {
			t.Fatalf("prepare: %v", err)
		}
		ran, err := SetupDevelopmentSecurity(ctx, pool, false)
		if err != nil {
			t.Fatalf("SetupDevelopmentSecurity: %v", err)
		}
		if ran {
			t.Errorf("SetupDevelopmentSecurity reported it ran outside development mode")
		}
		var password string
		var active bool
		if err := pool.QueryRow(ctx, `SELECT COALESCE(password, ''), active FROM res_users WHERE id = $1`, testID).Scan(&password, &active); err != nil {
			t.Fatalf("read test user: %v", err)
		}
		if active {
			t.Errorf("test user was reactivated outside development mode")
		}
		if password != marker {
			t.Errorf("test user's password was reset outside development mode")
		}
	})

	t.Run("missing test user is not created", func(t *testing.T) {
		saved := fmt.Sprintf("t3_saved_test_%d", time.Now().UnixNano())
		if _, err := pool.Exec(ctx, `UPDATE res_users SET login = $1 WHERE id = $2`, saved, testID); err != nil {
			t.Fatalf("prepare: %v", err)
		}
		t.Cleanup(func() {
			c := context.Background()
			// Drop a test user wrongly created by the code under test, then
			// give the original row its login back.
			if _, err := pool.Exec(c, `DELETE FROM res_groups_users_rel WHERE uid IN (SELECT id FROM res_users WHERE login = 'test' AND id <> $1)`, testID); err != nil {
				t.Logf("cleanup: %v", err)
			}
			if _, err := pool.Exec(c, `DELETE FROM res_users WHERE login = 'test' AND id <> $1`, testID); err != nil {
				t.Logf("cleanup: %v", err)
			}
			if _, err := pool.Exec(c, `UPDATE res_users SET login = 'test' WHERE id = $1`, testID); err != nil {
				t.Logf("cleanup: restore test login: %v", err)
			}
		})

		if _, err := SetupDevelopmentSecurity(ctx, pool, false); err != nil {
			t.Fatalf("SetupDevelopmentSecurity: %v", err)
		}
		var count int
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM res_users WHERE login = 'test'`).Scan(&count); err != nil {
			t.Fatalf("count: %v", err)
		}
		if count != 0 {
			t.Errorf("test user was created outside development mode")
		}
	})

	t.Run("development still provisions test/test", func(t *testing.T) {
		if _, err := pool.Exec(ctx, `UPDATE res_users SET active = false WHERE id = $1`, testID); err != nil {
			t.Fatalf("prepare: %v", err)
		}
		ran, err := SetupDevelopmentSecurity(ctx, pool, true)
		if err != nil {
			t.Fatalf("SetupDevelopmentSecurity: %v", err)
		}
		if !ran {
			t.Errorf("SetupDevelopmentSecurity did not run in development mode")
		}
		var password string
		var active bool
		if err := pool.QueryRow(ctx, `SELECT COALESCE(password, ''), active FROM res_users WHERE login = 'test'`).Scan(&password, &active); err != nil {
			t.Fatalf("read test user: %v", err)
		}
		if !active || !verifies(t, "test", password) {
			t.Errorf("development mode should provision an active test/test user (active=%v)", active)
		}
	})
}

// --- credentials left behind by an earlier development-mode boot ---

// insertUser creates an active user with the given stored password and
// removes it when the test ends.
func insertUser(t *testing.T, pool *db.Pool, login, storedPassword string, superuser bool) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO res_users (name, login, password, active, is_superuser)
		VALUES ($1, $1, $2, true, $3) RETURNING id
	`, login, storedPassword, superuser).Scan(&id); err != nil {
		t.Fatalf("insert %s: %v", login, err)
	}
	removeUserOnCleanup(t, pool, login)
	return id
}

func mustHash(t *testing.T, plain string) string {
	t.Helper()
	hashed, err := auth.HashPassword(plain)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	return hashed
}

func userState(t *testing.T, pool *db.Pool, id int64) (string, bool) {
	t.Helper()
	var password string
	var active bool
	if err := pool.QueryRow(context.Background(), `SELECT COALESCE(password, ''), active FROM res_users WHERE id = $1`, id).Scan(&password, &active); err != nil {
		t.Fatalf("read user %d: %v", id, err)
	}
	return password, active
}

// withSharedTestUser gives the shared 'test' row the stored password and
// active flag for the test, restoring the original afterwards.
func withSharedTestUser(t *testing.T, pool *db.Pool, storedPassword string, active bool) int64 {
	t.Helper()
	ctx := context.Background()
	if err := CreateTestUser(ctx, pool); err != nil {
		t.Fatalf("CreateTestUser: %v", err)
	}
	var id int64
	var origPassword string
	var origActive bool
	if err := pool.QueryRow(ctx, `SELECT id, COALESCE(password, ''), active FROM res_users WHERE login = 'test'`).Scan(&id, &origPassword, &origActive); err != nil {
		t.Fatalf("read test user: %v", err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `UPDATE res_users SET password = $1, active = $2 WHERE id = $3`, origPassword, origActive, id); err != nil {
			t.Logf("cleanup: restore test user: %v", err)
		}
	})
	if _, err := pool.Exec(ctx, `UPDATE res_users SET password = $1, active = $2 WHERE id = $3`, storedPassword, active, id); err != nil {
		t.Fatalf("prepare test user: %v", err)
	}
	return id
}

// TestDevSeededTestUserDeactivatedOutsideDevelopment: a database that once
// booted in development mode holds test/test. Booting outside development
// mode deactivates it (hashed or plaintext) and says why; development mode
// leaves it alone.
func TestDevSeededTestUserDeactivatedOutsideDevelopment(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	cases := []struct {
		name        string
		stored      func(t *testing.T) string
		development bool
		wantActive  bool
	}{
		{name: "hashed test/test", stored: func(t *testing.T) string { return mustHash(t, "test") }, wantActive: false},
		{name: "plaintext test/test", stored: func(t *testing.T) string { return "test" }, wantActive: false},
		{name: "development mode keeps test/test", stored: func(t *testing.T) string { return mustHash(t, "test") }, development: true, wantActive: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			buf := captureLog(t)
			id := withSharedTestUser(t, pool, tc.stored(t), true)

			if _, err := SetupDevelopmentSecurity(ctx, pool, tc.development); err != nil {
				t.Fatalf("SetupDevelopmentSecurity: %v", err)
			}
			_, active := userState(t, pool, id)
			if active != tc.wantActive {
				t.Fatalf("test user active = %v, want %v", active, tc.wantActive)
			}
			if !tc.wantActive {
				warned := false
				for _, entry := range logEntries(t, buf) {
					msg, _ := entry["message"].(string)
					if entry["level"] == "warn" && strings.Contains(msg, "Deactivated") {
						warned = true
					}
				}
				if !warned {
					t.Errorf("no warning explains the deactivation; log:\n%s", buf.String())
				}
				if _, err := auth.Authenticate(ctx, pool, "test", "test"); err == nil {
					t.Errorf("test/test still logs in outside development mode")
				}
			}
		})
	}
}

// TestDevSeededAdminPasswordRotatedOrRefusedOutsideDevelopment: an existing
// admin whose password is still 'admin' is rotated to GODO_ADMIN_PASSWORD
// outside development mode, or the start is refused; it is never deactivated.
func TestDevSeededAdminPasswordRotatedOrRefusedOutsideDevelopment(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	const envPassword = "operator-supplied-rotation-pw-9Z"

	stored := map[string]func(t *testing.T) string{
		"hashed":    func(t *testing.T) string { return mustHash(t, "admin") },
		"plaintext": func(t *testing.T) string { return "admin" },
	}
	for kind, makeStored := range stored {
		t.Run(kind+" admin/admin with env set is rotated", func(t *testing.T) {
			t.Setenv(AdminPasswordEnv, envPassword)
			buf := captureLog(t)
			login := uniqueAdminLogin(t)
			id := insertUser(t, pool, login, makeStored(t), true)
			var versionBefore int64
			if err := pool.QueryRow(ctx, `SELECT security_version FROM res_users WHERE id = $1`, id).Scan(&versionBefore); err != nil {
				t.Fatalf("read security_version: %v", err)
			}

			if err := bootstrapAdmin(ctx, pool, login, false); err != nil {
				t.Fatalf("bootstrapAdmin: %v", err)
			}
			password, active := userState(t, pool, id)
			if !active {
				t.Errorf("admin was deactivated")
			}
			// A rotated credential revokes every token issued under the old one.
			var versionAfter int64
			if err := pool.QueryRow(ctx, `SELECT security_version FROM res_users WHERE id = $1`, id).Scan(&versionAfter); err != nil {
				t.Fatalf("read security_version: %v", err)
			}
			if versionAfter <= versionBefore {
				t.Errorf("security_version %d -> %d: the rotation did not revoke tokens issued under the old password", versionBefore, versionAfter)
			}
			if password == "admin" || verifies(t, "admin", password) {
				t.Fatalf("admin still has the password 'admin'")
			}
			if !verifies(t, envPassword, password) {
				t.Errorf("admin password was not rotated to %s", AdminPasswordEnv)
			}
			if strings.Contains(buf.String(), envPassword) {
				t.Errorf("the password from %s was written to the log", AdminPasswordEnv)
			}
			if !strings.Contains(strings.ToLower(buf.String()), "rotated") {
				t.Errorf("the rotation was not logged; log:\n%s", buf.String())
			}
			if _, err := auth.Authenticate(ctx, pool, login, envPassword); err != nil {
				t.Errorf("rotated admin cannot log in: %v", err)
			}
		})

		t.Run(kind+" admin/admin without env refuses to start", func(t *testing.T) {
			unsetAdminPasswordEnv(t)
			captureLog(t)
			login := uniqueAdminLogin(t)
			before := makeStored(t)
			id := insertUser(t, pool, login, before, true)

			err := bootstrapAdmin(ctx, pool, login, false)
			if err == nil {
				t.Fatalf("expected an error: admin still has the default password and %s is unset", AdminPasswordEnv)
			}
			if !strings.Contains(err.Error(), AdminPasswordEnv) {
				t.Errorf("error does not tell the operator to set %s: %v", AdminPasswordEnv, err)
			}
			password, active := userState(t, pool, id)
			if !active || password != before {
				t.Errorf("refused start modified the admin (active=%v, password changed=%v)", active, password != before)
			}
		})
	}

	t.Run("short env value is refused", func(t *testing.T) {
		t.Setenv(AdminPasswordEnv, "short")
		captureLog(t)
		login := uniqueAdminLogin(t)
		before := mustHash(t, "admin")
		id := insertUser(t, pool, login, before, true)

		if err := bootstrapAdmin(ctx, pool, login, false); err == nil {
			t.Errorf("expected an error for a short %s", AdminPasswordEnv)
		}
		if password, _ := userState(t, pool, id); password != before {
			t.Errorf("admin password changed although %s was refused", AdminPasswordEnv)
		}
	})

	t.Run("development mode keeps admin/admin", func(t *testing.T) {
		t.Setenv(AdminPasswordEnv, envPassword)
		captureLog(t)
		login := uniqueAdminLogin(t)
		before := mustHash(t, "admin")
		id := insertUser(t, pool, login, before, true)

		if err := bootstrapAdmin(ctx, pool, login, true); err != nil {
			t.Fatalf("bootstrapAdmin: %v", err)
		}
		if password, active := userState(t, pool, id); password != before || !active {
			t.Errorf("development boot modified the admin")
		}
	})
}

// TestChangedDevCredentialsUntouchedOutsideDevelopment: a 'test' or 'admin'
// user whose password is no longer the default is left exactly as it is.
func TestChangedDevCredentialsUntouchedOutsideDevelopment(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	t.Run("test user with another password", func(t *testing.T) {
		captureLog(t)
		stored := mustHash(t, "a-changed-test-password")
		id := withSharedTestUser(t, pool, stored, true)

		if _, err := SetupDevelopmentSecurity(ctx, pool, false); err != nil {
			t.Fatalf("SetupDevelopmentSecurity: %v", err)
		}
		if password, active := userState(t, pool, id); password != stored || !active {
			t.Errorf("test user with a non-default password was modified (active=%v)", active)
		}
	})

	for _, envSet := range []bool{true, false} {
		t.Run(fmt.Sprintf("admin with another password, env set=%v", envSet), func(t *testing.T) {
			if envSet {
				t.Setenv(AdminPasswordEnv, "operator-supplied-rotation-pw-9Z")
			} else {
				unsetAdminPasswordEnv(t)
			}
			captureLog(t)
			login := uniqueAdminLogin(t)
			stored := mustHash(t, "a-changed-admin-password")
			id := insertUser(t, pool, login, stored, true)

			if err := bootstrapAdmin(ctx, pool, login, false); err != nil {
				t.Fatalf("bootstrapAdmin: %v", err)
			}
			if password, active := userState(t, pool, id); password != stored || !active {
				t.Errorf("admin with a non-default password was modified (active=%v)", active)
			}
		})
	}
}

// TestArchivedAdminDoesNotBlockStartup: an admin archived on purpose must not
// make bootstrap try to recreate the login (UNIQUE violation -> fatal start).
func TestArchivedAdminDoesNotBlockStartup(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	unsetAdminPasswordEnv(t)

	for _, development := range []bool{true, false} {
		t.Run(fmt.Sprintf("development=%v", development), func(t *testing.T) {
			login := uniqueAdminLogin(t)
			id := insertUser(t, pool, login, mustHash(t, "a-changed-password-1234"), true)
			if _, err := pool.Exec(ctx, `UPDATE res_users SET active = false WHERE id = $1`, id); err != nil {
				t.Fatalf("archive: %v", err)
			}
			if err := bootstrapAdmin(ctx, pool, login, development); err != nil {
				t.Fatalf("bootstrapAdmin with an archived admin: %v", err)
			}
			if _, active := userState(t, pool, id); active {
				t.Errorf("archived admin was reactivated")
			}
		})
	}
}
