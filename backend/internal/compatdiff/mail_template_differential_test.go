package compatdiff

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"
)

// MAIL-002d: mail.template placeholder rendering.
//
// The reference's mail.thread.message_post_with_source renders a mail.template
// onto a record and posts the result. The reference renders mail.template's
// subject with the inline-template engine ({{ object.field }} placeholders)
// and its body_html with QWeb by default; QWeb rendering is an accepted
// exclusion (user decision 2026-09-14, recorded for reports in TECH-004), so
// godo implements only the placeholder engine.
//
// This scenario drives both sides through message_post_with_source and
// compares the rendered subject and body of the posted message. The reference's
// default QWeb body engine leaves a bare inline {{ object.field }} literal
// (measured: _has_unsafe_expression_template_qweb is false for a simple
// placeholder, so _render_template_qweb_regex only substitutes t-out), so the
// body template each side stores uses the syntax its engine renders -- t-out on
// the reference, {{ }} on godo -- and the comparison is of the rendered result,
// which is the compatibility contract. godo additionally refuses a template
// whose render_engine is qweb with a clear error naming the exclusion.
//
// Every record this scenario creates carries a ZQ7 prefix and is deleted before
// the run ends. The reference's settings, groups, companies, currencies,
// pricelists and installed modules are never touched.

const mailTemplateModel = "mail.template"

type mailTemplateView struct {
	// The stored template sources differ by engine: the reference's body uses
	// its QWeb t-out form, godo's uses the inline {{ }} form.
	subjectSource string
	bodySource    string
	bodyEngine    string

	renderedSubject string
	renderedBody    string
	messageType     string
	subtypeXMLID    string

	// Godo-only: the error from posting a template whose render_engine is qweb.
	qwebError string

	partnerID  int64
	templateID int64
	xmlidID    int64
}

func TestDifferentialMailTemplateRender(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	// Mail lives in the apps reference database (godo_ref_apps), not the base
	// one: mail.followers is not installed in godo_ref.
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	version, err := pinnedReferenceVersion(refURL)
	if err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping mail template differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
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

	godoView := runMailTemplateScenario(t, "godo", h.godoExecuteKW, cleanupHarness.godoExecuteKW, unique, false)
	odooView := runMailTemplateScenario(t, "odoo", h.odooExecuteKW, cleanupHarness.odooExecuteKW, unique, true)

	compareMailTemplateRender(t, godoView, odooView)
	compareMailTemplateQWebExclusion(t, godoView)
}

// runMailTemplateScenario creates a ZQ7 partner, creates a mail.template whose
// subject and body use field placeholders, resolves it as the source_ref,
// posts it onto the partner through message_post_with_source, and reads the
// resulting mail.message. reference selects the reference's engine-specific
// body syntax and the xmlid source_ref that side needs.
func runMailTemplateScenario(t *testing.T, side string, exec, cleanupExec mailExecutor, unique string, reference bool) mailTemplateView {
	t.Helper()

	name := unique + " Partner"
	email := unique + "@example.com"

	created, class, err := exec(t, "res.partner", "create", []interface{}{map[string]interface{}{
		"name":  name,
		"email": email,
	}}, nil)
	if err != nil || class != nil {
		t.Fatalf("%s: create ZQ7 partner failed: err=%v class=%+v", side, err, class)
	}
	partnerID := mailInt(t, side, "res.partner.create", created)

	view := mailTemplateView{partnerID: partnerID, subjectSource: "ZQ7 tpl subject {{ object.name }}"}
	if reference {
		view.bodyEngine = "qweb"
		view.bodySource = `<p>ZQ7 tpl body <t t-out="object.name"/> (<t t-out="object.email"/>)</p>`
	} else {
		view.bodyEngine = "inline_template"
		view.bodySource = `<p>ZQ7 tpl body {{ object.name }} ({{ object.email }})</p>`
	}

	modelID := mailResPartnerModelID(t, side, exec)

	values := map[string]interface{}{
		"name":      unique + " Template",
		"model_id":  modelID,
		"subject":   view.subjectSource,
		"body_html": view.bodySource,
	}
	if !reference {
		values["model"] = "res.partner"
		values["render_engine"] = "inline_template"
	}
	created, class, err = exec(t, mailTemplateModel, "create", []interface{}{values}, nil)
	if err != nil || class != nil {
		t.Fatalf("%s: create ZQ7 mail.template failed: err=%v class=%+v", side, err, class)
	}
	view.templateID = mailInt(t, side, "mail.template.create", created)

	// The reference resolves a source_ref to a mail.template through
	// ir.model.data; godo accepts the template id directly.
	var sourceRef interface{} = view.templateID
	if reference {
		xmlidName := fmt.Sprintf("zq7_tpl_%d", time.Now().UnixNano())
		created, class, err = exec(t, mailIRModelData, "create", []interface{}{map[string]interface{}{
			"module": "zq7",
			"name":   xmlidName,
			"model":  mailTemplateModel,
			"res_id": view.templateID,
		}}, nil)
		if err != nil || class != nil {
			t.Fatalf("%s: create ZQ7 ir.model.data failed: err=%v class=%+v", side, err, class)
		}
		view.xmlidID = mailInt(t, side, "ir.model.data.create", created)
		sourceRef = "zq7." + xmlidName
	}

	// Register cleanup as soon as the partner exists so a failure below still
	// removes every ZQ7 row. Messages are removed first, then the template and
	// its xmlid, then the partner.
	t.Cleanup(func() {
		mailDeleteThreadMessages(t, side, cleanupExec, partnerID)
		if view.templateID != 0 {
			if _, class, err := cleanupExec(t, mailTemplateModel, "unlink", []interface{}{[]interface{}{view.templateID}}, nil); err != nil || class != nil {
				t.Logf("%s cleanup: unlink mail.template %d failed: err=%v class=%+v", side, view.templateID, err, class)
			}
		}
		if view.xmlidID != 0 {
			if _, class, err := cleanupExec(t, mailIRModelData, "unlink", []interface{}{[]interface{}{view.xmlidID}}, nil); err != nil || class != nil {
				t.Logf("%s cleanup: unlink ir.model.data %d failed: err=%v class=%+v", side, view.xmlidID, err, class)
			}
		}
		if _, class, err := cleanupExec(t, "res.partner", "unlink", []interface{}{[]interface{}{partnerID}}, nil); err != nil || class != nil {
			t.Logf("%s cleanup: reference refused to unlink partner %d (err=%v class=%+v); archiving", side, partnerID, err, class)
			if _, class, err := cleanupExec(t, "res.partner", "write", []interface{}{[]interface{}{partnerID}, map[string]interface{}{"active": false}}, nil); err != nil || class != nil {
				t.Logf("%s cleanup: archive partner %d failed: err=%v class=%+v", side, partnerID, err, class)
			}
		}
	})

	if _, class, err := exec(t, "res.partner", "message_post_with_source", []interface{}{[]interface{}{partnerID}, sourceRef}, nil); err != nil || class != nil {
		t.Fatalf("%s: message_post_with_source failed: err=%v class=%+v", side, err, class)
	}

	view.renderedSubject, view.renderedBody, view.messageType, view.subtypeXMLID =
		mailPostedTemplateMessage(t, side, exec, partnerID)

	// Godo-only guard: a template that asks for the excluded QWeb engine must
	// fail loudly instead of posting an unrendered body.
	if !reference {
		view.qwebError = mailGodoQWebTemplateError(t, side, exec, cleanupExec, partnerID, unique, modelID)
	}
	return view
}

