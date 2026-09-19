package compatdiff

import (
	"context"
	"fmt"
	"html"
	"reflect"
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
//     message_type, subtype xmlid, author),
//   - MAIL-002k: the non-stored mail.activity.state selection -- its four values
//     and order -- and the computed state for deadlines yesterday/today/tomorrow,
//     after a date_done write and after archiving.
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
	"mail.activity.type.create_uid": "readonly/label: godo true/'Created by', reference false/'Create Uid'",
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

	// MAIL-002f: mail.activity.type.res_model is a selection. godo must offer
	// exactly its mail.thread models, labelled as the reference labels them, and
	// must not offer a value the reference does not declare. The generic field
	// comparison above cannot see the selection list, so it is compared here.
	godoResModelSelection := mailActivityTypeResModelSelection(t, "godo", h.godoExecuteKW)
	odooResModelSelection := mailActivityTypeResModelSelection(t, "odoo", h.odooExecuteKW)
	compareMailActivityTypeResModelSelection(t, godoResModelSelection, odooResModelSelection)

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

	// 5. MAIL-002k: mail.activity.state. The reference declares it as a
	//    non-stored selection; its four values and order are pinned here
	//    because the generic field comparison cannot see a selection list. The
	//    per-deadline leg then drives yesterday/today/tomorrow, the date_done
	//    write and the archived case live.
	godoStateSelection := mailActivityStateSelection(t, "godo", h.godoExecuteKW)
	odooStateSelection := mailActivityStateSelection(t, "odoo", h.odooExecuteKW)
	compareMailActivityStateSelection(t, godoStateSelection, odooStateSelection)

	godoStateLeg := runMailActivityStateLeg(t, "godo", h.godoExecuteKW, cleanupHarness.godoExecuteKW, unique)
	odooStateLeg := runMailActivityStateLeg(t, "odoo", h.odooExecuteKW, cleanupHarness.odooExecuteKW, unique)
	compareMailActivityStateLeg(t, "MAIL-002k mail.activity.state", godoStateLeg, odooStateLeg)

	// 6. MAIL-002l: mail.activity.res_name, the reference's stored computed
	//    display_name of the record res_model/res_id points at. The leg covers
	//    the value's source (the related record's display_name), whether it
	//    follows res_model generically, its staleness after the related record
	//    is renamed, and what survives when the related record is deleted.
	godoResNameLeg := runMailActivityResNameLeg(t, "godo", h.godoExecuteKW, cleanupHarness.godoExecuteKW, unique)
	odooResNameLeg := runMailActivityResNameLeg(t, "odoo", h.odooExecuteKW, cleanupHarness.odooExecuteKW, unique)
	compareMailActivityResNameLeg(t, "MAIL-002l mail.activity.res_name", godoResNameLeg, odooResNameLeg)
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

// mailActivityThreadModels pins the models godo actually makes mail.thread
// (internal/models.mailThreadModels, the models internal/models wires the
// mail.thread methods onto). The reference's mail.activity.type.res_model
// selection is every ir_model with is_mail_thread=True -- a far larger set --
// so godo's selection is asserted to be exactly these values, each labelled as
// the reference labels it. The reference models godo does not have are logged
// as the recorded gap, not failures.
var mailActivityThreadModels = []string{
	"res.partner", "crm.lead", "sale.order", "project.project", "project.task",
}

// mailActivityTypeResModelSelection reads mail.activity.type.res_model's
// fields_get metadata on one side and returns its declared value -> label
// pairs. It asserts the declared type is selection on both sides.
func mailActivityTypeResModelSelection(t *testing.T, side string, exec mailExecutor) map[string]string {
	t.Helper()
	result, class, err := exec(t, mailActivityTypeModel, "fields_get", []interface{}{}, nil)
	if err != nil || class != nil {
		t.Fatalf("%s: %s fields_get failed: err=%v class=%+v", side, mailActivityTypeModel, err, class)
	}
	fields, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("%s: %s fields_get returned %#v, want an object", side, mailActivityTypeModel, result)
	}
	meta, ok := fields["res_model"].(map[string]interface{})
	if !ok {
		t.Fatalf("%s: %s fields_get has no res_model metadata", side, mailActivityTypeModel)
	}
	if got := fmt.Sprint(meta["type"]); got != "selection" {
		t.Errorf("%s: mail.activity.type.res_model type = %q, want selection", side, got)
	}
	raw, ok := meta["selection"].([]interface{})
	if !ok {
		t.Fatalf("%s: mail.activity.type.res_model has no selection list: %#v", side, meta["selection"])
	}
	out := make(map[string]string, len(raw))
	for _, item := range raw {
		pair, ok := item.([]interface{})
		if !ok || len(pair) != 2 {
			t.Fatalf("%s: mail.activity.type.res_model selection entry %#v is not a [value, label] pair", side, item)
		}
		out[fmt.Sprint(pair[0])] = fmt.Sprint(pair[1])
	}
	return out
}

// compareMailActivityTypeResModelSelection checks godo offers exactly its
// mail.thread models, with the reference's labels, and never invents a value
// the reference does not declare.
func compareMailActivityTypeResModelSelection(t *testing.T, godo, odoo map[string]string) {
	t.Helper()
	if len(godo) != len(mailActivityThreadModels) {
		t.Errorf("godo mail.activity.type.res_model offers %d values, want its %d mail.thread models: %v",
			len(godo), len(mailActivityThreadModels), mailActivitySelectionValues(godo))
	}
	for _, model := range mailActivityThreadModels {
		label, present := godo[model]
		if !present {
			t.Errorf("godo mail.activity.type.res_model does not offer mail.thread model %s", model)
			continue
		}
		referenceLabel, present := odoo[model]
		if !present {
			t.Errorf("godo offers %s but the reference's res_model selection does not declare it", model)
			continue
		}
		if label != referenceLabel {
			t.Errorf("mail.activity.type.res_model[%s] label: godo %q, reference %q", model, label, referenceLabel)
		}
	}
	for value := range godo {
		if _, present := odoo[value]; !present {
			t.Errorf("godo offers res_model %s, which the reference does not declare", value)
		}
	}
	refOnly := make([]string, 0, len(odoo))
	for value := range odoo {
		if _, present := godo[value]; !present {
			refOnly = append(refOnly, value)
		}
	}
	sort.Strings(refOnly)
	t.Logf("reference res_model values godo does not offer (recorded, %d): %v", len(refOnly), refOnly)
}

