package compatdiff

import (
	"context"
	"fmt"
	"html"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
)

// MAIL-002a differential: the mail.activity / mail.activity.type slice.
//
// It measures the pinned Odoo 18 reference (godo_ref_apps) and godo live:
//   - fields_get of mail.activity and mail.activity.type,
//   - the xmlids and names of the reference's default activity types,
//   - scheduling an activity on a ZQ7 res.partner with a type xmlid (and with a
//     ZQ7 keep_done type created on both sides), a summary, a note and a
//     date_deadline, reading the activity back,
//   - completing it with action_feedback, reading whether the row is deleted or
//     archived (and with which flag) and the message that was posted (body,
//     message_type, subtype xmlid, author).
//
// Every record this scenario creates is ZQ7-prefixed and is deleted before the
// run ends. The reference's settings, groups, companies, currencies,
// pricelists and installed modules are never touched.
const (
	mailActivityModel     = "mail.activity"
	mailActivityTypeModel = "mail.activity.type"
	mailActivityDoneXMLID = "mail.mt_activities"

	mailActivityTodoXMLID = "mail.mail_activity_data_todo"
)

// mailActivityDefaultTypeXMLIDs pins the reference's default types seeded by the
// mail module. The reference also has sale's res_model='sale.order' "Order
// Upsell" (module sale), which godo does not seed; the type-set assertion below
// ignores it.
var mailActivityDefaultTypeXMLIDs = []string{
	"mail.mail_activity_data_call",
	"mail.mail_activity_data_email",
	"mail.mail_activity_data_meeting",
	"mail.mail_activity_data_todo",
	"mail.mail_activity_data_upload_document",
	"mail.mail_activity_data_warning",
}

// mailActivityFieldDivergences records fields godo deliberately does not match
// value-for-value. Every other field/attribute godo declares must equal the
// reference's.
var mailActivityFieldDivergences = map[string]string{
	"mail.activity.res_id":          "type: godo integer, reference many2one_reference",
	"mail.activity.type.res_model":  "type: godo char, reference selection over every mail.thread model",
	"mail.activity.type.create_uid": "readonly/label: godo true/'Created by', reference false/'Create Uid'",
	// godo's base audit fields use its own labels on every model; the pinned
	// reference says "Created on" / "Last Updated on". This is the MODEL/RPC-001
	// base-field label gap, not a mail.activity divergence, so it is recorded.
	"mail.activity.create_date":      "label: godo 'Created At', reference 'Created on' (godo base audit field label)",
	"mail.activity.write_date":       "label: godo 'Updated At', reference 'Last Updated on' (godo base audit field label)",
	"mail.activity.type.create_date": "label: godo 'Created At', reference 'Created on' (godo base audit field label)",
	"mail.activity.type.write_date":  "label: godo 'Updated At', reference 'Last Updated on' (godo base audit field label)",
}

func TestDifferentialMailActivity(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	version, err := pinnedReferenceVersion(refURL)
	if err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping mail activity differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}
	t.Logf("pinned Odoo reference reachable at %s (server_version=%q)", refURL, version)

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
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

	cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancelCleanup)
	cleanupHarness := *h
	cleanupHarness.ctx = cleanupCtx

	// 1. fields_get of both models on both systems.
	godoActivityFields := mailActivityFieldsGet(t, "godo", h.godoExecuteKW, mailActivityModel)
	odooActivityFields := mailActivityFieldsGet(t, "odoo", h.odooExecuteKW, mailActivityModel)
	compareMailActivityFields(t, mailActivityModel, godoActivityFields, odooActivityFields)

	godoTypeFields := mailActivityFieldsGet(t, "godo", h.godoExecuteKW, mailActivityTypeModel)
	odooTypeFields := mailActivityFieldsGet(t, "odoo", h.odooExecuteKW, mailActivityTypeModel)
	compareMailActivityFields(t, mailActivityTypeModel, godoTypeFields, odooTypeFields)

	// 2. The default activity types seeded under the reference's xmlids.
	godoTypes := mailActivityTypeSeedFacts(t, "godo", h.godoExecuteKW, mailActivityDefaultTypeXMLIDs)
	odooTypes := mailActivityTypeSeedFacts(t, "odoo", h.odooExecuteKW, mailActivityDefaultTypeXMLIDs)
	compareMailActivityDefaultTypes(t, godoTypes, odooTypes)

	// 3. Schedule a To-Do on a ZQ7 partner and complete it (keep_done false, so
	//    the reference deletes the row).
	todoGodo := runMailActivityLeg(t, "godo", h.godoExecuteKW, cleanupHarness.godoExecuteKW, unique, "todo", mailActivityTodoXMLID, "")
	todoOdoo := runMailActivityLeg(t, "odoo", h.odooExecuteKW, cleanupHarness.odooExecuteKW, unique, "todo", mailActivityTodoXMLID, "")
	compareMailActivityLeg(t, "MAIL-002a activity_schedule/action_feedback (keep_done false)", todoGodo, todoOdoo)

	// 4. Schedule against a ZQ7 keep_done type created on both sides and complete
	//    it; the reference archives the row instead of deleting it.
	keepGodo := runMailActivityLeg(t, "godo", h.godoExecuteKW, cleanupHarness.godoExecuteKW, unique, "keepdone", "", unique+" Keep Done")
	keepOdoo := runMailActivityLeg(t, "odoo", h.odooExecuteKW, cleanupHarness.odooExecuteKW, unique, "keepdone", "", unique+" Keep Done")
	compareMailActivityLeg(t, "MAIL-002a activity_schedule/action_feedback (keep_done true)", keepGodo, keepOdoo)
}

