package compatdiff

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Differential check for APP-PROJ-001's project/task lifecycle. A project, two
// task stages and a task are created on godo and on the pinned Odoo reference;
// the task is moved through the stages, assigned to the current user, given a
// deadline and marked done; and the delete rules are compared at every step.
//
// The compared fields are the same-named ones both systems expose on
// project.task: stage_id (stage name), state and the date_deadline wire form.
// Assignees are compared by identity through res.users.login. APP-PROJ-001d
// moved godo's assignee off the godo-only user_id many2one onto the reference's
// user_ids many2many, so both sides now declare the same field and the
// comparison is a positive equivalence rather than a recorded divergence.
// The reference's project.task.type
// is created inline for the project through project_ids; godo's equivalent
// project.task.stage is created with project_id.
//
// The two identical-looking task.state columns used to carry different values:
// godo defaulted to 'normal' where Odoo 18 creates a task at '01_in_progress',
// and godo declared date_deadline a date where the reference declares a
// datetime. Both made an otherwise-equivalent lifecycle diverge, so the
// differential pins the reference value and the migration/model change aligns
// godo. The literal stage names are test-chosen, so only name equality within
// each system is asserted, never Odoo's stock stage labels.
//
// APP-PROJ-001e reconciles the remaining field divergences this fixture now
// pins: project.project's end field is the reference's `date` (DATE), not
// date_end; project.task.date_end is a DATETIME on both; and neither system
// declares project.task.date_start or progress. godo's godo-only start date was
// DROPPED rather than renamed: the reference's nearest field, date_assign, is
// an automatic DATETIME with no godo counterpart. The test measures that it is
// unset on creation and stays unset after a direct user_ids write on an
// existing task, and is only written when a task is created with an assignee,
// so godo's user-entered date_start was not renamed into it; the divergence is
// recorded instead.
//
// The project module lives in the reference database named by
// ODOO_REFERENCE_APPS_DB (default godo_ref_apps), not the default
// ODOO_REFERENCE_DB (godo_ref), so the test skips with a clear message when
// that database lacks project.task rather than reporting a false divergence.
func TestProjectLifecycleDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping project lifecycle differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	godoLogin, err := h.godo.Login(ctx, "admin", "admin")
	if err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	odooUID, err := h.odoo.Authenticate(ctx, "admin", "admin")
	if err != nil {
		t.Skipf("Odoo reference database %q is not reachable or admin login failed: %v; "+
			"set ODOO_REFERENCE_APPS_DB to a database with the project module installed", refDB, err)
	}
	var fieldInfo map[string]interface{}
	if err := h.odoo.ExecuteKW(ctx, "project.task", "fields_get",
		[]interface{}{[]interface{}{"date_deadline"}}, nil, &fieldInfo); err != nil {
		t.Skipf("Odoo reference database %q has no project.task model (%v); "+
			"set ODOO_REFERENCE_APPS_DB to a database with the project module installed", refDB, err)
	}

	// APP-PROJ-001e: compare the field names and TYPES the reconciliation
	// touched, on both systems, before creating any records.
	h.assertLifecycleFieldParity(t)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	projectName := "ZQ7Life-Project-" + suffix
	taskName := "ZQ7Life-Task-" + suffix
	freshTaskName := "ZQ7Life-Fresh-" + suffix
	movedTaskName := "ZQ7Life-Moved-" + suffix
	assignedTaskName := "ZQ7Life-Assigned-" + suffix
	stageOneName := "ZQ7Life-New-" + suffix
	stageTwoName := "ZQ7Life-Done-" + suffix
	const deadline = "2030-01-15 12:00:00"

	var (
		gProj, oProj                       int64
		gStage1, gStage2, oStage1, oStage2 int64
		gTask, oTask                       int64
		gFresh, oFresh                     int64
		gMoved, oMoved                     int64
		oAssigned                          int64
	)
	t.Cleanup(func() {
		// The test context is canceled by the time cleanups run, so use a fresh
		// one to actually remove the seeded records. Deleting a project cascades
		// its tasks on both systems, but the tasks and stages are removed first
		// so a failure earlier in the flow still leaves no ZQ7 records behind.
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx

		for _, record := range []struct {
			model string
			id    int64
		}{
			{"project.task", gTask}, {"project.task", gFresh}, {"project.task", gMoved},
			{"project.task.stage", gStage1}, {"project.task.stage", gStage2},
			{"project.project", gProj},
		} {
			if record.id != 0 {
				h.godoDeleteModel(t, record.model, record.id)
			}
		}
		for _, record := range []struct {
			model string
			id    int64
		}{
			{"project.task", oTask}, {"project.task", oFresh}, {"project.task", oMoved},
			{"project.task", oAssigned},
			{"project.task.type", oStage1}, {"project.task.type", oStage2},
			{"project.project", oProj},
		} {
			if record.id != 0 {
				h.odooUnlinkModel(t, record.model, record.id)
			}
		}
	})

	// Step 1: both systems create a project.
	gProj = h.godoCreateModel(t, "project.project", map[string]interface{}{"name": projectName})
	oProj = h.odooCreateModel(t, "project.project", map[string]interface{}{"name": projectName})
	h.logf("equivalent: project created (godo %d, reference %d)", gProj, oProj)

	// Step 2: a stage per project. Odoo's project.task.type is a global model
	// linked to projects through project_ids; godo's project.task.stage belongs
	// to one project through project_id.
	gStage1 = h.godoCreateModel(t, "project.task.stage", map[string]interface{}{
		"name": stageOneName, "project_id": gProj, "sequence": 1,
	})
	gStage2 = h.godoCreateModel(t, "project.task.stage", map[string]interface{}{
		"name": stageTwoName, "project_id": gProj, "sequence": 2,
	})
	oStage1 = h.odooCreateModel(t, "project.task.type", map[string]interface{}{
		"name": stageOneName, "sequence": 1,
		"project_ids": []interface{}{[]interface{}{6, 0, []interface{}{oProj}}},
	})
	oStage2 = h.odooCreateModel(t, "project.task.type", map[string]interface{}{
		"name": stageTwoName, "sequence": 2,
		"project_ids": []interface{}{[]interface{}{6, 0, []interface{}{oProj}}},
	})
	h.logf("equivalent: two task stages created per project")

	// Step 3: create the task and compare state, stage and unset deadline.
	gTask = h.godoCreateModel(t, "project.task", map[string]interface{}{
		"name": taskName, "project_id": gProj, "stage_id": gStage1,
	})
	oTask = h.odooCreateModel(t, "project.task", map[string]interface{}{
		"name": taskName, "project_id": oProj, "stage_id": oStage1,
	})
	h.compareTaskCreate(t, "create", gTask, oTask, stageOneName, deadline)

	// APP-PROJ-001e: the reference's date_assign is unset on creation, so it is
	// not a user-entered start date like godo's dropped date_start.
	if assigned := h.measureReferenceDateAssign(t, "create (unassigned)", oTask); assigned != "" {
		t.Errorf("reference project.task.date_assign = %q right after creation, want unset", assigned)
	}

	// Step 4: unlink is allowed at creation time on both systems.
	gFresh = h.godoCreateModel(t, "project.task", map[string]interface{}{
		"name": freshTaskName, "project_id": gProj, "stage_id": gStage1,
	})
	oFresh = h.odooCreateModel(t, "project.task", map[string]interface{}{
		"name": freshTaskName, "project_id": oProj, "stage_id": oStage1,
	})
	gAllowed, gErr := h.tryGodoUnlink(t, "project.task", gFresh)
	oAllowed, oErr := h.tryOdooUnlink(t, "project.task", oFresh)
	h.compareDelete(t, "create", gAllowed, gErr, oAllowed, oErr)
	if gAllowed {
		gFresh = 0
	}
	if oAllowed {
		oFresh = 0
	}

	// Step 5: move the task to the second stage.
	h.requireGodoWrite(t, "project.task", gTask, map[string]interface{}{"stage_id": gStage2})
	h.requireOdooWrite(t, "project.task", oTask, map[string]interface{}{"stage_id": oStage2})
	h.compareTaskState(t, "move stage", "01_in_progress",
		h.taskSnapshot(t, true, gTask), h.taskSnapshot(t, false, oTask))
	h.compareTaskStage(t, "move stage", stageTwoName,
		h.taskSnapshot(t, true, gTask), h.taskSnapshot(t, false, oTask))

	// Step 6: a task that has moved is still deletable on both systems.
	gMoved = h.godoCreateModel(t, "project.task", map[string]interface{}{
		"name": movedTaskName, "project_id": gProj, "stage_id": gStage1,
	})
	oMoved = h.odooCreateModel(t, "project.task", map[string]interface{}{
		"name": movedTaskName, "project_id": oProj, "stage_id": oStage1,
	})
	h.requireGodoWrite(t, "project.task", gMoved, map[string]interface{}{"stage_id": gStage2})
	h.requireOdooWrite(t, "project.task", oMoved, map[string]interface{}{"stage_id": oStage2})
	gAllowed, gErr = h.tryGodoUnlink(t, "project.task", gMoved)
	oAllowed, oErr = h.tryOdooUnlink(t, "project.task", oMoved)
	h.compareDelete(t, "move stage", gAllowed, gErr, oAllowed, oErr)
	if gAllowed {
		gMoved = 0
	}
	if oAllowed {
		oMoved = 0
	}

	// Step 7: assign the current user and set the deadline. Both systems model
	// project.task assignees as the user_ids many2many, written with the same
	// command list form the reference uses; the comparison resolves each side
	// through res.users.login so only the assigned identity is compared, not the
	// naturally different ids.
	h.requireGodoWrite(t, "project.task", gTask, map[string]interface{}{
		"user_ids":      []interface{}{[]interface{}{6, 0, []interface{}{godoLogin.UserID}}},
		"date_deadline": deadline,
	})
	h.requireOdooWrite(t, "project.task", oTask, map[string]interface{}{
		"user_ids":      []interface{}{[]interface{}{6, 0, []interface{}{odooUID}}},
		"date_deadline": deadline,
	})
	h.compareTaskAssignment(t, "assign + deadline", gTask, oTask, deadline)

	// APP-PROJ-001e measured semantics: a direct user_ids write on an existing
	// task does NOT write the reference's date_assign (measured here and logged),
	// so it is not a plain assignment timestamp. It is written only when a task
	// is created with an assignee, as measured next; godo has neither date_assign
	// nor (now) date_start, so this is recorded as a divergence, not asserted
	// away by a rename.
	h.measureReferenceDateAssign(t, "user_ids write on existing task", oTask)

	oAssigned = h.odooCreateModel(t, "project.task", map[string]interface{}{
		"name": assignedTaskName, "project_id": oProj, "stage_id": oStage1,
		"user_ids": []interface{}{[]interface{}{6, 0, []interface{}{odooUID}}},
	})
	if assigned := h.measureReferenceDateAssign(t, "create with assignee", oAssigned); assigned == "" {
		t.Errorf("reference project.task.date_assign is unset on a task created with an assignee; the recorded date_start divergence no longer holds")
	} else {
		h.logf("recorded divergence: reference project.task.date_assign is auto-written when a task is created with an assignee (%q); godo declares neither date_assign nor date_start", assigned)
	}
	if allowed, err := h.tryOdooUnlink(t, "project.task", oAssigned); !allowed {
		t.Errorf("reference project.task.unlink of the ZQ7 assigned task was refused (%s)", err)
	} else {
		oAssigned = 0
	}

	// Step 8: mark the task done the way each system models it.
	h.requireGodoWrite(t, "project.task", gTask, map[string]interface{}{"state": "1_done"})
	h.requireOdooWrite(t, "project.task", oTask, map[string]interface{}{"state": "1_done"})
	h.compareTaskState(t, "mark done", "1_done",
		h.taskSnapshot(t, true, gTask), h.taskSnapshot(t, false, oTask))
	h.compareTaskAssignment(t, "mark done", gTask, oTask, deadline)

	// Step 9: a done/closed task is still deletable on both systems.
	gAllowed, gErr = h.tryGodoUnlink(t, "project.task", gTask)
	oAllowed, oErr = h.tryOdooUnlink(t, "project.task", oTask)
	h.compareDelete(t, "mark done", gAllowed, gErr, oAllowed, oErr)
	if gAllowed {
		gTask = 0
	}
	if oAllowed {
		oTask = 0
	}
}

