package compatdiff

import (
	"context"
	"fmt"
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