// mailActivityFieldFact is the fields_get projection both sides are compared on.
type mailActivityFieldFact struct {
	Type     string
	Required bool
	Readonly bool
	Label    string
}

func mailActivityFieldsGet(t *testing.T, side string, exec mailExecutor, model string) map[string]mailActivityFieldFact {
	t.Helper()
	result, class, err := exec(t, model, "fields_get", []interface{}{}, nil)
	if err != nil || class != nil {
		t.Fatalf("%s: %s fields_get failed: err=%v class=%+v", side, model, err, class)
	}
	fields, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("%s: %s fields_get returned %#v, want an object", side, model, result)
	}
	out := make(map[string]mailActivityFieldFact, len(fields))
	for name, meta := range fields {
		attributes, ok := meta.(map[string]interface{})
		if !ok {
			continue
		}
		out[name] = mailActivityFieldFact{
			Type:     fmt.Sprint(attributes["type"]),
			Required: mailActivityBool(attributes["required"]),
			Readonly: mailActivityBool(attributes["readonly"]),
			Label:    fmt.Sprint(attributes["string"]),
		}
	}
	return out
}

// compareMailActivityFields asserts every field godo declares on model exists on
// the reference with the same type/required/readonly/label, except the recorded
// divergences. Fields the reference has that godo does not build are logged,
// not failed.
func compareMailActivityFields(t *testing.T, model string, godo, odoo map[string]mailActivityFieldFact) {
	t.Helper()
	var godoOnly, refOnly []string
	for name, candidate := range godo {
		reference, present := odoo[name]
		if !present {
			godoOnly = append(godoOnly, name)
			continue
		}
		key := model + "." + name
		if reason, recorded := mailActivityFieldDivergences[key]; recorded {
			t.Logf("recorded divergence %s: %s (godo %+v; reference %+v)", key, reason, candidate, reference)
			continue
		}
		if candidate != reference {
			t.Errorf("%s: godo fields_get %+v, reference %+v", key, candidate, reference)
		}
	}
	for name := range odoo {
		if _, present := godo[name]; !present {
			refOnly = append(refOnly, name)
		}
	}
	sort.Strings(godoOnly)
	sort.Strings(refOnly)
	if len(godoOnly) > 0 {
		t.Errorf("%s: godo declares fields the reference does not have: %v", model, godoOnly)
	}
	t.Logf("%s: reference-only fields godo does not build (recorded): %v", model, refOnly)
}

