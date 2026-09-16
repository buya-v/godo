package compatdiff

import (
	"context"
	"fmt"
	"sort"
	"testing"
	"time"
)

// The MAIL-001 mail.thread surface is reached over JSON-RPC on both sides, so
// this scenario drives godo through its /jsonrpc endpoint exactly like the
// lifecycle differential. It covers the slice MAIL-001c adds: creating a
// res.partner on the reference subscribes the creating user's partner as a
// follower (the Discussions subtype), and message_post then behaves the same
// on both systems.
//
// Every record this scenario creates carries a ZQ7 prefix and is deleted
// before the run ends: first the message and the follower rows, then the
// partner (archived instead when the reference refuses to unlink it). The
// reference's settings, groups, companies, currencies, pricelists and
// installed modules are never touched.

const (
	mailMessageModel      = "mail.message"
	mailFollowersModel    = "mail.followers"
	mailNotificationModel = "mail.notification"
	mailIRModelData       = "ir.model.data"
	mailCommentXMLID      = "mail.mt_comment"
	zq7MailPrefix         = "ZQ7"

	// MAIL-001c: the notification values the measured reference uses for a
	// follower with no user inbox preference -- notified by e-mail, and left in
	// the reference's initial "ready" status because godo sends no e-mail.
	mailNotificationTypeEmail   = "email"
	mailNotificationStatusReady = "ready"
)

// mailExecutor is the raw execute_kw shape both adapters share. It returns the
// decoded result, the reference error class when the call raised, or a
// transport error.
type mailExecutor func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass, error)

// mailPostView is everything one side of the scenario observes. It is filled
// before any comparison happens so a divergence can name both values.
type mailPostView struct {
	returnValueType string
	messageModel    string
	messageResID    int64
	messageType     string
	body            string
	subtypeXMLID    string
	authorName      string
	recordName      string
	followersBefore []string
	followersAfter  []string

	// The subtype xmlid set linked to the record's followers, aggregated across
	// follower rows. Before the post the only follower is the creator, so this
	// is the creator follower's subtype set the reference stamps at create
	// (mail.mt_comment).
	followerSubtypesBefore []string
	followerSubtypesAfter  []string

	// The mail.message and mail.followers search_count for the unlinked ZQ7
	// partner. MAIL-001f makes unlink delete the record's own thread rows, so
	// both are 0 on both sides once the partner is gone.
	messageCountAfterUnlink  int64
	followerCountAfterUnlink int64

	// MAIL-001c: the mail.notification rows message_post created. The recipients
	// are compared as names (ids are per-system), sorted by partner name; the
	// type, status, author, is_read and read_date are compared per row. The
	// author is proven absent from the recipient set against the posted
	// message's author name. notificationCount is the row count.
	notificationPartners    []string
	notificationTypes       []string
	notificationStatuses    []string
	notificationAuthorNames []string
	notificationIsRead      []bool
	notificationHasReadDate []bool
	notificationCount       int64

	// Internals kept for cleanup.
	messageID       int64
	partnerID       int64
	partnerUnlinked bool

	// MAIL-001c: the two ZQ7 follower partners subscribed before the post, so
	// the message has recipients other than its author.
	followerPartnerIDs []int64

	// MAIL-001b: the one ZQ7 ir.attachment record posted with the message.
	// messageAttachmentCount is the message's attachment_ids count read back
	// through the API; the attachment's name, res_model and res_id are read
	// through the API too. The attachment res_id is a per-system id, so it is
	// compared as "points at the ZQ7 partner this side created".
	attachmentID           int64
	messageAttachmentCount int64
	attachmentName         string
	attachmentResModel     string
	attachmentResIDMatches bool
}

