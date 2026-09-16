package models

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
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

-- mail.followers.subtype_ids (migration 000002_mail_followers_subtypes).
CREATE TABLE IF NOT EXISTS mail_followers_mail_message_subtype_rel (
	mail_followers_id INTEGER NOT NULL REFERENCES mail_followers(id) ON DELETE CASCADE,
	mail_message_subtype_id INTEGER NOT NULL REFERENCES mail_message_subtype(id) ON DELETE CASCADE,
	PRIMARY KEY (mail_followers_id, mail_message_subtype_id)
);

-- mail.activity (migration 000004_mail_activities), trimmed to the columns the
-- unlink cleanup touches.
CREATE TABLE IF NOT EXISTS mail_activity (
	id SERIAL PRIMARY KEY,
	res_model VARCHAR(255),
	res_id INTEGER,
	summary VARCHAR(255),
	note TEXT,
	date_deadline DATE NOT NULL,
	date_done DATE,
	user_id INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
	active BOOLEAN NOT NULL DEFAULT true
);

-- mail.message.attachment_ids (migration 000009_mail_message_attachments).
-- ir_attachment is a base table this package does not create; the test creates
-- an attachment row directly and the junction references it.
CREATE TABLE IF NOT EXISTS message_attachment_rel (
	message_id INTEGER NOT NULL REFERENCES mail_message(id) ON DELETE CASCADE,
	attachment_id INTEGER NOT NULL REFERENCES ir_attachment(id) ON DELETE CASCADE,
	PRIMARY KEY (message_id, attachment_id)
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

// ensureMailTestActivityModel registers a minimal mail.activity declaration when
// the mail module's own init has not (this package does not import it), so
// registerMailUnlinkCleanup is told the table exists and deletes a record's
// activity rows alongside its messages and followers.
func ensureMailTestActivityModel(t *testing.T) {
	t.Helper()
	reg := registry.GetRegistry()
	if reg.Exists("mail.activity") {
		return
	}
	fields := map[string]*registry.Field{
		"id":        registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"res_model": registry.NewField("res_model", "char", "Related Document Model", false, false, true, "", "", "", "", nil),
		"res_id":    registry.NewField("res_id", "integer", "Related Document ID", false, false, true, "", "", "", "", nil),
		"summary":   registry.NewField("summary", "char", "Summary", false, false, true, "", "", "", "", nil),
		"user_id":   registry.NewField("user_id", "many2one", "Assigned To", false, false, true, "res.users", "", "", "", nil),
		"active":    registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
	}
	if err := reg.Register(registry.NewModel("mail.activity", "mail_activity", "Activities", "", fields)); err != nil {
		t.Fatalf("failed to register mail.activity: %v", err)
	}
}

func mailTestMethod(t *testing.T, model, method string) registry.ModelMethod {
	t.Helper()
	fn, ok := registry.GetMethodRegistry().Get(model, method)
	if !ok {
		t.Fatalf("method %s.%s is not registered", model, method)
	}
	return fn
}

// mailTestCount returns the first-column count of a query.
func mailTestCount(t *testing.T, pool *db.Pool, query string, args ...interface{}) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&count); err != nil {
		t.Fatalf("count query failed: %v", err)
	}
	return count
}