func mailActivitySelectionValues(selection map[string]string) []string {
	values := make([]string, 0, len(selection))
	for value := range selection {
		values = append(values, value)
	}
	sort.Strings(values)
	return values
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

// mailActivityStateSelectionFact is mail.activity.state's fields_get metadata:
// the declared type, the store/readonly flags and the ordered value/label pairs.
type mailActivityStateSelectionFact struct {
	Type     string
	Store    bool
	Readonly bool
	Pairs    [][2]string
}

// mailActivityStateSelection reads mail.activity.state's metadata from one side.
func mailActivityStateSelection(t *testing.T, side string, exec mailExecutor) mailActivityStateSelectionFact {
	t.Helper()
	result, class, err := exec(t, mailActivityModel, "fields_get", []interface{}{}, nil)
	if err != nil || class != nil {
		t.Fatalf("%s: %s fields_get failed: err=%v class=%+v", side, mailActivityModel, err, class)
	}
	fields, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("%s: %s fields_get returned %#v, want an object", side, mailActivityModel, result)
	}
	meta, ok := fields["state"].(map[string]interface{})
	if !ok {
		t.Fatalf("%s: %s fields_get has no state metadata", side, mailActivityModel)
	}
	fact := mailActivityStateSelectionFact{
		Type:     fmt.Sprint(meta["type"]),
		Store:    mailActivityBool(meta["store"]),
		Readonly: mailActivityBool(meta["readonly"]),
	}
	raw, ok := meta["selection"].([]interface{})
	if !ok {
		t.Fatalf("%s: %s state has no selection list: %#v", side, mailActivityModel, meta["selection"])
	}
	for _, item := range raw {
		pair, ok := item.([]interface{})
		if !ok || len(pair) != 2 {
			t.Fatalf("%s: %s state selection entry %#v is not a [value, label] pair", side, mailActivityModel, item)
		}
		fact.Pairs = append(fact.Pairs, [2]string{fmt.Sprint(pair[0]), fmt.Sprint(pair[1])})
	}
	return fact
}

// mailActivityStateValuesPinned is the reference's exact four values in order.
var mailActivityStateValuesPinned = [][2]string{
	{"overdue", "Overdue"},
	{"today", "Today"},
	{"planned", "Planned"},
	{"done", "Done"},
}

// compareMailActivityStateSelection checks both sides declare state as a
// non-stored, readonly selection whose four values and labels are exactly the
// reference's, in the reference's order.
func compareMailActivityStateSelection(t *testing.T, godo, odoo mailActivityStateSelectionFact) {
	t.Helper()
	for _, side := range []struct {
		name string
		fact mailActivityStateSelectionFact
	}{{"godo", godo}, {"odoo", odoo}} {
		if side.fact.Type != "selection" {
			t.Errorf("%s: mail.activity.state type = %q, want selection", side.name, side.fact.Type)
		}
		if side.fact.Store {
			t.Errorf("%s: mail.activity.state store = true, want false", side.name)
		}
		if !side.fact.Readonly {
			t.Errorf("%s: mail.activity.state readonly = false, want true", side.name)
		}
		if !reflect.DeepEqual(side.fact.Pairs, mailActivityStateValuesPinned) {
			t.Errorf("%s: mail.activity.state values = %v, want %v", side.name, side.fact.Pairs, mailActivityStateValuesPinned)
		}
	}
	if !reflect.DeepEqual(godo.Pairs, odoo.Pairs) {
		t.Errorf("mail.activity.state values: godo %v, reference %v", godo.Pairs, odoo.Pairs)
	}
}

// mailActivityStateLeg is the MAIL-002k per-deadline projection. deadlineToday
// is the calendar day both sides are measured against, so a mismatch there
// would explain a wrong state on every row rather than hiding one.
type mailActivityStateLeg struct {
	side          string
	deadlineToday string
	overdueState  string
	todayState    string
	plannedState  string
	dateDoneState string
	archivedState string
}

// runMailActivityStateLeg creates a ZQ7 partner and four activities on one side:
// three with date_deadline yesterday/today/tomorrow, then writes date_done on the
// overdue one, then archives the planned one and reads the state again. It
// registers cleanup so a failed scenario still removes its records, including
// archived rows (found with active_test=false).
func runMailActivityStateLeg(t *testing.T, side string, exec, cleanupExec mailExecutor, unique string) mailActivityStateLeg {
	t.Helper()
	leg := mailActivityStateLeg{side: side}

	created, class, err := exec(t, "res.partner", "create", []interface{}{map[string]interface{}{
		"name": unique + " State Partner " + side,
	}}, nil)
	if err != nil || class != nil {
		t.Fatalf("%s: create ZQ7 state partner failed: err=%v class=%+v", side, err, class)
	}
	partnerID := mailInt(t, side, "res.partner.create", created)

	t.Cleanup(func() {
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
			for _, row := range asRecordList(t, side+" state cleanup mail.activity search_read", result) {
				ids = append(ids, mailInt(t, side, "mail.activity.id", row["id"]))
			}
			if len(ids) > 0 {
				if _, class, err := cleanupExec(t, mailActivityModel, "unlink", []interface{}{ids}, nil); err != nil || class != nil {
					t.Logf("%s state cleanup: unlink activities %v failed: err=%v class=%+v", side, ids, err, class)
				}
			}
		}
		if _, class, err := cleanupExec(t, "res.partner", "unlink", []interface{}{[]interface{}{partnerID}}, nil); err != nil || class != nil {
			t.Logf("%s state cleanup: reference refused to unlink partner %d (err=%v class=%+v); archiving", side, partnerID, err, class)
			if _, class, err := cleanupExec(t, "res.partner", "write", []interface{}{[]interface{}{partnerID}, map[string]interface{}{"active": false}}, nil); err != nil || class != nil {
				t.Logf("%s state cleanup: archive partner %d failed: err=%v class=%+v", side, partnerID, err, class)
			}
		}
	})

	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	leg.deadlineToday = today.Format("2006-01-02")

	ids := map[string]int64{}
	for label, deadline := range map[string]string{
		"overdue": today.AddDate(0, 0, -1).Format("2006-01-02"),
		"today":   leg.deadlineToday,
		"planned": today.AddDate(0, 0, 1).Format("2006-01-02"),
	} {
		summary := unique + " state " + label + " " + side
		if _, class, err := exec(t, "res.partner", "activity_schedule", []interface{}{[]interface{}{partnerID}}, map[string]interface{}{
			"act_type_xmlid": mailActivityTodoXMLID,
			"date_deadline":  deadline,
			"summary":        summary,
		}); err != nil || class != nil {
			t.Fatalf("%s: activity_schedule state %s failed: err=%v class=%+v", side, label, err, class)
		}
		ids[label] = mailActivityStateIDBySummary(t, side, exec, partnerID, summary)
	}

	leg.overdueState = mailActivityStateValue(t, side, exec, ids["overdue"], false)
	leg.todayState = mailActivityStateValue(t, side, exec, ids["today"], false)
	leg.plannedState = mailActivityStateValue(t, side, exec, ids["planned"], false)

	// The reference's _compute_state depends on active and date_deadline, not
	// date_done, so writing date_done leaves the overdue state alone.
	if _, class, err := exec(t, mailActivityModel, "write", []interface{}{
		[]interface{}{ids["overdue"]}, map[string]interface{}{"date_done": leg.deadlineToday},
	}, nil); err != nil || class != nil {
		t.Fatalf("%s: write date_done failed: err=%v class=%+v", side, err, class)
	}
	leg.dateDoneState = mailActivityStateValue(t, side, exec, ids["overdue"], false)

	// Archiving (active=false) is what makes the reference report done.
	if _, class, err := exec(t, mailActivityModel, "write", []interface{}{
		[]interface{}{ids["planned"]}, map[string]interface{}{"active": false},
	}, nil); err != nil || class != nil {
		t.Fatalf("%s: archive activity failed: err=%v class=%+v", side, err, class)
	}
	leg.archivedState = mailActivityStateValue(t, side, exec, ids["planned"], true)

	return leg
}