func TestDifferentialMailMessagePost(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	// Mail lives in the apps reference database (godo_ref_apps), not the base
	// one: mail.followers is not installed in godo_ref.
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	version, err := pinnedReferenceVersion(refURL)
	if err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping mail differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}
	t.Logf("pinned Odoo reference reachable at %s (server_version=%q)", refURL, version)

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Fatalf("failed to authenticate to pinned Odoo reference: %v", err)
	}

	unique := fmt.Sprintf("%s-%d", zq7MailPrefix, time.Now().UnixNano())

	// Cleanup runs after the test body, by which time the test context may
	// already be canceled; give it its own short-lived context so a failed
	// scenario still removes its ZQ7 records.
	cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancelCleanup)
	cleanupHarness := *h
	cleanupHarness.ctx = cleanupCtx

	// The reference subscription depends on the creating user having a
	// partner; the godo dev database's admin has none (res.users carries no
	// partner field yet), which the comparison below records rather than hides.
	godoView := runMailPostScenario(t, "godo", h.godoExecuteKW, cleanupHarness.godoExecuteKW, unique)
	odooView := runMailPostScenario(t, "odoo", h.odooExecuteKW, cleanupHarness.odooExecuteKW, unique)

	compareMailPostStructure(t, "MAIL-001 message_post", godoView, odooView)
	compareMailAutoFollow(t, godoView, odooView)
	compareMailNotifications(t, godoView, odooView)
	compareMailUnlinkCleanup(t, godoView, odooView)
	compareMailAttachmentLink(t, godoView, odooView)
}