// mailActivityTypeSeedFacts resolves the pinned xmlids to the stored type rows
// on one side. A missing xmlid is a nil fact so the comparison reports it.
func mailActivityTypeSeedFacts(t *testing.T, side string, exec mailExecutor, xmlids []string) map[string]map[string]interface{} {
	t.Helper()
	// The set of mail.activity.type xmlids this side seeds must be exactly the
	// pinned set; a stray or missing type is a divergence.
	seeded := mailActivityTypeSeededXMLIDs(t, side, exec)
	pinned := map[string]bool{}
	for _, xmlid := range xmlids {
		pinned[xmlid] = true
	}
	var extra, missing []string
	for xmlid := range seeded {
		if !pinned[xmlid] {
			extra = append(extra, xmlid)
		}
	}
	for xmlid := range pinned {
		if !seeded[xmlid] {
			missing = append(missing, xmlid)
		}
	}
	sort.Strings(extra)
	sort.Strings(missing)
	if len(extra) > 0 {
		t.Errorf("%s: seeds activity type xmlids the reference's mail module does not have: %v", side, extra)
	}
	if len(missing) > 0 {
		t.Errorf("%s: missing default activity type xmlids: %v", side, missing)
	}

	out := map[string]map[string]interface{}{}
	fields := []interface{}{"name", "icon", "sequence", "category", "delay_count", "delay_unit", "delay_from", "keep_done", "active"}
	for _, xmlid := range xmlids {
		module, name, _ := strings.Cut(xmlid, ".")
		domain := []interface{}{
			[]interface{}{"module", "=", module},
			[]interface{}{"name", "=", name},
			[]interface{}{"model", "=", mailActivityTypeModel},
		}
		result, class, err := exec(t, mailIRModelData, "search_read", []interface{}{domain}, map[string]interface{}{
			"fields": []interface{}{"res_id"},
		})
		if err != nil || class != nil {
			t.Fatalf("%s: resolve activity type xmlid %s failed: err=%v class=%+v", side, xmlid, err, class)
		}
		rows := asRecordList(t, side+" ir.model.data search_read", result)
		if len(rows) == 0 {
			out[xmlid] = nil
			continue
		}
		typeID := mailInt(t, side, "mail.activity.type xmlid res_id", rows[0]["res_id"])
		facts := mailActivityReadRow(t, side, exec, mailActivityTypeModel, typeID, fields)
		out[xmlid] = facts
	}
	return out
}

// mailActivityTypeSeededXMLIDs is the set of module.name xmlids this side has
// for model mail.activity.type, restricted to the mail module.
func mailActivityTypeSeededXMLIDs(t *testing.T, side string, exec mailExecutor) map[string]bool {
	t.Helper()
	domain := []interface{}{
		[]interface{}{"model", "=", mailActivityTypeModel},
		[]interface{}{"module", "=", "mail"},
	}
	result, class, err := exec(t, mailIRModelData, "search_read", []interface{}{domain}, map[string]interface{}{
		"fields": []interface{}{"module", "name"},
	})
	if err != nil || class != nil {
		t.Fatalf("%s: read mail.activity.type xmlids failed: err=%v class=%+v", side, err, class)
	}
	set := map[string]bool{}
	for _, row := range asRecordList(t, side+" ir.model.data search_read", result) {
		set[fmt.Sprintf("%v.%v", row["module"], row["name"])] = true
	}
	return set
}

func compareMailActivityDefaultTypes(t *testing.T, godo, odoo map[string]map[string]interface{}) {
	t.Helper()
	reference := Observation{Scenario: "MAIL-002a default activity types", Capability: "MAIL-002", Operation: "execute_kw", Result: odoo}
	candidate := Observation{Scenario: "MAIL-002a default activity types", Capability: "MAIL-002", Operation: "execute_kw", Result: godo}
	if err := Compare(reference, candidate, Options{IgnoreErrorMessage: true}); err != nil {
		t.Errorf("default activity types diverge from the pinned reference:\n%v", err)
		return
	}
	t.Logf("equivalent: the %d default activity types match the pinned reference", len(odoo))
}

// mailActivityReadRow reads exactly one row of a model by id and fails when it
// is not there. active_test is disabled so an archived row is still visible.
func mailActivityReadRow(t *testing.T, side string, exec mailExecutor, model string, id int64, fields []interface{}) map[string]interface{} {
	t.Helper()
	domain := []interface{}{[]interface{}{"id", "=", id}}
	result, class, err := exec(t, model, "search_read", []interface{}{domain}, map[string]interface{}{
		"fields":  fields,
		"context": map[string]interface{}{"active_test": false},
	})
	if err != nil || class != nil {
		t.Fatalf("%s: read %s %d failed: err=%v class=%+v", side, model, id, err, class)
	}
	rows := asRecordList(t, side+" "+model+" search_read", result)
	if len(rows) != 1 {
		t.Fatalf("%s: %s %d read returned %d rows, want 1", side, model, id, len(rows))
	}
	return rows[0]
}