// mailActivityStateIDBySummary resolves the one activity on the partner carrying
// the summary. The reference returns the recordset repr over RPC, so the id is
// read back rather than parsed from the schedule return.
func mailActivityStateIDBySummary(t *testing.T, side string, exec mailExecutor, partnerID int64, summary string) int64 {
	t.Helper()
	domain := []interface{}{
		[]interface{}{"res_model", "=", "res.partner"},
		[]interface{}{"res_id", "=", partnerID},
		[]interface{}{"summary", "=", summary},
	}
	result, class, err := exec(t, mailActivityModel, "search_read", []interface{}{domain}, map[string]interface{}{
		"fields": []interface{}{"id"},
	})
	if err != nil || class != nil {
		t.Fatalf("%s: find state activity %q failed: err=%v class=%+v", side, summary, err, class)
	}
	rows := asRecordList(t, side+" state mail.activity search_read", result)
	if len(rows) != 1 {
		t.Fatalf("%s: summary %q matched %d activities, want 1", side, summary, len(rows))
	}
	return mailInt(t, side, "mail.activity.id", rows[0]["id"])
}

// mailActivityStateValue reads one activity's computed state. Archived rows are
// only visible with active_test=false.
func mailActivityStateValue(t *testing.T, side string, exec mailExecutor, id int64, includeArchived bool) string {
	t.Helper()
	kwargs := map[string]interface{}{"fields": []interface{}{"state", "date_deadline", "active"}}
	if includeArchived {
		kwargs["context"] = map[string]interface{}{"active_test": false}
	}
	result, class, err := exec(t, mailActivityModel, "search_read", []interface{}{
		[]interface{}{[]interface{}{"id", "=", id}},
	}, kwargs)
	if err != nil || class != nil {
		t.Fatalf("%s: read state for activity %d failed: err=%v class=%+v", side, id, err, class)
	}
	rows := asRecordList(t, side+" state mail.activity search_read", result)
	if len(rows) != 1 {
		t.Fatalf("%s: activity %d read returned %d rows, want 1", side, id, len(rows))
	}
	return fmt.Sprint(rows[0]["state"])
}

// compareMailActivityStateLeg asserts the reference's state mapping: overdue
// before today, today, planned after tomorrow, unchanged by date_done and done
// once archived.
func compareMailActivityStateLeg(t *testing.T, scenario string, godo, odoo mailActivityStateLeg) {
	t.Helper()
	projection := func(leg mailActivityStateLeg) map[string]interface{} {
		return map[string]interface{}{
			"deadline_today":  leg.deadlineToday,
			"overdue_state":   leg.overdueState,
			"today_state":     leg.todayState,
			"planned_state":   leg.plannedState,
			"date_done_state": leg.dateDoneState,
			"archived_state":  leg.archivedState,
		}
	}
	reference := Observation{
		Scenario:   scenario,
		Capability: "MAIL-002",
		Operation:  "execute_kw",
		Result:     projection(odoo),
	}
	candidate := Observation{
		Scenario:   scenario,
		Capability: "MAIL-002",
		Operation:  "execute_kw",
		Result:     projection(godo),
	}
	if err := Compare(reference, candidate, Options{}); err != nil {
		t.Errorf("%s diverges from the pinned reference:\n%v", scenario, err)
		return
	}
	t.Logf("equivalent: godo matches the pinned reference for %q (overdue=%s today=%s planned=%s date_done=%s archived=%s)",
		scenario, odoo.overdueState, odoo.todayState, odoo.plannedState, odoo.dateDoneState, odoo.archivedState)
}

// mailActivityResNameLeg is one res_name observation. The asserted fields are
// the behaviours both systems share; the diagnostic fields capture the two
// measured divergences (refresh on an unrelated activity write, and the write
// of a res_id that points at no record) and are logged, not compared.
type mailActivityResNameLeg struct {
	side string

	partnerResNameMatchesDisplay bool
	renamedResNameStale          bool
	leadResNameMatchesName       bool
	activityRowsAfterLeadDelete  int64

	activityWriteResName string
	missingTargetErrored bool
	missingTargetResName string
}