// mailPostedTemplateMessage returns the subject, body, message_type and subtype
// xmlid of the one message posted for the partner with a non-empty subject.
func mailPostedTemplateMessage(t *testing.T, side string, exec mailExecutor, partnerID int64) (subject, body, messageType, subtypeXMLID string) {
	t.Helper()
	domain := []interface{}{
		[]interface{}{"model", "=", "res.partner"},
		[]interface{}{"res_id", "=", partnerID},
	}
	result, class, err := exec(t, mailMessageModel, "search_read", []interface{}{domain}, map[string]interface{}{
		"fields": []interface{}{"subject", "body", "message_type", "subtype_id"},
	})
	if err != nil || class != nil {
		t.Fatalf("%s: read mail.message for %d failed: err=%v class=%+v", side, partnerID, err, class)
	}
	for _, row := range asRecordList(t, side+" mail.message search_read", result) {
		if strings.TrimSpace(fmt.Sprint(row["subject"])) == "" || row["subject"] == false {
			continue
		}
		return fmt.Sprint(row["subject"]), fmt.Sprint(row["body"]), fmt.Sprint(row["message_type"]),
			mailSubtypeXMLID(t, side, exec, mailMany2oneID(row["subtype_id"]))
	}
	t.Fatalf("%s: no posted template message with a subject found for partner %d", side, partnerID)
	return "", "", "", ""
}

// mailGodoQWebTemplateError creates a godo mail.template with render_engine
// qweb and returns the error message_post_with_source answers with. The
// template is removed by the scenario's cleanup.
func mailGodoQWebTemplateError(t *testing.T, side string, exec, cleanupExec mailExecutor, partnerID int64, unique string, modelID int64) string {
	t.Helper()
	created, class, err := exec(t, mailTemplateModel, "create", []interface{}{map[string]interface{}{
		"name":          unique + " QWeb Template",
		"model_id":      modelID,
		"model":         "res.partner",
		"subject":       "ZQ7 qweb subject",
		"body_html":     "<p>ZQ7 qweb body</p>",
		"render_engine": "qweb",
	}}, nil)
	if err != nil || class != nil {
		t.Fatalf("%s: create ZQ7 qweb mail.template failed: err=%v class=%+v", side, err, class)
	}
	templateID := mailInt(t, side, "mail.template.create qweb", created)
	t.Cleanup(func() {
		if _, class, err := cleanupExec(t, mailTemplateModel, "unlink", []interface{}{[]interface{}{templateID}}, nil); err != nil || class != nil {
			t.Logf("%s cleanup: unlink qweb mail.template %d failed: err=%v class=%+v", side, templateID, err, class)
		}
	})

	_, class, err = exec(t, "res.partner", "message_post_with_source", []interface{}{[]interface{}{partnerID}, templateID}, nil)
	if err == nil && class == nil {
		t.Fatalf("%s: message_post_with_source with a qweb template succeeded, want the QWeb exclusion error", side)
	}
	if class != nil {
		return class.Message
	}
	return err.Error()
}

// mailResPartnerModelID resolves res.partner's ir.model id, the reference's
// required mail.template.model_id.
func mailResPartnerModelID(t *testing.T, side string, exec mailExecutor) int64 {
	t.Helper()
	domain := []interface{}{[]interface{}{"model", "=", "res.partner"}}
	result, class, err := exec(t, "ir.model", "search", []interface{}{domain}, map[string]interface{}{"limit": 1})
	if err != nil || class != nil {
		t.Fatalf("%s: search ir.model res.partner failed: err=%v class=%+v", side, err, class)
	}
	ids := mailIDList(result)
	if len(ids) == 0 {
		t.Fatalf("%s: ir.model has no row for res.partner", side)
	}
	return ids[0]
}

// mailIDList reads the ids from a JSON-RPC search result.
func mailIDList(value interface{}) []int64 {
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

// mailDeleteThreadMessages removes the mail.message rows for a partner so the
// cleanup does not depend on the record's unlink cascade.
func mailDeleteThreadMessages(t *testing.T, side string, exec mailExecutor, partnerID int64) {
	t.Helper()
	domain := []interface{}{
		[]interface{}{"model", "=", "res.partner"},
		[]interface{}{"res_id", "=", partnerID},
	}
	result, class, err := exec(t, mailMessageModel, "search", []interface{}{domain}, nil)
	if err != nil || class != nil {
		t.Logf("%s cleanup: search mail.message for %d failed: err=%v class=%+v", side, partnerID, err, class)
		return
	}
	ids := mailIDList(result)
	if len(ids) == 0 {
		return
	}
	args := make([]interface{}, 0, len(ids))
	for _, id := range ids {
		args = append(args, float64(id))
	}
	if _, class, err := exec(t, mailMessageModel, "unlink", []interface{}{args}, nil); err != nil || class != nil {
		t.Logf("%s cleanup: unlink mail.message rows %v failed: err=%v class=%+v", side, args, err, class)
	}
}

// compareMailTemplateRender asserts the rendered subject and body of the posted
// message match the pinned reference. The reference's default QWeb body engine
// does not render a bare {{ object.field }} placeholder (measured), so the body
// sources differ by engine and only the rendered result is compared; the
// subject uses the inline engine on both sides.
func compareMailTemplateRender(t *testing.T, godo, odoo mailTemplateView) {
	t.Helper()
	structure := func(view mailTemplateView) map[string]interface{} {
		return map[string]interface{}{
			"rendered_subject": view.renderedSubject,
			"rendered_body":    view.renderedBody,
			"message_type":     view.messageType,
			"subtype":          view.subtypeXMLID,
		}
	}
	reference := Observation{Scenario: "MAIL-002d mail.template render", Capability: "MAIL-002", Operation: "execute_kw", Result: structure(odoo)}
	candidate := Observation{Scenario: "MAIL-002d mail.template render", Capability: "MAIL-002", Operation: "execute_kw", Result: structure(godo)}
	if err := Compare(reference, candidate, Options{IgnoreErrorMessage: true}); err != nil {
		t.Errorf("MAIL-002d mail.template render diverges from the pinned reference:\n%v", err)
		return
	}
	t.Logf("equivalent: rendered subject=%q body=%q message_type=%q subtype=%q",
		godo.renderedSubject, godo.renderedBody, godo.messageType, godo.subtypeXMLID)
	t.Logf("recorded engine divergence: reference body engine=%q source=%q; godo body engine=%q source=%q; the rendered bodies match, "+
		"but the reference's QWeb engine leaves a bare {{ object.field }} body literal while godo's inline engine substitutes it "+
		"(QWeb rendering is the accepted exclusion, TECH-004)", odoo.bodyEngine, odoo.bodySource, godo.bodyEngine, godo.bodySource)
}

// compareMailTemplateQWebExclusion asserts godo refuses a template whose
// render_engine is qweb, with an error naming the exclusion.
func compareMailTemplateQWebExclusion(t *testing.T, godo mailTemplateView) {
	t.Helper()
	if godo.qwebError == "" {
		t.Fatal("MAIL-002d: godo accepted a render_engine=qweb template, want the QWeb exclusion error")
	}
	if !strings.Contains(godo.qwebError, "QWeb") || !strings.Contains(godo.qwebError, "TECH-004") {
		t.Errorf("MAIL-002d: qweb template error = %q, want it to name the QWeb exclusion and TECH-004", godo.qwebError)
	}
	t.Logf("equivalent: godo refuses a render_engine=qweb template with the recorded exclusion error %q", godo.qwebError)
}

// MAIL-002i: mail.template recipients and attachments.
//
// MATRIX MAIL-002 records the reference-only template fields as not built. Only
// the fields that mean something without outgoing e-mail are built here:
// partner_to, email_to, use_default_to and attachment_ids. reply_to,
// scheduled_date, auto_delete, mail_server_id and report_template_ids depend on
// sending mail or on QWeb reports, both open user decisions, and stay out.
//
// Measured on the reference (fields_get plus a ZQ7 create/read-back probe):
//   partner_to     char      "To (Partners)"      stored verbatim as a raw char
//   email_to       char      "To (Emails)"        a comma-separated address list
//   use_default_to boolean   "Default recipients"
//   attachment_ids many2many "Attachments"        relation ir.attachment,
//                                                 junction email_template_attachment_rel
// partner_to is not rendered on write: writing one partner id stores "23477",
// writing two stores "23477,23489". The reference renders and resolves it to
// mail.mail recipients only when an e-mail is sent. message_post_with_source
// carries the template's attachments onto the posted mail.message through
// mail.message.attachment_ids and does not deliver the template; godo records
// what partner_to would do once outgoing mail exists instead of implementing
// delivery.
//
// Every record carries the ZQ7 prefix and is deleted before the run ends. The
// reference's settings, groups, companies, currencies, pricelists and installed
// modules are never touched.

type mailTemplateRecipientView struct {
	// type/string/relation/store per field, as fields_get answers them.
	fieldMeta map[string]map[string]string

	// partner_to across two writes: one id, then a comma-separated pair.
	partnerToSingle string
	partnerToPair   string
	emailTo         string
	useDefaultTo    bool

	templateAttachmentCount int64
	messageAttachmentCount  int64
	messageAttachmentNames  []string
	messageAttachmentModel  string

	partnerID    int64
	partnerTwoID int64
	templateID   int64
	attachmentID int64
	xmlidID      int64
}

const mailTemplateRecipientSubject = "ZQ7 tpl recipients subject"

func TestDifferentialMailTemplateRecipientsAndAttachments(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	// Mail lives in the apps reference database (godo_ref_apps).
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	version, err := pinnedReferenceVersion(refURL)
	if err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping mail template recipients differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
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

	cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancelCleanup)
	cleanupHarness := *h
	cleanupHarness.ctx = cleanupCtx

	godoView := runMailTemplateRecipientScenario(t, "godo", h.godoExecuteKW, cleanupHarness.godoExecuteKW, unique, false)
	odooView := runMailTemplateRecipientScenario(t, "odoo", h.odooExecuteKW, cleanupHarness.odooExecuteKW, unique, true)

	compareMailTemplateRecipients(t, godoView, odooView)
}

