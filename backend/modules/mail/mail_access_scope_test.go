package mail

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/models"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
	"github.com/buya-v/godo/internal/testutil"

	// ir.attachment is a base model; the attachment threats read it through
	// the global registry exactly as the REST and JSON-RPC layers do.
	_ "github.com/buya-v/godo/modules/base/models"
)

// mailScopeFixture is a non-superuser who may read and write two document
// models: parentModel, where a record rule hides every record named "hidden",
// and roParentModel, which the caller may read but not write. The caller holds
// every ACL on mail.message, mail.followers, mail.activity and ir.attachment,
// so anything the tests see withheld is withheld by the parent-document scope,
// not by a missing model ACL.
type mailScopeFixture struct {
	pool          *db.Pool
	ctx           context.Context
	suCtx         context.Context
	userID        int64
	otherUserID   int64
	partnerID     int64
	parentModel   string
	parentTable   string
	visibleID     int64
	hiddenID      int64
	roParentModel string
	roParentTable string
	roID          int64
}

func setupMailScope(t *testing.T) *mailScopeFixture {
	t.Helper()
	pool := testutil.SharedTestDB(t)
	base := context.Background()
	service := security.NewService(pool)
	f := &mailScopeFixture{pool: pool}

	suffix := fmt.Sprintf("%d_%d_%d", os.Getpid(), time.Now().UnixNano(), testutil.UniqueID())
	f.parentModel = "x.mailscope_" + suffix
	f.parentTable = "x_mailscope_" + suffix
	f.roParentModel = "x.mailscope_ro_" + suffix
	f.roParentTable = "x_mailscope_ro_" + suffix

	exec := func(sql string, args ...interface{}) {
		t.Helper()
		if _, err := pool.Exec(base, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	scan := func(dest interface{}, sql string, args ...interface{}) {
		t.Helper()
		if err := pool.QueryRow(base, sql, args...).Scan(dest); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}

	var companyID, groupID int64
	scan(&companyID, "INSERT INTO res_company (name, active) VALUES ($1, TRUE) RETURNING id", "mailscope_"+suffix)
	scan(&f.partnerID, "INSERT INTO res_partner (name) VALUES ($1) RETURNING id", "mailscope partner "+suffix)
	scan(&f.userID,
		"INSERT INTO res_users (name, login, password, active, is_superuser, company_id, lang, tz) VALUES ($1,$2,'x',TRUE,FALSE,$3,'en_US','UTC') RETURNING id",
		"Mailscope User", "mailscope_user_"+suffix, companyID)
	scan(&f.otherUserID,
		"INSERT INTO res_users (name, login, password, active, is_superuser, company_id, lang, tz) VALUES ($1,$2,'x',TRUE,FALSE,$3,'en_US','UTC') RETURNING id",
		"Mailscope Other", "mailscope_other_"+suffix, companyID)
	if err := service.SetUserOrganisations(base, f.userID, []int64{companyID}); err != nil {
		t.Fatal(err)
	}
	scan(&groupID, "INSERT INTO res_groups (name, comment) VALUES ($1, 'mail scope') RETURNING id", "mailscope_group_"+suffix)
	exec("INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)", f.userID, groupID)

	var createdModels []string
	modelID := func(model string) int64 {
		var id int64
		err := pool.QueryRow(base, "SELECT id FROM ir_model WHERE model = $1", model).Scan(&id)
		if err == nil {
			return id
		}
		scan(&id, "INSERT INTO ir_model (model, name, state) VALUES ($1, $1, 'manual') RETURNING id", model)
		createdModels = append(createdModels, model)
		return id
	}
	grant := func(model string, write bool) {
		exec("INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active) VALUES ($1,$2,$3,TRUE,$4,$4,$4,TRUE)",
			"mailscope_access_"+model+"_"+suffix, modelID(model), groupID, write)
	}

	for _, table := range []string{f.parentTable, f.roParentTable} {
		exec(fmt.Sprintf(`CREATE TABLE %s (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			company_id INTEGER,
			create_date TIMESTAMP DEFAULT NOW(),
			write_date TIMESTAMP DEFAULT NOW()
		)`, table))
	}
	for model, table := range map[string]string{f.parentModel: f.parentTable, f.roParentModel: f.roParentTable} {
		if err := registry.GetRegistry().Register(registry.NewModel(model, table, "Mail scope document", "", map[string]*registry.Field{
			"id":         registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
			"name":       registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
			"company_id": registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", nil),
		})); err != nil {
			t.Fatal(err)
		}
	}
	grant(f.parentModel, true)
	grant(f.roParentModel, false)
	for _, model := range []string{"mail.message", "mail.followers", "mail.activity", "ir.attachment"} {
		grant(model, true)
	}

	scan(&f.visibleID, fmt.Sprintf("INSERT INTO %s (name, company_id) VALUES ('visible', $1) RETURNING id", f.parentTable), companyID)
	scan(&f.hiddenID, fmt.Sprintf("INSERT INTO %s (name, company_id) VALUES ('hidden', $1) RETURNING id", f.parentTable), companyID)
	scan(&f.roID, fmt.Sprintf("INSERT INTO %s (name, company_id) VALUES ('readonly', $1) RETURNING id", f.roParentTable), companyID)

	var ruleID int64
	scan(&ruleID,
		"INSERT INTO ir_rule (name, model_id, domain_force, groups, active, global) VALUES ($1,$2,$3,$4,TRUE,FALSE) RETURNING id",
		"mailscope hides hidden", modelID(f.parentModel), `[["name", "!=", "hidden"]]`, []int32{int32(groupID)})
	exec("INSERT INTO rule_group_rel (rule_id, group_id) VALUES ($1, $2)", ruleID, groupID)

	t.Cleanup(func() {
		clean := context.Background()
		for _, sql := range []string{
			"DELETE FROM mail_message WHERE model IN ($1, $2) OR create_uid IN ($3, $4)",
			"DELETE FROM mail_followers WHERE res_model IN ($1, $2)",
			"DELETE FROM ir_attachment WHERE res_model IN ($1, $2) OR create_uid IN ($3, $4) OR name LIKE 'mailscope_%'",
		} {
			_, _ = pool.Exec(clean, sql, f.parentModel, f.roParentModel, f.userID, f.otherUserID)
		}
		_, _ = pool.Exec(clean, "DELETE FROM ir_rule WHERE id = $1", ruleID)
		_, _ = pool.Exec(clean, "DELETE FROM ir_model_access WHERE group_id = $1", groupID)
		_, _ = pool.Exec(clean, fmt.Sprintf("DROP TABLE IF EXISTS %s", f.parentTable))
		_, _ = pool.Exec(clean, fmt.Sprintf("DROP TABLE IF EXISTS %s", f.roParentTable))
		for _, model := range createdModels {
			_, _ = pool.Exec(clean, "DELETE FROM ir_model WHERE model = $1", model)
		}
		_, _ = pool.Exec(clean, "DELETE FROM res_groups WHERE id = $1", groupID)
		_, _ = pool.Exec(clean, "DELETE FROM res_users WHERE id IN ($1, $2)", f.userID, f.otherUserID)
		_, _ = pool.Exec(clean, "DELETE FROM res_partner WHERE id = $1", f.partnerID)
		_, _ = pool.Exec(clean, "DELETE FROM res_company WHERE id = $1", companyID)
	})

	if err := service.LoadAccessRights(base); err != nil {
		t.Fatal(err)
	}
	if err := service.LoadRecordRules(base); err != nil {
		t.Fatal(err)
	}

	ctx := security.WithSecurityService(base, service)
	ctx = security.WithUserID(ctx, f.userID)
	ctx = env.WithEnv(ctx, env.New(ctx, pool, f.userID).WithOrganisation(companyID))
	f.ctx = ctx
	f.suCtx = security.WithSuperuser(ctx, true)
	return f
}

func (f *mailScopeFixture) message(t *testing.T, model string, resID int64, body string) int64 {
	t.Helper()
	var id int64
	if err := f.pool.QueryRow(context.Background(),
		"INSERT INTO mail_message (model, res_id, body, message_type, create_uid) VALUES ($1, $2, $3, 'comment', $4) RETURNING id",
		model, resID, body, f.otherUserID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *mailScopeFixture) attachment(t *testing.T, name, resModel string, resID, createUID int64) int64 {
	t.Helper()
	var id int64
	model := interface{}(resModel)
	if resModel == "" {
		model = nil
	}
	res := interface{}(resID)
	if resID == 0 {
		res = nil
	}
	if err := f.pool.QueryRow(context.Background(),
		"INSERT INTO ir_attachment (name, res_model, res_id, type, datas, create_uid) VALUES ($1, $2, $3, 'binary', $4, $5) RETURNING id",
		name, model, res, []byte("secret "+name), createUID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func requireMailAccessError(t *testing.T, label string, err error) {
	t.Helper()
	var classified *operations.ClassifiedError
	if !errors.As(err, &classified) || classified.Class != operations.OdooAccessError {
		t.Fatalf("%s: expected %s, got %T %v", label, operations.OdooAccessError, err, err)
	}
}

func sortedIDs(ids []int64) []int64 {
	out := append([]int64(nil), ids...)
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func equalIDs(got, want []int64) bool {
	got, want = sortedIDs(got), sortedIDs(want)
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// A non-follower who cannot read a document must not read its history: the
// search over mail.message drops the messages of the hidden record and keeps
// those of the readable and the read-only ones; the superuser sees all three.
func TestMailMessageSearchHidesMessagesOfUnreadableDocuments(t *testing.T) {
	f := setupMailScope(t)
	visibleMsg := f.message(t, f.parentModel, f.visibleID, "on visible")
	hiddenMsg := f.message(t, f.parentModel, f.hiddenID, "on hidden")
	roMsg := f.message(t, f.roParentModel, f.roID, "on read-only")
	domain := []interface{}{"|", []interface{}{"model", "=", f.parentModel}, []interface{}{"model", "=", f.roParentModel}}

	ids, err := operations.Search(f.ctx, f.pool, "mail.message", "mail_message", domain, 0, 0, "id asc")
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if !equalIDs(ids, []int64{visibleMsg, roMsg}) {
		t.Fatalf("search = %v, want only %v (hidden message %d must not appear)", ids, []int64{visibleMsg, roMsg}, hiddenMsg)
	}

	// Same filter on the search_read shape the chatter uses.
	ids, err = operations.Search(f.ctx, f.pool, "mail.message", "mail_message",
		[]interface{}{[]interface{}{"model", "=", f.parentModel}, []interface{}{"res_id", "=", f.hiddenID}}, 100, 0, "id desc")
	if err != nil {
		t.Fatalf("chatter search: %v", err)
	}
	if len(ids) != 0 {
		t.Fatalf("chatter search of the hidden record = %v, want none", ids)
	}

	suIDs, err := operations.Search(f.suCtx, f.pool, "mail.message", "mail_message", domain, 0, 0, "")
	if err != nil {
		t.Fatalf("superuser search: %v", err)
	}
	if !equalIDs(suIDs, []int64{visibleMsg, hiddenMsg, roMsg}) {
		t.Fatalf("superuser search = %v, want all three", suIDs)
	}
}

// Reading a message by id must not bypass the search filter.
func TestMailMessageReadByIdDeniedForUnreadableDocument(t *testing.T) {
	f := setupMailScope(t)
	visibleMsg := f.message(t, f.parentModel, f.visibleID, "on visible")
	hiddenMsg := f.message(t, f.parentModel, f.hiddenID, "hidden body")
	reg := registry.GetRegistry()

	rows, err := operations.Read(f.ctx, f.pool, reg, "mail.message", "mail_message", []int64{hiddenMsg}, []string{"body"})
	if err == nil {
		t.Fatalf("read of a message on a hidden document succeeded: %v", rows)
	}
	requireMailAccessError(t, "read hidden", err)

	// A mixed batch is refused as a whole, as for a record rule.
	if _, err := operations.Read(f.ctx, f.pool, reg, "mail.message", "mail_message", []int64{visibleMsg, hiddenMsg}, []string{"body"}); err == nil {
		t.Fatal("mixed read succeeded")
	} else {
		requireMailAccessError(t, "mixed read", err)
	}

	rows, err = operations.Read(f.ctx, f.pool, reg, "mail.message", "mail_message", []int64{visibleMsg}, []string{"body"})
	if err != nil || len(rows) != 1 || rows[0]["body"] != "on visible" {
		t.Fatalf("read visible = %v, %v", rows, err)
	}
	if _, err := operations.Read(f.suCtx, f.pool, reg, "mail.message", "mail_message", []int64{hiddenMsg}, []string{"body"}); err != nil {
		t.Fatalf("superuser read hidden: %v", err)
	}
}

// Writing or deleting a message needs a writable parent: a hidden one is
// refused, a read-only one is refused, and a message may not be moved onto a
// hidden document.
func TestMailMessageWriteDeniedForUnreadableDocument(t *testing.T) {
	f := setupMailScope(t)
	visibleMsg := f.message(t, f.parentModel, f.visibleID, "on visible")
	hiddenMsg := f.message(t, f.parentModel, f.hiddenID, "hidden body")
	roMsg := f.message(t, f.roParentModel, f.roID, "read-only body")
	reg := registry.GetRegistry()
	base := context.Background()

	bodyOf := func(id int64) string {
		var body string
		if err := f.pool.QueryRow(base, "SELECT body FROM mail_message WHERE id = $1", id).Scan(&body); err != nil {
			t.Fatal(err)
		}
		return body
	}

	err := operations.Write(f.ctx, f.pool, reg, nil, nil, "mail.message", "mail_message", []int64{hiddenMsg}, map[string]interface{}{"body": "defaced"})
	requireMailAccessError(t, "write hidden", err)
	if got := bodyOf(hiddenMsg); got != "hidden body" {
		t.Fatalf("hidden message body = %q after a refused write", got)
	}
	err = operations.Write(f.ctx, f.pool, reg, nil, nil, "mail.message", "mail_message", []int64{roMsg}, map[string]interface{}{"body": "defaced"})
	requireMailAccessError(t, "write on read-only parent", err)
	if got := bodyOf(roMsg); got != "read-only body" {
		t.Fatalf("read-only parent's message body = %q after a refused write", got)
	}

	err = operations.Unlink(f.ctx, f.pool, reg, nil, "mail.message", "mail_message", []int64{hiddenMsg})
	requireMailAccessError(t, "unlink hidden", err)
	err = operations.Unlink(f.ctx, f.pool, reg, nil, "mail.message", "mail_message", []int64{roMsg})
	requireMailAccessError(t, "unlink on read-only parent", err)
	var count int
	if err := f.pool.QueryRow(base, "SELECT count(*) FROM mail_message WHERE id IN ($1, $2)", hiddenMsg, roMsg).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("%d of 2 protected messages survive a refused unlink", count)
	}

	// Moving a visible message onto the hidden document is refused; run it in
	// a transaction the way the API layers do so the refusal rolls back.
	tx, err := f.pool.Begin(base)
	if err != nil {
		t.Fatal(err)
	}
	err = operations.Write(f.ctx, f.pool.WithTx(tx), reg, nil, nil, "mail.message", "mail_message", []int64{visibleMsg}, map[string]interface{}{"res_id": f.hiddenID})
	_ = tx.Rollback(base)
	requireMailAccessError(t, "move onto hidden", err)

	// A generic create of a message on the hidden document is refused too.
	tx, err = f.pool.Begin(base)
	if err != nil {
		t.Fatal(err)
	}
	_, err = operations.Create(f.ctx, f.pool.WithTx(tx), reg, nil, nil, "mail.message", "mail_message",
		map[string]interface{}{"model": f.parentModel, "res_id": f.hiddenID, "body": "injected", "message_type": "comment"})
	_ = tx.Rollback(base)
	requireMailAccessError(t, "create on hidden", err)

	if err := operations.Write(f.ctx, f.pool, reg, nil, nil, "mail.message", "mail_message", []int64{visibleMsg}, map[string]interface{}{"body": "edited"}); err != nil {
		t.Fatalf("write visible: %v", err)
	}
	if err := operations.Unlink(f.ctx, f.pool, reg, nil, "mail.message", "mail_message", []int64{visibleMsg}); err != nil {
		t.Fatalf("unlink visible: %v", err)
	}
}

// Follower lists of a hidden record must not reveal who follows it.
func TestMailFollowersHiddenForUnreadableDocument(t *testing.T) {
	f := setupMailScope(t)
	base := context.Background()
	follower := func(resID int64) int64 {
		var id int64
		if err := f.pool.QueryRow(base, "INSERT INTO mail_followers (res_model, res_id, partner_id) VALUES ($1, $2, $3) RETURNING id",
			f.parentModel, resID, f.partnerID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	visibleFollower := follower(f.visibleID)
	hiddenFollower := follower(f.hiddenID)

	ids, err := operations.Search(f.ctx, f.pool, "mail.followers", "mail_followers",
		[]interface{}{[]interface{}{"res_model", "=", f.parentModel}}, 0, 0, "id asc")
	if err != nil {
		t.Fatalf("search followers: %v", err)
	}
	if !equalIDs(ids, []int64{visibleFollower}) {
		t.Fatalf("followers = %v, want only %d (hidden follower %d leaked)", ids, visibleFollower, hiddenFollower)
	}
	count, err := operations.Count(f.ctx, f.pool, "mail.followers", "mail_followers",
		[]interface{}{[]interface{}{"res_model", "=", f.parentModel}})
	if err != nil || count != 1 {
		t.Fatalf("follower count = %d, %v; want 1", count, err)
	}
	_, err = operations.Read(f.ctx, f.pool, registry.GetRegistry(), "mail.followers", "mail_followers", []int64{hiddenFollower}, []string{"res_id"})
	requireMailAccessError(t, "read hidden follower", err)

	// Subscribing someone to the hidden record through a generic create is a
	// write on that record and is refused.
	tx, err := f.pool.Begin(base)
	if err != nil {
		t.Fatal(err)
	}
	_, err = operations.Create(f.ctx, f.pool.WithTx(tx), registry.GetRegistry(), nil, nil, "mail.followers", "mail_followers",
		map[string]interface{}{"res_model": f.parentModel, "res_id": f.hiddenID, "partner_id": f.partnerID})
	_ = tx.Rollback(base)
	requireMailAccessError(t, "create follower on hidden", err)
}

// search_count, pagination and read_group must count only visible rows.
func TestMailMessageCountMatchesVisibleRows(t *testing.T) {
	f := setupMailScope(t)
	var visible []int64
	for i := 0; i < 3; i++ {
		visible = append(visible, f.message(t, f.parentModel, f.visibleID, fmt.Sprintf("visible %d", i)))
	}
	for i := 0; i < 4; i++ {
		f.message(t, f.parentModel, f.hiddenID, fmt.Sprintf("hidden %d", i))
	}
	domain := []interface{}{[]interface{}{"model", "=", f.parentModel}}

	count, err := operations.Count(f.ctx, f.pool, "mail.message", "mail_message", domain)
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 3 {
		t.Fatalf("search_count = %d, want 3 visible messages", count)
	}
	exists, err := operations.Exists(f.ctx, f.pool, "mail.message", "mail_message",
		[]interface{}{[]interface{}{"model", "=", f.parentModel}, []interface{}{"res_id", "=", f.hiddenID}})
	if err != nil || exists {
		t.Fatalf("exists on the hidden record = %v, %v; want false", exists, err)
	}

	page1, err := operations.Search(f.ctx, f.pool, "mail.message", "mail_message", domain, 2, 0, "id asc")
	if err != nil {
		t.Fatal(err)
	}
	page2, err := operations.Search(f.ctx, f.pool, "mail.message", "mail_message", domain, 2, 2, "id asc")
	if err != nil {
		t.Fatal(err)
	}
	if !equalIDs(append(page1, page2...), visible) || len(page1) != 2 || len(page2) != 1 {
		t.Fatalf("pages = %v + %v, want the 3 visible messages %v split 2+1", page1, page2, visible)
	}

	groups, total, err := operations.ReadGroup(f.ctx, f.pool, "mail.message", "mail_message", domain, []string{"res_id"}, map[string]string{}, "", 0, 0)
	if err != nil {
		t.Fatalf("read_group: %v", err)
	}
	if total != 1 || len(groups) != 1 {
		t.Fatalf("read_group = %v (total %d), want one group for the visible record", groups, total)
	}
	if fmt.Sprint(groups[0]["res_id_count"]) != "3" {
		t.Fatalf("read_group count = %v, want 3", groups[0]["res_id_count"])
	}

	suCount, err := operations.Count(f.suCtx, f.pool, "mail.message", "mail_message", domain)
	if err != nil || suCount != 7 {
		t.Fatalf("superuser count = %d, %v; want 7", suCount, err)
	}
}

// The generic ir.attachment routes (REST /api/v1/ir.attachment/*, JSON-RPC
// search_read/read) go through operations.Search and Read: an attachment of a
// hidden record, or someone else's parentless upload, must not come back.
func TestGenericAttachmentReadHidesHiddenParents(t *testing.T) {
	f := setupMailScope(t)
	onVisible := f.attachment(t, "mailscope_visible", f.parentModel, f.visibleID, f.otherUserID)
	onHidden := f.attachment(t, "mailscope_hidden", f.parentModel, f.hiddenID, f.otherUserID)
	ownLoose := f.attachment(t, "mailscope_own", "", 0, f.userID)
	otherLoose := f.attachment(t, "mailscope_other", "", 0, f.otherUserID)
	domain := []interface{}{[]interface{}{"name", "like", "mailscope_%"}}
	reg := registry.GetRegistry()

	ids, err := operations.Search(f.ctx, f.pool, "ir.attachment", "ir_attachment", domain, 0, 0, "id asc")
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if !equalIDs(ids, []int64{onVisible, ownLoose}) {
		t.Fatalf("attachments = %v, want %v (hidden-parent %d and other's upload %d must not appear)", ids, []int64{onVisible, ownLoose}, onHidden, otherLoose)
	}
	count, err := operations.Count(f.ctx, f.pool, "ir.attachment", "ir_attachment", domain)
	if err != nil || count != 2 {
		t.Fatalf("count = %d, %v; want 2", count, err)
	}

	for label, id := range map[string]int64{"hidden parent": onHidden, "other's upload": otherLoose} {
		rows, err := operations.Read(f.ctx, f.pool, reg, "ir.attachment", "ir_attachment", []int64{id}, []string{"datas"})
		if err == nil {
			t.Fatalf("read datas of %s succeeded: %v", label, rows)
		}
		requireMailAccessError(t, "read "+label, err)
	}
	rows, err := operations.Read(f.ctx, f.pool, reg, "ir.attachment", "ir_attachment", []int64{onVisible, ownLoose}, []string{"name"})
	if err != nil || len(rows) != 2 {
		t.Fatalf("read visible attachments = %v, %v", rows, err)
	}
	suIDs, err := operations.Search(f.suCtx, f.pool, "ir.attachment", "ir_attachment", domain, 0, 0, "")
	if err != nil || len(suIDs) != 4 {
		t.Fatalf("superuser search = %v, %v; want all 4", suIDs, err)
	}
}

// generate_access_token mints the share-link secret: it needs a writable
// parent (or, for a parentless attachment, to be its creator).
func TestGenerateAccessTokenRequiresWritableParent(t *testing.T) {
	f := setupMailScope(t)
	reg := registry.GetRegistry()
	if err := models.RegisterMethods(f.pool, reg); err != nil {
		t.Fatalf("register methods: %v", err)
	}
	onVisible := f.attachment(t, "mailscope_tok_visible", f.parentModel, f.visibleID, f.otherUserID)
	onHidden := f.attachment(t, "mailscope_tok_hidden", f.parentModel, f.hiddenID, f.otherUserID)
	onReadOnly := f.attachment(t, "mailscope_tok_ro", f.roParentModel, f.roID, f.otherUserID)
	ownLoose := f.attachment(t, "mailscope_tok_own", "", 0, f.userID)
	otherLoose := f.attachment(t, "mailscope_tok_other", "", 0, f.otherUserID)

	tokenOf := func(id int64) string {
		var token *string
		if err := f.pool.QueryRow(context.Background(), "SELECT access_token FROM ir_attachment WHERE id = $1", id).Scan(&token); err != nil {
			t.Fatal(err)
		}
		if token == nil {
			return ""
		}
		return *token
	}

	for label, id := range map[string]int64{"hidden parent": onHidden, "read-only parent": onReadOnly, "other's upload": otherLoose} {
		_, err := operations.Call(f.ctx, f.pool, reg, "ir.attachment", "generate_access_token", []int64{id}, nil, nil)
		requireMailAccessError(t, "token for "+label, err)
		if tokenOf(id) != "" {
			t.Fatalf("a refused generate_access_token still stored a token on the %s attachment", label)
		}
	}
	// A batch with one forbidden id mints nothing.
	_, err := operations.Call(f.ctx, f.pool, reg, "ir.attachment", "generate_access_token", []int64{onVisible, onHidden}, nil, nil)
	requireMailAccessError(t, "mixed batch", err)
	if tokenOf(onVisible) != "" {
		t.Fatal("a refused batch stored a token on its permitted attachment")
	}

	result, err := operations.Call(f.ctx, f.pool, reg, "ir.attachment", "generate_access_token", []int64{onVisible, ownLoose}, nil, nil)
	if err != nil {
		t.Fatalf("token for writable parent and own upload: %v", err)
	}
	if tokens, ok := result.([]interface{}); !ok || len(tokens) != 2 || tokenOf(onVisible) == "" || tokenOf(ownLoose) == "" {
		t.Fatalf("tokens = %v", result)
	}
	if _, err := operations.Call(f.suCtx, f.pool, reg, "ir.attachment", "generate_access_token", []int64{onHidden}, nil, nil); err != nil {
		t.Fatalf("superuser token for hidden parent: %v", err)
	}
}