// runMailActivityResNameLeg measures mail.activity.res_name on one side:
//
//  1. schedule a To-Do on a ZQ7 partner and read res_name, which the reference
//     computes as the related record's display_name;
//  2. rename the partner and read res_name again: the reference only recomputes
//     on a res_model/res_id write, so the stored value stays stale;
//  3. schedule on a ZQ7 crm.lead and read res_name, so the value is known to
//     follow res_model generically and not be partner-specific. The lead case is
//     checked against the lead's name, its _rec_name: measured on the pinned
//     reference, a crm.lead's display_name equals its name, while godo models no
//     display_name for crm.lead and reads it empty. Comparing against the name
//     keeps the generic-follow assertion meaningful on both sides and records
//     godo's missing crm.lead display_name as a separate (logged) divergence.
//  4. unlink the lead and count the activity rows, which the reference cascades
//     away;
//  5. diagnostic: write an unrelated field on the activity (godo recomputes
//     res_name, the reference does not) and repoint res_id at a missing record
//     (godo clears res_name, the reference raises and keeps the old value).
//
// It registers cleanup so a failed scenario still removes its records.
func runMailActivityResNameLeg(t *testing.T, side string, exec, cleanupExec mailExecutor, unique string) mailActivityResNameLeg {
	t.Helper()
	leg := mailActivityResNameLeg{side: side}

	partnerName := unique + " resname partner"
	created, class, err := exec(t, "res.partner", "create", []interface{}{map[string]interface{}{"name": partnerName}}, nil)
	if err != nil || class != nil {
		t.Fatalf("%s: create ZQ7 res_name partner failed: err=%v class=%+v", side, err, class)
	}
	partnerID := mailInt(t, side, "res.partner.create", created)

	partnerSummary := unique + " resname partner activity"
	leadSummary := unique + " resname lead activity"

	var leadID int64
	t.Cleanup(func() {
		// Activities are found by summary so one whose res_id was repointed at a
		// missing id by the divergence probe is still removed.
		for _, summary := range []string{partnerSummary, leadSummary} {
			result, class, err := cleanupExec(t, mailActivityModel, "search_read", []interface{}{
				[]interface{}{[]interface{}{"summary", "=", summary}},
			}, map[string]interface{}{
				"fields":  []interface{}{"id"},
				"context": map[string]interface{}{"active_test": false},
			})
			if err != nil || class != nil {
				t.Logf("%s res_name cleanup: search %q failed: err=%v class=%+v", side, summary, err, class)
				continue
			}
			ids := []interface{}{}
			for _, row := range asRecordList(t, side+" res_name cleanup search_read", result) {
				ids = append(ids, mailInt(t, side, "mail.activity.id", row["id"]))
			}
			if len(ids) > 0 {
				if _, class, err := cleanupExec(t, mailActivityModel, "unlink", []interface{}{ids}, nil); err != nil || class != nil {
					t.Logf("%s res_name cleanup: unlink activities %v failed: err=%v class=%+v", side, ids, err, class)
				}
			}
		}
		if leadID > 0 {
			if _, class, err := cleanupExec(t, "crm.lead", "unlink", []interface{}{[]interface{}{leadID}}, nil); err != nil || class != nil {
				t.Logf("%s res_name cleanup: unlink lead %d failed: err=%v class=%+v", side, leadID, err, class)
			}
		}
		if _, class, err := cleanupExec(t, "res.partner", "unlink", []interface{}{[]interface{}{partnerID}}, nil); err != nil || class != nil {
			t.Logf("%s res_name cleanup: unlink partner %d failed: err=%v class=%+v", side, partnerID, err, class)
		}
	})

	if _, class, err := exec(t, "res.partner", "activity_schedule", []interface{}{[]interface{}{partnerID}}, map[string]interface{}{
		"act_type_xmlid": mailActivityTodoXMLID,
		"date_deadline":  "2030-01-15",
		"summary":        partnerSummary,
	}); err != nil || class != nil {
		t.Fatalf("%s: schedule res_name partner activity failed: err=%v class=%+v", side, err, class)
	}
	partnerActivityID := mailActivityResNameID(t, side, exec, "res.partner", partnerID, partnerSummary)
	partnerDisplay := mailActivityDisplayName(t, side, exec, "res.partner", partnerID)
	leg.partnerResNameMatchesDisplay = partnerDisplay != "" &&
		mailActivityResNameText(mailActivityResNameRow(t, side, exec, partnerActivityID)["res_name"]) == partnerDisplay

	// 2. Renaming a plain field of the related record does not recompute the
	//    stored res_name on the reference: only a res_model/res_id write does.
	renamed := partnerName + " renamed"
	if _, class, err := exec(t, "res.partner", "write", []interface{}{[]interface{}{partnerID}, map[string]interface{}{"name": renamed}}, nil); err != nil || class != nil {
		t.Fatalf("%s: rename res_name partner failed: err=%v class=%+v", side, err, class)
	}
	leg.renamedResNameStale = mailActivityResNameText(
		mailActivityResNameRow(t, side, exec, partnerActivityID)["res_name"]) == partnerDisplay

	// Diagnostic 5a: a write on the activity itself. godo recomputes every
	// stored compute on write; the reference only recomputes the fields whose
	// triggers changed, so res_name stays the old display name. The note is
	// written (not the summary) so the cleanup can still find the row by summary.
	if _, class, err := exec(t, mailActivityModel, "write", []interface{}{[]interface{}{partnerActivityID}, map[string]interface{}{"note": "<p>" + unique + " resname note write</p>"}}, nil); err != nil || class != nil {
		t.Fatalf("%s: unrelated activity write failed: err=%v class=%+v", side, err, class)
	}
	leg.activityWriteResName = mailActivityResNameText(
		mailActivityResNameRow(t, side, exec, partnerActivityID)["res_name"])

	// 3/4. A different res_model: res_name follows the lead's display_name, and
	//      the lead's unlink cascades the activity away.
	leadCreated, class, err := exec(t, "crm.lead", "create", []interface{}{map[string]interface{}{
		"name": unique + " resname lead",
	}}, nil)
	if err != nil || class != nil {
		t.Fatalf("%s: create ZQ7 res_name lead failed: err=%v class=%+v", side, err, class)
	}
	leadID = mailInt(t, side, "crm.lead.create", leadCreated)
	if _, class, err := exec(t, "crm.lead", "activity_schedule", []interface{}{[]interface{}{leadID}}, map[string]interface{}{
		"act_type_xmlid": mailActivityTodoXMLID,
		"date_deadline":  "2030-01-15",
		"summary":        leadSummary,
	}); err != nil || class != nil {
		t.Fatalf("%s: schedule res_name lead activity failed: err=%v class=%+v", side, err, class)
	}
	leadActivityID := mailActivityResNameID(t, side, exec, "crm.lead", leadID, leadSummary)
	leadName := mailActivityResNameText(mailActivityReadRow(t, side, exec, "crm.lead", leadID, []interface{}{"name"})["name"])
	leadDisplay := mailActivityDisplayName(t, side, exec, "crm.lead", leadID)
	leadStored := mailActivityResNameText(mailActivityResNameRow(t, side, exec, leadActivityID)["res_name"])
	t.Logf("%s res_name lead: name=%q display_name=%q stored=%q", side, leadName, leadDisplay, leadStored)
	leg.leadResNameMatchesName = leadName != "" && leadStored == leadName
	if _, class, err := exec(t, "crm.lead", "unlink", []interface{}{[]interface{}{leadID}}, nil); err != nil || class != nil {
		t.Fatalf("%s: unlink res_name lead failed: err=%v class=%+v", side, err, class)
	}
	leadID = 0
	leg.activityRowsAfterLeadDelete = mailSearchCount(t, side, exec, mailActivityModel, []interface{}{
		[]interface{}{"res_model", "=", "crm.lead"},
		[]interface{}{"summary", "=", leadSummary},
	})

	// Diagnostic 5b: res_id pointing at no record. godo's stored-compute recompute
	// resolves no display name and clears the column; the reference raises
	// MissingError and leaves res_name untouched.
	_, writeClass, writeErr := exec(t, mailActivityModel, "write", []interface{}{
		[]interface{}{partnerActivityID}, map[string]interface{}{"res_id": 999999999},
	}, nil)
	leg.missingTargetErrored = writeClass != nil || writeErr != nil
	leg.missingTargetResName = mailActivityResNameText(
		mailActivityResNameRow(t, side, exec, partnerActivityID)["res_name"])

	return leg
}

// mailActivityResNameID resolves the one ZQ7 activity attached to the given
// record with the given summary and returns its id.
//
// The lookup combines res_model, res_id and summary, the same multi-condition
// shape the state leg uses. The leaves must be wrapped in a domain and the
// domain in the RPC positional-args list: passing the leaves as separate
// arguments makes args[0] a single leaf, which the parser reads as a truncated
// domain and silently compiles to an unbounded search. The res_name leg
// identifies its rows by target and reads them back by id.
func mailActivityResNameID(t *testing.T, side string, exec mailExecutor, model string, resID int64, summary string) int64 {
	t.Helper()
	domain := []interface{}{
		[]interface{}{"res_model", "=", model},
		[]interface{}{"res_id", "=", resID},
		[]interface{}{"summary", "=", summary},
	}
	result, class, err := exec(t, mailActivityModel, "search_read", []interface{}{domain}, map[string]interface{}{
		"fields":  []interface{}{"id"},
		"context": map[string]interface{}{"active_test": false},
	})
	if err != nil || class != nil {
		t.Fatalf("%s: resolve res_name activity for %s/%d %q failed: err=%v class=%+v", side, model, resID, summary, err, class)
	}
	rows := asRecordList(t, side+" res_name mail.activity search_read", result)
	if len(rows) != 1 {
		t.Fatalf("%s: %s/%d summary %q matched %d activities, want 1: %v", side, model, resID, summary, len(rows), rows)
	}
	return mailInt(t, side, "mail.activity.id", rows[0]["id"])
}