// runMailTemplateRecipientScenario creates two ZQ7 partners and a ZQ7
// ir.attachment, creates a mail.template that declares partner_to, email_to,
// use_default_to and attachment_ids, reads those fields back, writes a two-id
// partner_to and reads it back, then posts the template onto the first partner
// through message_post_with_source and reads the posted message's attachments.
func runMailTemplateRecipientScenario(t *testing.T, side string, exec, cleanupExec mailExecutor, unique string, reference bool) mailTemplateRecipientView {
	t.Helper()

	view := mailTemplateRecipientView{
		fieldMeta: mailTemplateFieldMeta(t, side, exec, []string{"partner_to", "email_to", "use_default_to", "attachment_ids"}),
	}

	createPartner := func(label string) int64 {
		created, class, err := exec(t, "res.partner", "create", []interface{}{map[string]interface{}{
			"name":  unique + " " + label,
			"email": unique + "-" + label + "@example.com",
		}}, nil)
		if err != nil || class != nil {
			t.Fatalf("%s: create ZQ7 partner %s failed: err=%v class=%+v", side, label, err, class)
		}
		return mailInt(t, side, "res.partner.create", created)
	}
	view.partnerID = createPartner("Recipient")
	view.partnerTwoID = createPartner("RecipientTwo")

	created, class, err := exec(t, "ir.attachment", "create", []interface{}{map[string]interface{}{
		"name":      unique + " Template Attachment",
		"res_model": "res.partner",
		"res_id":    view.partnerID,
	}}, nil)
	if err != nil || class != nil {
		t.Fatalf("%s: create ZQ7 ir.attachment failed: err=%v class=%+v", side, err, class)
	}
	view.attachmentID = mailInt(t, side, "ir.attachment.create", created)

	// Register cleanup as soon as the first rows exist so a failure below still
	// removes every ZQ7 row. Messages first, then the template and its xmlid,
	// then the attachment, then the two partners.
	t.Cleanup(func() {
		mailDeleteThreadMessages(t, side, cleanupExec, view.partnerID)
		mailDeleteThreadMessages(t, side, cleanupExec, view.partnerTwoID)
		if view.templateID != 0 {
			if _, class, err := cleanupExec(t, mailTemplateModel, "unlink", []interface{}{[]interface{}{view.templateID}}, nil); err != nil || class != nil {
				t.Logf("%s cleanup: unlink mail.template %d failed: err=%v class=%+v", side, view.templateID, err, class)
			}
		}
		if view.xmlidID != 0 {
			if _, class, err := cleanupExec(t, mailIRModelData, "unlink", []interface{}{[]interface{}{view.xmlidID}}, nil); err != nil || class != nil {
				t.Logf("%s cleanup: unlink ir.model.data %d failed: err=%v class=%+v", side, view.xmlidID, err, class)
			}
		}
		if view.attachmentID != 0 {
			mailUnlinkAttachmentIfPresent(t, side, cleanupExec, view.attachmentID)
		}
		for _, partnerID := range []int64{view.partnerTwoID, view.partnerID} {
			if partnerID == 0 {
				continue
			}
			if _, class, err := cleanupExec(t, "res.partner", "unlink", []interface{}{[]interface{}{partnerID}}, nil); err != nil || class != nil {
				t.Logf("%s cleanup: reference refused to unlink partner %d (err=%v class=%+v); archiving", side, partnerID, err, class)
				if _, class, err := cleanupExec(t, "res.partner", "write", []interface{}{[]interface{}{partnerID}, map[string]interface{}{"active": false}}, nil); err != nil || class != nil {
					t.Logf("%s cleanup: archive partner %d failed: err=%v class=%+v", side, partnerID, err, class)
				}
			}
		}
	})

	modelID := mailResPartnerModelID(t, side, exec)
	values := map[string]interface{}{
		"name":           unique + " Recipients Template",
		"model_id":       modelID,
		"subject":        mailTemplateRecipientSubject,
		"body_html":      "<p>ZQ7 tpl recipients body</p>",
		"partner_to":     fmt.Sprint(view.partnerID),
		"email_to":       unique + "-to@example.com",
		"use_default_to": true,
		"attachment_ids": []interface{}{[]interface{}{6, 0, []interface{}{float64(view.attachmentID)}}},
	}
	if !reference {
		values["model"] = "res.partner"
		values["render_engine"] = "inline_template"
	}
	created, class, err = exec(t, mailTemplateModel, "create", []interface{}{values}, nil)
	if err != nil || class != nil {
		t.Fatalf("%s: create ZQ7 mail.template failed: err=%v class=%+v", side, err, class)
	}
	view.templateID = mailInt(t, side, "mail.template.create", created)

	// The reference resolves a source_ref to a mail.template through
	// ir.model.data; godo accepts the template id directly.
	var sourceRef interface{} = view.templateID
	if reference {
		xmlidName := fmt.Sprintf("zq7_tpl_rcpt_%d", time.Now().UnixNano())
		created, class, err = exec(t, mailIRModelData, "create", []interface{}{map[string]interface{}{
			"module": "zq7",
			"name":   xmlidName,
			"model":  mailTemplateModel,
			"res_id": view.templateID,
		}}, nil)
		if err != nil || class != nil {
			t.Fatalf("%s: create ZQ7 ir.model.data failed: err=%v class=%+v", side, err, class)
		}
		view.xmlidID = mailInt(t, side, "ir.model.data.create", created)
		sourceRef = "zq7." + xmlidName
	}

	recipientFields := []interface{}{"partner_to", "email_to", "use_default_to", "attachment_ids"}
	row := mailTemplateRow(t, side, exec, view.templateID, recipientFields)
	view.partnerToSingle = fmt.Sprint(row["partner_to"])
	view.emailTo = fmt.Sprint(row["email_to"])
	view.useDefaultTo = mailBoolValue(row["use_default_to"])
	view.templateAttachmentCount = int64(len(mailMany2manyIDs(row["attachment_ids"])))

	if _, class, err := exec(t, mailTemplateModel, "write", []interface{}{
		[]interface{}{view.templateID},
		map[string]interface{}{"partner_to": fmt.Sprintf("%d,%d", view.partnerID, view.partnerTwoID)},
	}, nil); err != nil || class != nil {
		t.Fatalf("%s: write mail.template.partner_to failed: err=%v class=%+v", side, err, class)
	}
	row = mailTemplateRow(t, side, exec, view.templateID, recipientFields)
	view.partnerToPair = fmt.Sprint(row["partner_to"])

	if _, class, err := exec(t, "res.partner", "message_post_with_source", []interface{}{[]interface{}{view.partnerID}, sourceRef}, nil); err != nil || class != nil {
		t.Fatalf("%s: message_post_with_source failed: err=%v class=%+v", side, err, class)
	}

	messageID := mailMessageIDBySubject(t, side, exec, "res.partner", view.partnerID, mailTemplateRecipientSubject)
	attachmentIDs := mailMessageAttachmentIDs(t, side, exec, messageID)
	view.messageAttachmentCount = int64(len(attachmentIDs))
	names := make([]string, 0, len(attachmentIDs))
	for _, attachmentID := range attachmentIDs {
		name, resModel, _ := mailAttachmentFacts(t, side, exec, attachmentID, view.partnerID)
		names = append(names, name)
		view.messageAttachmentModel = resModel
	}
	sort.Strings(names)
	view.messageAttachmentNames = names
	return view
}

