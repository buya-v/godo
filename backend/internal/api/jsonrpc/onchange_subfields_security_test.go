package jsonrpc

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
	"github.com/buya-v/godo/internal/testutil"
)

// Onchange many2one subfields (security-hardening T12).
//
// An onchange whose fields_spec asks a many2one for subfields,
// {"msg_id": {"fields": {"body": {}}}}, answers {"id": ..., "body": ...}.
// Those subfields used to be read as superuser, so onchange on any model the
// caller could open returned any field of any record: a mail.message body of a
// document the caller may not read, a record a rule hides, a record of another
// Organisation, a record of a model the caller holds no read ACL on. The
// subfields are now read with the caller's own context; when that read is
// denied or returns nothing the answer is {id, display_name} only, the label
// the read-side relation labeller already shows.
//
// The fixture is a non-superuser in one Organisation who holds read/write on:
//   - docModel: a rule hides every record named "hidden"; one record lives in
//     another Organisation; field "restricted" is withheld from everyone by a
//     global ir.model.fields.access row.
//   - mail.message: scoped by its parent document (T9).
//   - holderModel: the form the onchange runs on.
// and holds NO ACL on noACLModel.

const t12Secret = "T12-SECRET"

type onchangeSubfieldsFixture struct {
	pool        *db.Pool
	ctx         context.Context
	reg         *registry.Registry
	holderModel string
	docModel    string
	docTable    string
	noACLModel  string
	noACLTable  string
	visibleDoc  int64
	hiddenDoc   int64
	foreignDoc  int64
	noACLRecord int64
	visibleMsg  int64
	hiddenMsg   int64
}