// runMailPostScenario creates a ZQ7 partner, reads its followers, posts one
// ZQ7 comment through message_post, reads the message and the followers again,
// and registers cleanup. It returns the observed view; a failed step is fatal
// because the comparison is meaningless without it. cleanupExec is bound to a
// context that outlives the test body so a failure still removes the records.
func runMailPostScenario(t *testing.T, side string, exec, cleanupExec mailExecutor, unique string) mailPostView {
	t.Helper()

	// The same name on both sides keeps record_name comparable.
	partnerName := unique + " Partner"
	created, class, err := exec(t, "res.partner", "create", []interface{}{map[string]interface{}{"name": partnerName}}, nil)
	if err != nil || class != nil {
		t.Fatalf("%s: create ZQ7 partner failed: err=%v class=%+v", side, err, class)
	}
	partnerID := mailInt(t, side, "res.partner.create", created)
	view := mailPostView{partnerID: partnerID}

	// The scenario unlinks the ZQ7 partner itself to observe MAIL-001f, so the
	// cleanup only has to remove it when the scenario failed before that point.
	// That unlink is what deletes the record's mail.message and mail.followers
	// rows on both sides, so the cleanup no longer deletes those rows by hand.
	// A reference that refuses to unlink the partner (because something still
	// references it) is archived instead, as the task requires. This never
	// deletes the creating user's partner, only the ZQ7 record.
	t.Cleanup(func() {
		// MAIL-001b: remove the ZQ7 attachment first, before its partner. It is
		// best effort: unlinking the partner deletes a bound attachment on both
		// sides, so this only has work to do when the scenario failed early.
		if view.attachmentID > 0 {
			if _, class, err := cleanupExec(t, "ir.attachment", "unlink", []interface{}{[]interface{}{view.attachmentID}}, nil); err != nil || class != nil {
				t.Logf("%s cleanup: unlink attachment %d failed (err=%v class=%+v)", side, view.attachmentID, err, class)
			}
		}
		// MAIL-001c: remove the two ZQ7 follower partners this scenario created.
		for _, followerID := range view.followerPartnerIDs {
			if _, class, err := cleanupExec(t, "res.partner", "unlink", []interface{}{[]interface{}{followerID}}, nil); err != nil || class != nil {
				t.Logf("%s cleanup: unlink ZQ7 follower %d failed (err=%v class=%+v)", side, followerID, err, class)
			}
		}
		if view.partnerUnlinked {
			return
		}
		if _, class, err := cleanupExec(t, "res.partner", "unlink", []interface{}{[]interface{}{partnerID}}, nil); err != nil || class != nil {
			t.Logf("%s cleanup: reference refused to unlink partner %d (err=%v class=%+v); archiving", side, partnerID, err, class)
			if _, class, err := cleanupExec(t, "res.partner", "write", []interface{}{[]interface{}{partnerID}, map[string]interface{}{"active": false}}, nil); err != nil || class != nil {
				t.Logf("%s cleanup: archive partner %d failed: err=%v class=%+v", side, partnerID, err, class)
			}
		}
	})

	view.followersBefore = mailFollowerNames(t, side, exec, partnerID)
	view.followerSubtypesBefore = mailFollowerSubtypeXMLIDs(t, side, exec, partnerID)

	// MAIL-001c: subscribe two ZQ7 follower partners before the post, so the
	// message has recipients other than its author. The reference notifies
	// followers through mail.notification; godo must create the same rows.
	view.followerPartnerIDs = []int64{}
	for i := 1; i <= 2; i++ {
		createdFollower, class, err := exec(t, "res.partner", "create", []interface{}{map[string]interface{}{
			"name": fmt.Sprintf("%s Follower %d", unique, i),
		}}, nil)
		if err != nil || class != nil {
			t.Fatalf("%s: create ZQ7 follower %d failed: err=%v class=%+v", side, i, err, class)
		}
		view.followerPartnerIDs = append(view.followerPartnerIDs, mailInt(t, side, "res.partner.create follower", createdFollower))
	}
	if _, class, err := exec(t, "res.partner", "message_subscribe", []interface{}{[]interface{}{partnerID}},
		map[string]interface{}{"partner_ids": view.followerPartnerIDs}); err != nil || class != nil {
		t.Fatalf("%s: message_subscribe ZQ7 followers failed: err=%v class=%+v", side, err, class)
	}

	// MAIL-001b: create one ZQ7 ir.attachment already bound to the partner and
	// pass it to message_post's attachment_ids, then read the link back. The
	// attachment is bound before the post on both sides, so the comparison
	// covers the linking message_post does rather than a rebinding side effect.
	attachmentName := unique + " Attachment"
	createdAttachment, class, err := exec(t, "ir.attachment", "create", []interface{}{map[string]interface{}{
		"name":      attachmentName,
		"res_model": "res.partner",
		"res_id":    partnerID,
	}}, nil)
	if err != nil || class != nil {
		t.Fatalf("%s: create ZQ7 attachment failed: err=%v class=%+v", side, err, class)
	}
	view.attachmentID = mailInt(t, side, "ir.attachment.create", createdAttachment)

	posted, class, err := exec(t, "res.partner", "message_post", []interface{}{[]interface{}{partnerID}}, map[string]interface{}{
		"body":           "<p>ZQ7 hello</p>",
		"message_type":   "comment",
		"subtype_xmlid":  mailCommentXMLID,
		"attachment_ids": []interface{}{view.attachmentID},
	})
	if err != nil || class != nil {
		t.Fatalf("%s: message_post failed: err=%v class=%+v", side, err, class)
	}
	view.returnValueType = fmt.Sprintf("%T", posted)
	view.messageID = mailInt(t, side, "message_post return", posted)

	view.messageModel, view.messageResID, view.messageType, view.body, view.subtypeXMLID, view.authorName, view.recordName =
		mailMessageFacts(t, side, exec, view.messageID)
	view.messageAttachmentCount = int64(len(mailMessageAttachmentIDs(t, side, exec, view.messageID)))
	view.attachmentName, view.attachmentResModel, view.attachmentResIDMatches =
		mailAttachmentFacts(t, side, exec, view.attachmentID, partnerID)
	view.followersAfter = mailFollowerNames(t, side, exec, partnerID)
	view.followerSubtypesAfter = mailFollowerSubtypeXMLIDs(t, side, exec, partnerID)
	view.notificationPartners, view.notificationTypes, view.notificationStatuses, view.notificationAuthorNames,
		view.notificationIsRead, view.notificationHasReadDate = mailNotificationFacts(t, side, exec, view.messageID)
	view.notificationCount = int64(len(view.notificationPartners))

	// A missing message id makes every later comparison meaningless.
	if view.messageResID != partnerID {
		t.Fatalf("%s: message %d res_id = %d, want the ZQ7 partner %d", side, view.messageID, view.messageResID, partnerID)
	}

	// MAIL-001f: unlink the ZQ7 partner through the API and read the thread
	// rows back. The reference's mail.thread.unlink deletes the record's own
	// mail.message and mail.followers rows; godo must do the same, so the
	// search_count for that res_id is 0 on both sides.
	if _, class, err := exec(t, "res.partner", "unlink", []interface{}{[]interface{}{partnerID}}, nil); err != nil || class != nil {
		t.Fatalf("%s: unlink ZQ7 partner failed: err=%v class=%+v", side, err, class)
	}
	view.partnerUnlinked = true
	view.messageCountAfterUnlink = mailSearchCount(t, side, exec, mailMessageModel, []interface{}{
		[]interface{}{"model", "=", "res.partner"},
		[]interface{}{"res_id", "=", partnerID},
	})
	view.followerCountAfterUnlink = mailSearchCount(t, side, exec, mailFollowersModel, []interface{}{
		[]interface{}{"res_model", "=", "res.partner"},
		[]interface{}{"res_id", "=", partnerID},
	})
	return view
}