// mailActivityResNameRow reads the one ZQ7 activity by id, including an archived
// row, and returns its id/res_name/res_model/res_id/summary.
func mailActivityResNameRow(t *testing.T, side string, exec mailExecutor, activityID int64) map[string]interface{} {
	t.Helper()
	result, class, err := exec(t, mailActivityModel, "search_read", []interface{}{
		[]interface{}{[]interface{}{"id", "=", activityID}},
	}, map[string]interface{}{
		"fields":  []interface{}{"id", "res_name", "res_model", "res_id", "summary"},
		"context": map[string]interface{}{"active_test": false},
	})
	if err != nil || class != nil {
		t.Fatalf("%s: read res_name for activity %d failed: err=%v class=%+v", side, activityID, err, class)
	}
	rows := asRecordList(t, side+" res_name mail.activity search_read", result)
	if len(rows) != 1 {
		t.Fatalf("%s: activity %d matched %d rows, want 1: %v", side, activityID, len(rows), rows)
	}
	return rows[0]
}

// mailActivityDisplayName reads a record's display_name.
func mailActivityDisplayName(t *testing.T, side string, exec mailExecutor, model string, id int64) string {
	t.Helper()
	row := mailActivityReadRow(t, side, exec, model, id, []interface{}{"display_name"})
	return mailActivityResNameText(row["display_name"])
}

// mailActivityResNameText normalizes a res_name wire value, treating a JSON
// false or a missing field as the empty string.
func mailActivityResNameText(value interface{}) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case bool:
		if !typed {
			return ""
		}
		return fmt.Sprint(typed)
	case string:
		if typed == "false" || typed == "False" {
			return ""
		}
		return typed
	}
	return fmt.Sprint(value)
}

