package rest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/api/middleware"
	"github.com/buya-v/godo/internal/attachment"
	"github.com/buya-v/godo/internal/db"
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
	"github.com/buya-v/godo/internal/testutil"
	"github.com/gin-gonic/gin"
)

// irAttachmentRegistry returns a private registry holding ir.attachment with
// the field set of modules/base/models/ir_attachment_model.go. Neither the real
// base models (blank import) nor these fixture models may go into the global
// registry: the base models break other tests here whose fixture tables lack
// their columns (TestUATPartnerManagement, TestReportEndpoints,
// TestAPI_ResponsePayloadFiltering_*), and an ir.attachment whose company_id
// (or a fixture model's) points at an unregistered res.company makes a later
// registry rebuild fail
// (TestModuleLifecycleAPI) -- both measured. The masking under test is keyed by
// model name, not by the registry entry.
func irAttachmentRegistry(t *testing.T) *registry.Registry {
	t.Helper()
	reg := registry.NewRegistry()
	f := func(name, typ, label string, readonly bool, relation string) *registry.Field {
		return registry.NewField(name, typ, label, false, readonly, true, relation, "", "", "", nil)
	}
	fields := map[string]*registry.Field{
		"id":           f("id", "integer", "ID", true, ""),
		"name":         registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"type":         f("type", "selection", "Type", false, "").SetSelection("url", "URL", "binary", "File"),
		"res_model":    f("res_model", "char", "Resource Model", false, ""),
		"res_id":       f("res_id", "integer", "Resource ID", false, ""),
		"res_field":    f("res_field", "char", "Resource Field", false, ""),
		"datas":        f("datas", "binary", "File Content", false, ""),
		"url":          f("url", "char", "URL", false, ""),
		"store_fname":  f("store_fname", "char", "Stored Filename", false, ""),
		"file_size":    f("file_size", "integer", "File Size", false, ""),
		"mimetype":     f("mimetype", "char", "Mime Type", false, ""),
		"checksum":     f("checksum", "char", "Checksum", false, ""),
		"description":  f("description", "text", "Description", false, ""),
		"company_id":   f("company_id", "many2one", "Organisation", false, "res.company"),
		"public":       f("public", "boolean", "Is Public", false, ""),
		"access_token": f("access_token", "char", "Access Token", false, ""),
		"create_date":  f("create_date", "datetime", "Created on", true, ""),
		"write_date":   f("write_date", "datetime", "Last Updated on", true, ""),
		"create_uid":   f("create_uid", "many2one", "Created by", true, "res.users"),
		"write_uid":    f("write_uid", "many2one", "Last Updated by", true, "res.users"),
	}
	if err := reg.Register(registry.NewModel("ir.attachment", "ir_attachment", "Attachment", "", fields)); err != nil {
		t.Fatalf("register ir.attachment: %v", err)
	}
	return reg
}

// attachmentRulesFixture: a real model with a company_id column, two
// Organisations, three parent records (visible, in the other Organisation,
// hidden by an ir.rule), a reader (read ACL only) and a writer (full ACL), both
// members of orgA only, and one attachment on each parent.
type attachmentRulesFixture struct {
	pool                                       *db.Pool
	service                                    *security.Service
	reg                                        *registry.Registry
	model                                      string
	suffix                                     string
	reader, writer                             int64
	deleter                                    int64 // read+unlink, no write, on the parent model
	visibleID, otherOrgID, ruleHiddenID        int64
	attVisible, attOtherOrg, attRuleHidden     int64
	contentVisible, contentOther, contentRuled string
	attachmentModelID                          int64
}

