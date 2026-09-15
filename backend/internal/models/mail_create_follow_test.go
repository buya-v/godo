package models

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// TestMailCreateAutoFollow pins the reference's mail.thread.create behaviour
// for the slice MAIL-001c covers: creating a res.partner subscribes the
// creating user's partner as a follower, linked to the default non-internal
// subtype the reference stamps on that row (the Discussions subtype,
// mail.mt_comment). The test links the creator to a partner the way the
// reference always does, then creates through operations.Create -- the ORM
// entry point the REST and JSON-RPC create paths use -- and asserts the
// follower row and its subtype link are written in the same operation.
func TestMailCreateAutoFollow(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ensureMailTestSchema(t, pool)
	ensureMailTestPartnerModel(t)

	ctx := context.Background()
	commentSubtypeID := ensureMailTestSubtype(t, pool, "mail", "mt_comment", "Discussions", false, true, 10)
	if err := RegisterMethods(pool, registry.GetRegistry()); err != nil {
		t.Fatalf("RegisterMethods() error = %v", err)
	}

	creatorPartnerID := testutil.GetTestPartnerID(ctx, pool, t)
	uid := testutil.GetTestUserID(ctx, pool, t)
	if _, err := pool.Exec(ctx, `UPDATE res_users SET partner_id = $1 WHERE id = $2`, creatorPartnerID, uid); err != nil {
		t.Fatalf("failed to link creator partner: %v", err)
	}
	callCtx := env.WithEnv(ctx, env.New(ctx, pool, uid))

	createPartner := func(name string) int64 {
		t.Helper()
		id, err := operations.Create(callCtx, pool, registry.GetRegistry(), nil, nil, mailTestModel, "res_partner", map[string]interface{}{"name": name})
		if err != nil {
			t.Fatalf("create res.partner %q: %v", name, err)
		}
		t.Cleanup(func() {
			cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM mail_followers WHERE res_model = $1 AND res_id = $2`, mailTestModel, id)
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM res_partner WHERE id = $1`, id)
		})
		return id
	}

	firstID := createPartner("ZQ7 auto-follow partner")
	if got := mailTestCount(t, pool,
		`SELECT COUNT(*) FROM mail_followers WHERE res_model = $1 AND res_id = $2 AND partner_id = $3`,
		mailTestModel, firstID, creatorPartnerID); got != 1 {
		t.Errorf("create subscribed the creator's partner %d times, want exactly 1", got)
	}
	// The follower is linked to the default non-internal subtype.
	if got := mailTestFollowerSubtypeIDs(t, pool, mailTestModel, firstID, creatorPartnerID); !reflect.DeepEqual(got, []int64{commentSubtypeID}) {
		t.Errorf("creator follower subtypes = %v, want [%d] (mail.mt_comment)", got, commentSubtypeID)
	}

	// Each created record starts with no followers, so a second create is one
	// row again rather than an accumulated duplicate.
	secondID := createPartner("ZQ7 auto-follow partner 2")
	if got := mailTestCount(t, pool,
		`SELECT COUNT(*) FROM mail_followers WHERE res_model = $1 AND res_id = $2`,
		mailTestModel, secondID); got != 1 {
		t.Errorf("second create left %d followers, want exactly 1", got)
	}
}