func setupOnchangeSubfields(t *testing.T) *onchangeSubfieldsFixture {
	t.Helper()
	pool := testutil.SharedTestDB(t)
	base := context.Background()
	service := security.NewService(pool)
	f := &onchangeSubfieldsFixture{pool: pool}

	suffix := fmt.Sprintf("%d_%d_%d", os.Getpid(), time.Now().UnixNano(), testutil.UniqueID())
	f.holderModel = "x.t12holder_" + suffix
	f.docModel = "x.t12doc_" + suffix
	f.docTable = "x_t12doc_" + suffix
	f.noACLModel = "x.t12noacl_" + suffix
	f.noACLTable = "x_t12noacl_" + suffix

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

	var companyID, otherCompanyID, groupID, userID, otherUserID, ruleID int64
	var createdModels []string
	t.Cleanup(func() {
		clean := context.Background()
		_, _ = pool.Exec(clean, "DELETE FROM mail_message WHERE model = $1", f.docModel)
		_, _ = pool.Exec(clean, "DELETE FROM ir_rule WHERE id = $1", ruleID)
		_, _ = pool.Exec(clean, "DELETE FROM ir_model_access WHERE group_id = $1", groupID)
		for _, model := range createdModels {
			_, _ = pool.Exec(clean, "DELETE FROM ir_model_fields_access WHERE model_id IN (SELECT id FROM ir_model WHERE model = $1)", model)
			_, _ = pool.Exec(clean, "DELETE FROM ir_model WHERE model = $1", model)
		}
		_, _ = pool.Exec(clean, fmt.Sprintf("DROP TABLE IF EXISTS %s", f.docTable))
		_, _ = pool.Exec(clean, fmt.Sprintf("DROP TABLE IF EXISTS %s", f.noACLTable))
		_, _ = pool.Exec(clean, "DELETE FROM res_groups WHERE id = $1", groupID)
		_, _ = pool.Exec(clean, "DELETE FROM res_users WHERE id IN ($1, $2)", userID, otherUserID)
		_, _ = pool.Exec(clean, "DELETE FROM res_company WHERE id IN ($1, $2)", companyID, otherCompanyID)
	})

	scan(&companyID, "INSERT INTO res_company (name, active) VALUES ($1, TRUE) RETURNING id", "t12_a_"+suffix)
	scan(&otherCompanyID, "INSERT INTO res_company (name, active) VALUES ($1, TRUE) RETURNING id", "t12_b_"+suffix)
	scan(&userID,
		"INSERT INTO res_users (name, login, password, active, is_superuser, company_id, lang, tz) VALUES ($1,$2,'x',TRUE,FALSE,$3,'en_US','UTC') RETURNING id",
		"T12 User", "t12_user_"+suffix, companyID)
	scan(&otherUserID,
		"INSERT INTO res_users (name, login, password, active, is_superuser, company_id, lang, tz) VALUES ($1,$2,'x',TRUE,FALSE,$3,'en_US','UTC') RETURNING id",
		"T12 Other", "t12_other_"+suffix, companyID)
	if err := service.SetUserOrganisations(base, userID, []int64{companyID}); err != nil {
		t.Fatal(err)
	}
	scan(&groupID, "INSERT INTO res_groups (name, comment) VALUES ($1, 't12') RETURNING id", "t12_group_"+suffix)
	exec("INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)", userID, groupID)

	modelID := func(model string) int64 {
		var id int64
		if err := pool.QueryRow(base, "SELECT id FROM ir_model WHERE model = $1", model).Scan(&id); err == nil {
			return id
		}
		scan(&id, "INSERT INTO ir_model (model, name, state) VALUES ($1, $1, 'manual') RETURNING id", model)
		createdModels = append(createdModels, model)
		return id
	}
	grant := func(model string) {
		exec("INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active) VALUES ($1,$2,$3,TRUE,TRUE,TRUE,TRUE,TRUE)",
			"t12_access_"+model+"_"+suffix, modelID(model), groupID)
	}

	for _, table := range []string{f.docTable, f.noACLTable} {
		exec(fmt.Sprintf(`CREATE TABLE %s (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			secret TEXT,
			restricted TEXT,
			company_id INTEGER,
			create_date TIMESTAMP DEFAULT NOW(),
			write_date TIMESTAMP DEFAULT NOW()
		)`, table))
	}

	recordFields := func() map[string]*registry.Field {
		return map[string]*registry.Field{
			"name":       registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
			"secret":     registry.NewField("secret", "text", "Secret", false, false, true, "", "", "", "", nil),
			"restricted": registry.NewField("restricted", "text", "Restricted", false, false, true, "", "", "", "", nil),
			"company_id": registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", nil),
		}
	}
	docDef := registry.NewModel(f.docModel, f.docTable, "T12 document", "", recordFields())
	noACLDef := registry.NewModel(f.noACLModel, f.noACLTable, "T12 no-ACL record", "", recordFields())
	// The parent-document scope resolves a message's parent model through the
	// global registry, as the server does; register the document there too.
	if err := registry.GetRegistry().Register(docDef); err != nil {
		t.Fatal(err)
	}
	messageDef := registry.NewModel("mail.message", "mail_message", "Messages", "", map[string]*registry.Field{
		"body":        registry.NewField("body", "html", "Body", false, false, true, "", "", "", "", nil),
		"model":       registry.NewField("model", "char", "Model", false, false, true, "", "", "", "", nil),
		"res_id":      registry.NewField("res_id", "integer", "Record", false, false, true, "", "", "", "", nil),
		"record_name": registry.NewField("record_name", "char", "Record Name", false, false, true, "", "", "", "", nil),
	})
	holderDef := registry.NewModel(f.holderModel, "", "T12 holder", "", map[string]*registry.Field{
		"doc_id":   registry.NewField("doc_id", "many2one", "Document", false, false, true, f.docModel, "", "", "", nil),
		"msg_id":   registry.NewField("msg_id", "many2one", "Message", false, false, true, "mail.message", "", "", "", nil),
		"noacl_id": registry.NewField("noacl_id", "many2one", "No ACL", false, false, true, f.noACLModel, "", "", "", nil),
	})
	f.reg = registry.NewRegistry()
	for _, model := range []*registry.Model{docDef, noACLDef, messageDef, holderDef} {
		if err := f.reg.Register(model); err != nil {
			t.Fatalf("register %s: %v", model.Name(), err)
		}
	}

	grant(f.docModel)
	grant(f.holderModel)
	grant("mail.message")
	modelID(f.noACLModel) // known model, no ACL row for the caller's group

	insertRecord := func(table, name string, company int64) int64 {
		var id int64
		scan(&id, fmt.Sprintf("INSERT INTO %s (name, secret, restricted, company_id) VALUES ($1, $2, $3, $4) RETURNING id", table),
			name, t12Secret+"-"+name, t12Secret+"-restricted-"+name, company)
		return id
	}
	f.visibleDoc = insertRecord(f.docTable, "visible", companyID)
	f.hiddenDoc = insertRecord(f.docTable, "hidden", companyID)
	f.foreignDoc = insertRecord(f.docTable, "foreign", otherCompanyID)
	f.noACLRecord = insertRecord(f.noACLTable, "noacl", companyID)

	message := func(resID int64, body string) int64 {
		var id int64
		scan(&id, "INSERT INTO mail_message (model, res_id, body, message_type, create_uid) VALUES ($1, $2, $3, 'comment', $4) RETURNING id",
			f.docModel, resID, body, otherUserID)
		return id
	}
	f.visibleMsg = message(f.visibleDoc, "visible body")
	f.hiddenMsg = message(f.hiddenDoc, t12Secret+" hidden body")

	scan(&ruleID,
		"INSERT INTO ir_rule (name, model_id, domain_force, groups, active, global) VALUES ($1,$2,$3,$4,TRUE,FALSE) RETURNING id",
		"t12 hides hidden", modelID(f.docModel), `[["name", "!=", "hidden"]]`, []int32{int32(groupID)})
	exec("INSERT INTO rule_group_rel (rule_id, group_id) VALUES ($1, $2)", ruleID, groupID)
	exec(`INSERT INTO ir_model_fields_access (model_id, field_name, group_id, perm_read, perm_write, perm_create, active)
		VALUES ($1, 'restricted', NULL, FALSE, FALSE, FALSE, TRUE)`, modelID(f.docModel))

	if err := service.Reload(base); err != nil {
		t.Fatalf("security reload: %v", err)
	}

	ctx := security.WithSecurityService(base, service)
	ctx = security.WithUserID(ctx, userID)
	ctx = env.WithEnv(ctx, env.New(ctx, pool, userID).WithOrganisation(companyID))
	f.ctx = ctx
	return f
}