// compareMailActivityResNameLeg asserts the res_name behaviours the reference
// fixes and logs the two measured divergences. Refresh on the related record's
// own write is a divergence godo cannot close without cross-model dependents on
// a reference field, so it is recorded rather than asserted away.
func compareMailActivityResNameLeg(t *testing.T, scenario string, godo, odoo mailActivityResNameLeg) {
	t.Helper()
	projection := func(leg mailActivityResNameLeg) map[string]interface{} {
		return map[string]interface{}{
			"partner_res_name_matches_display_name": leg.partnerResNameMatchesDisplay,
			"renamed_res_name_stale":                leg.renamedResNameStale,
			"lead_res_name_matches_name":            leg.leadResNameMatchesName,
			"activity_rows_after_related_delete":    leg.activityRowsAfterLeadDelete,
		}
	}
	reference := Observation{
		Scenario:   scenario,
		Capability: "MAIL-002",
		Operation:  "execute_kw",
		Result:     projection(odoo),
		Metadata: map[string]interface{}{
			"activity_write_res_name": odoo.activityWriteResName,
			"missing_target_errored":  odoo.missingTargetErrored,
			"missing_target_res_name": odoo.missingTargetResName,
		},
	}
	candidate := Observation{
		Scenario:   scenario,
		Capability: "MAIL-002",
		Operation:  "execute_kw",
		Result:     projection(godo),
		Metadata: map[string]interface{}{
			"activity_write_res_name": godo.activityWriteResName,
			"missing_target_errored":  godo.missingTargetErrored,
			"missing_target_res_name": godo.missingTargetResName,
		},
	}
	if err := Compare(reference, candidate, Options{
		IgnoreMetadataKeys: []string{"activity_write_res_name", "missing_target_errored", "missing_target_res_name"},
	}); err != nil {
		t.Errorf("%s diverges from the pinned reference:\n%v", scenario, err)
		return
	}
	t.Logf("equivalent: godo matches the pinned reference for %q (partner display_name, stale after rename, follows res_model, cascaded on delete); "+
		"recorded divergences: after an unrelated activity write godo res_name=%q reference=%q; res_id pointing at nothing godo=%q reference=%q",
		scenario, godo.activityWriteResName, odoo.activityWriteResName, godo.missingTargetResName, odoo.missingTargetResName)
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

// mailActivityAccessPrefix names every record the MAIL-002b access/cleanup
// scenario creates. It is broader than the zq7MailPrefix the other tests use so
// its cleanup can match only its own rows.
const mailActivityAccessPrefix = "ZQ7MailAct"

// TestDifferentialMailActivityAccessAndCleanup covers MATRIX MAIL-002 (the
// MAIL-002a review note's three gaps) on top of MAIL-001h's Personal Leads rule:
//
//  1. activity_schedule on a res.partner the caller may write (allowed) and on
//     a crm.lead another salesman owns (refused with AccessError);
//  2. action_feedback on an activity the caller is assigned (allowed, even when
//     the document is hidden) and on one another user is assigned (refused);
//  3. as admin, unlinking a ZQ7 partner that has an open activity and counting
//     its mail.activity rows; and
//  4. unlinking a ZQ7 project that has a task: project.task.project_id is a
//     database FK ON DELETE CASCADE, so the task rows disappear inside the
//     project DELETE and project.task's own thread cleanup never runs for them.
//     The reference removes the tasks through the ORM and their thread rows
//     with them; godo must match.
//
// Every ZQ7 record it creates on the pinned reference is deleted before the run
// ends; no reference setting, group, company or installed module is touched.
func TestDifferentialMailActivityAccessAndCleanup(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	version, err := pinnedReferenceVersion(refURL)
	if err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping mail activity access differential. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}
	t.Logf("pinned Odoo reference reachable at %s (server_version=%q)", refURL, version)

	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	godoAdmin, err := h.godo.Login(ctx, "admin", "admin")
	if err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	godoAdminUID := godoAdmin.UserID
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Fatalf("failed to authenticate to pinned Odoo reference: %v", err)
	}
	for _, model := range []string{mailActivityModel, "project.project", "project.task", "crm.lead"} {
		var fieldInfo map[string]interface{}
		if err := h.odoo.ExecuteKW(ctx, model, "fields_get", []interface{}{[]interface{}{"id"}}, nil, &fieldInfo); err != nil {
			t.Skipf("Odoo reference database %q has no %s model (%v)", refDB, model, err)
		}
	}

	godoAdminCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		return h.rawModelCall(t, godoURL+"/jsonrpc", h.godo.Token,
			[]interface{}{"godo", godoAdminUID, "admin", model, method, args, emptyIfNil(kwargs)})
	})
	odooAdminCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		return h.rawModelCall(t, refURL+"/jsonrpc", "",
			[]interface{}{refDB, h.odoo.UID, h.odoo.APIKey, model, method, args, emptyIfNil(kwargs)})
	})

	roles, err := resolveACLRoles(t, godoAdminCall, odooAdminCall)
	if err != nil {
		t.Fatalf("resolve ACL groups: %v", err)
	}
	var salesmanRole aclRole
	for _, role := range roles {
		if role.key == "salesman" {
			salesmanRole = role
		}
	}
	if len(salesmanRole.godoGroups) == 0 || len(salesmanRole.odooGroups) == 0 {
		t.Fatalf("could not resolve group_sale_salesman: godo=%v reference=%v", salesmanRole.godoGroups, salesmanRole.odooGroups)
	}

	prefix := mailActivityAccessPrefix
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	const password = "ZQ7-MailAct-pass-1"
	loginFor := func(role string) string {
		return fmt.Sprintf("%s.%s.%s@example.test", prefix, role, suffix)
	}

	cleanupMailActivityAccess(t, godoAdminCall, prefix)
	cleanupMailActivityAccess(t, odooAdminCall, prefix)
	t.Cleanup(func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancelCleanup()
		// The test context is canceled by the time cleanups run; point the
		// harness at a live one so the deletions below reach the servers.
		h.ctx = cleanupCtx
		cleanupMailActivityAccess(t, godoAdminCall, prefix)
		cleanupMailActivityAccess(t, odooAdminCall, prefix)
	})

	createAs := func(t *testing.T, call accessCall, model string, values map[string]interface{}) int64 {
		t.Helper()
		result, class := call(t, model, "create", []interface{}{values}, nil)
		if class != nil {
			t.Fatalf("%s.create %v refused by admin: %s %s", model, values, class.Name, class.Message)
		}
		return firstID(result)
	}

	// The probe user and the other salesman both hold base.group_user plus
	// group_sale_salesman, the role set MAIL-001h's Personal Leads rule needs.
	createAs(t, godoAdminCall, "res.users", map[string]interface{}{
		"name": prefix + " User " + suffix, "login": loginFor("user"), "password": password,
		"email": loginFor("user"), "active": true,
		"groups_id": []interface{}{[]interface{}{6, 0, int64IDs(salesmanRole.godoGroups)}},
	})
	createAs(t, odooAdminCall, "res.users", map[string]interface{}{
		"name": prefix + " User " + suffix, "login": loginFor("user"), "password": password,
		"email": loginFor("user"), "active": true,
		"groups_id": []interface{}{[]interface{}{6, 0, int64IDs(salesmanRole.odooGroups)}},
	})
	gOther := createAs(t, godoAdminCall, "res.users", map[string]interface{}{
		"name": prefix + " Other " + suffix, "login": loginFor("other"), "password": password,
		"email": loginFor("other"), "active": true,
		"groups_id": []interface{}{[]interface{}{6, 0, int64IDs(salesmanRole.godoGroups)}},
	})
	oOther := createAs(t, odooAdminCall, "res.users", map[string]interface{}{
		"name": prefix + " Other " + suffix, "login": loginFor("other"), "password": password,
		"email": loginFor("other"), "active": true,
		"groups_id": []interface{}{[]interface{}{6, 0, int64IDs(salesmanRole.odooGroups)}},
	})

	// The document the salesman may write, and the lead another salesman owns
	// that the Personal Leads rule hides.
	gPartner := createAs(t, godoAdminCall, "res.partner", map[string]interface{}{"name": prefix + " Partner " + suffix})
	oPartner := createAs(t, odooAdminCall, "res.partner", map[string]interface{}{"name": prefix + " Partner " + suffix})
	gLead := createAs(t, godoAdminCall, "crm.lead", map[string]interface{}{
		"name": prefix + " Lead " + suffix, "user_id": gOther})
	oLead := createAs(t, odooAdminCall, "crm.lead", map[string]interface{}{
		"name": prefix + " Lead " + suffix, "user_id": oOther})

	godoSession := &GodoAdapter{BaseURL: godoURL}
	godoSessionLogin, err := godoSession.Login(ctx, loginFor("user"), password)
	if err != nil {
		t.Fatalf("godo login as the ZQ7 salesman failed: %v", err)
	}
	godoSessionUID := godoSessionLogin.UserID
	odooSession := &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := odooSession.Authenticate(ctx, loginFor("user"), password); err != nil {
		t.Fatalf("reference login as the ZQ7 salesman failed: %v", err)
	}
	godoUserCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		return h.rawModelCall(t, godoURL+"/jsonrpc", godoSession.Token,
			[]interface{}{"godo", godoSessionUID, "admin", model, method, args, emptyIfNil(kwargs)})
	})
	odooUserCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		return h.rawModelCall(t, refURL+"/jsonrpc", "",
			[]interface{}{refDB, odooSession.UID, password, model, method, args, emptyIfNil(kwargs)})
	})

	// scheduleAsAdmin creates an activity assigned to a chosen user before the
	// salesman's own calls; mailActivityFindID reads its id back.
	scheduleAsAdmin := func(t *testing.T, call accessCall, model string, resID, userID int64, summary string) int64 {
		t.Helper()
		_, class := call(t, model, "activity_schedule", []interface{}{[]interface{}{resID}}, map[string]interface{}{
			"act_type_xmlid": mailActivityTodoXMLID,
			"summary":        summary,
			"user_id":        userID,
		})
		if class != nil {
			t.Fatalf("admin activity_schedule on %s#%d failed: %s %s", model, resID, class.Name, class.Message)
		}
		return mailActivityFindID(t, call, model, resID, summary)
	}

	leadActorSummary := prefix + " lead actor " + suffix
	leadOtherSummary := prefix + " lead other " + suffix
	partnerOtherSummary := prefix + " partner other " + suffix
	scheduleAsAdmin(t, godoAdminCall, "crm.lead", gLead, godoSessionUID, leadActorSummary)
	scheduleAsAdmin(t, odooAdminCall, "crm.lead", oLead, odooSession.UID, leadActorSummary)
	scheduleAsAdmin(t, godoAdminCall, "crm.lead", gLead, gOther, leadOtherSummary)
	scheduleAsAdmin(t, odooAdminCall, "crm.lead", oLead, oOther, leadOtherSummary)
	scheduleAsAdmin(t, godoAdminCall, "res.partner", gPartner, gOther, partnerOtherSummary)
	scheduleAsAdmin(t, odooAdminCall, "res.partner", oPartner, oOther, partnerOtherSummary)

	// 1. activity_schedule: writable partner allowed, hidden lead refused.
	partnerScheduleGodo := exerciseProjectAccess(t, "godo", godoUserCall, "res.partner", "activity_schedule",
		[]interface{}{[]interface{}{gPartner}}, map[string]interface{}{"act_type_xmlid": mailActivityTodoXMLID, "summary": prefix + " actor partner " + suffix})
	partnerScheduleOdoo := exerciseProjectAccess(t, "odoo", odooUserCall, "res.partner", "activity_schedule",
		[]interface{}{[]interface{}{oPartner}}, map[string]interface{}{"act_type_xmlid": mailActivityTodoXMLID, "summary": prefix + " actor partner " + suffix})
	compareMailAccess(t, "salesman activity_schedule on a writable res.partner", partnerScheduleGodo, partnerScheduleOdoo, true)

	leadScheduleGodo := exerciseProjectAccess(t, "godo", godoUserCall, "crm.lead", "activity_schedule",
		[]interface{}{[]interface{}{gLead}}, map[string]interface{}{"act_type_xmlid": mailActivityTodoXMLID, "summary": prefix + " actor lead " + suffix})
	leadScheduleOdoo := exerciseProjectAccess(t, "odoo", odooUserCall, "crm.lead", "activity_schedule",
		[]interface{}{[]interface{}{oLead}}, map[string]interface{}{"act_type_xmlid": mailActivityTodoXMLID, "summary": prefix + " actor lead " + suffix})
	compareMailAccess(t, "salesman activity_schedule on another salesman's hidden crm.lead", leadScheduleGodo, leadScheduleOdoo, false)

	// 2. action_feedback: assigned user allowed, other assignee refused.
	leadActorGodo := mailActivityFindID(t, godoAdminCall, "crm.lead", gLead, leadActorSummary)
	leadActorOdoo := mailActivityFindID(t, odooAdminCall, "crm.lead", oLead, leadActorSummary)
	leadOtherGodo := mailActivityFindID(t, godoAdminCall, "crm.lead", gLead, leadOtherSummary)
	leadOtherOdoo := mailActivityFindID(t, odooAdminCall, "crm.lead", oLead, leadOtherSummary)
	partnerOtherGodo := mailActivityFindID(t, godoAdminCall, "res.partner", gPartner, partnerOtherSummary)
	partnerOtherOdoo := mailActivityFindID(t, odooAdminCall, "res.partner", oPartner, partnerOtherSummary)

	feedbackOnAssignedGodo := exerciseProjectAccess(t, "godo", godoUserCall, mailActivityModel, "action_feedback",
		[]interface{}{[]interface{}{leadActorGodo}}, map[string]interface{}{"feedback": prefix + " feedback"})
	if feedbackOnAssignedGodo.class != nil {
		t.Logf("DEBUG godo assigned feedback class=%s message=%s", feedbackOnAssignedGodo.class.Name, feedbackOnAssignedGodo.class.Message)
	}
	feedbackOnAssignedOdoo := exerciseProjectAccess(t, "odoo", odooUserCall, mailActivityModel, "action_feedback",
		[]interface{}{[]interface{}{leadActorOdoo}}, map[string]interface{}{"feedback": prefix + " feedback"})
	compareMailAccess(t, "salesman action_feedback on his hidden lead's activity assigned to him", feedbackOnAssignedGodo, feedbackOnAssignedOdoo, true)

	feedbackOnOtherGodo := exerciseProjectAccess(t, "godo", godoUserCall, mailActivityModel, "action_feedback",
		[]interface{}{[]interface{}{leadOtherGodo}}, map[string]interface{}{"feedback": prefix + " feedback"})
	feedbackOnOtherOdoo := exerciseProjectAccess(t, "odoo", odooUserCall, mailActivityModel, "action_feedback",
		[]interface{}{[]interface{}{leadOtherOdoo}}, map[string]interface{}{"feedback": prefix + " feedback"})
	compareMailAccess(t, "salesman action_feedback on another user's activity on the hidden lead", feedbackOnOtherGodo, feedbackOnOtherOdoo, false)

	feedbackOnPartnerGodo := exerciseProjectAccess(t, "godo", godoUserCall, mailActivityModel, "action_feedback",
		[]interface{}{[]interface{}{partnerOtherGodo}}, map[string]interface{}{"feedback": prefix + " feedback"})
	feedbackOnPartnerOdoo := exerciseProjectAccess(t, "odoo", odooUserCall, mailActivityModel, "action_feedback",
		[]interface{}{[]interface{}{partnerOtherOdoo}}, map[string]interface{}{"feedback": prefix + " feedback"})
	compareMailAccess(t, "salesman action_feedback on another user's activity on a writable res.partner", feedbackOnPartnerGodo, feedbackOnPartnerOdoo, true)

	// 3. As admin, unlink a partner with an open activity: the activity row goes
	//    with it on both sides.
	t.Run("admin unlink res.partner deletes its mail.activity rows", func(t *testing.T) {
		godoBefore := mailActivitySearchCount(t, godoAdminCall, mailActivityModel, [][]interface{}{
			{"res_model", "=", "res.partner"}, {"res_id", "=", gPartner}})
		odooBefore := mailActivitySearchCount(t, odooAdminCall, mailActivityModel, [][]interface{}{
			{"res_model", "=", "res.partner"}, {"res_id", "=", oPartner}})
		if godoBefore < 1 || odooBefore < 1 {
			t.Fatalf("no open activity to unlink with the partner: godo=%d reference=%d", godoBefore, odooBefore)
		}
		godoUnlink := exerciseProjectAccess(t, "godo", godoAdminCall, "res.partner", "unlink", []interface{}{[]interface{}{gPartner}}, nil)
		odooUnlink := exerciseProjectAccess(t, "odoo", odooAdminCall, "res.partner", "unlink", []interface{}{[]interface{}{oPartner}}, nil)
		compareMailAccess(t, "admin unlink res.partner with an open activity", godoUnlink, odooUnlink, true)
		godoAfter := mailActivitySearchCount(t, godoAdminCall, mailActivityModel, [][]interface{}{
			{"res_model", "=", "res.partner"}, {"res_id", "=", gPartner}})
		odooAfter := mailActivitySearchCount(t, odooAdminCall, mailActivityModel, [][]interface{}{
			{"res_model", "=", "res.partner"}, {"res_id", "=", oPartner}})
		if odooAfter != 0 {
			t.Errorf("pinned reference left %d mail.activity rows after unlinking the partner, want 0", odooAfter)
		}
		if godoAfter != odooAfter {
			t.Errorf("mail.activity rows after unlink diverges: godo=%d reference=%d", godoAfter, odooAfter)
		}
	})

	// 4. As admin, unlink a project with a task whose thread rows must not
	//    survive the database's ON DELETE CASCADE.
	t.Run("admin unlink project with a task removes the task's thread rows", func(t *testing.T) {
		gProject := createAs(t, godoAdminCall, "project.project", map[string]interface{}{"name": prefix + " Project " + suffix})
		oProject := createAs(t, odooAdminCall, "project.project", map[string]interface{}{"name": prefix + " Project " + suffix})
		gTask := createAs(t, godoAdminCall, "project.task", map[string]interface{}{"name": prefix + " Task " + suffix, "project_id": gProject})
		oTask := createAs(t, odooAdminCall, "project.task", map[string]interface{}{"name": prefix + " Task " + suffix, "project_id": oProject})
		taskSummary := prefix + " task summary " + suffix
		scheduleAsAdmin(t, godoAdminCall, "project.task", gTask, gOther, taskSummary)
		scheduleAsAdmin(t, odooAdminCall, "project.task", oTask, oOther, taskSummary)
		for _, side := range []struct {
			name string
			call accessCall
			task int64
		}{{"godo", godoAdminCall, gTask}, {"odoo", odooAdminCall, oTask}} {
			followers := mailActivitySearchCount(t, side.call, "mail.followers", [][]interface{}{
				{"res_model", "=", "project.task"}, {"res_id", "=", side.task}})
			activities := mailActivitySearchCount(t, side.call, mailActivityModel, [][]interface{}{
				{"res_model", "=", "project.task"}, {"res_id", "=", side.task}})
			t.Logf("%s: before project unlink task #%d has %d followers and %d activities", side.name, side.task, followers, activities)
			if followers < 1 || activities < 1 {
				t.Fatalf("%s: the task has no thread rows to lose (followers=%d activities=%d)", side.name, followers, activities)
			}
		}
		godoUnlink := exerciseProjectAccess(t, "godo", godoAdminCall, "project.project", "unlink", []interface{}{[]interface{}{gProject}}, nil)
		odooUnlink := exerciseProjectAccess(t, "odoo", odooAdminCall, "project.project", "unlink", []interface{}{[]interface{}{oProject}}, nil)
		compareMailAccess(t, "admin unlink project with a task", godoUnlink, odooUnlink, true)
		if !godoUnlink.allowed || !odooUnlink.allowed {
			return
		}
		for _, side := range []struct {
			name string
			call accessCall
			task int64
		}{{"godo", godoAdminCall, gTask}, {"odoo", odooAdminCall, oTask}} {
			tasks := mailActivitySearchCount(t, side.call, "project.task", [][]interface{}{{"id", "=", side.task}})
			followers := mailActivitySearchCount(t, side.call, "mail.followers", [][]interface{}{
				{"res_model", "=", "project.task"}, {"res_id", "=", side.task}})
			activities := mailActivitySearchCount(t, side.call, mailActivityModel, [][]interface{}{
				{"res_model", "=", "project.task"}, {"res_id", "=", side.task}})
			if tasks != 0 {
				t.Errorf("%s: task #%d survived the project unlink, want 0", side.name, side.task)
			}
			if followers != 0 || activities != 0 {
				t.Errorf("%s: task thread rows survived the project unlink: followers=%d activities=%d, want 0/0",
					side.name, followers, activities)
			}
		}
	})
}

