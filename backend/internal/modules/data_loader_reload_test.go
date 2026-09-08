package modules

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// TestDataLoader_XMLReloadSemantics verifies Odoo external-ID data-loading
// semantics on module data reload:
//
//   - a record under <data noupdate="0"> whose external ID already exists is
//     UPDATED in place instead of being inserted a second time (no duplicates,
//     the ir_model_data mapping keeps pointing at the same row);
//   - a record under <data noupdate="1"> is only created on the first load and
//     is left untouched on every subsequent load.
//
// This is the executable slice behind MOD-002 (external-ID / noupdate data
// lifecycle). It drives the public LoadData API directly with a throwaway
// module whose XML data file targets the real ir_actions_act_window table.
func TestDataLoader_XMLReloadSemantics(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()

	const moduleName = "xtest_data_xml"
	const (
		reloadModel   = "xtest.model.reload"
		noupdateModel = "xtest.model.noupdate"
	)

	// Clean state from any previous (or interrupted) run of this test.
	_, _ = pool.Exec(ctx, `DELETE FROM ir_model_data WHERE module = $1`, moduleName)
	_, _ = pool.Exec(ctx, `DELETE FROM ir_actions_act_window WHERE res_model = ANY($1)`,
		[]string{reloadModel, noupdateModel})
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM ir_model_data WHERE module = $1`, moduleName)
		_, _ = pool.Exec(ctx, `DELETE FROM ir_actions_act_window WHERE res_model = ANY($1)`,
			[]string{reloadModel, noupdateModel})
	})

	tempDir, err := os.MkdirTemp("", "godo_reload_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	modulePath := filepath.Join(tempDir, moduleName)
	if err := os.MkdirAll(filepath.Join(modulePath, "data"), 0755); err != nil {
		t.Fatalf("Failed to create module dir: %v", err)
	}
	actionsFile := filepath.Join(modulePath, "data", "actions.xml")

	module := &Module{
		Name: moduleName,
		Path: modulePath,
		Manifest: &Manifest{
			Name:    "XT Data",
			Version: "1.0",
			Data:    []string{"data/actions.xml"},
		},
		State: "uninstalled",
	}

	loader := NewDataLoader(pool, reg)

	writeActions := func(noupdate, extID, model, actionName string) {
		t.Helper()
		content := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<odoo>
<data noupdate="%s">
    <record id="%s" model="ir.actions.act_window">
        <field name="name">%s</field>
        <field name="res_model">%s</field>
        <field name="view_mode">list,form</field>
        <field name="active">true</field>
    </record>
</data>
</odoo>`, noupdate, extID, actionName, model)
		if err := os.WriteFile(actionsFile, []byte(content), 0644); err != nil {
			t.Fatalf("Failed to write XML file: %v", err)
		}
	}

	loadData := func() {
		t.Helper()
		if err := loader.LoadData(ctx, module); err != nil {
			t.Fatalf("LoadData failed: %v", err)
		}
	}

	countActions := func(model string) int {
		t.Helper()
		var count int
		if err := pool.QueryRow(ctx,
			`SELECT COUNT(*) FROM ir_actions_act_window WHERE res_model = $1`, model).Scan(&count); err != nil {
			t.Fatalf("Failed to count actions for %s: %v", model, err)
		}
		return count
	}

	actionName := func(model string) string {
		t.Helper()
		var name string
		if err := pool.QueryRow(ctx,
			`SELECT name FROM ir_actions_act_window WHERE res_model = $1`, model).Scan(&name); err != nil {
			t.Fatalf("Failed to query action name for %s: %v", model, err)
		}
		return name
	}

	externalResID := func(extID string) int {
		t.Helper()
		var resID int
		if err := pool.QueryRow(ctx,
			`SELECT res_id FROM ir_model_data WHERE module = $1 AND name = $2`,
			moduleName, extID).Scan(&resID); err != nil {
			t.Fatalf("Failed to query external ID %s: %v", extID, err)
		}
		return resID
	}

	t.Run("noupdate=0 reload updates the existing record in place", func(t *testing.T) {
		// First load creates the record.
		writeActions("0", "action_reload", reloadModel, "First Name")
		loadData()

		if got := countActions(reloadModel); got != 1 {
			t.Fatalf("after first load: action count = %d, want 1", got)
		}
		if got := actionName(reloadModel); got != "First Name" {
			t.Fatalf("after first load: name = %q, want %q", got, "First Name")
		}
		originalID := externalResID("action_reload")

		// Second load of the same file with changed values must update the
		// existing row: still exactly one physical row, same external-ID target.
		writeActions("0", "action_reload", reloadModel, "Second Name")
		loadData()

		if got := countActions(reloadModel); got != 1 {
			t.Fatalf("after reload: action count = %d, want 1 (no duplicate rows)", got)
		}
		if got := actionName(reloadModel); got != "Second Name" {
			t.Fatalf("after reload: name = %q, want %q (record must be updated in place)", got, "Second Name")
		}
		if got := externalResID("action_reload"); got != originalID {
			t.Fatalf("after reload: external ID res_id = %d, want %d (must keep pointing at the same row)", got, originalID)
		}
	})

	t.Run("noupdate=1 reload skips existing records", func(t *testing.T) {
		// noupdate only protects records that already exist: the first load
		// still creates the record.
		writeActions("1", "action_noupdate", noupdateModel, "Gamma Name")
		loadData()

		if got := countActions(noupdateModel); got != 1 {
			t.Fatalf("after first load: action count = %d, want 1", got)
		}
		if got := actionName(noupdateModel); got != "Gamma Name" {
			t.Fatalf("after first load: name = %q, want %q", got, "Gamma Name")
		}
		originalID := externalResID("action_noupdate")

		// Second load must not modify the existing row.
		writeActions("1", "action_noupdate", noupdateModel, "Delta Name")
		loadData()

		if got := countActions(noupdateModel); got != 1 {
			t.Fatalf("after reload: action count = %d, want 1 (no duplicate rows)", got)
		}
		if got := actionName(noupdateModel); got != "Gamma Name" {
			t.Fatalf("after reload: name = %q, want %q (noupdate record must not change)", got, "Gamma Name")
		}
		if got := externalResID("action_noupdate"); got != originalID {
			t.Fatalf("after reload: external ID res_id = %d, want %d", got, originalID)
		}
	})
}
