package models

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"strings"

	"github.com/rs/zerolog/log"

	"github.com/buya-v/godo/internal/auth"
	"github.com/buya-v/godo/internal/db"
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/operations"
)

// AdminPasswordEnv names the environment variable that supplies the initial
// password of the bootstrap admin outside development mode.
const AdminPasswordEnv = "GODO_ADMIN_PASSWORD"

// developmentAdminPassword is the admin password of a development first run
// only; the dev stack and the browser specs log in with it.
const developmentAdminPassword = "admin"

// minAdminPasswordLength is the shortest initial admin password accepted from
// AdminPasswordEnv. generatedAdminPasswordBytes random bytes encode to 32
// base64url characters.
const (
	minAdminPasswordLength      = 12
	generatedAdminPasswordBytes = 24
)

// BootstrapDefaultUser creates the "admin" superuser when no user with that
// login exists. An existing admin is never modified.
//
// In development mode the password is "admin". Outside development mode it is
// AdminPasswordEnv when set (never logged), otherwise a random password that
// is logged once at warn level. The password is always stored hashed.
func BootstrapDefaultUser(ctx context.Context, dbPool *db.Pool, development bool) error {
	return bootstrapAdmin(ctx, dbPool, "admin", development)
}

// bootstrapAdmin is BootstrapDefaultUser for an arbitrary login, so tests can
// exercise the first-run path without touching the real admin.
func bootstrapAdmin(ctx context.Context, dbPool *db.Pool, login string, development bool) error {
	// Include archived rows: an admin archived on purpose still owns the login,
	// and without this the create below hits UNIQUE(login) and stops startup.
	domain := dom.Domain{
		[]interface{}{"login", "=", login},
		[]interface{}{"active", "in", []interface{}{true, false}},
	}
	ids, err := operations.Search(ctx, dbPool, "res.users", "res_users", domain, 1, 0, "")
	if err != nil {
		return fmt.Errorf("failed to search for admin user: %w", err)
	}
	// An existing admin is left alone, except that outside development mode
	// a password still equal to the development default is rotated (or the
	// start is refused).
	if len(ids) > 0 {
		if development {
			return nil
		}
		return rotateDefaultAdminPassword(ctx, dbPool, ids[0], login)
	}

	password, generated, err := initialAdminPassword(development)
	if err != nil {
		return err
	}
	hashed, err := auth.HashPassword(password)
	if err != nil {
		return fmt.Errorf("failed to hash admin password: %w", err)
	}

	values := map[string]interface{}{
		"name":         "Administrator",
		"login":        login,
		"password":     hashed,
		"email":        "admin@example.com",
		"active":       true,
		"is_superuser": true,
	}
	// No registry, recompute manager or constraint validator during bootstrap.
	id, err := operations.Create(ctx, dbPool, nil, nil, nil, "res.users", "res_users", values)
	if err != nil {
		return fmt.Errorf("failed to create admin user: %w", err)
	}

	switch {
	case development:
		log.Info().Int64("user_id", id).Str("login", login).Msg("Created development admin user with the development password (development mode only)")
	case generated:
		log.Warn().
			Int64("user_id", id).
			Str("login", login).
			Str("password", password).
			Msg("Created admin user with a generated initial password. It is shown only this once: log in and change it now. Set " + AdminPasswordEnv + " before the first start to choose it instead.")
	default:
		log.Info().Int64("user_id", id).Str("login", login).Msg("Created admin user with the initial password from " + AdminPasswordEnv)
	}
	return nil
}

// initialAdminPassword returns the password for a new bootstrap admin and
// whether it was generated (and so must be shown to the operator).
func initialAdminPassword(development bool) (string, bool, error) {
	if development {
		return developmentAdminPassword, false, nil
	}
	fromEnv, set, err := adminPasswordFromEnv()
	if err != nil {
		return "", false, err
	}
	if set {
		return fromEnv, false, nil
	}
	buf := make([]byte, generatedAdminPasswordBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", false, fmt.Errorf("failed to generate admin password: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), true, nil
}

// adminPasswordFromEnv returns AdminPasswordEnv and whether it is set. A
// whitespace-only value counts as unset; a value shorter than
// minAdminPasswordLength is an error.
func adminPasswordFromEnv() (string, bool, error) {
	fromEnv := os.Getenv(AdminPasswordEnv)
	if strings.TrimSpace(fromEnv) == "" {
		return "", false, nil
	}
	if len(fromEnv) < minAdminPasswordLength {
		return "", false, fmt.Errorf("%s is shorter than %d characters; refusing to use it as the admin password", AdminPasswordEnv, minAdminPasswordLength)
	}
	return fromEnv, true, nil
}

// isDefaultCredential reports whether a stored password accepts plain, either
// as an argon2id hash or as a plaintext value left by development mode. A hash
// that cannot be verified is reported as not matching (login refuses it too).
func isDefaultCredential(stored, plain string) bool {
	if stored == plain {
		return true
	}
	if !strings.HasPrefix(stored, "$argon2id$") {
		return false
	}
	ok, err := auth.VerifyPassword(plain, stored)
	if err != nil {
		log.Warn().Err(err).Msg("Could not verify a stored password against a development default")
		return false
	}
	return ok
}

// rotateDefaultAdminPassword handles an existing admin outside development
// mode. If its password is still the development default it is replaced by
// AdminPasswordEnv, or, when that is unset, an error refuses the start. The
// admin is never deactivated, and an admin with any other password is left
// untouched.
func rotateDefaultAdminPassword(ctx context.Context, dbPool *db.Pool, id int64, login string) error {
	var stored string
	if err := dbPool.QueryRow(ctx, `SELECT COALESCE(password, '') FROM res_users WHERE id = $1`, id).Scan(&stored); err != nil {
		return fmt.Errorf("failed to read admin password: %w", err)
	}
	if !isDefaultCredential(stored, developmentAdminPassword) {
		return nil
	}

	fromEnv, set, err := adminPasswordFromEnv()
	if err != nil {
		return fmt.Errorf("admin user %q still has the development password: %w", login, err)
	}
	if !set {
		return fmt.Errorf("admin user %q still has the development password %q; refusing to start outside development mode: set %s (at least %d characters) to rotate it at startup, or change the admin password", login, developmentAdminPassword, AdminPasswordEnv, minAdminPasswordLength)
	}

	hashed, err := auth.HashPassword(fromEnv)
	if err != nil {
		return fmt.Errorf("failed to hash admin password: %w", err)
	}
	// The version bump revokes every token issued under the old password.
	if _, err := dbPool.Exec(ctx, `UPDATE res_users SET password = $1, security_version = security_version + 1, write_date = NOW() WHERE id = $2`, hashed, id); err != nil {
		return fmt.Errorf("failed to rotate admin password: %w", err)
	}
	log.Warn().Int64("user_id", id).Str("login", login).Msg("Admin user still had the development password; rotated it to the value of " + AdminPasswordEnv)
	return nil
}