// mailTemplateFieldMeta asks a side for the fields_get metadata of the named
// mail.template fields and normalizes type/string/relation/store to strings so
// both sides compare value-for-value. The reference omits keys that do not
// apply (a char has no relation); the normalization records the absence as the
// empty string on both sides.
func mailTemplateFieldMeta(t *testing.T, side string, exec mailExecutor, fields []string) map[string]map[string]string {
	t.Helper()
	fieldNames := make([]interface{}, 0, len(fields))
	for _, field := range fields {
		fieldNames = append(fieldNames, field)
	}
	result, class, err := exec(t, mailTemplateModel, "fields_get", []interface{}{fieldNames}, map[string]interface{}{
		"attributes": []interface{}{"type", "string", "relation", "store"},
	})
	if err != nil || class != nil {
		t.Fatalf("%s: mail.template.fields_get failed: err=%v class=%+v", side, err, class)
	}
	raw, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("%s: mail.template.fields_get returned %#v, want an object", side, result)
	}
	meta := make(map[string]map[string]string, len(fields))
	for _, field := range fields {
		entry, ok := raw[field].(map[string]interface{})
		if !ok {
			t.Fatalf("%s: fields_get returned no metadata for mail.template.%s (%#v)", side, field, raw[field])
		}
		meta[field] = map[string]string{
			"type":     mailMetaString(entry["type"]),
			"string":   mailMetaString(entry["string"]),
			"relation": mailMetaString(entry["relation"]),
			"store":    mailMetaString(entry["store"]),
		}
	}
	return meta
}

func mailMetaString(value interface{}) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case bool:
		return fmt.Sprintf("%t", typed)
	case string:
		return strings.TrimSpace(typed)
	default:
		return strings.TrimSpace(fmt.Sprint(value))
	}
}

// mailTemplateRow reads the named fields of one mail.template record.
func mailTemplateRow(t *testing.T, side string, exec mailExecutor, templateID int64, fields []interface{}) map[string]interface{} {
	t.Helper()
	result, class, err := exec(t, mailTemplateModel, "search_read", []interface{}{
		[]interface{}{[]interface{}{"id", "=", templateID}},
	}, map[string]interface{}{"fields": fields})
	if err != nil || class != nil {
		t.Fatalf("%s: read mail.template %d failed: err=%v class=%+v", side, templateID, err, class)
	}
	rows := asRecordList(t, side+" mail.template search_read", result)
	if len(rows) != 1 {
		t.Fatalf("%s: mail.template %d read returned %d rows, want 1", side, templateID, len(rows))
	}
	return rows[0]
}

func mailBoolValue(value interface{}) bool {
	typed, ok := value.(bool)
	return ok && typed
}

// mailUnlinkAttachmentIfPresent removes one ZQ7 ir.attachment. The reference can
// delete a template's attachment together with the posted message it was linked
// to, so a blind unlink answers "Record does not exist"; checking first keeps
// cleanup deterministic on both sides and still leaves no ZQ7 row behind.
func mailUnlinkAttachmentIfPresent(t *testing.T, side string, exec mailExecutor, attachmentID int64) {
	t.Helper()
	result, class, err := exec(t, "ir.attachment", "search", []interface{}{
		[]interface{}{[]interface{}{"id", "=", attachmentID}},
	}, nil)
	if err != nil || class != nil {
		t.Logf("%s cleanup: search ir.attachment %d failed: err=%v class=%+v", side, attachmentID, err, class)
		return
	}
	if len(mailIDList(result)) == 0 {
		return
	}
	if _, class, err := exec(t, "ir.attachment", "unlink", []interface{}{[]interface{}{attachmentID}}, nil); err != nil || class != nil {
		t.Logf("%s cleanup: unlink ir.attachment %d failed: err=%v class=%+v", side, attachmentID, err, class)
	}
}

// mailMessageIDBySubject returns the id of the one message on model/resID whose
// subject matches exactly.
func mailMessageIDBySubject(t *testing.T, side string, exec mailExecutor, model string, resID int64, subject string) int64 {
	t.Helper()
	domain := []interface{}{
		[]interface{}{"model", "=", model},
		[]interface{}{"res_id", "=", resID},
		[]interface{}{"subject", "=", subject},
	}
	result, class, err := exec(t, mailMessageModel, "search_read", []interface{}{domain}, map[string]interface{}{
		"fields": []interface{}{"id"},
	})
	if err != nil || class != nil {
		t.Fatalf("%s: read mail.message %q failed: err=%v class=%+v", side, subject, err, class)
	}
	rows := asRecordList(t, side+" mail.message search_read", result)
	if len(rows) != 1 {
		t.Fatalf("%s: mail.message with subject %q on %s %d returned %d rows, want 1", side, subject, model, resID, len(rows))
	}
	return mailInt(t, side, "mail.message.id", rows[0]["id"])
}

// mailTemplateRecipientShape replaces the two ZQ7 partner ids in a stored
// partner_to char with placeholders so the two systems' ids can be compared.
// Any other token is reported as "<other>", so a rendered expression or an
// unexpected id fails the comparison instead of passing by accident.
func mailTemplateRecipientShape(raw string, partnerID, partnerTwoID int64) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	tokens := strings.Split(trimmed, ",")
	parts := make([]string, 0, len(tokens))
	for _, token := range tokens {
		switch strings.TrimSpace(token) {
		case fmt.Sprint(partnerID):
			parts = append(parts, "<partner1>")
		case fmt.Sprint(partnerTwoID):
			parts = append(parts, "<partner2>")
		default:
			parts = append(parts, "<other>")
		}
	}
	return strings.Join(parts, ",")
}