// mailMessageFacts reads the posted message and resolves its subtype to an
// ir_model_data xmlid and its author to a partner name.
func mailMessageFacts(t *testing.T, side string, exec mailExecutor, messageID int64) (model string, resID int64, messageType, body, subtypeXMLID, authorName, recordName string) {
	t.Helper()
	domain := []interface{}{[]interface{}{"id", "=", messageID}}
	result, class, err := exec(t, mailMessageModel, "search_read", []interface{}{domain}, map[string]interface{}{
		"fields": []interface{}{"model", "res_id", "message_type", "body", "subtype_id", "author_id", "record_name"},
	})
	if err != nil || class != nil {
		t.Fatalf("%s: read mail.message %d failed: err=%v class=%+v", side, messageID, err, class)
	}
	rows := asRecordList(t, side+" mail.message search_read", result)
	if len(rows) != 1 {
		t.Fatalf("%s: mail.message %d read returned %d rows, want 1", side, messageID, len(rows))
	}
	row := rows[0]
	return fmt.Sprint(row["model"]),
		mailInt(t, side, "mail.message.res_id", row["res_id"]),
		fmt.Sprint(row["message_type"]),
		fmt.Sprint(row["body"]),
		mailSubtypeXMLID(t, side, exec, mailMany2oneID(row["subtype_id"])),
		mailMany2oneName(row["author_id"]),
		fmt.Sprint(row["record_name"])
}

// mailMessageAttachmentIDs reads a message's attachment_ids through the API:
// the ids the reference links to the message when attachment_ids are passed to
// message_post. A failed read is fatal.
func mailMessageAttachmentIDs(t *testing.T, side string, exec mailExecutor, messageID int64) []int64 {
	t.Helper()
	domain := []interface{}{[]interface{}{"id", "=", messageID}}
	result, class, err := exec(t, mailMessageModel, "search_read", []interface{}{domain}, map[string]interface{}{
		"fields": []interface{}{"attachment_ids"},
	})
	if err != nil || class != nil {
		t.Fatalf("%s: read mail.message %d attachment_ids failed: err=%v class=%+v", side, messageID, err, class)
	}
	rows := asRecordList(t, side+" mail.message search_read", result)
	if len(rows) != 1 {
		t.Fatalf("%s: mail.message %d read returned %d rows, want 1", side, messageID, len(rows))
	}
	return mailMany2manyIDs(rows[0]["attachment_ids"])
}

// mailAttachmentFacts reads the created ir.attachment's name, res_model and
// whether its res_id points at the ZQ7 partner this side created. A failed read
// is fatal.
func mailAttachmentFacts(t *testing.T, side string, exec mailExecutor, attachmentID, partnerID int64) (name, resModel string, resIDMatches bool) {
	t.Helper()
	domain := []interface{}{[]interface{}{"id", "=", attachmentID}}
	result, class, err := exec(t, "ir.attachment", "search_read", []interface{}{domain}, map[string]interface{}{
		"fields": []interface{}{"name", "res_model", "res_id"},
	})
	if err != nil || class != nil {
		t.Fatalf("%s: read ir.attachment %d failed: err=%v class=%+v", side, attachmentID, err, class)
	}
	rows := asRecordList(t, side+" ir.attachment search_read", result)
	if len(rows) != 1 {
		t.Fatalf("%s: ir.attachment %d read returned %d rows, want 1", side, attachmentID, len(rows))
	}
	row := rows[0]
	return fmt.Sprint(row["name"]), fmt.Sprint(row["res_model"]), asInt64(row["res_id"]) == partnerID
}