// projectTaskSnapshot holds the compared view of one project.task record.
type projectTaskSnapshot struct {
	StageName string
	State     string
	Deadline  string
}

func (h *diffHarness) taskSnapshot(t *testing.T, godo bool, id int64) projectTaskSnapshot {
	t.Helper()
	record := h.rpcReadFields(t, godo, "project.task", id, "stage_id", "state", "date_deadline")
	snapshot := projectTaskSnapshot{}
	if relation, ok := record["stage_id"].([]interface{}); ok && len(relation) == 2 {
		snapshot.StageName, _ = relation[1].(string)
	}
	snapshot.State, _ = record["state"].(string)
	snapshot.Deadline, _ = record["date_deadline"].(string)
	return snapshot
}

// assigneeIDs reads project.task.user_ids on both systems. APP-PROJ-001d moved
// godo's assignee off its godo-only user_id many2one onto the reference's
// user_ids many2many, so both sides are now read through the same field name on
// the same relation.
func (h *diffHarness) assigneeIDs(t *testing.T, godo bool, id int64) []int64 {
	t.Helper()
	record := h.rpcReadFields(t, godo, "project.task", id, "user_ids")
	var ids []int64
	if list, ok := record["user_ids"].([]interface{}); ok {
		for _, item := range list {
			ids = append(ids, asInt64(item))
		}
	}
	return ids
}