// onchange runs the JSON-RPC onchange of holderModel with field set to id and
// fields_spec {field: {fields: {<subfields>: {}}}}, and returns the object the
// answer carries for field.
func (f *onchangeSubfieldsFixture) onchange(t *testing.T, field string, id int64, subfields ...string) map[string]interface{} {
	t.Helper()
	sub := map[string]interface{}{}
	for _, name := range subfields {
		sub[name] = map[string]interface{}{}
	}
	result, err := executeModelCall(f.ctx, f.pool, f.reg, nil, nil, modelCall{
		Model:  f.holderModel,
		Method: "onchange",
		Args: []interface{}{
			[]interface{}{},
			map[string]interface{}{field: float64(id)},
			[]interface{}{field},
			map[string]interface{}{field: map[string]interface{}{"fields": sub}},
		},
		Kwargs: map[string]interface{}{},
	})
	if err != nil {
		t.Fatalf("onchange %s=%d: %v", field, id, err)
	}
	raw, _ := json.Marshal(result)
	envelope, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("onchange answered %T %s, want an envelope", result, raw)
	}
	values, _ := envelope["value"].(map[string]interface{})
	object, ok := values[field].(map[string]interface{})
	if !ok {
		t.Fatalf("onchange %s answered %s, want an object", field, raw)
	}
	return object
}

// requireLabelOnly asserts the answer for a target the caller may not read is
// {id, display_name} at most, and that no secret value appears anywhere in it.
func requireLabelOnly(t *testing.T, label string, object map[string]interface{}, id int64, wantName string) {
	t.Helper()
	raw, _ := json.Marshal(object)
	if strings.Contains(string(raw), t12Secret) {
		t.Fatalf("%s: onchange leaked a field of an unreadable target: %s", label, raw)
	}
	for key := range object {
		if key != "id" && key != "display_name" {
			t.Errorf("%s: onchange answered key %q for an unreadable target: %s", label, key, raw)
		}
	}
	if got, _ := many2oneID(object["id"]); got != id {
		t.Errorf("%s: id = %v, want %d", label, object["id"], id)
	}
	if wantName != "" && object["display_name"] != wantName {
		t.Errorf("%s: display_name = %v, want %q", label, object["display_name"], wantName)
	}
}