// mailNotificationFacts reads the mail.notification rows message_post created
// for one message and returns, sorted by recipient partner name: the recipient
// names, the notification_type, notification_status and author name per row,
// and whether is_read is true and read_date is set. A failed read is fatal.
func mailNotificationFacts(t *testing.T, side string, exec mailExecutor, messageID int64) (partners, types, statuses, authors []string, isRead, hasReadDate []bool) {
	t.Helper()
	domain := []interface{}{[]interface{}{"mail_message_id", "=", messageID}}
	result, class, err := exec(t, mailNotificationModel, "search_read", []interface{}{domain}, map[string]interface{}{
		"fields": []interface{}{"res_partner_id", "notification_type", "notification_status", "author_id", "is_read", "read_date"},
	})
	if err != nil || class != nil {
		t.Fatalf("%s: read mail.notification for message %d failed: err=%v class=%+v", side, messageID, err, class)
	}
	rows := asRecordList(t, side+" mail.notification search_read", result)
	sort.Slice(rows, func(i, j int) bool {
		return mailMany2oneName(rows[i]["res_partner_id"]) < mailMany2oneName(rows[j]["res_partner_id"])
	})
	partners, types, statuses, authors = []string{}, []string{}, []string{}, []string{}
	isRead, hasReadDate = []bool{}, []bool{}
	for _, row := range rows {
		partners = append(partners, mailMany2oneName(row["res_partner_id"]))
		types = append(types, fmt.Sprint(row["notification_type"]))
		statuses = append(statuses, fmt.Sprint(row["notification_status"]))
		authors = append(authors, mailMany2oneName(row["author_id"]))
		read, _ := row["is_read"].(bool)
		isRead = append(isRead, read)
		hasReadDate = append(hasReadDate, row["read_date"] != false && row["read_date"] != nil)
	}
	return partners, types, statuses, authors, isRead, hasReadDate
}

// compareMailAttachmentLink asserts the MAIL-001b contract: posting a message
// with attachment_ids links exactly the given attachments to the message, and
// the attachment keeps its name and its res_model/res_id pointer, on both
// sides. The message's attachment_ids count and the attachment's name and
// res_model are compared cross-side; res_id is a per-system id, so it is
// compared as "points at the ZQ7 partner this side created".
func compareMailAttachmentLink(t *testing.T, godo, odoo mailPostView) {
	t.Helper()
	if godo.messageAttachmentCount != odoo.messageAttachmentCount {
		t.Errorf("MAIL-001b message attachment_ids count: godo=%d reference=%d", godo.messageAttachmentCount, odoo.messageAttachmentCount)
	}
	if godo.messageAttachmentCount != 1 || odoo.messageAttachmentCount != 1 {
		t.Errorf("MAIL-001b message attachment_ids count: godo=%d reference=%d, want 1 on both",
			godo.messageAttachmentCount, odoo.messageAttachmentCount)
	}
	if godo.attachmentName != odoo.attachmentName {
		t.Errorf("MAIL-001b attachment name: godo=%q reference=%q", godo.attachmentName, odoo.attachmentName)
	}
	if godo.attachmentResModel != odoo.attachmentResModel {
		t.Errorf("MAIL-001b attachment res_model: godo=%q reference=%q", godo.attachmentResModel, odoo.attachmentResModel)
	}
	if !godo.attachmentResIDMatches || !odoo.attachmentResIDMatches {
		t.Errorf("MAIL-001b attachment res_id points at the ZQ7 partner: godo=%v reference=%v, want true on both",
			godo.attachmentResIDMatches, odoo.attachmentResIDMatches)
	}
	t.Logf("equivalent: message attachment link matches the pinned reference (count=%d/%d name=%q/%q res_model=%q/%q res_id->partner=%v/%v)",
		godo.messageAttachmentCount, odoo.messageAttachmentCount, godo.attachmentName, odoo.attachmentName,
		godo.attachmentResModel, odoo.attachmentResModel, godo.attachmentResIDMatches, odoo.attachmentResIDMatches)
}

// mailSubtypeXMLID resolves a mail.message.subtype id to its module.name
// xmlid through ir_model_data, the same key message_post received.
func mailSubtypeXMLID(t *testing.T, side string, exec mailExecutor, subtypeID int64) string {
	t.Helper()
	if subtypeID == 0 {
		return ""
	}
	domain := []interface{}{
		[]interface{}{"model", "=", "mail.message.subtype"},
		[]interface{}{"res_id", "=", subtypeID},
	}
	result, class, err := exec(t, mailIRModelData, "search_read", []interface{}{domain}, map[string]interface{}{
		"fields": []interface{}{"module", "name"},
	})
	if err != nil || class != nil {
		t.Fatalf("%s: resolve subtype %d xmlid failed: err=%v class=%+v", side, subtypeID, err, class)
	}
	rows := asRecordList(t, side+" ir_model_data search_read", result)
	if len(rows) == 0 {
		return ""
	}
	return fmt.Sprintf("%v.%v", rows[0]["module"], rows[0]["name"])
}

func mailFollowerIDs(t *testing.T, side string, exec mailExecutor, recordID int64) []int64 {
	t.Helper()
	rows := mailFollowerRows(t, side, exec, recordID, []interface{}{"id"})
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, mailInt(t, side, "mail.followers.id", row["id"]))
	}
	return ids
}