// requireMany2manyField asserts, from fields_get on both systems, that model's
// field is declared as a many2many rather than assuming its type.
func (h *diffHarness) requireMany2manyField(t *testing.T, model, field string) {
	t.Helper()
	for _, side := range []struct {
		name string
		godo bool
	}{{"godo", true}, {"reference", false}} {
		args := []interface{}{[]interface{}{field}, []interface{}{"type"}}
		var (
			result interface{}
			class  *rpcErrorClass
			err    error
		)
		if side.godo {
			result, class, err = h.godoExecuteKW(t, model, "fields_get", args, nil)
		} else {
			result, class, err = h.odooExecuteKW(t, model, "fields_get", args, nil)
		}
		if err != nil {
			t.Fatalf("%s %s.fields_get(%s) transport failed: %v", side.name, model, field, err)
		}
		if class != nil {
			t.Fatalf("%s %s.fields_get(%s) raised %s: %s", side.name, model, field, class.Name, class.Message)
		}
		all, ok := result.(map[string]interface{})
		if !ok {
			t.Fatalf("%s %s.fields_get returned %T, want an object keyed by field name", side.name, model, result)
		}
		def, ok := all[field].(map[string]interface{})
		if !ok {
			t.Fatalf("%s %s has no %s field: %v", side.name, model, field, all)
		}
		if typ, _ := def["type"].(string); typ != "many2many" {
			t.Errorf("%s %s.%s type = %q, want many2many like the reference", side.name, model, field, typ)
		}
	}
}

