package models

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// uniqueUserLogin returns a login no other test in the shared database uses.
func uniqueUserLogin(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf("zq7_mail001d_%d", time.Now().UnixNano())
}

// TestResUsersCreateCreatesPartner pins the reference's _inherits res.partner
// behaviour MAIL-001d restores: creating a res.users without partner_id
// creates a res.partner carrying the user's name, email and active flag and
// links it through res_users.partner_id, all in the same create. The test runs
// on the shared test database, through operations.Create -- the ORM entry
// point the REST and JSON-RPC create paths use -- and deletes every row it
// creates.
func TestResUsersCreateCreatesPartner(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()
	reg := registry.GetRegistry()

	name := "ZQ7 user without partner"
	email := fmt.Sprintf("zq7_%d@example.com", time.Now().UnixNano())
	userID, err := operations.Create(ctx, pool, reg, nil, nil, "res.users", "res_users", map[string]interface{}{
		"name":     name,
		"login":    uniqueUserLogin(t),
		"email":    email,
		"password": "secret",
		"active":   true,
	})
	if err != nil {
		t.Fatalf("create res.users without partner_id: %v", err)
	}

	var partnerID int64
	if err := pool.QueryRow(ctx, `SELECT partner_id FROM res_users WHERE id = $1`, userID).Scan(&partnerID); err != nil {
		t.Fatalf("read created user partner_id: %v", err)
	}
	// Retrieve the partner id before registering cleanup, so a failure here
	// still deletes the user and the partner the create made.
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM res_users WHERE id = $1`, userID)
		if partnerID != 0 {
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM res_partner WHERE id = $1`, partnerID)
		}
	})
	if partnerID == 0 {
		t.Fatal("creating a user without partner_id left res_users.partner_id NULL, want a new res.partner")
	}

	var partnerName, partnerEmail string
	var partnerActive bool
	if err := pool.QueryRow(ctx,
		`SELECT name, email, active FROM res_partner WHERE id = $1`, partnerID).
		Scan(&partnerName, &partnerEmail, &partnerActive); err != nil {
		t.Fatalf("read created partner: %v", err)
	}
	if partnerName != name {
		t.Errorf("created partner name = %q, want the user's name %q", partnerName, name)
	}
	if partnerEmail != email {
		t.Errorf("created partner email = %q, want the user's email %q", partnerEmail, email)
	}
	if !partnerActive {
		t.Error("created partner active = false, want the user's active flag true")
	}
}

// TestResUsersCreateKeepsGivenPartner pins the other half of the create
// default: a user created with partner_id keeps it and no second partner is
// created.
func TestResUsersCreateKeepsGivenPartner(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()
	reg := registry.GetRegistry()

	partnerName := "ZQ7 chosen partner"
	var partnerID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO res_partner (name, email, active) VALUES ($1, $2, $3) RETURNING id`,
		partnerName, "zq7_chosen@example.com", true).Scan(&partnerID); err != nil {
		t.Fatalf("insert chosen partner: %v", err)
	}

	userName := "ZQ7 user with chosen partner"
	userID, err := operations.Create(ctx, pool, reg, nil, nil, "res.users", "res_users", map[string]interface{}{
		"name":       userName,
		"login":      uniqueUserLogin(t),
		"email":      "zq7_chosen_user@example.com",
		"password":   "secret",
		"active":     true,
		"partner_id": partnerID,
	})
	if err != nil {
		_, _ = pool.Exec(ctx, `DELETE FROM res_partner WHERE id = $1`, partnerID)
		t.Fatalf("create res.users with partner_id: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM res_users WHERE id = $1`, userID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM res_partner WHERE id = $1`, partnerID)
	})

	var gotPartnerID int64
	if err := pool.QueryRow(ctx, `SELECT partner_id FROM res_users WHERE id = $1`, userID).Scan(&gotPartnerID); err != nil {
		t.Fatalf("read created user partner_id: %v", err)
	}
	if gotPartnerID != partnerID {
		t.Errorf("res_users.partner_id = %d, want the supplied partner %d", gotPartnerID, partnerID)
	}

	var created int
	if err := pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM res_partner WHERE name = $1`, userName).Scan(&created); err != nil {
		t.Fatalf("count partners named after the user: %v", err)
	}
	if created != 0 {
		t.Errorf("create made %d extra partner(s) named %q, want 0 when partner_id is supplied", created, userName)
	}
}