// mailSearchCount returns the number of rows a domain matches, the same count
// an operator reads with search_count. A failed read is fatal: comparing a
// missing count would hide a divergence.
func mailSearchCount(t *testing.T, side string, exec mailExecutor, model string, domain []interface{}) int64 {
	t.Helper()
	result, class, err := exec(t, model, "search_count", []interface{}{domain}, nil)
	if err != nil || class != nil {
		t.Fatalf("%s: %s search_count failed: err=%v class=%+v", side, model, err, class)
	}
	return mailInt(t, side, model+".search_count", result)
}

// mailFollowerNames returns the sorted partner names following the record, so
// the comparison is an order-independent set.
func mailFollowerNames(t *testing.T, side string, exec mailExecutor, recordID int64) []string {
	t.Helper()
	rows := mailFollowerRows(t, side, exec, recordID, []interface{}{"partner_id"})
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		names = append(names, mailMany2oneName(row["partner_id"]))
	}
	sort.Strings(names)
	return names
}

func mailFollowerRows(t *testing.T, side string, exec mailExecutor, recordID int64, fields []interface{}) []map[string]interface{} {
	t.Helper()
	domain := []interface{}{
		[]interface{}{"res_model", "=", "res.partner"},
		[]interface{}{"res_id", "=", recordID},
	}
	result, class, err := exec(t, mailFollowersModel, "search_read", []interface{}{domain}, map[string]interface{}{"fields": fields})
	if err != nil || class != nil {
		t.Fatalf("%s: read mail.followers for %d failed: err=%v class=%+v", side, recordID, err, class)
	}
	return asRecordList(t, side+" mail.followers search_read", result)
}

// mailFollowerSubtypeXMLIDs returns the sorted xmlid set of the subtypes linked
// to the record's followers, resolved through ir_model_data. Before the post
// the only follower is the creator, so this is the creator follower's subtype
// set; the reference stamps mail.mt_comment on it at create.
func mailFollowerSubtypeXMLIDs(t *testing.T, side string, exec mailExecutor, recordID int64) []string {
	t.Helper()
	rows := mailFollowerRows(t, side, exec, recordID, []interface{}{"subtype_ids"})
	xmlids := []string{}
	for _, row := range rows {
		for _, id := range mailMany2manyIDs(row["subtype_ids"]) {
			if xmlid := mailSubtypeXMLID(t, side, exec, id); xmlid != "" {
				xmlids = append(xmlids, xmlid)
			}
		}
	}
	sort.Strings(xmlids)
	return xmlids
}

// mailMany2manyIDs reads the ids from a JSON-RPC many2many value (a list of
// ids).
func mailMany2manyIDs(value interface{}) []int64 {
	list, ok := value.([]interface{})
	if !ok {
		return nil
	}
	ids := make([]int64, 0, len(list))
	for _, item := range list {
		if id, ok := item.(float64); ok {
			ids = append(ids, int64(id))
		}
	}
	return ids
}

// mailMany2oneID reads the id from a JSON-RPC many2one pair ([id, name]);
// absent relations decode to false.
func mailMany2oneID(value interface{}) int64 {
	pair, ok := value.([]interface{})
	if !ok || len(pair) == 0 {
		return 0
	}
	if id, ok := pair[0].(float64); ok {
		return int64(id)
	}
	return 0
}

func mailMany2oneName(value interface{}) string {
	pair, ok := value.([]interface{})
	if !ok || len(pair) < 2 || pair[1] == nil {
		return ""
	}
	return fmt.Sprint(pair[1])
}

// mailInt extracts an integer from a JSON-RPC result, where numbers decode to
// float64.
func mailInt(t *testing.T, side, label string, value interface{}) int64 {
	t.Helper()
	switch typed := value.(type) {
	case float64:
		return int64(typed)
	case int64:
		return typed
	case int:
		return int64(typed)
	}
	t.Fatalf("%s: %s = %#v, want an integer", side, label, value)
	return 0
}