func compareMailTemplateRecipients(t *testing.T, godo, odoo mailTemplateRecipientView) {
	t.Helper()

	for _, field := range []string{"partner_to", "email_to", "use_default_to", "attachment_ids"} {
		godoMeta := godo.fieldMeta[field]
		odooMeta := odoo.fieldMeta[field]
		for _, attribute := range []string{"type", "string", "relation", "store"} {
			if godoMeta[attribute] != odooMeta[attribute] {
				t.Errorf("MAIL-002i mail.template.%s fields_get %s: godo=%q reference=%q",
					field, attribute, godoMeta[attribute], odooMeta[attribute])
			}
		}
	}

	// partner_to is a raw char on both sides. One id is stored verbatim, and a
	// comma-separated list is stored verbatim rather than rendered.
	godoSingle := mailTemplateRecipientShape(godo.partnerToSingle, godo.partnerID, godo.partnerTwoID)
	odooSingle := mailTemplateRecipientShape(odoo.partnerToSingle, odoo.partnerID, odoo.partnerTwoID)
	if godoSingle != "<partner1>" {
		t.Errorf("MAIL-002i godo partner_to after one id = %q (shape %q), want the raw id", godo.partnerToSingle, godoSingle)
	}
	if odooSingle != "<partner1>" {
		t.Errorf("MAIL-002i reference partner_to after one id = %q (shape %q), want the raw id", odoo.partnerToSingle, odooSingle)
	}
	godoPair := mailTemplateRecipientShape(godo.partnerToPair, godo.partnerID, godo.partnerTwoID)
	odooPair := mailTemplateRecipientShape(odoo.partnerToPair, odoo.partnerID, odoo.partnerTwoID)
	if godoPair != odooPair {
		t.Errorf("MAIL-002i partner_to after two ids: godo=%q (shape %q) reference=%q (shape %q)",
			godo.partnerToPair, godoPair, odoo.partnerToPair, odooPair)
	}
	if !strings.Contains(godo.partnerToPair, ",") || !strings.Contains(odoo.partnerToPair, ",") {
		t.Errorf("MAIL-002i partner_to with two ids is a comma-separated char: godo=%q reference=%q",
			godo.partnerToPair, odoo.partnerToPair)
	}

	if godo.emailTo != odoo.emailTo {
		t.Errorf("MAIL-002i stored email_to: godo=%q reference=%q", godo.emailTo, odoo.emailTo)
	}
	if !godo.useDefaultTo || !odoo.useDefaultTo {
		t.Errorf("MAIL-002i stored use_default_to: godo=%v reference=%v, want true on both", godo.useDefaultTo, odoo.useDefaultTo)
	}

	if godo.templateAttachmentCount != 1 || odoo.templateAttachmentCount != 1 {
		t.Errorf("MAIL-002i mail.template.attachment_ids count: godo=%d reference=%d, want 1 on both",
			godo.templateAttachmentCount, odoo.templateAttachmentCount)
	}

	// message_post_with_source must carry the template's attachment onto the
	// posted message through mail.message.attachment_ids, without sending mail.
	if godo.messageAttachmentCount != odoo.messageAttachmentCount {
		t.Errorf("MAIL-002i posted message attachment count: godo=%d reference=%d",
			godo.messageAttachmentCount, odoo.messageAttachmentCount)
	}
	if godo.messageAttachmentCount != 1 || odoo.messageAttachmentCount != 1 {
		t.Errorf("MAIL-002i posted message attachment count: godo=%d reference=%d, want 1 on both",
			godo.messageAttachmentCount, odoo.messageAttachmentCount)
	}
	godoNames := strings.Join(godo.messageAttachmentNames, "|")
	odooNames := strings.Join(odoo.messageAttachmentNames, "|")
	if godoNames != odooNames {
		t.Errorf("MAIL-002i posted message attachment names: godo=%q reference=%q", godoNames, odooNames)
	}
	if godo.messageAttachmentModel != odoo.messageAttachmentModel {
		t.Errorf("MAIL-002i posted message attachment res_model: godo=%q reference=%q",
			godo.messageAttachmentModel, odoo.messageAttachmentModel)
	}

	t.Logf("equivalent: mail.template recipients and attachments match the pinned reference "+
		"(partner_to one=%q/%q pair-shape=%q/%q email_to=%q/%q use_default_to=%v/%v "+
		"template attachments=%d/%d message attachments=%d/%d names=%q/%q res_model=%q/%q)",
		godo.partnerToSingle, odoo.partnerToSingle, godoPair, odooPair, godo.emailTo, odoo.emailTo,
		godo.useDefaultTo, odoo.useDefaultTo, godo.templateAttachmentCount, odoo.templateAttachmentCount,
		godo.messageAttachmentCount, odoo.messageAttachmentCount, godoNames, odooNames,
		godo.messageAttachmentModel, odoo.messageAttachmentModel)
}

// MAIL-002j: mail.compose.message in comment mode.
//
// The reference's composer is a transient wizard. Created with the context
// defaults its own client sends (default_model/default_res_ids and
// default_composition_mode 'comment') it stores the caller's values, fills the
// fields the caller left empty from the selected mail.template -- the subject
// rendered with the inline engine, the body with the template's engine, and the
// template's attachments -- and its action_send_mail posts the composed note on
// every target record through mail.thread.message_post, answering
// ir.actions.act_window_close. Measured on the pinned reference with a ZQ7
// probe: the wizard stores composition_mode 'comment', model 'res.partner',
// res_ids as the Python repr of the id list ("[24730]"), record_name as the
// target's display name, message_type 'comment', subtype mail.mt_comment and the
// caller's partner as author, with the template's attachment on attachment_ids;
// posting produces a mail.message with the wizard's subject and body,
// message_type 'comment', subtype mail.mt_comment, the same author and the
// attachment; and an explicit subject/body wins over the template's while the
// template's attachments still travel.
//
// The scenario compares the wizard's field metadata (fields_get)
// value-for-value, the stored wizard row, action_send_mail's return value and
// the posted message. The send / mass-mail mode is GATED -- it depends on the
// outgoing-mail decision that is still open -- so the scenario also pins godo's
// refusal of a non-comment mode while the reference's field contract still
// lists the mode.
//
// Every record carries the ZQ7 prefix. The reference grants no group the unlink
// right on mail.compose.message (measured: "You are not allowed to delete 'Email
// composition wizard' (mail.compose.message) records") and its create_date is
// write-protected, so a transient wizard row cannot be removed through the RPC
// at all; the cleanup verifies the unlink and logs the id of any row that
// survives, for direct deletion. No reference setting, group, company or
// installed module is touched.

const mailComposeMessageModel = "mail.compose.message"

const (
	// The template the scenario selects. The subject uses the inline engine on
	// both sides; the body uses the engine each side renders (QWeb t-out on the
	// reference, an inline placeholder on godo), so the comparison is of the
	// rendered result, which is the compatibility contract.
	mailComposeMessageSubjectSource   = "ZQ7 composer subject {{ object.name }}"
	mailComposeMessageSubjectRendered = "ZQ7 composer subject "
	mailComposeMessageBodyRendered    = "<p>ZQ7 composer body "
	mailComposeMessageExplicitSubject = "ZQ7 composer explicit subject"
	mailComposeMessageExplicitBody    = "<p>ZQ7 composer explicit body</p>"
	mailComposeMessageCloseAction     = "ir.actions.act_window_close"
)

// mailComposeMessageMetaFields are the wizard fields the scenario pins against
// the reference's fields_get: the six the capability names (composition_mode,
// template_id, body, subject, partner_ids, attachment_ids) plus the other stored
// columns a comment-mode composer writes.
var mailComposeMessageMetaFields = []string{
	"composition_mode", "template_id", "body", "subject", "partner_ids", "attachment_ids",
	"model", "res_ids", "record_name", "message_type", "subtype_id", "author_id",
}

