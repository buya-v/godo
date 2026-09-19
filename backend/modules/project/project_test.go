package project_test

import (
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"

	// Import the project package to ensure its init() registers models.
	_ "github.com/buya-v/godo/modules/project"
)

func TestProjectModelsRegistration(t *testing.T) {
	reg := registry.GetRegistry()

	cases := []struct {
		model string
		table string
	}{
		{"project.project", "project_project"},
		{"project.task.stage", "project_task_stage"},
		{"project.task", "project_task"},
	}

	for _, tc := range cases {
		model, ok := reg.Get(tc.model)
		if !ok {
			t.Errorf("model %q was not found in the registry", tc.model)
			continue
		}
		if model.Table() != tc.table {
			t.Errorf("model %q has table %q, want %q", tc.model, model.Table(), tc.table)
		}
	}
}

func TestProjectRequiredFields(t *testing.T) {
	reg := registry.GetRegistry()

	// project.project requires a name.
	project, ok := reg.Get("project.project")
	if !ok {
		t.Fatal("project.project not registered")
	}
	if f, ok := project.Fields()["name"]; !ok {
		t.Error("project.project missing field name")
	} else {
		if !f.Required() {
			t.Error("project.project field name should be required")
		}
		if f.Type() != "char" {
			t.Errorf("project.project field name should be char, got %q", f.Type())
		}
	}

	// project.task.stage requires a name.
	stage, ok := reg.Get("project.task.stage")
	if !ok {
		t.Fatal("project.task.stage not registered")
	}
	if f, ok := stage.Fields()["name"]; !ok {
		t.Error("project.task.stage missing field name")
	} else {
		if !f.Required() {
			t.Error("project.task.stage field name should be required")
		}
		if f.Type() != "char" {
			t.Errorf("project.task.stage field name should be char, got %q", f.Type())
		}
	}

	// project.task requires a name and a project_id (many2one).
	task, ok := reg.Get("project.task")
	if !ok {
		t.Fatal("project.task not registered")
	}
	for _, field := range []string{"name", "project_id"} {
		f, ok := task.Fields()[field]
		if !ok {
			t.Errorf("project.task missing field %q", field)
			continue
		}
		if !f.Required() {
			t.Errorf("project.task field %q should be required", field)
		}
	}
	if f, ok := task.Fields()["project_id"]; ok && f.Type() != "many2one" {
		t.Errorf("project.task field %q should be many2one, got %q", "project_id", f.Type())
	}
}

// TestProjectTaskDeadlineIsDatetime guards the project.task deadline shape
// against the pinned Odoo 18 reference: project.task.date_deadline is a
// datetime there, so storing and formatting it as a date diverges on the wire.
func TestProjectTaskDeadlineIsDatetime(t *testing.T) {
	reg := registry.GetRegistry()

	task, ok := reg.Get("project.task")
	if !ok {
		t.Fatal("project.task not registered")
	}

	f, ok := task.Fields()["date_deadline"]
	if !ok {
		t.Fatal("project.task missing date_deadline")
	}
	if f.Type() != "datetime" {
		t.Errorf("project.task date_deadline should be datetime like the reference, got %q", f.Type())
	}
}

func TestProjectTaskDependencies(t *testing.T) {
	reg := registry.GetRegistry()

	task, ok := reg.Get("project.task")
	if !ok {
		t.Fatal("project.task not registered")
	}

	f, ok := task.Fields()["depend_on_ids"]
	if !ok {
		t.Fatal("project.task missing field depend_on_ids")
	}
	if f.Type() != "many2many" {
		t.Errorf("project.task field depend_on_ids should be many2many, got %q", f.Type())
	}
	if f.Relation() != "project.task" {
		t.Errorf("project.task field depend_on_ids relation should be project.task, got %q", f.Relation())
	}
	if table, own, other := f.RelationTable(); table != "project_task_dependency_rel" || own != "task_id" || other != "depend_on_id" {
		t.Errorf("project.task field depend_on_ids junction should be project_task_dependency_rel(task_id, depend_on_id), got %q(%q, %q)", table, own, other)
	}
	if f.Index() != "" || f.Compute() != "" {
		t.Errorf("project.task field depend_on_ids must not carry its junction in index/compute, got index %q compute %q", f.Index(), f.Compute())
	}
}

// TestProjectTaskAssignees guards project.task's assignee shape against the
// pinned Odoo 18 reference, which declares user_ids as a stored many2many to
// res.users stringed 'Assignees' over project_task_user_rel (APP-PROJ-001d).
// Only the task<->user link is modelled; the reference's personal-stage columns
// on that shared table are out of scope.
func TestProjectTaskAssignees(t *testing.T) {
	reg := registry.GetRegistry()

	task, ok := reg.Get("project.task")
	if !ok {
		t.Fatal("project.task not registered")
	}

	f, ok := task.Fields()["user_ids"]
	if !ok {
		t.Fatal("project.task missing field user_ids")
	}
	if f.Type() != "many2many" {
		t.Errorf("project.task user_ids should be many2many like the reference, got %q", f.Type())
	}
	if f.Relation() != "res.users" {
		t.Errorf("project.task user_ids relation should be res.users, got %q", f.Relation())
	}
	if f.Description() != "Assignees" {
		t.Errorf("project.task user_ids string should be Assignees like the reference, got %q", f.Description())
	}
	if !f.Store() {
		t.Error("project.task user_ids must be stored like the reference")
	}
	if f.Required() {
		t.Error("project.task user_ids must not be required")
	}
	if table, own, other := f.RelationTable(); table != "project_task_user_rel" || own != "task_id" || other != "user_id" {
		t.Errorf("project.task user_ids junction should be project_task_user_rel(task_id, user_id), got %q(%q, %q)", table, own, other)
	}
	if _, stale := task.Fields()["user_id"]; stale {
		t.Error("project.task must not also declare the old user_id many2one")
	}
	if f.Index() != "" || f.Compute() != "" {
		t.Errorf("project.task user_ids must not carry its junction in index/compute, got index %q compute %q", f.Index(), f.Compute())
	}
}