// compareMailPostStructure asserts the message_post result shape and the
// stored message fields the reference contract fixes.
func compareMailPostStructure(t *testing.T, scenario string, godo, odoo mailPostView) {
	t.Helper()
	structure := func(view mailPostView) map[string]interface{} {
		// res_id is a per-system record id, so it is compared as "the message
		// points at the ZQ7 partner this side created", not across systems.
		return map[string]interface{}{
			"return_type":    view.returnValueType,
			"model":          view.messageModel,
			"res_id_matches": view.messageResID == view.partnerID,
			"message_type":   view.messageType,
			"body":           view.body,
			"subtype":        view.subtypeXMLID,
			"record_name":    view.recordName,
		}
	}
	reference := Observation{Scenario: scenario, Capability: "MAIL-001", Operation: "execute_kw", Result: structure(odoo)}
	candidate := Observation{Scenario: scenario, Capability: "MAIL-001", Operation: "execute_kw", Result: structure(godo)}
	if err := Compare(reference, candidate, Options{IgnoreErrorMessage: true}); err != nil {
		t.Errorf("%s diverges from the pinned reference:\n%v", scenario, err)
		return
	}
	t.Logf("equivalent: godo matches the pinned Odoo reference for %q", scenario)
}

// compareMailAutoFollow asserts the part of the reference behaviour MAIL-001c
// adds, MAIL-001d completes and MAIL-001e extends: the creating user's partner
// follows the new record linked to the default non-internal subtypes, so the
// follower set, the creator follower's subtype xmlid set and the message author
// are non-empty and equal on both sides. MAIL-001d gives every user a partner
// (core migration 000060) and MAIL-001e gives mail.followers its subtype_ids
// many2many (migration 000002), so all three are compared for equality.
func compareMailAutoFollow(t *testing.T, godo, odoo mailPostView) {
	t.Helper()
	same := func(a, b []string) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	}
	if !same(godo.followersBefore, odoo.followersBefore) {
		t.Errorf("MAIL-001d creator auto-follow before the post: godo=%v reference=%v", godo.followersBefore, odoo.followersBefore)
	}
	if !same(godo.followersAfter, odoo.followersAfter) {
		t.Errorf("MAIL-001d creator auto-follow after the post: godo=%v reference=%v", godo.followersAfter, odoo.followersAfter)
	}
	if !same(godo.followerSubtypesBefore, odoo.followerSubtypesBefore) {
		t.Errorf("MAIL-001e creator follower subtype set before the post: godo=%v reference=%v", godo.followerSubtypesBefore, odoo.followerSubtypesBefore)
	}
	if !same(godo.followerSubtypesAfter, odoo.followerSubtypesAfter) {
		t.Errorf("MAIL-001e creator follower subtype set after the post: godo=%v reference=%v", godo.followerSubtypesAfter, odoo.followerSubtypesAfter)
	}
	if godo.authorName != odoo.authorName {
		t.Errorf("MAIL-001d message author: godo=%q reference=%q", godo.authorName, odoo.authorName)
	}
	t.Logf("equivalent: creator auto-follow matches the pinned reference (before=%v subtypes=%v after=%v subtypes=%v author=%q)",
		godo.followersBefore, godo.followerSubtypesBefore, godo.followersAfter, godo.followerSubtypesAfter, godo.authorName)
}

// compareMailUnlinkCleanup asserts the reference behaviour MAIL-001f adds:
// unlinking a followed record deletes the record's own mail.message and
// mail.followers rows (the reference's mail.thread.unlink), so a search_count
// for its res_id is 0 on both sides. Before the fix godo left the rows behind
// because the mail tables' generic res_id has no foreign key to cascade.
func compareMailUnlinkCleanup(t *testing.T, godo, odoo mailPostView) {
	t.Helper()
	if godo.messageCountAfterUnlink != 0 || odoo.messageCountAfterUnlink != 0 {
		t.Errorf("MAIL-001f mail.message search_count for the unlinked record: godo=%d reference=%d, want 0 on both",
			godo.messageCountAfterUnlink, odoo.messageCountAfterUnlink)
	}
	if godo.followerCountAfterUnlink != 0 || odoo.followerCountAfterUnlink != 0 {
		t.Errorf("MAIL-001f mail.followers search_count for the unlinked record: godo=%d reference=%d, want 0 on both",
			godo.followerCountAfterUnlink, odoo.followerCountAfterUnlink)
	}
	t.Logf("equivalent: unlink removed the record's thread on both sides (mail.message=%d/%d mail.followers=%d/%d)",
		godo.messageCountAfterUnlink, odoo.messageCountAfterUnlink, godo.followerCountAfterUnlink, odoo.followerCountAfterUnlink)
}