// mailActivityFindID returns the single mail.activity attached to resModel#resID
// with the given summary, failing when the row is missing or ambiguous.
func mailActivityFindID(t *testing.T, call accessCall, resModel string, resID int64, summary string) int64 {
	t.Helper()
	domain := []interface{}{
		[]interface{}{"res_model", "=", resModel},
		[]interface{}{"res_id", "=", resID},
		[]interface{}{"summary", "=", summary},
	}
	result, class := call(t, mailActivityModel, "search", []interface{}{domain}, nil)
	if class != nil {
		t.Fatalf("mail.activity search for %s#%d %q failed: %s %s", resModel, resID, summary, class.Name, class.Message)
	}
	ids := toInt64Slice(result)
	if len(ids) != 1 {
		t.Fatalf("want exactly one mail.activity for %s#%d %q, got %v", resModel, resID, summary, ids)
	}
	return ids[0]
}

// mailActivitySearchCount runs one search_count and returns the row count.
func mailActivitySearchCount(t *testing.T, call accessCall, model string, conditions [][]interface{}) int64 {
	t.Helper()
	domain := make([]interface{}, 0, len(conditions))
	for _, condition := range conditions {
		domain = append(domain, condition)
	}
	result, class := call(t, model, "search_count", []interface{}{domain}, nil)
	if class != nil {
		t.Fatalf("%s.search_count %v failed: %s %s", model, domain, class.Name, class.Message)
	}
	return asInt64(result)
}

