package base

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/testutil"
)

// TestRenameCompanyLabelsMigration applies base migration 000016, which
// rewrites the user-facing "Company" display copy on the seeded
// ir_ui_menu / ir_actions_act_window / ir_ui_view rows. The rows are seeded by
// core migrations, so editing module XML cannot reach an installed database.
//
// It runs in a throwaway schema inside a transaction that rolls back, so the
// shared test database is untouched. It pins the up migration, that a
// string attribute such as `string="Company Information"` is NOT rewritten,
// and that the down migration restores the original copy.
func TestRenameCompanyLabelsMigration(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })

	schema := fmt.Sprintf("renamecompanylabels_%d", time.Now().UnixNano())
	exec := func(sql string) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql); err != nil {
			t.Fatalf("exec %q: %v", sql, err)
		}
	}
	exec(`CREATE SCHEMA ` + schema)
	exec(`SET LOCAL search_path TO ` + schema)
	exec(`CREATE TABLE ir_model (id serial PRIMARY KEY, model text, name text)`)
	exec(`CREATE TABLE ir_ui_menu (id serial PRIMARY KEY, name text)`)
	exec(`CREATE TABLE ir_actions_act_window (id serial PRIMARY KEY, name text)`)
	exec(`CREATE TABLE ir_ui_view (id serial PRIMARY KEY, model text, type text, name text, arch text)`)

	exec(`INSERT INTO ir_model (model, name) VALUES ('res.company', 'Companies')`)
	exec(`INSERT INTO ir_ui_menu (name) VALUES ('Companies')`)
	exec(`INSERT INTO ir_actions_act_window (name) VALUES ('Companies'), ('Companies')`)
	exec(`INSERT INTO ir_ui_view (model, type, name, arch) VALUES
		('res.company', 'list', 'Companies List',
			'<list string="Companies"><field name="name"/></list>'),
		('res.company', 'form', 'Companies Form',
			'<form string="Company"><group string="Company"><field name="name"/><field name="company_registry"/></group><group string="Company Information"><field name="vat"/></group></form>'),
		('res.company', 'search', 'Companies Search',
			'<search string="Search Companies"><field name="name"/></search>')`)

	up, err := os.ReadFile("migrations/000016_rename_company_labels_to_organisation.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	down, err := os.ReadFile("migrations/000016_rename_company_labels_to_organisation.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}

	exec(string(up))

	var modelName string
	if err := tx.QueryRow(ctx, `SELECT name FROM ir_model WHERE model = 'res.company'`).Scan(&modelName); err != nil {
		t.Fatalf("query ir_model: %v", err)
	}
	if modelName != "Organisations" {
		t.Fatalf("ir_model.name after up = %q, want %q", modelName, "Organisations")
	}

	var menuNames []string
	rows, err := tx.Query(ctx, `SELECT name FROM ir_ui_menu ORDER BY name`)
	if err != nil {
		t.Fatalf("query menus: %v", err)
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan menu: %v", err)
		}
		menuNames = append(menuNames, name)
	}
	rows.Close()
	if strings.Join(menuNames, ",") != "Organisations" {
		t.Fatalf("ir_ui_menu names after up = %v, want [Organisations]", menuNames)
	}

	var actionCount int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM ir_actions_act_window WHERE name = 'Organisations'`).Scan(&actionCount); err != nil {
		t.Fatalf("count action windows: %v", err)
	}
	if actionCount != 2 {
		t.Fatalf("ir_actions_act_window 'Organisations' rows after up = %d, want 2", actionCount)
	}

	type viewRow struct{ name, arch string }
	views := map[string]viewRow{}
	rows, err = tx.Query(ctx, `SELECT type, name, arch FROM ir_ui_view`)
	if err != nil {
		t.Fatalf("query views: %v", err)
	}
	for rows.Next() {
		var vType string
		var v viewRow
		if err := rows.Scan(&vType, &v.name, &v.arch); err != nil {
			t.Fatalf("scan view: %v", err)
		}
		views[vType] = v
	}
	rows.Close()

	wantNames := map[string]string{
		"list":   "Organisations List",
		"form":   "Organisations Form",
		"search": "Organisations Search",
	}
	for vType, wantName := range wantNames {
		if views[vType].name != wantName {
			t.Errorf("ir_ui_view %s name after up = %q, want %q", vType, views[vType].name, wantName)
		}
	}
	if !strings.Contains(views["list"].arch, `string="Organisations"`) {
		t.Errorf("list arch not rewritten: %s", views["list"].arch)
	}
	if !strings.Contains(views["form"].arch, `string="Organisation"`) {
		t.Errorf("form arch not rewritten: %s", views["form"].arch)
	}
	if !strings.Contains(views["search"].arch, `string="Search Organisations"`) {
		t.Errorf("search arch not rewritten: %s", views["search"].arch)
	}
	// The field identifier and an unrelated multi-word string attribute must
	// survive: only the exact `string="Company"` / `string="Companies"`
	// attribute values are in scope.
	if !strings.Contains(views["form"].arch, `name="company_registry"`) {
		t.Errorf("field identifier was touched: %s", views["form"].arch)
	}
	if !strings.Contains(views["form"].arch, `string="Company Information"`) {
		t.Errorf("unrelated string attribute was rewritten: %s", views["form"].arch)
	}

	exec(string(down))

	if err := tx.QueryRow(ctx, `SELECT name FROM ir_model WHERE model = 'res.company'`).Scan(&modelName); err != nil {
		t.Fatalf("query ir_model after down: %v", err)
	}
	if modelName != "Companies" {
		t.Errorf("ir_model.name after down = %q, want %q", modelName, "Companies")
	}
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM ir_ui_view WHERE model = 'res.company' AND name LIKE 'Companies %'`).Scan(&actionCount); err != nil {
		t.Fatalf("count restored views: %v", err)
	}
	if actionCount != 3 {
		t.Errorf("restored 'Companies *' views after down = %d, want 3", actionCount)
	}
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM ir_actions_act_window WHERE name = 'Companies'`).Scan(&actionCount); err != nil {
		t.Fatalf("count restored actions: %v", err)
	}
	if actionCount != 2 {
		t.Errorf("restored 'Companies' action windows after down = %d, want 2", actionCount)
	}
}
