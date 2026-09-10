package testutil_test

import (
	"context"
	"testing"

	"github.com/buya-v/godo/internal/testutil"
)

// The fixture helpers used to insert rows and never remove them, so the shared
// test database grew by roughly a hundred users per suite run and had reached
// 46,000 of them. That is not merely untidy: it is what pushed internal/modules
// past its package timeout, a failure that reads as a hang.
//
// These tests pin the contract, because a cleanup nobody checks is how the
// original leak survived for so long.
func TestGetTestUserIDCleansUpAfterItself(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	if pool == nil {
		t.Skip("no test database available")
	}
	ctx := context.Background()

	var id int64
	t.Run("create", func(t *testing.T) {
		id = testutil.GetTestUserID(ctx, pool, t)
	})
	// The subtest has returned, so the t.Cleanup it registered has run.

	var count int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE id = $1", id).Scan(&count); err != nil {
		t.Fatalf("failed to query for the fixture user: %v", err)
	}
	if count != 0 {
		t.Errorf("user %d is still present after its test finished; the fixture leak has returned", id)
	}
}

func TestGetTestPartnerIDCleansUpAfterItself(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	if pool == nil {
		t.Skip("no test database available")
	}
	ctx := context.Background()

	var id int64
	t.Run("create", func(t *testing.T) {
		id = testutil.GetTestPartnerID(ctx, pool, t)
	})

	var count int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_partner WHERE id = $1", id).Scan(&count); err != nil {
		t.Fatalf("failed to query for the fixture partner: %v", err)
	}
	if count != 0 {
		t.Errorf("partner %d is still present after its test finished; the fixture leak has returned", id)
	}
}

// A fixture must still be usable for the whole of the test that created it --
// cleanup runs at the end, not eagerly.
func TestFixtureRowsSurviveTheTestThatUsesThem(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	if pool == nil {
		t.Skip("no test database available")
	}
	ctx := context.Background()

	userID := testutil.GetTestUserID(ctx, pool, t)
	partnerID := testutil.GetTestPartnerID(ctx, pool, t)

	var users, partners int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE id = $1", userID).Scan(&users); err != nil {
		t.Fatalf("failed to query for the fixture user: %v", err)
	}
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_partner WHERE id = $1", partnerID).Scan(&partners); err != nil {
		t.Fatalf("failed to query for the fixture partner: %v", err)
	}
	if users != 1 || partners != 1 {
		t.Errorf("fixtures were removed while still in use: users=%d partners=%d", users, partners)
	}
}