func setupAttachmentRulesFixture(t *testing.T) *attachmentRulesFixture {
	t.Helper()
	_, pool := setupTestRouter(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d_%d", time.Now().UnixNano(), testutil.UniqueID())
	model := "x.attr_" + suffix
	table := "x_attr_" + suffix
	// A private registry: models registered here never reach the global one,
	// whose later rebuild (TestModuleLifecycleAPI) rejects a fixture model
	// whose company_id points at an unregistered res.company.
	f := &attachmentRulesFixture{pool: pool, reg: irAttachmentRegistry(t), model: model, suffix: suffix}

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("fixture: %v", err)
		}
	}

	var orgA, orgB int64
	must(pool.QueryRow(ctx, "INSERT INTO res_company (name, active) VALUES ($1, TRUE) RETURNING id", "attr_a_"+suffix).Scan(&orgA))
	must(pool.QueryRow(ctx, "INSERT INTO res_company (name, active) VALUES ($1, TRUE) RETURNING id", "attr_b_"+suffix).Scan(&orgB))

	_, _ = pool.Exec(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", table))
	_, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TABLE %s (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		company_id INTEGER,
		create_date TIMESTAMP DEFAULT NOW(),
		write_date TIMESTAMP DEFAULT NOW()
	)`, table))
	must(err)
	{
		must(registry.GetRegistry().Register(registry.NewModel(model, table, "Attachment Rules Fixture", "", map[string]*registry.Field{
			"id":   registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
			"name": registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		})))
		must(f.reg.Register(registry.NewModel(model, table, "Attachment Rules Fixture", "", map[string]*registry.Field{
			"id":         registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
			"name":       registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
			"company_id": registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", nil),
		})))
	}
	must(pool.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s (name, company_id) VALUES ('visible', $1) RETURNING id", table), orgA).Scan(&f.visibleID))
	must(pool.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s (name, company_id) VALUES ('other org', $1) RETURNING id", table), orgB).Scan(&f.otherOrgID))
	must(pool.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s (name, company_id) VALUES ('rule hidden', $1) RETURNING id", table), orgA).Scan(&f.ruleHiddenID))

	var modelID int64
	must(pool.QueryRow(ctx, "INSERT INTO ir_model (model, name, state) VALUES ($1, $2, 'manual') RETURNING id", model, model).Scan(&modelID))

	// ir.attachment itself: the reader gets read on it so the access_token
	// test exercises a caller who may read attachments through the ORM.
	createdAttachmentModel := false
	if err := pool.QueryRow(ctx, "SELECT id FROM ir_model WHERE model = 'ir.attachment' LIMIT 1").Scan(&f.attachmentModelID); err != nil {
		must(pool.QueryRow(ctx, "INSERT INTO ir_model (model, name, state) VALUES ('ir.attachment', 'Attachment', 'base') RETURNING id").Scan(&f.attachmentModelID))
		createdAttachmentModel = true
	}

	// newUser: read on both models always; write/create on the parent model
	// when write; unlink on the parent model when unlink; unlink on
	// ir.attachment when attUnlink.
	newUser := func(role string, write, unlink, attUnlink bool) (int64, int64) {
		var uid, gid int64
		must(pool.QueryRow(ctx,
			"INSERT INTO res_users (name, login, password, active, is_superuser, company_id, lang, tz) VALUES ($1,$2,'x',TRUE,FALSE,$3,'en_US','UTC') RETURNING id",
			"Attachment "+role, "attr_"+role+"_"+suffix, orgA).Scan(&uid))
		must(pool.QueryRow(ctx, "INSERT INTO res_groups (name, comment) VALUES ($1, 'attachment security') RETURNING id", "attr_"+role+"_"+suffix).Scan(&gid))
		_, err := pool.Exec(ctx, "INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)", uid, gid)
		must(err)
		_, err = pool.Exec(ctx,
			"INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active) VALUES ($1,$2,$3,TRUE,$4,$4,$5,TRUE)",
			"attr_access_"+role+"_"+suffix, modelID, gid, write, unlink)
		must(err)
		_, err = pool.Exec(ctx,
			"INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active) VALUES ($1,$2,$3,TRUE,FALSE,FALSE,$4,TRUE)",
			"attr_att_access_"+role+"_"+suffix, f.attachmentModelID, gid, attUnlink)
		must(err)
		return uid, gid
	}
	var readerGroup, writerGroup, deleterGroup int64
	f.reader, readerGroup = newUser("reader", false, false, false)
	f.writer, writerGroup = newUser("writer", true, true, false)
	// Isolates the write-on-parent requirement of delete: it has every other
	// permission delete checks (unlink on the parent model and on
	// ir.attachment), and no record rule applies to its group.
	f.deleter, deleterGroup = newUser("deleter", false, true, true)

	f.service = security.NewService(pool)
	must(f.service.SetUserOrganisations(ctx, f.reader, []int64{orgA}))
	must(f.service.SetUserOrganisations(ctx, f.writer, []int64{orgA}))
	must(f.service.SetUserOrganisations(ctx, f.deleter, []int64{orgA}))

	// Both groups see every record of the model except ruleHidden.
	var ruleID int64
	must(pool.QueryRow(ctx,
		"INSERT INTO ir_rule (name, model_id, domain_force, groups, active, global) VALUES ($1,$2,$3,$4,TRUE,FALSE) RETURNING id",
		"attr_rule_"+suffix, modelID, fmt.Sprintf(`[["id", "!=", %d]]`, f.ruleHiddenID), []int32{int32(readerGroup), int32(writerGroup)}).Scan(&ruleID))
	_, err = pool.Exec(ctx, "INSERT INTO rule_group_rel (rule_id, group_id) VALUES ($1, $2), ($1, $3)", ruleID, readerGroup, writerGroup)
	must(err)
	must(f.service.LoadAccessRights(ctx))
	must(f.service.LoadRecordRules(ctx))

	attachment.InitAttachmentService(pool, t.TempDir(), false)
	svc := attachment.GetAttachmentServiceOrNil()
	seed := func(resID int64, content string) int64 {
		id, err := svc.Create(ctx, &attachment.Attachment{
			Name: "file_" + content + ".txt", Type: "binary", ResModel: model, ResID: resID,
			Datas: []byte(content), Mimetype: "text/plain",
		})
		must(err)
		return id
	}
	f.contentVisible = "visible_" + suffix
	f.contentOther = "otherorg_" + suffix
	f.contentRuled = "rulehidden_" + suffix
	f.attVisible = seed(f.visibleID, f.contentVisible)
	f.attOtherOrg = seed(f.otherOrgID, f.contentOther)
	f.attRuleHidden = seed(f.ruleHiddenID, f.contentRuled)

	t.Cleanup(func() {
		clean := context.Background()
		_, _ = pool.Exec(clean, "DELETE FROM ir_attachment WHERE res_model = $1 OR name LIKE $2", model, "%"+suffix+"%")
		_, _ = pool.Exec(clean, "DELETE FROM ir_rule WHERE id = $1", ruleID)
		_, _ = pool.Exec(clean, "DELETE FROM ir_model_access WHERE group_id = ANY($1)", []int64{readerGroup, writerGroup, deleterGroup})
		_, _ = pool.Exec(clean, "DELETE FROM ir_model WHERE id = $1", modelID)
		if createdAttachmentModel {
			_, _ = pool.Exec(clean, "DELETE FROM ir_model WHERE id = $1", f.attachmentModelID)
		}
		_, _ = pool.Exec(clean, "DELETE FROM res_groups WHERE id = ANY($1)", []int64{readerGroup, writerGroup, deleterGroup})
		_, _ = pool.Exec(clean, "DELETE FROM res_users WHERE id = ANY($1)", []int64{f.reader, f.writer, f.deleter})
		_, _ = pool.Exec(clean, fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", table))
	})
	return f
}

// engine is the production middleware chain for one caller (0 = anonymous).
func (f *attachmentRulesFixture) engine(uid int64) *gin.Engine {
	return f.engineWith(uid, f.reg)
}

func (f *attachmentRulesFixture) engineWith(uid int64, reg *registry.Registry) *gin.Engine {
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set("uid", uid)
		c.Next()
	})
	engine.Use(middleware.SecurityMiddleware(f.service, f.pool))
	router := NewRouter(engine, f.pool, reg)
	router.SetupRoutes()
	return engine
}

func (f *attachmentRulesFixture) attachmentExists(t *testing.T, id int64) bool {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(), "SELECT COUNT(*) FROM ir_attachment WHERE id = $1", id).Scan(&n); err != nil {
		t.Fatalf("count attachment: %v", err)
	}
	return n == 1
}

// TestAttachmentReadDeniedWhenParentHiddenByRecordRule: a record rule hides
// the parent, so the attachment's metadata and its content answer 404 exactly
// like an id that does not exist; the attachment of a readable parent is
// served.
func TestAttachmentReadDeniedWhenParentHiddenByRecordRule(t *testing.T) {
	f := setupAttachmentRulesFixture(t)
	reader := f.engine(f.reader)

	w := serve(reader, http.MethodGet, fmt.Sprintf("/api/v1/attachments/%d", f.attVisible), nil)
	if w.Code != http.StatusOK {
		t.Fatalf("readable parent metadata: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	w = serve(reader, http.MethodGet, fmt.Sprintf("/api/v1/attachments/%d/download", f.attVisible), nil)
	if w.Code != http.StatusOK || w.Body.String() != f.contentVisible {
		t.Fatalf("readable parent download: expected 200 with content, got %d: %s", w.Code, w.Body.String())
	}

	missing := serve(reader, http.MethodGet, "/api/v1/attachments/2147483000", nil)
	for _, path := range []string{
		fmt.Sprintf("/api/v1/attachments/%d", f.attRuleHidden),
		fmt.Sprintf("/api/v1/attachments/%d/download", f.attRuleHidden),
	} {
		w := serve(reader, http.MethodGet, path, nil)
		if w.Code != http.StatusNotFound {
			t.Errorf("%s with rule-hidden parent: expected 404, got %d: %s", path, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), f.contentRuled) {
			t.Errorf("%s leaked the rule-hidden attachment", path)
		}
		if w.Body.String() != missing.Body.String() {
			t.Errorf("%s answer differs from a missing id (%q vs %q): existence revealed", path, w.Body.String(), missing.Body.String())
		}
	}
}

// TestAttachmentDownloadDeniedAcrossOrganisations: a member of orgA only
// cannot fetch, by id, a file attached to an orgB record.
func TestAttachmentDownloadDeniedAcrossOrganisations(t *testing.T) {
	f := setupAttachmentRulesFixture(t)
	reader := f.engine(f.reader)

	w := serve(reader, http.MethodGet, fmt.Sprintf("/api/v1/attachments/%d/download", f.attVisible), nil)
	if w.Code != http.StatusOK || w.Body.String() != f.contentVisible {
		t.Fatalf("same-Organisation download: expected 200 with content, got %d: %s", w.Code, w.Body.String())
	}
	for _, path := range []string{
		fmt.Sprintf("/api/v1/attachments/%d/download", f.attOtherOrg),
		fmt.Sprintf("/api/v1/attachments/%d", f.attOtherOrg),
	} {
		w := serve(reader, http.MethodGet, path, nil)
		if w.Code != http.StatusNotFound {
			t.Errorf("%s of another Organisation's record: expected 404, got %d: %s", path, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), f.contentOther) {
			t.Errorf("%s leaked another Organisation's file", path)
		}
	}
}

// TestAttachmentListOmitsHiddenParents: listing the attachments of a parent
// the caller cannot read (record rule or Organisation) answers 404 and leaks
// no file; a readable parent lists its own attachment.
func TestAttachmentListOmitsHiddenParents(t *testing.T) {
	f := setupAttachmentRulesFixture(t)
	reader := f.engine(f.reader)

	w := serve(reader, http.MethodGet, fmt.Sprintf("/api/v1/%s/%d/attachments", f.model, f.visibleID), nil)
	if w.Code != http.StatusOK {
		t.Fatalf("readable parent list: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp struct {
		Records []map[string]interface{} `json:"records"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("parse list: %v", err)
	}
	if len(resp.Records) != 1 || int64(resp.Records[0]["id"].(float64)) != f.attVisible {
		t.Fatalf("readable parent list: expected exactly attachment %d, got %s", f.attVisible, w.Body.String())
	}

	for name, parent := range map[string]int64{"rule-hidden": f.ruleHiddenID, "other-Organisation": f.otherOrgID} {
		w := serve(reader, http.MethodGet, fmt.Sprintf("/api/v1/%s/%d/attachments", f.model, parent), nil)
		if w.Code != http.StatusNotFound {
			t.Errorf("%s parent list: expected 404, got %d: %s", name, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "file_") {
			t.Errorf("%s parent list leaked attachments: %s", name, w.Body.String())
		}
	}
}