type mailComposeMessageView struct {
	// type/string/relation/store/required/selection per field, as fields_get
	// answers them.
	fieldMeta map[string]map[string]string

	targetName     string
	attachmentName string

	// The wizard row after create.
	compositionMode         string
	model                   string
	resIDs                  string
	recordName              string
	messageType             string
	subtypeXMLID            string
	authorName              string
	composerSubject         string
	composerBody            string
	composerAttachmentCount int64
	composerPartnerCount    int64

	// action_send_mail's return value.
	closeActionType string

	// The mail.message action_send_mail posted on the target.
	postedSubject         string
	postedBody            string
	postedMessageType     string
	postedSubtypeXMLID    string
	postedAuthorName      string
	postedRecordName      string
	postedAttachmentCount int64
	postedAttachmentNames []string

	// The same wizard created with the caller's own subject and body: the
	// caller's values win over the template's while the template's attachments
	// still travel.
	explicitSubject         string
	explicitBody            string
	explicitMessageBody     string
	explicitAttachmentCount int64

	// Godo-only: what a non-comment composition mode answers.
	massMailError string

	partnerID          int64
	templateID         int64
	attachmentID       int64
	composerID         int64
	explicitComposerID int64
}

func TestDifferentialMailComposeMessageCommentMode(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	// Mail lives in the apps reference database (godo_ref_apps).
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	version, err := pinnedReferenceVersion(refURL)
	if err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping mail compose message differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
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

	cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancelCleanup)
	cleanupHarness := *h
	cleanupHarness.ctx = cleanupCtx

	godoView := runMailComposeMessageScenario(t, "godo", h.godoExecuteKW, cleanupHarness.godoExecuteKW, unique, false)
	odooView := runMailComposeMessageScenario(t, "odoo", h.odooExecuteKW, cleanupHarness.odooExecuteKW, unique, true)

	compareMailComposeMessage(t, godoView, odooView)
	compareMailComposeMessageModeGate(t, godoView)
}

// runMailComposeMessageScenario creates a ZQ7 target partner, a ZQ7 attachment
// and a ZQ7 mail.template that renders a placeholder subject, an
// engine-specific body and carries the attachment, then opens two comment-mode
// composers on the partner -- the first with only template_id, the second with
// an explicit subject and body as well -- posts each through action_send_mail
// and reads the mail.message each one produced.
func runMailComposeMessageScenario(t *testing.T, side string, exec, cleanupExec mailExecutor, unique string, reference bool) mailComposeMessageView {
	t.Helper()

	view := mailComposeMessageView{
		fieldMeta:      mailComposeMessageFieldMeta(t, side, exec, mailComposeMessageMetaFields),
		targetName:     unique + " Composer Target",
		attachmentName: unique + " Composer Attachment",
	}

	created, class, err := exec(t, "res.partner", "create", []interface{}{map[string]interface{}{
		"name":  view.targetName,
		"email": unique + "-composer@example.com",
	}}, nil)
	if err != nil || class != nil {
		t.Fatalf("%s: create ZQ7 partner failed: err=%v class=%+v", side, err, class)
	}
	view.partnerID = mailInt(t, side, "res.partner.create", created)

	t.Cleanup(func() {
		// Messages first, then the wizard rows, then the template, the
		// attachment and the partner, so no ZQ7 row is left behind where the
		// RPC allows the delete.
		mailDeleteThreadMessages(t, side, cleanupExec, view.partnerID)
		for _, composerID := range []int64{view.explicitComposerID, view.composerID} {
			mailCleanupTransientComposer(t, side, cleanupExec, composerID)
		}
		if view.templateID != 0 {
			if _, class, err := cleanupExec(t, mailTemplateModel, "unlink", []interface{}{[]interface{}{view.templateID}}, nil); err != nil || class != nil {
				t.Logf("%s cleanup: unlink mail.template %d failed: err=%v class=%+v", side, view.templateID, err, class)
			}
		}
		if view.attachmentID != 0 {
			mailUnlinkAttachmentIfPresent(t, side, cleanupExec, view.attachmentID)
		}
		if _, class, err := cleanupExec(t, "res.partner", "unlink", []interface{}{[]interface{}{view.partnerID}}, nil); err != nil || class != nil {
			t.Logf("%s cleanup: reference refused to unlink partner %d (err=%v class=%+v); archiving", side, view.partnerID, err, class)
			if _, class, err := cleanupExec(t, "res.partner", "write", []interface{}{[]interface{}{view.partnerID}, map[string]interface{}{"active": false}}, nil); err != nil || class != nil {
				t.Logf("%s cleanup: archive partner %d failed: err=%v class=%+v", side, view.partnerID, err, class)
			}
		}
	})

	created, class, err = exec(t, "ir.attachment", "create", []interface{}{map[string]interface{}{
		"name": view.attachmentName,
	}}, nil)
	if err != nil || class != nil {
		t.Fatalf("%s: create ZQ7 ir.attachment failed: err=%v class=%+v", side, err, class)
	}
	view.attachmentID = mailInt(t, side, "ir.attachment.create", created)

	// The template: an inline-rendered subject, a body in the engine this side
	// renders, and the attachment the composer must carry onto the message.
	bodySource := mailComposeMessageBodyRendered + "{{ object.name }}</p>"
	if reference {
		bodySource = mailComposeMessageBodyRendered + `<t t-out="object.name"/></p>`
	}
	templateValues := map[string]interface{}{
		"name":           unique + " Composer Template",
		"model_id":       mailResPartnerModelID(t, side, exec),
		"subject":        mailComposeMessageSubjectSource,
		"body_html":      bodySource,
		"attachment_ids": []interface{}{[]interface{}{6, 0, []interface{}{float64(view.attachmentID)}}},
	}
	if !reference {
		templateValues["model"] = "res.partner"
		templateValues["render_engine"] = "inline_template"
	}
	created, class, err = exec(t, mailTemplateModel, "create", []interface{}{templateValues}, nil)
	if err != nil || class != nil {
		t.Fatalf("%s: create ZQ7 mail.template failed: err=%v class=%+v", side, err, class)
	}
	view.templateID = mailInt(t, side, "mail.template.create", created)

	// The wizard's own client opens the composer with these context defaults;
	// template_id travels as a value.
	composerContext := map[string]interface{}{
		"default_model":            "res.partner",
		"default_res_ids":          []interface{}{float64(view.partnerID)},
		"default_composition_mode": "comment",
	}
	createComposer := func(values map[string]interface{}, composerCtx map[string]interface{}) int64 {
		t.Helper()
		created, class, err := exec(t, mailComposeMessageModel, "create", []interface{}{values}, map[string]interface{}{"context": composerCtx})
		if err != nil || class != nil {
			t.Fatalf("%s: create ZQ7 mail.compose.message failed: err=%v class=%+v", side, err, class)
		}
		return mailInt(t, side, "mail.compose.message.create", created)
	}
	sendComposer := func(composerID int64) interface{} {
		t.Helper()
		result, class, err := exec(t, mailComposeMessageModel, "action_send_mail", []interface{}{[]interface{}{float64(composerID)}}, nil)
		if err != nil || class != nil {
			t.Fatalf("%s: mail.compose.message.action_send_mail failed: err=%v class=%+v", side, err, class)
		}
		return result
	}

	view.composerID = createComposer(map[string]interface{}{"template_id": float64(view.templateID)}, composerContext)

	composerFields := []interface{}{
		"composition_mode", "model", "res_ids", "record_name", "message_type", "subtype_id",
		"author_id", "subject", "body", "partner_ids", "attachment_ids",
	}
	row := mailComposeMessageRow(t, side, exec, view.composerID, composerFields)
	view.compositionMode = fmt.Sprint(row["composition_mode"])
	view.model = fmt.Sprint(row["model"])
	view.resIDs = fmt.Sprint(row["res_ids"])
	view.recordName = fmt.Sprint(row["record_name"])
	view.messageType = fmt.Sprint(row["message_type"])
	view.subtypeXMLID = mailSubtypeXMLID(t, side, exec, mailMany2oneID(row["subtype_id"]))
	view.authorName = mailMany2oneName(row["author_id"])
	view.composerSubject = fmt.Sprint(row["subject"])
	view.composerBody = fmt.Sprint(row["body"])
	view.composerAttachmentCount = int64(len(mailMany2manyIDs(row["attachment_ids"])))
	view.composerPartnerCount = int64(len(mailMany2manyIDs(row["partner_ids"])))

	result := sendComposer(view.composerID)
	action, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("%s: action_send_mail returned %#v, want an action object", side, result)
	}
	view.closeActionType = fmt.Sprint(action["type"])

	postedID := mailMessageIDBySubject(t, side, exec, "res.partner", view.partnerID,
		mailComposeMessageSubjectRendered+view.targetName)
	view.postedSubject, view.postedBody, view.postedMessageType, view.postedSubtypeXMLID,
		view.postedAuthorName, view.postedRecordName = mailComposeMessageMessageFacts(t, side, exec, postedID)
	names := mailComposeMessageAttachmentNames(t, side, exec, postedID, view.partnerID)
	view.postedAttachmentCount = int64(len(names))
	view.postedAttachmentNames = names

	// The second composer: the caller's own subject and body, with the same
	// template selected. The caller's values must win; the template's
	// attachment must still travel.
	view.explicitComposerID = createComposer(map[string]interface{}{
		"template_id": float64(view.templateID),
		"subject":     mailComposeMessageExplicitSubject,
		"body":        mailComposeMessageExplicitBody,
	}, composerContext)
	row = mailComposeMessageRow(t, side, exec, view.explicitComposerID, []interface{}{"subject", "body"})
	view.explicitSubject = fmt.Sprint(row["subject"])
	view.explicitBody = fmt.Sprint(row["body"])

	sendComposer(view.explicitComposerID)
	explicitID := mailMessageIDBySubject(t, side, exec, "res.partner", view.partnerID, mailComposeMessageExplicitSubject)
	_, view.explicitMessageBody, _, _, _, _ = mailComposeMessageMessageFacts(t, side, exec, explicitID)
	view.explicitAttachmentCount = int64(len(mailComposeMessageAttachmentNames(t, side, exec, explicitID, view.partnerID)))

	if !reference {
		view.massMailError = mailComposeMessageModeGate(t, side, exec, view.partnerID)
	}
	return view
}

