package models

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

const mailTestModel = "res.partner"

// mailTestSchema mirrors the three tables migration 000001_mail_tables creates.
// The hand-written test schema predates the mail module, so the tests build the
// tables they need (idempotently) rather than skip.
const mailTestSchema = `
ALTER TABLE res_users ADD COLUMN IF NOT EXISTS partner_id INTEGER;

CREATE TABLE IF NOT EXISTS mail_message_subtype (
	id SERIAL PRIMARY KEY,
	name VARCHAR(255) NOT NULL,
	description TEXT,
	internal BOOLEAN DEFAULT false,
	"default" BOOLEAN DEFAULT false,
	sequence INTEGER DEFAULT 10,
	create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
	write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
	create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
	write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE TABLE IF NOT EXISTS mail_message (
	id SERIAL PRIMARY KEY,
	model VARCHAR(255),
	res_id INTEGER,
	body TEXT,
	message_type VARCHAR(50) NOT NULL,
	subtype_id INTEGER REFERENCES mail_message_subtype(id) ON DELETE SET NULL,
	author_id INTEGER REFERENCES res_partner(id) ON DELETE SET NULL,
	date TIMESTAMP WITH TIME ZONE,
	record_name VARCHAR(255),
	create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
	write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
	create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
	write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE TABLE IF NOT EXISTS mail_followers (
	id SERIAL PRIMARY KEY,
	res_model VARCHAR(255) NOT NULL,
	res_id INTEGER,
	partner_id INTEGER NOT NULL REFERENCES res_partner(id) ON DELETE CASCADE,
	create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
	write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
	create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
	write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);
`

func ensureMailTestSchema(t *testing.T, pool *db.Pool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), mailTestSchema); err != nil {
		t.Fatalf("failed to ensure mail test schema: %v", err)
	}
}