// THREAT (leak): a record hidden by a record rule, by the Organisation scope or
// by the parent-document scope must not leak its fields through onchange
// subfields. Each case first proves the caller's own ORM read withholds it.
func TestOnchangeMany2oneSubfieldsRespectRecordRules(t *testing.T) {
	f := setupOnchangeSubfields(t)

	t.Run("parent scope: message of a hidden document", func(t *testing.T) {
		if _, err := operations.Read(f.ctx, f.pool, f.reg, "mail.message", "mail_message", []int64{f.hiddenMsg}, []string{"body"}); err == nil {
			t.Fatal("precondition: the caller's read of the hidden message must be denied")
		}
		object := f.onchange(t, "msg_id", f.hiddenMsg, "body")
		requireLabelOnly(t, "hidden message", object, f.hiddenMsg, "")
		if _, present := object["body"]; present {
			t.Fatalf("hidden message body returned: %v", object)
		}
	})

	t.Run("record rule: hidden document", func(t *testing.T) {
		if _, err := operations.Read(f.ctx, f.pool, f.reg, f.docModel, f.docTable, []int64{f.hiddenDoc}, []string{"secret"}); err == nil {
			t.Fatal("precondition: the caller's read of the rule-hidden document must be denied")
		}
		object := f.onchange(t, "doc_id", f.hiddenDoc, "display_name", "secret", "name")
		// The label is the one relationLabels shows on read: name only.
		requireLabelOnly(t, "rule-hidden document", object, f.hiddenDoc, "hidden")
	})

	t.Run("organisation: document of another Organisation", func(t *testing.T) {
		rows, err := operations.Read(f.ctx, f.pool, f.reg, f.docModel, f.docTable, []int64{f.foreignDoc}, []string{"secret"})
		if err == nil && len(rows) != 0 {
			t.Fatalf("precondition: the caller's read of another Organisation's document returned %v", rows)
		}
		object := f.onchange(t, "doc_id", f.foreignDoc, "display_name", "secret")
		requireLabelOnly(t, "foreign document", object, f.foreignDoc, "foreign")
	})
}

// THREAT (authz): a model the caller holds no read ACL on must not answer its
// fields through onchange subfields.
func TestOnchangeMany2oneSubfieldsRespectModelAccess(t *testing.T) {
	f := setupOnchangeSubfields(t)

	if err := operations.RequireModelAccess(f.ctx, f.noACLModel, security.PermRead); err == nil {
		t.Fatal("precondition: the caller must hold no read ACL on the target model")
	}
	object := f.onchange(t, "noacl_id", f.noACLRecord, "display_name", "secret", "name")
	requireLabelOnly(t, "no-ACL target", object, f.noACLRecord, "noacl")
}

// THREAT (partial-failure): a target the caller may read still answers its
// requested subfields, so forms keep working; a field the caller's field
// access withholds is omitted.
func TestOnchangeMany2oneStillLabelsReadableTarget(t *testing.T) {
	f := setupOnchangeSubfields(t)

	object := f.onchange(t, "doc_id", f.visibleDoc, "display_name", "secret", "restricted")
	if object["display_name"] != "visible" {
		t.Errorf("display_name = %v, want %q (%v)", object["display_name"], "visible", object)
	}
	if object["secret"] != t12Secret+"-visible" {
		t.Errorf("secret = %v, want %q (%v)", object["secret"], t12Secret+"-visible", object)
	}
	if _, present := object["restricted"]; present {
		t.Errorf("a field withheld by field access was returned: %v", object)
	}
	if _, present := object["name"]; present {
		t.Errorf("name was not requested but returned: %v", object)
	}

	message := f.onchange(t, "msg_id", f.visibleMsg, "body")
	if message["body"] != "visible body" {
		t.Errorf("readable message body = %v, want %q (%v)", message["body"], "visible body", message)
	}
}