// userLogins resolves ids through res.users.login so the naturally different
// ids on each system compare as identities.
func (h *diffHarness) userLogins(t *testing.T, godo bool, ids []int64) []string {
	t.Helper()
	logins := make([]string, 0, len(ids))
	for _, id := range ids {
		record := h.rpcReadFields(t, godo, "res.users", id, "login")
		login, _ := record["login"].(string)
		logins = append(logins, login)
	}
	return logins
}

// compareAssignedIdentity requires that both systems declare the assignee as a
// many2many and that the assigned identities read back equal. This was a
// recorded divergence (godo user_id many2one vs reference user_ids many2many)
// until APP-PROJ-001d; it is now a positive comparison.
func (h *diffHarness) compareAssignedIdentity(t *testing.T, label string, godoID, odooID int64) {
	t.Helper()
	h.requireMany2manyField(t, "project.task", "user_ids")
	g := h.userLogins(t, true, h.assigneeIDs(t, true, godoID))
	o := h.userLogins(t, false, h.assigneeIDs(t, false, odooID))
	if strings.Join(g, ",") != strings.Join(o, ",") {
		t.Errorf("%s assigned identity diverges: godo %v != reference %v", label, g, o)
		return
	}
	h.logf("equivalent: %s project.task.user_ids (many2many) resolves to %v on both systems", label, g)
}

// compareTaskCreate checks the state, stage and unset deadline right after a
// task is created on each system.
func (h *diffHarness) compareTaskCreate(t *testing.T, label string, godoID, odooID int64, stageName, deadline string) {
	t.Helper()
	g := h.taskSnapshot(t, true, godoID)
	o := h.taskSnapshot(t, false, odooID)
	h.compareTaskState(t, label, "01_in_progress", g, o)
	h.compareTaskStage(t, label, stageName, g, o)
	h.compareStringField(t, label+" deadline (unset)", g.Deadline, o.Deadline)
	if g.Deadline != deadline && g.Deadline != "" {
		t.Errorf("%s godo deadline = %q, want unset (%q)", label, g.Deadline, deadline)
	}
}