// ensureMailTestSubtype returns the subtype id for an ir_model_data xmlid,
// seeding both rows if the xmlid is absent. Rows this helper inserts are
// removed when the test finishes.
func ensureMailTestSubtype(t *testing.T, pool *db.Pool, module, name, subtypeName string, internal, isDefault bool, sequence int) int64 {
	t.Helper()
	ctx := context.Background()

	var subtypeID int64
	err := pool.QueryRow(ctx,
		`SELECT res_id FROM ir_model_data WHERE module = $1 AND name = $2`, module, name).Scan(&subtypeID)
	if err == nil {
		return subtypeID
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("failed to look up subtype xmlid %s.%s: %v", module, name, err)
	}

	if err := pool.QueryRow(ctx,
		`INSERT INTO mail_message_subtype (name, internal, "default", sequence) VALUES ($1, $2, $3, $4) RETURNING id`,
		subtypeName, internal, isDefault, sequence).Scan(&subtypeID); err != nil {
		t.Fatalf("failed to seed subtype %s: %v", subtypeName, err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO ir_model_data (module, name, model, res_id) VALUES ($1, $2, 'mail.message.subtype', $3)`,
		module, name, subtypeID); err != nil {
		t.Fatalf("failed to seed subtype xmlid %s.%s: %v", module, name, err)
	}

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM ir_model_data WHERE module = $1 AND name = $2`, module, name)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM mail_message_subtype WHERE id = $1`, subtypeID)
	})
	return subtypeID
}

// ensureMailTestPartnerModel registers the shared res.partner declaration so
// registerMailThreadMethods has a model to hook. It goes through the shared
// helper because the global registry is process-wide: a bespoke minimal
// res.partner here would leave the computed-field integration tests (which run
// later and only register when the model is absent) without display_name.
func ensureMailTestPartnerModel(t *testing.T) {
	t.Helper()
	testutil.RegisterTestModels(t, registry.GetRegistry())
}

func mailTestMethod(t *testing.T, model, method string) registry.ModelMethod {
	t.Helper()
	fn, ok := registry.GetMethodRegistry().Get(model, method)
	if !ok {
		t.Fatalf("method %s.%s is not registered", model, method)
	}
	return fn
}

func mailTestCount(t *testing.T, pool *db.Pool, query string, args ...interface{}) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&count); err != nil {
		t.Fatalf("count query failed: %v", err)
	}
	return count
}

// TestMailThreadMethods exercises message_post, message_subscribe and
// message_unsubscribe against the shared test database. It pins the reference
// behaviour measured on godo_ref_apps: the body is HTML-escaped and wrapped,
// the author is the calling user's partner, the subtype comes from the given
// ir_model_data xmlid, and the author is subscribed once and only once.
func TestMailThreadMethods(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ensureMailTestSchema(t, pool)
	ensureMailTestPartnerModel(t)

	ctx := context.Background()

	// The default subtype the task pins: mail.mt_comment -> Discussions.
	commentSubtypeID := ensureMailTestSubtype(t, pool, "mail", "mt_comment", "Discussions", false, true, 10)

	if err := RegisterMethods(pool, registry.GetRegistry()); err != nil {
		t.Fatalf("RegisterMethods() error = %v", err)
	}

	messagePost := mailTestMethod(t, mailTestModel, "message_post")
	messageSubscribe := mailTestMethod(t, mailTestModel, "message_subscribe")
	messageUnsubscribe := mailTestMethod(t, mailTestModel, "message_unsubscribe")

	recordID := testutil.GetTestPartnerID(ctx, pool, t)
	authorPartnerID := testutil.GetTestPartnerID(ctx, pool, t)
	otherPartnerID := testutil.GetTestPartnerID(ctx, pool, t)
	thirdPartnerID := testutil.GetTestPartnerID(ctx, pool, t)

	uid := testutil.GetTestUserID(ctx, pool, t)
	if _, err := pool.Exec(ctx, `UPDATE res_users SET partner_id = $1 WHERE id = $2`, authorPartnerID, uid); err != nil {
		t.Fatalf("failed to link user partner: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM mail_message WHERE model = $1 AND res_id = $2`, mailTestModel, recordID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM mail_followers WHERE res_model = $1 AND res_id = $2`, mailTestModel, recordID)
	})

	var recordName string
	if err := pool.QueryRow(ctx, `SELECT name FROM res_partner WHERE id = $1`, recordID).Scan(&recordName); err != nil {
		t.Fatalf("failed to read record name: %v", err)
	}

	callCtx := env.WithEnv(ctx, env.New(ctx, pool, uid))

	// message_post with the defaults: message_type comment, subtype
	// mail.mt_comment. A string body over RPC is plain text, so the reference
	// escapes it and wraps it in a paragraph.
	result, err := messagePost(callCtx, []int64{recordID}, nil, map[string]interface{}{"body": "<p>ZQ7 hello</p>"})
	if err != nil {
		t.Fatalf("message_post() error = %v", err)
	}
	messageID, ok := result.(int64)
	if !ok || messageID <= 0 {
		t.Fatalf("message_post() returned %#v, want a positive integer id", result)
	}

	var body, messageType, storedModel, storedRecordName string
	var resID, subtypeID, authorID sql.NullInt64
	var date sql.NullTime
	if err := pool.QueryRow(ctx, `
		SELECT body, message_type, model, res_id, subtype_id, author_id, record_name, date
		  FROM mail_message WHERE id = $1`, messageID).Scan(
		&body, &messageType, &storedModel, &resID, &subtypeID, &authorID, &storedRecordName, &date); err != nil {
		t.Fatalf("failed to read posted message: %v", err)
	}
	if body != "<p>&lt;p&gt;ZQ7 hello&lt;/p&gt;</p>" {
		t.Errorf("body = %q, want %q", body, "<p>&lt;p&gt;ZQ7 hello&lt;/p&gt;</p>")
	}
	if storedModel != mailTestModel {
		t.Errorf("model = %q, want %q", storedModel, mailTestModel)
	}
	if !resID.Valid || resID.Int64 != recordID {
		t.Errorf("res_id = %v, want %d", resID, recordID)
	}
	if messageType != "comment" {
		t.Errorf("message_type = %q, want %q", messageType, "comment")
	}
	if !subtypeID.Valid || subtypeID.Int64 != commentSubtypeID {
		t.Errorf("subtype_id = %v, want %d (mail.mt_comment)", subtypeID, commentSubtypeID)
	}
	if !authorID.Valid || authorID.Int64 != authorPartnerID {
		t.Errorf("author_id = %v, want %d (the calling user's partner)", authorID, authorPartnerID)
	}
	if storedRecordName != recordName {
		t.Errorf("record_name = %q, want %q (the record's display name)", storedRecordName, recordName)
	}
	if !date.Valid {
		t.Errorf("date is not set")
	}

	// The author is subscribed exactly once.
	followerCount := func() int {
		return mailTestCount(t, pool,
			`SELECT COUNT(*) FROM mail_followers WHERE res_model = $1 AND res_id = $2`, mailTestModel, recordID)
	}
	if got := followerCount(); got != 1 {
		t.Fatalf("followers after message_post = %d, want 1 (the author)", got)
	}

	// A second post must not duplicate the author's follower row, and an
	// explicitly given message_type is stored as given.
	if _, err := messagePost(callCtx, []int64{recordID}, nil, map[string]interface{}{
		"body":          "second",
		"message_type":  "note",
		"subtype_xmlid": "mail.mt_comment",
	}); err != nil {
		t.Fatalf("second message_post() error = %v", err)
	}
	if got := followerCount(); got != 1 {
		t.Errorf("followers after second message_post = %d, want 1 (no duplicate)", got)
	}
	var secondType string
	if err := pool.QueryRow(ctx,
		`SELECT message_type FROM mail_message WHERE model = $1 AND res_id = $2 ORDER BY id DESC LIMIT 1`,
		mailTestModel, recordID).Scan(&secondType); err != nil {
		t.Fatalf("failed to read second message: %v", err)
	}
	if secondType != "note" {
		t.Errorf("explicit message_type = %q, want %q", secondType, "note")
	}

	// message_subscribe adds a row per partner not already following; a repeat
	// call is a no-op.
	if _, err := messageSubscribe(callCtx, []int64{recordID}, nil, map[string]interface{}{
		"partner_ids": []interface{}{float64(otherPartnerID), float64(thirdPartnerID)},
	}); err != nil {
		t.Fatalf("message_subscribe() error = %v", err)
	}
	if got := followerCount(); got != 3 {
		t.Fatalf("followers after message_subscribe = %d, want 3", got)
	}
	if _, err := messageSubscribe(callCtx, []int64{recordID}, nil, map[string]interface{}{
		"partner_ids": []interface{}{float64(otherPartnerID), float64(thirdPartnerID)},
	}); err != nil {
		t.Fatalf("second message_subscribe() error = %v", err)
	}
	if got := followerCount(); got != 3 {
		t.Errorf("followers after repeated message_subscribe = %d, want 3 (no duplicates)", got)
	}

	// message_unsubscribe removes only the partners it is given.
	if _, err := messageUnsubscribe(callCtx, []int64{recordID}, nil, map[string]interface{}{
		"partner_ids": []interface{}{float64(otherPartnerID)},
	}); err != nil {
		t.Fatalf("message_unsubscribe() error = %v", err)
	}
	if got := followerCount(); got != 2 {
		t.Errorf("followers after message_unsubscribe = %d, want 2", got)
	}
	if got := mailTestCount(t, pool,
		`SELECT COUNT(*) FROM mail_followers WHERE res_model = $1 AND res_id = $2 AND partner_id = $3`,
		mailTestModel, recordID, otherPartnerID); got != 0 {
		t.Errorf("unsubscribed partner still follows")
	}
	if got := mailTestCount(t, pool,
		`SELECT COUNT(*) FROM mail_followers WHERE res_model = $1 AND res_id = $2 AND partner_id = $3`,
		mailTestModel, recordID, thirdPartnerID); got != 1 {
		t.Errorf("untouched partner stopped following")
	}
}

// TestRegisterMailThreadMethodsKnownModels pins the registration gate: the
// methods land on a model the registry knows and nowhere else.
func TestRegisterMailThreadMethodsKnownModels(t *testing.T) {
	ensureMailTestPartnerModel(t)
	reg := registry.GetRegistry()
	if err := RegisterMethods(nil, reg); err != nil {
		t.Fatalf("RegisterMethods() error = %v", err)
	}
	mr := registry.GetMethodRegistry()
	for _, method := range []string{"message_post", "message_subscribe", "message_unsubscribe"} {
		if !mr.Has(mailTestModel, method) {
			t.Errorf("%s.%s is not registered", mailTestModel, method)
		}
		if mr.Has("zq7.mail.nonexistent", method) {
			t.Errorf("%s registered on an unknown model", method)
		}
	}
}