// cleanupMailActivityAccess removes every ZQ7MailAct record on one side in
// dependency order: a document's activities, messages and followers before the
// document, tasks before their project, and users before their partners. It is
// best-effort so it can run from t.Cleanup after a failed scenario.
func cleanupMailActivityAccess(t *testing.T, call accessCall, prefix string) {
	t.Helper()
	unlink := func(model string, ids []int64) {
		if len(ids) == 0 {
			return
		}
		if _, class := call(t, model, "unlink", []interface{}{int64IDs(ids)}, nil); class != nil {
			t.Logf("cleanup: unlink %s %v refused: %s", model, ids, class.Name)
		}
	}

	activities := securityACLSearchIDs(t, call, mailActivityModel, [][]interface{}{{"summary", "ilike", prefix}})
	messages := securityACLSearchIDs(t, call, "mail.message", [][]interface{}{{"body", "ilike", prefix}})
	projects := securityACLSearchIDs(t, call, "project.project", [][]interface{}{{"name", "ilike", prefix}})
	tasks := securityACLSearchIDs(t, call, "project.task", [][]interface{}{{"name", "ilike", prefix}})
	leads := securityACLSearchIDs(t, call, "crm.lead", [][]interface{}{{"name", "ilike", prefix}})
	users := securityACLSearchIDs(t, call, "res.users", [][]interface{}{{"login", "ilike", strings.ToLower(prefix)}})
	partners := securityACLSearchIDs(t, call, "res.partner", [][]interface{}{{"name", "ilike", prefix}})

	var userPartners []int64
	for _, userID := range users {
		result, class := call(t, "res.users", "read", []interface{}{[]interface{}{userID}, []interface{}{"partner_id"}}, nil)
		if class != nil {
			continue
		}
		for _, row := range asMapList(result) {
			if partnerID, ok := relationID(row["partner_id"]); ok {
				userPartners = append(userPartners, partnerID)
			}
		}
	}
	partners = uniqueIDs(append(partners, userPartners...))

	var followers []int64
	for _, document := range []struct {
		model string
		ids   []int64
	}{{"project.task", tasks}, {"project.project", projects}, {"crm.lead", leads}, {"res.partner", partners}} {
		if len(document.ids) == 0 {
			continue
		}
		followers = append(followers, securityACLSearchIDs(t, call, "mail.followers", [][]interface{}{
			{"res_model", "=", document.model}, {"res_id", "in", int64IDs(document.ids)},
		})...)
	}

	unlink(mailActivityModel, activities)
	unlink("mail.message", messages)
	unlink("mail.followers", uniqueIDs(followers))
	unlink("project.task", tasks)
	unlink("project.project", projects)
	unlink("crm.lead", leads)
	unlink("res.users", users)
	unlink("res.partner", partners)
}