// TestAttachmentDeleteDeniedWhenParentHidden: a caller with full ACL on the
// parent model cannot delete the file of a record a rule hides from them, or
// of another Organisation's record (404, row kept); a caller without write on
// the parent -- even one holding unlink on the parent model and on
// ir.attachment -- cannot delete a visible record's file (403, row kept); the
// writer deletes a visible record's file.
func TestAttachmentDeleteDeniedWhenParentHidden(t *testing.T) {
	f := setupAttachmentRulesFixture(t)
	writer := f.engine(f.writer)
	reader := f.engine(f.reader)

	for name, id := range map[string]int64{"rule-hidden": f.attRuleHidden, "other-Organisation": f.attOtherOrg} {
		w := serve(writer, http.MethodDelete, fmt.Sprintf("/api/v1/attachments/%d", id), nil)
		if w.Code != http.StatusNotFound {
			t.Errorf("delete %s parent's file: expected 404, got %d: %s", name, w.Code, w.Body.String())
		}
		if !f.attachmentExists(t, id) {
			t.Errorf("delete %s parent's file removed the row", name)
		}
	}

	w := serve(reader, http.MethodDelete, fmt.Sprintf("/api/v1/attachments/%d", f.attVisible), nil)
	if w.Code != http.StatusForbidden {
		t.Errorf("reader (no write on parent) delete: expected 403, got %d: %s", w.Code, w.Body.String())
	}
	if !f.attachmentExists(t, f.attVisible) {
		t.Fatalf("reader delete removed the row")
	}

	// Unlink on the parent model and on ir.attachment, the parent visible, but
	// no write on the parent: still refused (403, the parent is visible).
	deleter := f.engine(f.deleter)
	w = serve(deleter, http.MethodGet, fmt.Sprintf("/api/v1/attachments/%d", f.attVisible), nil)
	if w.Code != http.StatusOK {
		t.Fatalf("deleter must see the visible parent's file (fixture check): got %d: %s", w.Code, w.Body.String())
	}
	w = serve(deleter, http.MethodDelete, fmt.Sprintf("/api/v1/attachments/%d", f.attVisible), nil)
	if w.Code != http.StatusForbidden {
		t.Errorf("deleter (unlink but no write on parent) delete: expected 403, got %d: %s", w.Code, w.Body.String())
	}
	if !f.attachmentExists(t, f.attVisible) {
		t.Fatalf("deleter (no write on parent) delete removed the row")
	}

	w = serve(writer, http.MethodDelete, fmt.Sprintf("/api/v1/attachments/%d", f.attVisible), nil)
	if w.Code != http.StatusOK {
		t.Fatalf("writer delete of a visible record's file: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if f.attachmentExists(t, f.attVisible) {
		t.Errorf("writer delete answered 200 but the row is still there")
	}
}

// TestAttachmentAccessTokenNotReadable: ir_attachment.access_token is a share
// secret. A caller with read on ir.attachment gets "" for it on every ORM read
// path (REST GET, search_read with and without a field list, operations.Read),
// cannot use it as a search oracle and cannot sort or group on it. The share
// link itself keeps working: it is checked by a direct lookup, not the ORM.
func TestAttachmentAccessTokenNotReadable(t *testing.T) {
	f := setupAttachmentRulesFixture(t)
	ctx := context.Background()
	reg := f.reg
	var token string
	if err := f.pool.QueryRow(ctx, "SELECT access_token FROM ir_attachment WHERE id = $1", f.attVisible).Scan(&token); err != nil || token == "" {
		t.Fatalf("fixture: attachment %d has no stored access_token (%v)", f.attVisible, err)
	}

	reader := f.engineWith(f.reader, reg)
	assertNoToken := func(label, body string) {
		t.Helper()
		if strings.Contains(body, token) {
			t.Errorf("%s returned the access_token: %s", label, body)
		}
	}

	w := serve(reader, http.MethodGet, fmt.Sprintf("/api/v1/ir.attachment/%d", f.attVisible), nil)
	if w.Code != http.StatusOK {
		t.Fatalf("REST GET ir.attachment: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "file_"+f.contentVisible) {
		t.Fatalf("REST GET did not return the record (name missing): %s", w.Body.String())
	}
	assertNoToken("REST GET ir.attachment", w.Body.String())

	for _, body := range []string{
		fmt.Sprintf(`{"domain": [["id", "=", %d]], "fields": ["name", "access_token"]}`, f.attVisible),
		fmt.Sprintf(`{"domain": [["id", "=", %d]]}`, f.attVisible),
	} {
		w := serve(reader, http.MethodPost, "/api/v1/ir.attachment/search_read", []byte(body))
		if w.Code != http.StatusOK {
			t.Fatalf("search_read %s: expected 200, got %d: %s", body, w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), "file_"+f.contentVisible) {
			t.Fatalf("search_read %s did not return the record: %s", body, w.Body.String())
		}
		assertNoToken("search_read "+body, w.Body.String())
	}

	records, err := operations.Read(ctx, f.pool, reg, "ir.attachment", "ir_attachment", []int64{f.attVisible}, []string{"name", "access_token"})
	if err != nil || len(records) != 1 {
		t.Fatalf("operations.Read: %v (%d records)", err, len(records))
	}
	if got := records[0]["access_token"]; got != "" {
		t.Errorf("operations.Read access_token = %v, want \"\"", got)
	}

	// A leaf on access_token must not filter: the right token and a wrong one
	// select the same rows, so the domain is no lookup oracle.
	scope := dom.Domain{[]interface{}{"res_model", "=", f.model}}
	right, err := operations.Search(ctx, f.pool, "ir.attachment", "ir_attachment",
		append(append(dom.Domain{}, scope...), []interface{}{"access_token", "=", token}), 0, 0, "")
	if err != nil {
		t.Fatalf("search on access_token: %v", err)
	}
	wrong, err := operations.Search(ctx, f.pool, "ir.attachment", "ir_attachment",
		append(append(dom.Domain{}, scope...), []interface{}{"access_token", "=", "not-the-token"}), 0, 0, "")
	if err != nil {
		t.Fatalf("search on access_token: %v", err)
	}
	if len(right) != len(wrong) || len(right) != 3 {
		t.Errorf("access_token leaf filtered the search: right token %v, wrong token %v (want the same 3 rows)", right, wrong)
	}

	if _, err := operations.Search(ctx, f.pool, "ir.attachment", "ir_attachment", scope, 0, 0, "access_token asc"); err == nil {
		t.Errorf("ordering by access_token was accepted")
	}
	if _, _, err := operations.ReadGroup(ctx, f.pool, "ir.attachment", "ir_attachment", []interface{}(scope), []string{"access_token"}, nil, "", 0, 0); err == nil {
		t.Errorf("grouping by access_token was accepted")
	}
	if _, _, err := operations.ReadGroup(ctx, f.pool, "ir.attachment", "ir_attachment", []interface{}(scope), []string{"res_model"}, map[string]string{"access_token": "max"}, "", 0, 0); err == nil {
		t.Errorf("aggregating access_token was accepted")
	}

	// The share link still works for an anonymous caller holding the token.
	anon := f.engine(0)
	w = serve(anon, http.MethodGet, fmt.Sprintf("/api/v1/attachments/%d/download?access_token=%s", f.attVisible, token), nil)
	if w.Code != http.StatusOK || w.Body.String() != f.contentVisible {
		t.Errorf("share link with the token: expected 200 with content, got %d: %s", w.Code, w.Body.String())
	}
	w = serve(anon, http.MethodGet, fmt.Sprintf("/api/v1/attachments/%d/download?access_token=wrong", f.attVisible), nil)
	if w.Code == http.StatusOK {
		t.Errorf("share link with a wrong token was served")
	}
}

// TestAttachmentParentlessRequiresOwnership: an attachment with no parent
// record is readable and deletable only by the user who created it (plus the
// model ACL on ir.attachment); another user with the same ACL gets 404.
func TestAttachmentParentlessRequiresOwnership(t *testing.T) {
	f := setupAttachmentRulesFixture(t)
	ctx := context.Background()
	svc := attachment.GetAttachmentServiceOrNil()
	content := "parentless_" + f.suffix
	id, err := svc.Create(ctx, &attachment.Attachment{
		Name: "file_" + content + ".txt", Type: "binary", Datas: []byte(content), Mimetype: "text/plain", CreateUID: f.writer,
	})
	if err != nil {
		t.Fatalf("create parentless attachment: %v", err)
	}
	// Both users get unlink on ir.attachment so only ownership separates them.
	if _, err := f.pool.Exec(ctx, "UPDATE ir_model_access SET perm_unlink = TRUE WHERE model_id = $1 AND name LIKE $2", f.attachmentModelID, "attr_att_access_%_"+f.suffix); err != nil {
		t.Fatalf("grant unlink: %v", err)
	}
	if err := f.service.LoadAccessRights(ctx); err != nil {
		t.Fatalf("reload access: %v", err)
	}

	reader := f.engine(f.reader)
	for _, req := range []struct{ method, path string }{
		{http.MethodGet, fmt.Sprintf("/api/v1/attachments/%d", id)},
		{http.MethodGet, fmt.Sprintf("/api/v1/attachments/%d/download", id)},
		{http.MethodDelete, fmt.Sprintf("/api/v1/attachments/%d", id)},
	} {
		w := serve(reader, req.method, req.path, nil)
		if w.Code != http.StatusNotFound {
			t.Errorf("non-owner %s %s: expected 404, got %d: %s", req.method, req.path, w.Code, w.Body.String())
		}
	}
	if !f.attachmentExists(t, id) {
		t.Fatalf("non-owner delete removed the parentless attachment")
	}

	owner := f.engine(f.writer)
	w := serve(owner, http.MethodGet, fmt.Sprintf("/api/v1/attachments/%d/download", id), nil)
	if w.Code != http.StatusOK || w.Body.String() != content {
		t.Fatalf("owner download: expected 200 with content, got %d: %s", w.Code, w.Body.String())
	}
	w = serve(owner, http.MethodDelete, fmt.Sprintf("/api/v1/attachments/%d", id), nil)
	if w.Code != http.StatusOK || f.attachmentExists(t, id) {
		t.Fatalf("owner delete: expected 200 and the row gone, got %d: %s", w.Code, w.Body.String())
	}
}