// mailActivityLeg is one schedule/complete observation.
type mailActivityLeg struct {
	side string

	scheduleReturnType string
	feedbackReturnType string

	activityID int64

	typeName  string
	typeXMLID string

	summary      string
	noteText     string
	deadline     string
	assignee     string
	activeBefore bool

	messageModel      string
	messageType       string
	messageSubtype    string
	messageAuthor     string
	messageRecordName string
	messageBody       string
	messageBodyText   string

	countAfter       int64
	kept             bool
	keptActive       bool
	keptDateDone     bool
	keptDateDoneText string
}

// runMailActivityLeg creates a ZQ7 partner (and, when customTypeName is set, a
// ZQ7 keep_done activity type), schedules one activity, reads it back, completes
// it with action_feedback and observes the result. It registers its own
// cleanup, bound to cleanupExec so a failed scenario still removes its records.
func runMailActivityLeg(t *testing.T, side string, exec, cleanupExec mailExecutor, unique, label, typeXMLID, customTypeName string) mailActivityLeg {
	t.Helper()
	leg := mailActivityLeg{side: side}

	var activityTypeID int64
	if customTypeName != "" {
		created, class, err := exec(t, mailActivityTypeModel, "create", []interface{}{map[string]interface{}{
			"name":        customTypeName,
			"keep_done":   true,
			"delay_count": 0,
			"delay_unit":  "days",
			"delay_from":  "previous_activity",
		}}, nil)
		if err != nil || class != nil {
			t.Fatalf("%s: create ZQ7 activity type failed: err=%v class=%+v", side, err, class)
		}
		activityTypeID = mailInt(t, side, "mail.activity.type.create", created)
		leg.typeName = customTypeName
	}

	partnerName := unique + " " + label + " Partner"
	created, class, err := exec(t, "res.partner", "create", []interface{}{map[string]interface{}{"name": partnerName}}, nil)
	if err != nil || class != nil {
		t.Fatalf("%s: create ZQ7 partner failed: err=%v class=%+v", side, err, class)
	}
	partnerID := mailInt(t, side, "res.partner.create", created)

	summary := unique + " " + label + " summary"
	note := "<p>" + unique + " " + label + " note</p>"
	deadline := "2030-01-15"

	t.Cleanup(func() {
		// Remove the activities still attached to the partner (archived rows a
		// failed run left behind), then the type, then the partner itself.
		domain := []interface{}{
			[]interface{}{"res_model", "=", "res.partner"},
			[]interface{}{"res_id", "=", partnerID},
		}
		result, class, err := cleanupExec(t, mailActivityModel, "search_read", []interface{}{domain}, map[string]interface{}{
			"fields":  []interface{}{"id"},
			"context": map[string]interface{}{"active_test": false},
		})
		if err == nil && class == nil {
			ids := []interface{}{}
			for _, row := range asRecordList(t, side+" cleanup mail.activity search_read", result) {
				ids = append(ids, mailInt(t, side, "mail.activity.id", row["id"]))
			}
			if len(ids) > 0 {
				if _, class, err := cleanupExec(t, mailActivityModel, "unlink", []interface{}{ids}, nil); err != nil || class != nil {
					t.Logf("%s cleanup: unlink activities %v failed: err=%v class=%+v", side, ids, err, class)
				}
			}
		}
		if activityTypeID > 0 {
			if _, class, err := cleanupExec(t, mailActivityTypeModel, "unlink", []interface{}{[]interface{}{activityTypeID}}, nil); err != nil || class != nil {
				t.Logf("%s cleanup: unlink activity type %d failed: err=%v class=%+v", side, activityTypeID, err, class)
			}
		}
		if _, class, err := cleanupExec(t, "res.partner", "unlink", []interface{}{[]interface{}{partnerID}}, nil); err != nil || class != nil {
			t.Logf("%s cleanup: reference refused to unlink partner %d (err=%v class=%+v); archiving", side, partnerID, err, class)
			if _, class, err := cleanupExec(t, "res.partner", "write", []interface{}{[]interface{}{partnerID}, map[string]interface{}{"active": false}}, nil); err != nil || class != nil {
				t.Logf("%s cleanup: archive partner %d failed: err=%v class=%+v", side, partnerID, err, class)
			}
		}
	})

	scheduleArgs := map[string]interface{}{
		"date_deadline": deadline,
		"summary":       summary,
		"note":          note,
	}
	if typeXMLID != "" {
		scheduleArgs["act_type_xmlid"] = typeXMLID
	} else {
		scheduleArgs["activity_type_id"] = activityTypeID
	}
	scheduled, class, err := exec(t, "res.partner", "activity_schedule", []interface{}{[]interface{}{partnerID}}, scheduleArgs)
	if err != nil || class != nil {
		t.Fatalf("%s: activity_schedule failed: err=%v class=%+v", side, err, class)
	}
	leg.scheduleReturnType = fmt.Sprintf("%T", scheduled)

	// Read the created activity back. The reference returns the recordset repr
	// (a string over RPC), so the activity is found by its res_model/res_id
	// rather than by the return value.
	domain := []interface{}{
		[]interface{}{"res_model", "=", "res.partner"},
		[]interface{}{"res_id", "=", partnerID},
	}
	fields := []interface{}{"res_model", "res_id", "activity_type_id", "summary", "note", "date_deadline", "user_id", "active"}
	result, class, err := exec(t, mailActivityModel, "search_read", []interface{}{domain}, map[string]interface{}{"fields": fields})
	if err != nil || class != nil {
		t.Fatalf("%s: read activity back failed: err=%v class=%+v", side, err, class)
	}
	rows := asRecordList(t, side+" mail.activity search_read", result)
	if len(rows) != 1 {
		t.Fatalf("%s: activity_schedule created %d activities for partner %d, want 1", side, len(rows), partnerID)
	}
	row := rows[0]
	leg.activityID = mailInt(t, side, "mail.activity.id", row["id"])
	leg.summary = fmt.Sprint(row["summary"])
	leg.noteText = mailActivityTextContent(fmt.Sprint(row["note"]))
	leg.deadline = mailActivityDate(row["date_deadline"])
	leg.assignee = mailMany2oneName(row["user_id"])
	leg.activeBefore = mailActivityBool(row["active"])

	typeID := mailMany2oneID(row["activity_type_id"])
	if typeID > 0 {
		typeFields := []interface{}{"name"}
		typeRow := mailActivityReadRow(t, side, exec, mailActivityTypeModel, typeID, typeFields)
		leg.typeName = fmt.Sprint(typeRow["name"])
		leg.typeXMLID = mailActivityRecordXMLID(t, side, exec, mailActivityTypeModel, typeID)
	}

	feedback := unique + " " + label + " feedback"
	completed, class, err := exec(t, mailActivityModel, "action_feedback", []interface{}{[]interface{}{leg.activityID}}, map[string]interface{}{
		"feedback": feedback,
	})
	if err != nil || class != nil {
		t.Fatalf("%s: action_feedback failed: err=%v class=%+v", side, err, class)
	}
	leg.feedbackReturnType = fmt.Sprintf("%T", completed)
	messageID := mailInt(t, side, "action_feedback return", completed)
	leg.messageModel, _, leg.messageType, leg.messageBody, leg.messageSubtype, leg.messageAuthor, leg.messageRecordName =
		mailMessageFacts(t, side, exec, messageID)
	leg.messageBodyText = mailActivityTextContent(leg.messageBody)
	if leg.messageBodyText != mailActivityTextContent("<div><p>"+leg.typeName+" done: "+summary+"</p><div>Original note:</div><div>"+note+"</div><div>Feedback:</div><div>"+feedback+"</div></div>") {
		t.Logf("%s: activity feedback text %q (recorded markup/ordering divergence, not asserted)", side, leg.messageBodyText)
	}

	// Whether the row survived. search_count with the default active filter is
	// 0 once the reference has deleted or archived it; a read with
	// active_test=False says which of the two happened.
	leg.countAfter = mailSearchCount(t, side, exec, mailActivityModel, domain)
	all, class, err := exec(t, mailActivityModel, "search_read", []interface{}{domain}, map[string]interface{}{
		"fields":  []interface{}{"active", "date_done"},
		"context": map[string]interface{}{"active_test": false},
	})
	if err != nil || class != nil {
		t.Fatalf("%s: read activity after completion failed: err=%v class=%+v", side, err, class)
	}
	remaining := asRecordList(t, side+" mail.activity search_read", all)
	if len(remaining) > 0 {
		leg.kept = true
		leg.keptActive = mailActivityBool(remaining[0]["active"])
		leg.keptDateDoneText = mailActivityDate(remaining[0]["date_done"])
		leg.keptDateDone = leg.keptDateDoneText != ""
	}

	return leg
}