// mailComposeMessageFieldMeta asks a side for the fields_get metadata of the
// named mail.compose.message fields, normalized like the mail.template helper:
// a key the reference omits reads as the empty string on both sides.
func mailComposeMessageFieldMeta(t *testing.T, side string, exec mailExecutor, fields []string) map[string]map[string]string {
	t.Helper()
	fieldNames := make([]interface{}, 0, len(fields))
	for _, field := range fields {
		fieldNames = append(fieldNames, field)
	}
	result, class, err := exec(t, mailComposeMessageModel, "fields_get", []interface{}{fieldNames}, map[string]interface{}{
		"attributes": []interface{}{"type", "string", "relation", "store", "required", "selection"},
	})
	if err != nil || class != nil {
		t.Fatalf("%s: mail.compose.message fields_get failed: err=%v class=%+v", side, err, class)
	}
	rows, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("%s: mail.compose.message fields_get returned %#v, want an object", side, result)
	}
	meta := make(map[string]map[string]string, len(fields))
	for _, field := range fields {
		entry, _ := rows[field].(map[string]interface{})
		attributes := make(map[string]string, 6)
		for _, attribute := range []string{"type", "string", "relation", "store", "required", "selection"} {
			attributes[attribute] = mailMetaString(entry[attribute])
		}
		meta[field] = attributes
	}
	return meta
}

// mailCleanupTransientComposer removes one ZQ7 mail.compose.message wizard row
// and verifies it is gone. The reference grants no group the unlink right on the
// model (measured: "You are not allowed to delete 'Email composition wizard'
// (mail.compose.message) records"), so a refused unlink leaves the transient row
// behind. It cannot be forced: create_date is write-protected on the pinned
// reference (measured -- a write of create_date moves write_date only), so the
// row will not look older to the reference's own auto-vacuum job ("Base:
// Auto-vacuum internal data", 1 day, active, deletes transient rows older than
// _transient_max_hours) any sooner either. The surviving id is therefore logged
// loudly, and the run's cleanup deletes it directly on both databases; the row
// is inert either way.
func mailCleanupTransientComposer(t *testing.T, side string, cleanupExec mailExecutor, composerID int64) {
	t.Helper()
	if composerID == 0 {
		return
	}
	_, class, err := cleanupExec(t, mailComposeMessageModel, "unlink", []interface{}{[]interface{}{composerID}}, nil)
	gone := err == nil && class == nil &&
		mailSearchCount(t, side, cleanupExec, mailComposeMessageModel, []interface{}{[]interface{}{"id", "=", float64(composerID)}}) == 0
	if gone {
		return
	}
	t.Logf("%s cleanup: mail.compose.message %d survives its unlink (err=%v class=%+v); no group may unlink this transient model, so it is deleted directly on %s and otherwise waits for the reference's auto-vacuum job",
		side, composerID, err, class, side)
}

// mailComposeMessageRow reads the named fields of one mail.compose.message row.
func mailComposeMessageRow(t *testing.T, side string, exec mailExecutor, composerID int64, fields []interface{}) map[string]interface{} {
	t.Helper()
	result, class, err := exec(t, mailComposeMessageModel, "search_read", []interface{}{
		[]interface{}{[]interface{}{"id", "=", composerID}},
	}, map[string]interface{}{"fields": fields})
	if err != nil || class != nil {
		t.Fatalf("%s: read mail.compose.message %d failed: err=%v class=%+v", side, composerID, err, class)
	}
	rows := asRecordList(t, side+" mail.compose.message search_read", result)
	if len(rows) != 1 {
		t.Fatalf("%s: mail.compose.message %d read returned %d rows, want 1", side, composerID, len(rows))
	}
	return rows[0]
}

// mailComposeMessageMessageFacts reads the message a composer posted: its
// subject, body, type, subtype xmlid, author name and record name.
func mailComposeMessageMessageFacts(t *testing.T, side string, exec mailExecutor, messageID int64) (subject, body, messageType, subtypeXMLID, authorName, recordName string) {
	t.Helper()
	domain := []interface{}{[]interface{}{"id", "=", messageID}}
	result, class, err := exec(t, mailMessageModel, "search_read", []interface{}{domain}, map[string]interface{}{
		"fields": []interface{}{"subject", "body", "message_type", "subtype_id", "author_id", "record_name"},
	})
	if err != nil || class != nil {
		t.Fatalf("%s: read mail.message %d failed: err=%v class=%+v", side, messageID, err, class)
	}
	rows := asRecordList(t, side+" mail.message search_read", result)
	if len(rows) != 1 {
		t.Fatalf("%s: mail.message %d read returned %d rows, want 1", side, messageID, len(rows))
	}
	row := rows[0]
	return fmt.Sprint(row["subject"]), fmt.Sprint(row["body"]), fmt.Sprint(row["message_type"]),
		mailSubtypeXMLID(t, side, exec, mailMany2oneID(row["subtype_id"])),
		mailMany2oneName(row["author_id"]), fmt.Sprint(row["record_name"])
}