// mailTestFollowerSubtypeIDs returns the subtype ids linked to a partner's
// follower row for a record, ascending. An empty slice means the follower has
// no subtype links.
func mailTestFollowerSubtypeIDs(t *testing.T, pool *db.Pool, model string, resID, partnerID int64) []int64 {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT r.mail_message_subtype_id
		   FROM mail_followers_mail_message_subtype_rel r
		   JOIN mail_followers f ON f.id = r.mail_followers_id
		  WHERE f.res_model = $1 AND f.res_id = $2 AND f.partner_id = $3
		  ORDER BY r.mail_message_subtype_id`, model, resID, partnerID)
	if err != nil {
		t.Fatalf("failed to read follower subtypes: %v", err)
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("failed to scan follower subtype: %v", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("failed to iterate follower subtypes: %v", err)
	}
	return ids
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
	// BUS-001a: every post queues one realtime notification per follower, on
	// that follower partner's own channel. Both posts have one follower (the
	// author), so its channel carries exactly two rows for this record.
	busChannel := "res.partner," + strconv.FormatInt(authorPartnerID, 10)
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanupCtx,
			`DELETE FROM bus_bus WHERE channel = $1 AND message->>'model' = $2 AND (message->>'res_id')::int = $3`,
			busChannel, mailTestModel, recordID)
	})
	if got := mailTestCount(t, pool,
		`SELECT COUNT(*) FROM bus_bus WHERE channel = $1 AND message->>'model' = $2 AND (message->>'res_id')::int = $3`,
		busChannel, mailTestModel, recordID); got != 2 {
		t.Errorf("bus notifications for the author channel = %d, want 2 (one per post)", got)
	}
	var notifiedID int64
	if err := pool.QueryRow(ctx, `
		SELECT (message->>'message_id')::bigint FROM bus_bus
		 WHERE channel = $1 AND (message->>'message_id')::bigint = $2`, busChannel, messageID).Scan(&notifiedID); err != nil {
		t.Errorf("first post has no bus notification on the author channel: %v", err)
	} else if notifiedID != messageID {
		t.Errorf("bus message_id = %d, want %d", notifiedID, messageID)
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

// TestMailFollowerSubtypes pins the reference's mail.followers.subtype_ids
// behaviour: a follower added without explicit subtypes is linked to the
// default non-internal subtypes (mail.mt_comment), a non-empty subtype_ids
// argument is stored as given and replaces the follower's existing subtypes,
// and a repeated default subscribe leaves an existing follower untouched. Every
// row the test creates is deleted.
func TestMailFollowerSubtypes(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ensureMailTestSchema(t, pool)
	ensureMailTestPartnerModel(t)

	ctx := context.Background()
	commentSubtypeID := ensureMailTestSubtype(t, pool, "mail", "mt_comment", "Discussions", false, true, 10)
	noteSubtypeID := ensureMailTestSubtype(t, pool, "mail", "mt_note", "Note", true, false, 20)

	if err := RegisterMethods(pool, registry.GetRegistry()); err != nil {
		t.Fatalf("RegisterMethods() error = %v", err)
	}
	messageSubscribe := mailTestMethod(t, mailTestModel, "message_subscribe")

	recordID := testutil.GetTestPartnerID(ctx, pool, t)
	defaultPartnerID := testutil.GetTestPartnerID(ctx, pool, t)
	explicitPartnerID := testutil.GetTestPartnerID(ctx, pool, t)

	uid := testutil.GetTestUserID(ctx, pool, t)
	var previousPartner sql.NullInt64
	if err := pool.QueryRow(ctx, `SELECT partner_id FROM res_users WHERE id = $1`, uid).Scan(&previousPartner); err != nil {
		t.Fatalf("failed to read user partner: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE res_users SET partner_id = $1 WHERE id = $2`, defaultPartnerID, uid); err != nil {
		t.Fatalf("failed to link user partner: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		// Deleting the follower rows cascades to their subtype links.
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM mail_followers WHERE res_model = $1 AND res_id = $2`, mailTestModel, recordID)
		var restore interface{}
		if previousPartner.Valid {
			restore = previousPartner.Int64
		}
		_, _ = pool.Exec(cleanupCtx, `UPDATE res_users SET partner_id = $1 WHERE id = $2`, restore, uid)
	})

	callCtx := env.WithEnv(ctx, env.New(ctx, pool, uid))
	subscribe := func(partnerID int64, kwargs map[string]interface{}) {
		t.Helper()
		kwargs["partner_ids"] = []interface{}{float64(partnerID)}
		if _, err := messageSubscribe(callCtx, []int64{recordID}, nil, kwargs); err != nil {
			t.Fatalf("message_subscribe() error = %v", err)
		}
	}

	// No subtype_ids: the default non-internal subtypes (mail.mt_comment).
	subscribe(defaultPartnerID, map[string]interface{}{})
	if got := mailTestFollowerSubtypeIDs(t, pool, mailTestModel, recordID, defaultPartnerID); !reflect.DeepEqual(got, []int64{commentSubtypeID}) {
		t.Errorf("default follower subtypes = %v, want [%d] (mail.mt_comment)", got, commentSubtypeID)
	}

	// An explicit subtype_ids list (here an internal, non-default subtype) is
	// stored as given instead of the defaults.
	subscribe(explicitPartnerID, map[string]interface{}{"subtype_ids": []interface{}{float64(noteSubtypeID)}})
	if got := mailTestFollowerSubtypeIDs(t, pool, mailTestModel, recordID, explicitPartnerID); !reflect.DeepEqual(got, []int64{noteSubtypeID}) {
		t.Errorf("explicit follower subtypes = %v, want [%d] (mail.mt_note)", got, noteSubtypeID)
	}

	// Explicit subtypes replace the existing set: add mail.mt_comment, then
	// replace with only mail.mt_note.
	subscribe(explicitPartnerID, map[string]interface{}{"subtype_ids": []interface{}{float64(commentSubtypeID), float64(noteSubtypeID)}})
	want := []int64{commentSubtypeID, noteSubtypeID}
	if got := mailTestFollowerSubtypeIDs(t, pool, mailTestModel, recordID, explicitPartnerID); !reflect.DeepEqual(got, want) {
		t.Errorf("follower subtypes after adding = %v, want %v", got, want)
	}
	subscribe(explicitPartnerID, map[string]interface{}{"subtype_ids": []interface{}{float64(noteSubtypeID)}})
	if got := mailTestFollowerSubtypeIDs(t, pool, mailTestModel, recordID, explicitPartnerID); !reflect.DeepEqual(got, []int64{noteSubtypeID}) {
		t.Errorf("follower subtypes after replace = %v, want [%d] (replaced)", got, noteSubtypeID)
	}

	// A repeated default subscribe skips the existing follower (the
	// reference's 'skip' policy for missing subtypes), so its explicit set is
	// left alone.
	subscribe(explicitPartnerID, map[string]interface{}{})
	if got := mailTestFollowerSubtypeIDs(t, pool, mailTestModel, recordID, explicitPartnerID); !reflect.DeepEqual(got, []int64{noteSubtypeID}) {
		t.Errorf("existing follower subtypes after default subscribe = %v, want [%d] (untouched)", got, noteSubtypeID)
	}
}

// TestMailUnlinkDeletesThread pins the reference's mail.thread.unlink cleanup
// MAIL-001f adds: unlinking a record through the ORM deletes its own
// mail_message and mail_followers rows in the same transaction, matched by
// model/res_model and res_id. Without the hook godo's generic res_id has no
// foreign key to cascade those rows, so a create-then-delete left them behind.
// Every row the test creates is deleted.
func TestMailUnlinkDeletesThread(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ensureMailTestSchema(t, pool)
	ensureMailTestPartnerModel(t)

	ctx := context.Background()
	ensureMailTestSubtype(t, pool, "mail", "mt_comment", "Discussions", false, true, 10)
	ensureMailTestActivityModel(t)
	if err := RegisterMethods(pool, registry.GetRegistry()); err != nil {
		t.Fatalf("RegisterMethods() error = %v", err)
	}

	creatorPartnerID := testutil.GetTestPartnerID(ctx, pool, t)
	subscriberPartnerID := testutil.GetTestPartnerID(ctx, pool, t)
	uid := testutil.GetTestUserID(ctx, pool, t)
	var previousPartner sql.NullInt64
	if err := pool.QueryRow(ctx, `SELECT partner_id FROM res_users WHERE id = $1`, uid).Scan(&previousPartner); err != nil {
		t.Fatalf("failed to read user partner: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE res_users SET partner_id = $1 WHERE id = $2`, creatorPartnerID, uid); err != nil {
		t.Fatalf("failed to link creator partner: %v", err)
	}
	// Give the shared test user its own partner back, as TestMailFollowerSubtypes does.
	t.Cleanup(func() {
		var restore interface{}
		if previousPartner.Valid {
			restore = previousPartner.Int64
		}
		_, _ = pool.Exec(context.Background(), `UPDATE res_users SET partner_id = $1 WHERE id = $2`, restore, uid)
	})
	callCtx := env.WithEnv(ctx, env.New(ctx, pool, uid))

	// Creating through the ORM runs the create-time auto-follow, so the record
	// already has a follower before the post.
	recordID, err := operations.Create(callCtx, pool, registry.GetRegistry(), nil, nil,
		mailTestModel, "res_partner", map[string]interface{}{"name": "ZQ7 unlink partner"})
	if err != nil {
		t.Fatalf("create res.partner: %v", err)
	}
	// If the test fails before the unlink, remove the thread rows and the
	// partner so a ZQ7 row does not leak into the shared test database.
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM mail_activity WHERE res_model = $1 AND res_id = $2`, mailTestModel, recordID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM mail_message WHERE model = $1 AND res_id = $2`, mailTestModel, recordID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM mail_followers WHERE res_model = $1 AND res_id = $2`, mailTestModel, recordID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM res_partner WHERE id = $1`, recordID)
	})

	// An open activity on the record. The reference deletes a document's
	// mail.activity rows when the document is unlinked (activity_schedule
	// creates them; the ORM unlink removes them), so the hook must too.
	if _, err := pool.Exec(ctx,
		`INSERT INTO mail_activity (res_model, res_id, summary, date_deadline, user_id) VALUES ($1, $2, $3, CURRENT_DATE, $4)`,
		mailTestModel, recordID, "ZQ7 unlink activity", uid); err != nil {
		t.Fatalf("failed to seed mail_activity: %v", err)
	}

	messagePost := mailTestMethod(t, mailTestModel, "message_post")
	messageSubscribe := mailTestMethod(t, mailTestModel, "message_subscribe")
	if _, err := messagePost(callCtx, []int64{recordID}, nil, map[string]interface{}{"body": "ZQ7 unlink body"}); err != nil {
		t.Fatalf("message_post() error = %v", err)
	}
	if _, err := messageSubscribe(callCtx, []int64{recordID}, nil, map[string]interface{}{
		"partner_ids": []interface{}{float64(subscriberPartnerID)},
	}); err != nil {
		t.Fatalf("message_subscribe() error = %v", err)
	}

	// Sanity check: the record has one message and two followers before the
	// unlink (the creator auto-subscribed at create, the explicit subscriber).
	if got := mailTestCount(t, pool,
		`SELECT COUNT(*) FROM mail_message WHERE model = $1 AND res_id = $2`, mailTestModel, recordID); got != 1 {
		t.Fatalf("messages before unlink = %d, want 1", got)
	}
	if got := mailTestCount(t, pool,
		`SELECT COUNT(*) FROM mail_followers WHERE res_model = $1 AND res_id = $2`, mailTestModel, recordID); got != 2 {
		t.Fatalf("followers before unlink = %d, want 2", got)
	}
	if got := mailTestCount(t, pool,
		`SELECT COUNT(*) FROM mail_activity WHERE res_model = $1 AND res_id = $2`, mailTestModel, recordID); got != 1 {
		t.Fatalf("activities before unlink = %d, want 1", got)
	}

	if err := operations.Unlink(callCtx, pool, registry.GetRegistry(), nil, mailTestModel, "res_partner", []int64{recordID}); err != nil {
		t.Fatalf("unlink res.partner: %v", err)
	}

	if got := mailTestCount(t, pool,
		`SELECT COUNT(*) FROM mail_message WHERE model = $1 AND res_id = $2`, mailTestModel, recordID); got != 0 {
		t.Errorf("messages after unlink = %d, want 0", got)
	}
	if got := mailTestCount(t, pool,
		`SELECT COUNT(*) FROM mail_followers WHERE res_model = $1 AND res_id = $2`, mailTestModel, recordID); got != 0 {
		t.Errorf("followers after unlink = %d, want 0", got)
	}
	if got := mailTestCount(t, pool,
		`SELECT COUNT(*) FROM mail_activity WHERE res_model = $1 AND res_id = $2`, mailTestModel, recordID); got != 0 {
		t.Errorf("activities after unlink = %d, want 0", got)
	}
	// The follower rows' subtype links cascade away with the follower rows.
	if got := mailTestCount(t, pool,
		`SELECT COUNT(*) FROM mail_followers_mail_message_subtype_rel r
		  LEFT JOIN mail_followers f ON f.id = r.mail_followers_id
		 WHERE f.id IS NULL`); got != 0 {
		t.Errorf("orphan follower subtype links after unlink = %d, want 0", got)
	}
}