// mailActivityRecordXMLID resolves a record's module.name xmlid through
// ir_model_data, or "" when it has none.
func mailActivityRecordXMLID(t *testing.T, side string, exec mailExecutor, model string, id int64) string {
	t.Helper()
	domain := []interface{}{
		[]interface{}{"model", "=", model},
		[]interface{}{"res_id", "=", id},
	}
	result, class, err := exec(t, mailIRModelData, "search_read", []interface{}{domain}, map[string]interface{}{
		"fields": []interface{}{"module", "name"},
	})
	if err != nil || class != nil {
		t.Fatalf("%s: resolve %s %d xmlid failed: err=%v class=%+v", side, model, id, err, class)
	}
	rows := asRecordList(t, side+" ir_model_data search_read", result)
	if len(rows) == 0 {
		return ""
	}
	return fmt.Sprintf("%v.%v", rows[0]["module"], rows[0]["name"])
}

// compareMailActivityLeg asserts the schedule and completion behaviour the
// reference contract fixes. The raw bodies are kept in Metadata and ignored;
// only their text content is compared.
func compareMailActivityLeg(t *testing.T, scenario string, godo, odoo mailActivityLeg) {
	t.Helper()
	projection := func(leg mailActivityLeg) map[string]interface{} {
		return map[string]interface{}{
			"type_name":               leg.typeName,
			"type_xmlid":              leg.typeXMLID,
			"summary":                 leg.summary,
			"note_text":               leg.noteText,
			"deadline":                leg.deadline,
			"assignee":                leg.assignee,
			"active_before":           leg.activeBefore,
			"message_model":           leg.messageModel,
			"message_type":            leg.messageType,
			"message_subtype":         leg.messageSubtype,
			"message_author":          leg.messageAuthor,
			"message_record_name":     leg.messageRecordName,
			"message_body_text":       leg.messageBodyText,
			"activity_count_after":    leg.countAfter,
			"activity_kept":           leg.kept,
			"activity_kept_active":    leg.keptActive,
			"activity_kept_date_done": leg.keptDateDone,
		}
	}
	reference := Observation{
		Scenario:   scenario,
		Capability: "MAIL-002",
		Operation:  "execute_kw",
		Result:     projection(odoo),
		Metadata:   map[string]interface{}{"activity_schedule_return": odoo.scheduleReturnType, "action_feedback_return": odoo.feedbackReturnType, "message_body_raw": odoo.messageBody},
	}
	candidate := Observation{
		Scenario:   scenario,
		Capability: "MAIL-002",
		Operation:  "execute_kw",
		Result:     projection(godo),
		Metadata:   map[string]interface{}{"activity_schedule_return": godo.scheduleReturnType, "action_feedback_return": godo.feedbackReturnType, "message_body_raw": godo.messageBody},
	}
	if err := Compare(reference, candidate, Options{
		IgnoreErrorMessage: true,
		IgnoreMetadataKeys: []string{"activity_schedule_return", "action_feedback_return", "message_body_raw"},
	}); err != nil {
		t.Errorf("%s diverges from the pinned reference:\n%v", scenario, err)
		return
	}
	t.Logf("equivalent: godo matches the pinned reference for %q (reference schedule return %s, godo %s; kept=%v active=%v date_done=%v)",
		scenario, odoo.scheduleReturnType, godo.scheduleReturnType, godo.kept, godo.keptActive, godo.keptDateDone)
}

var mailActivityTagPattern = regexp.MustCompile(`<[^>]*>`)

// mailActivityTextContent reduces an HTML body to its visible text with all
// whitespace removed, so the comparison is on the words and punctuation the
// message shows, not on markup or template indentation.
func mailActivityTextContent(body string) string {
	text := mailActivityTagPattern.ReplaceAllString(body, "")
	text = html.UnescapeString(text)
	return strings.Join(strings.Fields(text), "")
}

// mailActivityBool reads a boolean attribute from either side's wire form.
func mailActivityBool(value interface{}) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		return typed == "true" || typed == "True"
	case float64:
		return typed != 0
	}
	return false
}

// mailActivityDate normalizes a date value to its calendar day: the reference
// answers "YYYY-MM-DD" while godo's JSON-RPC answers an RFC3339 timestamp
// (RPC-001). An absent date is "".
func mailActivityDate(value interface{}) string {
	switch typed := value.(type) {
	case string:
		if typed == "" || typed == "false" || typed == "False" {
			return ""
		}
		if len(typed) >= 10 {
			return typed[:10]
		}
		return typed
	}
	return ""
}