// compareTaskAssignment checks the assigned identity (now the same many2many
// field on both systems) and the exact deadline wire form after a write.
func (h *diffHarness) compareTaskAssignment(t *testing.T, label string, godoID, odooID int64, deadline string) {
	t.Helper()
	g := h.taskSnapshot(t, true, godoID)
	o := h.taskSnapshot(t, false, odooID)
	h.compareAssignedIdentity(t, label, godoID, odooID)
	h.compareStringField(t, label+" deadline wire form", g.Deadline, o.Deadline)
	if g.Deadline != deadline {
		t.Errorf("%s godo deadline = %q, want %q like the reference", label, g.Deadline, deadline)
	}
	if o.Deadline != deadline {
		t.Errorf("%s reference deadline = %q, want %q", label, o.Deadline, deadline)
	}
}

// compareTaskState requires the same expected state on both systems; because
// godo's state selection is not declared, the reference value must be asserted
// explicitly rather than only cross-compared. The reference value is Odoo 18's
// project.task state for this lifecycle step, not an arbitrary godo choice.
func (h *diffHarness) compareTaskState(t *testing.T, label, expected string, godo, odoo projectTaskSnapshot) {
	t.Helper()
	if godo.State != expected {
		t.Errorf("%s: godo state = %q, want the reference's %q", label, godo.State, expected)
	}
	if odoo.State != expected {
		t.Errorf("%s: reference state = %q, want %q", label, odoo.State, expected)
	}
	if godo.State == odoo.State && godo.State == expected {
		h.logf("equivalent: %s state = %q on both systems", label, expected)
	}
}

func (h *diffHarness) compareTaskStage(t *testing.T, label, expected string, godo, odoo projectTaskSnapshot) {
	t.Helper()
	if godo.StageName != expected {
		t.Errorf("%s: godo stage name = %q, want %q", label, godo.StageName, expected)
	}
	if odoo.StageName != expected {
		t.Errorf("%s: reference stage name = %q, want %q", label, odoo.StageName, expected)
	}
	if godo.StageName == odoo.StageName && godo.StageName == expected {
		h.logf("equivalent: %s stage name = %q on both systems", label, expected)
	}
}

// compareDelete records whether deleting is allowed at a lifecycle step. Both
// systems must agree; when they refuse, the error classes are logged so a
// future divergence is visible without failing an equivalent refusal.
func (h *diffHarness) compareDelete(t *testing.T, label string, godoAllowed bool, godoErr string, odooAllowed bool, odooErr string) {
	t.Helper()
	if godoAllowed != odooAllowed {
		t.Errorf("%s delete diverges: godo allows=%v (error %q) reference allows=%v (error %q)",
			label, godoAllowed, godoErr, odooAllowed, odooErr)
		return
	}
	if godoAllowed {
		h.logf("equivalent: %s delete = allowed on both systems", label)
		return
	}
	h.logf("equivalent: %s delete = refused on both systems (godo %q, reference %q)", label, godoErr, odooErr)
}

func (h *diffHarness) tryGodoUnlink(t *testing.T, model string, id int64) (bool, string) {
	t.Helper()
	result, class, err := h.godoExecuteKW(t, model, "unlink", []interface{}{[]interface{}{id}}, nil)
	if err != nil {
		t.Fatalf("godo %s.unlink(%d) transport failed: %v", model, id, err)
	}
	if class != nil {
		return false, class.Name
	}
	ok, _ := result.(bool)
	return ok, ""
}

func (h *diffHarness) tryOdooUnlink(t *testing.T, model string, id int64) (bool, string) {
	t.Helper()
	result, class, err := h.odooExecuteKW(t, model, "unlink", []interface{}{[]interface{}{id}}, nil)
	if err != nil {
		t.Fatalf("reference %s.unlink(%d) transport failed: %v", model, id, err)
	}
	if class != nil {
		return false, class.Name
	}
	ok, _ := result.(bool)
	return ok, ""
}

func (h *diffHarness) requireGodoWrite(t *testing.T, model string, id int64, values map[string]interface{}) {
	t.Helper()
	_, class, err := h.godoExecuteKW(t, model, "write", []interface{}{[]interface{}{id}, values}, nil)
	if err != nil {
		t.Fatalf("godo %s.write(%d, %v) transport failed: %v", model, id, values, err)
	}
	if class != nil {
		t.Fatalf("godo %s.write(%d, %v) raised %s: %s", model, id, values, class.Name, class.Message)
	}
}