// TestMailMessagePostAttachments pins MAIL-001b: message_post links the existing
// ir.attachment records passed in attachment_ids through the reference's
// message_attachment_rel junction, and refuses an attachment the caller may not
// read with the reference's AccessError instead of linking it.
func TestMailMessagePostAttachments(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ensureMailTestSchema(t, pool)
	ensureMailTestPartnerModel(t)

	ctx := context.Background()
	ensureMailTestSubtype(t, pool, "mail", "mt_comment", "Discussions", false, true, 10)
	if err := RegisterMethods(pool, registry.GetRegistry()); err != nil {
		t.Fatalf("RegisterMethods() error = %v", err)
	}
	messagePost := mailTestMethod(t, mailTestModel, "message_post")

	recordID := testutil.GetTestPartnerID(ctx, pool, t)
	authorPartnerID := testutil.GetTestPartnerID(ctx, pool, t)
	uid := testutil.GetTestUserID(ctx, pool, t)
	if _, err := pool.Exec(ctx, `UPDATE res_users SET partner_id = $1 WHERE id = $2`, authorPartnerID, uid); err != nil {
		t.Fatalf("failed to link user partner: %v", err)
	}

	attachmentName := "ZQ7 attachment " + strconv.FormatInt(time.Now().UnixNano(), 10)
	var attachmentID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO ir_attachment (name, res_model, res_id, type) VALUES ($1, $2, $3, 'binary') RETURNING id`,
		attachmentName, mailTestModel, recordID).Scan(&attachmentID); err != nil {
		t.Fatalf("failed to seed ir.attachment: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM mail_message WHERE model = $1 AND res_id = $2`, mailTestModel, recordID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM mail_followers WHERE res_model = $1 AND res_id = $2`, mailTestModel, recordID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM ir_attachment WHERE id = $1`, attachmentID)
	})

	callCtx := env.WithEnv(ctx, env.New(ctx, pool, uid))

	result, err := messagePost(callCtx, []int64{recordID}, nil, map[string]interface{}{
		"body":           "ZQ7 attachment body",
		"attachment_ids": []interface{}{float64(attachmentID)},
	})
	if err != nil {
		t.Fatalf("message_post() error = %v", err)
	}
	messageID, ok := result.(int64)
	if !ok || messageID <= 0 {
		t.Fatalf("message_post() returned %#v, want a positive integer id", result)
	}
	if got := mailTestCount(t, pool,
		`SELECT COUNT(*) FROM message_attachment_rel WHERE message_id = $1 AND attachment_id = $2`, messageID, attachmentID); got != 1 {
		t.Errorf("message_attachment_rel rows for message %d attachment %d = %d, want 1", messageID, attachmentID, got)
	}
	// The junction is what the declared mail.message.attachment_ids many2many
	// resolves through: the attachment must be linked to exactly this message.
	if got := mailTestCount(t, pool,
		`SELECT COUNT(*) FROM message_attachment_rel WHERE attachment_id = $1`, attachmentID); got != 1 {
		t.Errorf("attachment %d linked to %d messages, want 1", attachmentID, got)
	}

	// A caller whose groups grant no ir.attachment read ACL is refused with the
	// reference's AccessError before any message is posted, and nothing is
	// linked. NewService without LoadAccessRights models a caller the
	// AccessChecker denies by default.
	denyCtx := security.WithSecurityService(callCtx, security.NewService(pool))
	denyCtx = security.WithUserID(denyCtx, uid)
	denyCtx = security.WithSuperuser(denyCtx, false)

	messagesBefore := mailTestCount(t, pool,
		`SELECT COUNT(*) FROM mail_message WHERE model = $1 AND res_id = $2`, mailTestModel, recordID)
	_, err = messagePost(denyCtx, []int64{recordID}, nil, map[string]interface{}{
		"body":           "ZQ7 refused attachment body",
		"attachment_ids": []interface{}{float64(attachmentID)},
	})
	if err == nil {
		t.Fatalf("message_post() with an unreadable attachment succeeded, want an AccessError")
	}
	var classified *operations.ClassifiedError
	if !errors.As(err, &classified) || classified.Class != operations.OdooAccessError {
		t.Fatalf("message_post() error = %v, want the reference's AccessError class", err)
	}
	if got := mailTestCount(t, pool,
		`SELECT COUNT(*) FROM mail_message WHERE model = $1 AND res_id = $2`, mailTestModel, recordID); got != messagesBefore {
		t.Errorf("messages after refused message_post = %d, want %d (nothing posted)", got, messagesBefore)
	}
	if got := mailTestCount(t, pool,
		`SELECT COUNT(*) FROM message_attachment_rel WHERE attachment_id = $1`, attachmentID); got != 1 {
		t.Errorf("attachment links after refused message_post = %d, want 1 (only the successful post)", got)
	}
}