// mailComposeMessageAttachmentNames reads the names of the attachments linked
// to a posted message, sorted so the comparison does not depend on link order.
func mailComposeMessageAttachmentNames(t *testing.T, side string, exec mailExecutor, messageID, partnerID int64) []string {
	t.Helper()
	attachmentIDs := mailMessageAttachmentIDs(t, side, exec, messageID)
	names := make([]string, 0, len(attachmentIDs))
	for _, attachmentID := range attachmentIDs {
		name, _, _ := mailAttachmentFacts(t, side, exec, attachmentID, partnerID)
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// mailComposeMessageModeGate opens a composer in mass-mail mode and returns the
// error godo answers with, or "" when it accepted the mode.
func mailComposeMessageModeGate(t *testing.T, side string, exec mailExecutor, partnerID int64) string {
	t.Helper()
	_, class, err := exec(t, mailComposeMessageModel, "create", []interface{}{map[string]interface{}{}}, map[string]interface{}{
		"context": map[string]interface{}{
			"default_model":            "res.partner",
			"default_res_ids":          []interface{}{float64(partnerID)},
			"default_composition_mode": "mass_mail",
		},
	})
	if err != nil {
		return err.Error()
	}
	if class == nil {
		return ""
	}
	return strings.TrimSpace(class.Message)
}

func compareMailComposeMessage(t *testing.T, godo, odoo mailComposeMessageView) {
	t.Helper()

	for _, field := range mailComposeMessageMetaFields {
		godoMeta := godo.fieldMeta[field]
		odooMeta := odoo.fieldMeta[field]
		for _, attribute := range []string{"type", "string", "relation", "store", "required", "selection"} {
			if godoMeta[attribute] != odooMeta[attribute] {
				t.Errorf("MAIL-002j mail.compose.message.%s fields_get %s: godo=%q reference=%q",
					field, attribute, godoMeta[attribute], odooMeta[attribute])
			}
		}
	}

	if godo.targetName != odoo.targetName {
		t.Fatalf("MAIL-002j target partner name: godo=%q reference=%q", godo.targetName, odoo.targetName)
	}
	// The same unique token names the target on both sides, so the rendered
	// subject and body are literal, not just equal.
	expectedSubject := mailComposeMessageSubjectRendered + godo.targetName
	expectedBody := mailComposeMessageBodyRendered + godo.targetName + "</p>"

	assert := func(side string, view mailComposeMessageView) {
		t.Helper()
		check := func(label string, got, want interface{}) {
			t.Helper()
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("MAIL-002j %s %s = %v, want %v", side, label, got, want)
			}
		}
		check("composition_mode", view.compositionMode, "comment")
		check("model", view.model, "res.partner")
		check("res_ids", view.resIDs, fmt.Sprintf("[%d]", view.partnerID))
		check("record_name", view.recordName, view.targetName)
		check("message_type", view.messageType, "comment")
		check("subtype", view.subtypeXMLID, "mail.mt_comment")
		check("composer subject", view.composerSubject, expectedSubject)
		check("composer body", view.composerBody, expectedBody)
		check("composer attachments", view.composerAttachmentCount, 1)
		check("composer additional contacts", view.composerPartnerCount, 0)
		check("action_send_mail return type", view.closeActionType, mailComposeMessageCloseAction)
		check("posted subject", view.postedSubject, expectedSubject)
		check("posted body", view.postedBody, expectedBody)
		check("posted message_type", view.postedMessageType, "comment")
		check("posted subtype", view.postedSubtypeXMLID, "mail.mt_comment")
		check("posted author", view.postedAuthorName, view.authorName)
		check("posted record_name", view.postedRecordName, view.targetName)
		check("posted attachments", view.postedAttachmentCount, 1)
		check("posted attachment names", strings.Join(view.postedAttachmentNames, "|"), view.attachmentName)
		check("explicit composer subject", view.explicitSubject, mailComposeMessageExplicitSubject)
		check("explicit composer body", view.explicitBody, mailComposeMessageExplicitBody)
		check("explicit posted body", view.explicitMessageBody, mailComposeMessageExplicitBody)
		check("explicit posted attachments", view.explicitAttachmentCount, 1)
		if view.authorName == "" {
			t.Errorf("MAIL-002j %s composer author is empty, want the posting partner", side)
		}
	}
	assert("godo", godo)
	assert("odoo", odoo)

	structure := func(view mailComposeMessageView) map[string]interface{} {
		// res_ids and the wizard's own ids are per-system record ids, so they
		// are compared as shapes rather than across systems.
		return map[string]interface{}{
			"composition_mode":          view.compositionMode,
			"model":                     view.model,
			"res_ids_shape":             strings.ReplaceAll(view.resIDs, fmt.Sprint(view.partnerID), "<target>"),
			"record_name":               view.recordName,
			"message_type":              view.messageType,
			"subtype":                   view.subtypeXMLID,
			"author":                    view.authorName,
			"composer_subject":          view.composerSubject,
			"composer_body":             view.composerBody,
			"composer_attachments":      view.composerAttachmentCount,
			"composer_additional":       view.composerPartnerCount,
			"close_action":              view.closeActionType,
			"posted_subject":            view.postedSubject,
			"posted_body":               view.postedBody,
			"posted_message_type":       view.postedMessageType,
			"posted_subtype":            view.postedSubtypeXMLID,
			"posted_author":             view.postedAuthorName,
			"posted_record_name":        view.postedRecordName,
			"posted_attachments":        view.postedAttachmentCount,
			"posted_attachment_names":   strings.Join(view.postedAttachmentNames, "|"),
			"explicit_subject":          view.explicitSubject,
			"explicit_body":             view.explicitBody,
			"explicit_posted_body":      view.explicitMessageBody,
			"explicit_attachment_count": view.explicitAttachmentCount,
		}
	}
	godoStructure := structure(godo)
	odooStructure := structure(odoo)
	keys := make([]string, 0, len(godoStructure))
	for key := range godoStructure {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	diverged := false
	for _, key := range keys {
		if fmt.Sprint(godoStructure[key]) != fmt.Sprint(odooStructure[key]) {
			diverged = true
			t.Errorf("MAIL-002j %s: godo=%v reference=%v", key, godoStructure[key], odooStructure[key])
		}
	}
	if diverged || t.Failed() {
		return
	}
	t.Logf("equivalent: comment-mode mail.compose.message matches the pinned reference "+
		"(composition_mode=%q model=%q res_ids=%q record_name=%q composer subject=%q body=%q attachments=%d "+
		"action=%q posted subject=%q body=%q message_type=%q subtype=%q author=%q attachments=%d/%v "+
		"explicit overriding subject=%q body=%q posted body=%q attachments=%d)",
		odoo.compositionMode, odoo.model, odoo.resIDs, odoo.recordName, odoo.composerSubject, odoo.composerBody,
		odoo.composerAttachmentCount, odoo.closeActionType, odoo.postedSubject, odoo.postedBody, odoo.postedMessageType,
		odoo.postedSubtypeXMLID, odoo.postedAuthorName, odoo.postedAttachmentCount, odoo.postedAttachmentNames,
		odoo.explicitSubject, odoo.explicitBody, odoo.explicitMessageBody, odoo.explicitAttachmentCount)
}

// compareMailComposeMessageModeGate pins the gate: godo exposes the reference's
// composition_mode selection but refuses the mode it does not build, naming the
// outgoing-mail decision it waits on, instead of silently composing without the
// delivery fields that mode needs.
func compareMailComposeMessageModeGate(t *testing.T, godo mailComposeMessageView) {
	t.Helper()
	if godo.massMailError == "" {
		t.Fatalf("MAIL-002j godo accepted composition_mode \"mass_mail\"; the send and mass-mail modes are gated on the " +
			"outgoing-mail decision and must be refused, not silently accepted without the delivery fields they need")
	}
	if !strings.Contains(godo.massMailError, "mass_mail") || !strings.Contains(godo.massMailError, "gated") {
		t.Errorf("MAIL-002j godo mass_mail refusal = %q, want it to name the mode and the gate", godo.massMailError)
	}
	t.Logf("gated (not built): mail.compose.message composition_mode \"mass_mail\" -> %q; the reference's field contract "+
		"still lists the mode, so this is a recorded gate, not a missing field", godo.massMailError)
}