func (h *diffHarness) requireOdooWrite(t *testing.T, model string, id int64, values map[string]interface{}) {
	t.Helper()
	var result interface{}
	if err := h.odoo.ExecuteKW(h.ctx, model, "write",
		[]interface{}{[]interface{}{id}, values}, nil, &result); err != nil {
		t.Fatalf("reference %s.write(%d, %v) failed: %v", model, id, values, err)
	}
}

// lifecycleFieldPin is a (model, field, type) expectation applied to both
// systems. An empty typ means the field must be absent.
type lifecycleFieldPin struct {
	model string
	field string
	typ   string
}

// assertLifecycleFieldParity compares, from fields_get on both systems, the
// project.project / project.task field names and types APP-PROJ-001e
// reconciled. Same-named fields must carry the same type; godo-only fields must
// be gone. date_assign is checked separately because it is reference-only.
func (h *diffHarness) assertLifecycleFieldParity(t *testing.T) {
	t.Helper()
	pins := []lifecycleFieldPin{
		{"project.project", "date", "date"},
		{"project.project", "date_start", "date"},
		{"project.project", "date_end", ""},
		{"project.task", "date_end", "datetime"},
		{"project.task", "date_start", ""},
		{"project.task", "progress", ""},
	}
	for _, pin := range pins {
		for _, side := range []struct {
			name string
			godo bool
		}{{"godo", true}, {"reference", false}} {
			typ, present := h.fieldType(t, side.godo, pin.model, pin.field)
			if pin.typ == "" {
				if present {
					t.Errorf("%s %s.%s is declared (%q); APP-PROJ-001e requires it absent like the reference", side.name, pin.model, pin.field, typ)
				}
				continue
			}
			if !present {
				t.Errorf("%s %s.%s is missing, want type %q", side.name, pin.model, pin.field, pin.typ)
				continue
			}
			if typ != pin.typ {
				t.Errorf("%s %s.%s type = %q, want %q like the reference", side.name, pin.model, pin.field, typ, pin.typ)
			}
		}
	}

	// The reference's nearest-to-date_start field is date_assign, an automatic
	// DATETIME written when a task is created with an assignee (a direct
	// user_ids write on an existing task does not write it); godo drops
	// date_start instead of renaming into it.
	typ, present := h.fieldType(t, false, "project.task", "date_assign")
	if !present {
		t.Fatalf("reference project.task.date_assign is missing; the recorded date_start divergence no longer holds")
	}
	if typ != "datetime" {
		t.Errorf("reference project.task.date_assign type = %q, want datetime", typ)
	}
	for _, field := range []string{"date_start", "date_assign"} {
		if typ, present := h.fieldType(t, true, "project.task", field); present {
			t.Errorf("godo project.task.%s is declared (%q); the reference has no date_start and date_assign is a reference-only automatic timestamp", field, typ)
		}
	}
	h.logf("equivalent: project.project date/date_start and project.task date_end types match the reference; godo declares neither date_start nor progress")
}

// fieldType returns a field's declared type from fields_get, and whether the
// model declares it at all.
func (h *diffHarness) fieldType(t *testing.T, godo bool, model, field string) (string, bool) {
	t.Helper()
	args := []interface{}{[]interface{}{field}, []interface{}{"type"}}
	var (
		result interface{}
		class  *rpcErrorClass
		err    error
	)
	if godo {
		result, class, err = h.godoExecuteKW(t, model, "fields_get", args, nil)
	} else {
		result, class, err = h.odooExecuteKW(t, model, "fields_get", args, nil)
	}
	if err != nil {
		t.Fatalf("%s.fields_get(%s) transport failed: %v", model, field, err)
	}
	if class != nil {
		t.Fatalf("%s.fields_get(%s) raised %s: %s", model, field, class.Name, class.Message)
	}
	all, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("%s.fields_get returned %T, want an object keyed by field name", model, result)
	}
	def, ok := all[field].(map[string]interface{})
	if !ok {
		return "", false
	}
	typ, _ := def["type"].(string)
	return typ, true
}

// measureReferenceDateAssign reads the reference's project.task.date_assign at
// a lifecycle step so the test establishes when it is written.
func (h *diffHarness) measureReferenceDateAssign(t *testing.T, label string, id int64) string {
	t.Helper()
	record := h.rpcReadFields(t, false, "project.task", id, "date_assign")
	value, _ := record["date_assign"].(string)
	h.logf("measured: reference project.task.date_assign after %s = %q", label, value)
	return value
}