// compareMailNotifications asserts the MAIL-001c contract: message_post creates
// one mail.notification row per follower subscribed to the message's subtype,
// with the author excluded. The row count, the recipient partner set and the
// notification_type are compared for equality; the author name and the is_read
// / read_date pair are compared per row, and each side's recipients are checked
// not to contain the message author.
//
// notification_status is the one recorded divergence: the reference then tries
// to deliver an e-mail to each recipient and stamps the outcome, and the pinned
// reference has no reachable outgoing mail server, so its rows read "exception"
// (failure_type "mail_smtp", failure_reason "Connection refused"). godo does not
// send e-mail -- an explicit exclusion -- so it leaves the reference's initial
// status "ready" on every row. That difference is logged, not hidden.
func compareMailNotifications(t *testing.T, godo, odoo mailPostView) {
	t.Helper()
	same := func(a, b []string) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	}
	if godo.notificationCount != odoo.notificationCount {
		t.Errorf("MAIL-001c mail.notification count: godo=%d reference=%d", godo.notificationCount, odoo.notificationCount)
	}
	if godo.notificationCount != 2 || odoo.notificationCount != 2 {
		t.Errorf("MAIL-001c mail.notification count: godo=%d reference=%d, want 2 on both (one per subscribed follower, the two ZQ7 followers; the author is not notified)",
			godo.notificationCount, odoo.notificationCount)
	}
	if !same(godo.notificationPartners, odoo.notificationPartners) {
		t.Errorf("MAIL-001c mail.notification recipients: godo=%v reference=%v", godo.notificationPartners, odoo.notificationPartners)
	}
	if !same(godo.notificationTypes, odoo.notificationTypes) {
		t.Errorf("MAIL-001c mail.notification notification_type: godo=%v reference=%v", godo.notificationTypes, odoo.notificationTypes)
	}
	for _, ty := range godo.notificationTypes {
		if ty != mailNotificationTypeEmail {
			t.Errorf("MAIL-001c godo notification_type = %q, want %q (followers with no user inbox preference are notified by e-mail)", ty, mailNotificationTypeEmail)
		}
	}
	for _, name := range godo.notificationPartners {
		if name == godo.authorName {
			t.Errorf("MAIL-001c godo mail.notification includes the message author %q", name)
		}
	}
	for _, name := range odoo.notificationPartners {
		if name == odoo.authorName {
			t.Errorf("MAIL-001c reference mail.notification includes the message author %q", name)
		}
	}
	if godo.authorName != odoo.authorName {
		t.Errorf("MAIL-001c message author: godo=%q reference=%q", godo.authorName, odoo.authorName)
	}
	if !same(godo.notificationAuthorNames, odoo.notificationAuthorNames) {
		t.Errorf("MAIL-001c mail.notification author_id: godo=%v reference=%v", godo.notificationAuthorNames, odoo.notificationAuthorNames)
	}
	for i, read := range godo.notificationIsRead {
		if !read {
			t.Errorf("MAIL-001c godo mail.notification row %d is_read = false, want true (the reference marks a delivered e-mail notification read)", i)
		}
		if !godo.notificationHasReadDate[i] {
			t.Errorf("MAIL-001c godo mail.notification row %d has no read_date, want one when is_read is true", i)
		}
	}
	// godo does not send e-mail, so every row keeps the reference's initial
	// status; the reference has always stamped a delivery outcome by the time
	// message_post returns.
	for _, s := range godo.notificationStatuses {
		if s != mailNotificationStatusReady {
			t.Errorf("MAIL-001c godo notification_status = %q, want %q", s, mailNotificationStatusReady)
		}
	}
	for _, s := range odoo.notificationStatuses {
		if s == mailNotificationStatusReady {
			t.Errorf("MAIL-001c reference notification_status = %q, want the e-mail delivery outcome the reference stamps", s)
		}
	}
	t.Logf("equivalent: mail.notification matches the pinned reference (count=%d recipients=%v type=%v author=%v is_read=%v read_date=%v)",
		godo.notificationCount, godo.notificationPartners, godo.notificationTypes, godo.notificationAuthorNames, godo.notificationIsRead, godo.notificationHasReadDate)
	t.Logf("recorded divergence: mail.notification notification_status godo=%v reference=%v (godo sends no e-mail; the reference stamps the delivery outcome and has no reachable outgoing mail server)",
		godo.notificationStatuses, odoo.notificationStatuses)
}
