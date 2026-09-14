package modules

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/testutil"

	"github.com/jackc/pgx/v5"
)

var viewInheritanceTestCounter int64

// fixtureViewIDs records every ir_ui_view row this file creates so TestMain can
// prove, after the package's tests finish, that none of them survived its test.
// The cleanups registered in createTestViewWithPriority normally remove each
// row at the end of its test; this is the end-of-run pin that catches one that
// did not.
var fixtureViewIDs sync.Map

func uniqueViewTestName(prefix string) string {
	return fmt.Sprintf("%s_%d_%d", prefix, time.Now().UnixNano(), atomic.AddInt64(&viewInheritanceTestCounter, 1))
}

// createTestView creates a test view and associated ir_model_data record
func createTestView(t *testing.T, pool *db.Pool, ctx context.Context, model, viewType, arch string, inheritID *int, module, externalID string) int {
	t.Helper()
	return createTestViewWithPriority(t, pool, ctx, model, viewType, arch, inheritID, module, externalID, 16, true)
}

// createTestViewWithPriority creates a test view with specified priority and active state
func createTestViewWithPriority(t *testing.T, pool *db.Pool, ctx context.Context, model, viewType, arch string, inheritID *int, module, externalID string, priority int, active bool) int {
	t.Helper()

	var viewID int
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_ui_view (name, model, type, arch, inherit_id, priority, active, create_date, write_date)
		VALUES ($1, $2, $3, $4, $5, $6, $7, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		RETURNING id
	`, externalID, model, viewType, arch, inheritID, priority, active).Scan(&viewID)
	if err != nil {
		t.Fatalf("Failed to create test view: %v", err)
	}

	// Create external ID
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_model_data (module, name, model, res_id)
		VALUES ($1, $2, 'ir.ui.view', $3)
		ON CONFLICT (module, name) DO UPDATE SET res_id = $3
	`, module, externalID, viewID)
	if err != nil {
		t.Fatalf("Failed to create external ID: %v", err)
	}

	fixtureViewIDs.Store(viewID, externalID)

	// Remove the fixture view, its inheriting descendants and its external id
	// when the test ends. The descendants are deleted explicitly and before the
	// view they inherit from, so cleanup does not depend on the inherit_id
	// foreign key's cascade behavior (migration 000001 declares ON DELETE
	// CASCADE, but the order must stay correct if that ever changes).
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		if _, err := pool.Exec(cleanupCtx, `
			WITH RECURSIVE descendants AS (
				SELECT id FROM ir_ui_view WHERE inherit_id = $1
				UNION ALL
				SELECT v.id FROM ir_ui_view v JOIN descendants d ON v.inherit_id = d.id
			)
			DELETE FROM ir_ui_view WHERE id IN (SELECT id FROM descendants)
		`, viewID); err != nil {
			t.Errorf("Failed to clean up inheriting children of test view %d: %v", viewID, err)
		}
		if _, err := pool.Exec(cleanupCtx, `DELETE FROM ir_ui_view WHERE id = $1`, viewID); err != nil {
			t.Errorf("Failed to clean up test view %d: %v", viewID, err)
		}
		if _, err := pool.Exec(cleanupCtx, `DELETE FROM ir_model_data WHERE module = $1 AND name = $2`, module, externalID); err != nil {
			t.Errorf("Failed to clean up test external id %s.%s: %v", module, externalID, err)
		}
	})

	return viewID
}

// cleanupTestView removes a view a test inserted straight into ir_ui_view,
// along with any ir_model_data row that points at it. Tests that do not go
// through createTestViewWithPriority need this: the shared test database is
// never reset between runs, so an unremoved view accumulates and every later
// module install has one more row to walk.
func cleanupTestView(t *testing.T, pool *db.Pool, viewID int) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := pool.Exec(ctx, `DELETE FROM ir_model_data WHERE model = 'ir.ui.view' AND res_id = $1`, viewID); err != nil {
			t.Logf("cleanup: failed to delete ir_model_data for view %d: %v", viewID, err)
		}
		if _, err := pool.Exec(ctx, `DELETE FROM ir_ui_view WHERE id = $1`, viewID); err != nil {
			t.Errorf("Failed to clean up test view %d: %v", viewID, err)
		}
	})
}

// cleanupViewsAbove queues removal of every view created after the watermark,
// along with the ir_model_data rows that point at them. It is for sequential
// tests whose loader does not return the new row's id; a parallel test must use
// cleanupTestView with its own id, because a watermark would also catch rows a
// sibling test created in the meantime.
func cleanupViewsAbove(t *testing.T, pool *db.Pool, watermark int) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := pool.Exec(ctx, `
			DELETE FROM ir_model_data
			WHERE model = 'ir.ui.view'
			  AND res_id IN (SELECT id FROM ir_ui_view WHERE id > $1)
		`, watermark); err != nil {
			t.Logf("cleanup: failed to delete ir_model_data for views above %d: %v", watermark, err)
		}
		if _, err := pool.Exec(ctx, `DELETE FROM ir_ui_view WHERE id > $1`, watermark); err != nil {
			t.Errorf("Failed to clean up views above %d: %v", watermark, err)
		}
	})
}

// TestMain runs the package's tests and then pins the whole package's view
// fixtures. createTestViewWithPriority's cleanups cover the inheritance
// fixtures (fixtureViewIDs); the watermark below covers the tests in
// view_cache_test.go, view_loader_test.go and data_loader_test.go that insert
// views directly. A leaked view is not cosmetic: every later module install
// walks ir_ui_view, and the accumulated rows once pushed this package past its
// timeout.
func TestMain(m *testing.M) {
	// Record the highest existing view id before any test runs. This package
	// never runs concurrently with another package's tests, so any id above
	// this watermark when the run ends belongs to this run.
	watermark, watermarkErr := irUIViewMaxID(context.Background())
	// Record the highest existing menu id too. Module install/uninstall walks
	// ir_ui_menu; a menu that survives its test (or its module uninstall) is a
	// duplicate on the next install and eventually pushes real menus past the
	// REST API's LIMIT 1000.
	menuWatermark, menuWatermarkErr := irUIMenuMaxID(context.Background())

	code := m.Run()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	leaked, err := leakedFixtureViews(ctx)
	switch {
	case err != nil:
		fmt.Fprintf(os.Stderr, "view inheritance leak check did not run: %v\n", err)
		if os.Getenv("TEST_DB_REQUIRED") == "true" {
			code = 1
		}
	case len(leaked) > 0:
		fmt.Fprintf(os.Stderr, "view inheritance fixtures leaked %d ir_ui_view row(s): %s\n",
			len(leaked), strings.Join(leaked, ", "))
		code = 1
	}

	// The package-wide pin only runs when the watermark could be read before
	// the tests, so a unit-only run without a database is unaffected.
	if watermarkErr == nil {
		residue, rerr := irUIViewsAbove(ctx, watermark)
		switch {
		case rerr != nil:
			fmt.Fprintf(os.Stderr, "view leak check did not run: %v\n", rerr)
			if os.Getenv("TEST_DB_REQUIRED") == "true" {
				code = 1
			}
		case len(residue) > 0:
			fmt.Fprintf(os.Stderr, "view fixtures leaked %d ir_ui_view row(s) above id %d: %s\n",
				len(residue), watermark, strings.Join(residue, ", "))
			code = 1
		}
	}

	// The same pin for ir_ui_menu: every menu this package creates must be
	// removed by its test (or by the module uninstall it drives).
	if menuWatermarkErr == nil {
		residue, rerr := irUIMenusAbove(ctx, menuWatermark)
		switch {
		case rerr != nil:
			fmt.Fprintf(os.Stderr, "menu leak check did not run: %v\n", rerr)
			if os.Getenv("TEST_DB_REQUIRED") == "true" {
				code = 1
			}
		case len(residue) > 0:
			fmt.Fprintf(os.Stderr, "menu fixtures leaked %d ir_ui_menu row(s) above id %d: %s\n",
				len(residue), menuWatermark, strings.Join(residue, ", "))
			code = 1
		}
	}

	os.Exit(code)
}

// irUIMenuMaxID returns the highest ir_ui_menu id in the test database, or 0
// when the table is empty.
func irUIMenuMaxID(ctx context.Context) (int, error) {
	conn, err := pgx.Connect(ctx, testDatabaseDSN())
	if err != nil {
		return 0, fmt.Errorf("connect to test database: %w", err)
	}
	defer conn.Close(context.Background())

	var maxID int
	if err := conn.QueryRow(ctx, `SELECT COALESCE(MAX(id), 0) FROM ir_ui_menu`).Scan(&maxID); err != nil {
		return 0, fmt.Errorf("query ir_ui_menu watermark: %w", err)
	}
	return maxID, nil
}

// irUIMenusAbove returns the menus whose ids are above the pre-run watermark,
// i.e. rows this package created and no cleanup removed.
func irUIMenusAbove(ctx context.Context, watermark int) ([]string, error) {
	conn, err := pgx.Connect(ctx, testDatabaseDSN())
	if err != nil {
		return nil, fmt.Errorf("connect to test database: %w", err)
	}
	defer conn.Close(context.Background())

	rows, err := conn.Query(ctx, `SELECT id, name FROM ir_ui_menu WHERE id > $1 ORDER BY id`, watermark)
	if err != nil {
		return nil, fmt.Errorf("query menus above watermark: %w", err)
	}
	defer rows.Close()

	var leaked []string
	for rows.Next() {
		var id int
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("scan menu above watermark: %w", err)
		}
		leaked = append(leaked, fmt.Sprintf("%d (%s)", id, name))
	}
	return leaked, rows.Err()
}

// irUIViewMaxID returns the highest ir_ui_view id in the test database, or 0
// when the table is empty.
func irUIViewMaxID(ctx context.Context) (int, error) {
	conn, err := pgx.Connect(ctx, testDatabaseDSN())
	if err != nil {
		return 0, fmt.Errorf("connect to test database: %w", err)
	}
	defer conn.Close(context.Background())

	var maxID int
	if err := conn.QueryRow(ctx, `SELECT COALESCE(MAX(id), 0) FROM ir_ui_view`).Scan(&maxID); err != nil {
		return 0, fmt.Errorf("query ir_ui_view watermark: %w", err)
	}
	return maxID, nil
}

// irUIViewsAbove returns the views whose ids are above the pre-run watermark,
// i.e. rows this package created and no cleanup removed.
func irUIViewsAbove(ctx context.Context, watermark int) ([]string, error) {
	conn, err := pgx.Connect(ctx, testDatabaseDSN())
	if err != nil {
		return nil, fmt.Errorf("connect to test database: %w", err)
	}
	defer conn.Close(context.Background())

	rows, err := conn.Query(ctx, `SELECT id, name FROM ir_ui_view WHERE id > $1 ORDER BY id`, watermark)
	if err != nil {
		return nil, fmt.Errorf("query views above watermark: %w", err)
	}
	defer rows.Close()

	var leaked []string
	for rows.Next() {
		var id int
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("scan view above watermark: %w", err)
		}
		leaked = append(leaked, fmt.Sprintf("%d (%s)", id, name))
	}
	return leaked, rows.Err()
}

// leakedFixtureViews returns the fixture views still present in the test
// database. It returns nothing when the run created no fixture, so a unit-only
// run with no database never opens a connection.
func leakedFixtureViews(ctx context.Context) ([]string, error) {
	var ids []int
	fixtureViewIDs.Range(func(key, _ interface{}) bool {
		ids = append(ids, key.(int))
		return true
	})
	if len(ids) == 0 {
		return nil, nil
	}

	conn, err := pgx.Connect(ctx, testDatabaseDSN())
	if err != nil {
		return nil, fmt.Errorf("connect to test database: %w", err)
	}
	defer conn.Close(context.Background())

	rows, err := conn.Query(ctx, `SELECT id, name FROM ir_ui_view WHERE id = ANY($1) ORDER BY id`, ids)
	if err != nil {
		return nil, fmt.Errorf("query leaked fixture views: %w", err)
	}
	defer rows.Close()

	var leaked []string
	for rows.Next() {
		var id int
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("scan leaked fixture view: %w", err)
		}
		leaked = append(leaked, fmt.Sprintf("%d (%s)", id, name))
	}
	return leaked, rows.Err()
}

// testDatabaseDSN mirrors the shared test database connection settings testutil
// uses. TestMain has no *testing.T, so it cannot call testutil directly.
func testDatabaseDSN() string {
	host := os.Getenv("TEST_DB_HOST")
	if host == "" {
		host = "localhost"
	}
	port := os.Getenv("TEST_DB_PORT")
	if port == "" {
		port = "5433"
	}
	user := os.Getenv("TEST_DB_USER")
	if user == "" {
		user = "godo"
	}
	password := os.Getenv("TEST_DB_PASSWORD")
	if password == "" {
		password = "godo"
	}
	name := os.Getenv("TEST_DB_NAME")
	if name == "" {
		name = "godo_test"
	}
	return fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		host, port, user, password, name)
}

// Helper functions for XML inspection

// combinedArchForTest returns the arch a client sees for a view: the stored
// (pristine) arch combined with its inheritance chain at read time. This is
// the same path the REST and JSON-RPC view readers use, so tests must assert
// against it rather than against the stored arch.
func combinedArchForTest(t *testing.T, ctx context.Context, pool *db.Pool, viewID int) string {
	t.Helper()
	arch, err := CombinedArch(ctx, pool, viewID)
	if err != nil {
		t.Fatalf("Failed to combine view arch for view %d: %v", viewID, err)
	}
	return arch
}

func containsField(xml, fieldName string) bool {
	return strings.Contains(xml, fmt.Sprintf(`name="%s"`, fieldName)) ||
		strings.Contains(xml, fmt.Sprintf(`name='%s'`, fieldName))
}

func containsString(s, substr string) bool {
	return strings.Contains(s, substr)
}

func findFieldIndex(xml, fieldName string) int {
	idx := strings.Index(xml, fmt.Sprintf(`name="%s"`, fieldName))
	if idx == -1 {
		idx = strings.Index(xml, fmt.Sprintf(`name='%s'`, fieldName))
	}
	return idx
}

// --- End-to-End View Inheritance Resolution Tests ---

func TestViewInheritanceManager_ResolveInheritance(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	vim := NewViewInheritanceManager(pool)
	modelName := uniqueViewTestName("res.partner")
	baseExtID := uniqueViewTestName("view_partner_form")
	childExtID := uniqueViewTestName("view_partner_form_inherit")

	// Create base view
	baseViewID := createTestView(t, pool, ctx, modelName, "form", `
		<form>
			<sheet>
				<group>
					<field name="name"/>
					<field name="email"/>
				</group>
			</sheet>
		</form>
	`, nil, "base", baseExtID)

	// Create inherited view that adds a field after name
	_ = createTestView(t, pool, ctx, modelName, "form", `
		<xpath expr="//field[@name='name']" position="after">
			<field name="phone"/>
		</xpath>
	`, &baseViewID, "custom", childExtID)

	// Resolve inheritance
	err := vim.ResolveInheritance(ctx)
	if err != nil {
		t.Fatalf("Failed to resolve inheritance: %v", err)
	}

	// Verify merged view contains the new field
	mergedArch := combinedArchForTest(t, ctx, pool, baseViewID)

	// Check that phone field was added
	if !containsField(mergedArch, "phone") {
		t.Error("Merged view should contain 'phone' field")
	}

	// Verify name field comes before phone field and phone comes before email
	nameIndex := findFieldIndex(mergedArch, "name")
	phoneIndex := findFieldIndex(mergedArch, "phone")
	emailIndex := findFieldIndex(mergedArch, "email")

	if nameIndex == -1 || phoneIndex == -1 || emailIndex == -1 {
		t.Errorf("All fields should exist in merged view: name=%d, phone=%d, email=%d", nameIndex, phoneIndex, emailIndex)
	}
	if !(nameIndex < phoneIndex && phoneIndex < emailIndex) {
		t.Errorf("Expected name < phone < email, got name=%d, phone=%d, email=%d", nameIndex, phoneIndex, emailIndex)
	}
}

func TestViewInheritanceManager_ResolveInheritance_ChainedMultiLevel(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	vim := NewViewInheritanceManager(pool)
	modelName := uniqueViewTestName("res.partner.chained")
	baseExtID := uniqueViewTestName("view_base")
	child1ExtID := uniqueViewTestName("view_child1")
	child2ExtID := uniqueViewTestName("view_child2")

	// Base View (Root)
	baseViewID := createTestView(t, pool, ctx, modelName, "form", `
		<form>
			<sheet>
				<field name="id"/>
			</sheet>
		</form>
	`, nil, "base", baseExtID)

	// Child 1 inherits from Base (adds name after id)
	child1ID := createTestView(t, pool, ctx, modelName, "form", `
		<xpath expr="//field[@name='id']" position="after">
			<field name="name"/>
		</xpath>
	`, &baseViewID, "module_a", child1ExtID)

	// Child 2 inherits from Child 1 (adds email after name)
	_ = createTestView(t, pool, ctx, modelName, "form", `
		<xpath expr="//field[@name='name']" position="after">
			<field name="email"/>
		</xpath>
	`, &child1ID, "module_b", child2ExtID)

	// Resolve inheritance across multi-level chain
	err := vim.ResolveInheritance(ctx)
	if err != nil {
		t.Fatalf("Failed to resolve inheritance: %v", err)
	}

	// Verify Child 1 merged view has both id, name, and email
	child1Arch := combinedArchForTest(t, ctx, pool, child1ID)

	if !containsField(child1Arch, "name") || !containsField(child1Arch, "email") {
		t.Errorf("Child1 view should contain both 'name' and 'email' fields, got: %s", child1Arch)
	}

	// Verify Base view has Child 1's modifications merged into it
	baseArch := combinedArchForTest(t, ctx, pool, baseViewID)

	if !containsField(baseArch, "name") {
		t.Errorf("Base view should contain 'name' field from child1, got: %s", baseArch)
	}
}

func TestViewInheritanceManager_ResolveInheritance_MultipleChildrenWithPriority(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	vim := NewViewInheritanceManager(pool)
	modelName := uniqueViewTestName("res.partner.priority")
	baseExtID := uniqueViewTestName("view_base_priority")
	childLowExtID := uniqueViewTestName("view_child_low")
	childHighExtID := uniqueViewTestName("view_child_high")

	// Base View
	baseViewID := createTestViewWithPriority(t, pool, ctx, modelName, "form", `
		<form>
			<field name="title"/>
		</form>
	`, nil, "base", baseExtID, 16, true)

	// High priority child (priority 32)
	_ = createTestViewWithPriority(t, pool, ctx, modelName, "form", `
		<xpath expr="//field[@name='title']" position="after">
			<field name="high_priority_field"/>
		</xpath>
	`, &baseViewID, "module_high", childHighExtID, 32, true)

	// Low priority child (priority 8)
	_ = createTestViewWithPriority(t, pool, ctx, modelName, "form", `
		<xpath expr="//field[@name='title']" position="after">
			<field name="low_priority_field"/>
		</xpath>
	`, &baseViewID, "module_low", childLowExtID, 8, true)

	// Resolve inheritance
	err := vim.ResolveInheritance(ctx)
	if err != nil {
		t.Fatalf("Failed to resolve inheritance: %v", err)
	}

	baseArch := combinedArchForTest(t, ctx, pool, baseViewID)

	if !containsField(baseArch, "high_priority_field") || !containsField(baseArch, "low_priority_field") {
		t.Errorf("Both high and low priority fields should be merged into base view: %s", baseArch)
	}
}

func TestViewInheritanceManager_ResolveInheritance_InactiveViewsIgnored(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	vim := NewViewInheritanceManager(pool)
	modelName := uniqueViewTestName("res.partner.inactive")
	baseExtID := uniqueViewTestName("view_base_active")
	childInactiveExtID := uniqueViewTestName("view_child_inactive")

	// Base View (Active)
	baseViewID := createTestViewWithPriority(t, pool, ctx, modelName, "form", `
		<form>
			<field name="public_field"/>
		</form>
	`, nil, "base", baseExtID, 16, true)

	// Inactive child view (active = false)
	_ = createTestViewWithPriority(t, pool, ctx, modelName, "form", `
		<xpath expr="//field[@name='public_field']" position="after">
			<field name="inactive_secret_field"/>
		</xpath>
	`, &baseViewID, "custom", childInactiveExtID, 16, false)

	// Resolve inheritance
	err := vim.ResolveInheritance(ctx)
	if err != nil {
		t.Fatalf("Failed to resolve inheritance: %v", err)
	}

	baseArch := combinedArchForTest(t, ctx, pool, baseViewID)

	// Inactive child view modifications should NOT be present
	if containsField(baseArch, "inactive_secret_field") {
		t.Errorf("Inactive child view modification should not be applied to base view: %s", baseArch)
	}
}

func TestViewInheritanceManager_ResolveInheritance_TreeView(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	vim := NewViewInheritanceManager(pool)
	modelName := uniqueViewTestName("product.product.tree")
	baseExtID := uniqueViewTestName("view_product_tree")
	childExtID := uniqueViewTestName("view_product_tree_inherit")

	baseViewID := createTestView(t, pool, ctx, modelName, "tree", `
		<tree string="Products">
			<field name="name"/>
			<field name="list_price"/>
		</tree>
	`, nil, "product", baseExtID)

	_ = createTestView(t, pool, ctx, modelName, "tree", `
		<xpath expr="//field[@name='name']" position="after">
			<field name="default_code"/>
		</xpath>
	`, &baseViewID, "custom_product", childExtID)

	err := vim.ResolveInheritance(ctx)
	if err != nil {
		t.Fatalf("Failed to resolve inheritance: %v", err)
	}

	mergedArch := combinedArchForTest(t, ctx, pool, baseViewID)

	if !containsField(mergedArch, "default_code") {
		t.Errorf("Merged tree view should contain 'default_code', got: %s", mergedArch)
	}
	nameIdx := findFieldIndex(mergedArch, "name")
	codeIdx := findFieldIndex(mergedArch, "default_code")
	priceIdx := findFieldIndex(mergedArch, "list_price")

	if !(nameIdx < codeIdx && codeIdx < priceIdx) {
		t.Errorf("Expected name < default_code < list_price in tree view, got indices %d, %d, %d", nameIdx, codeIdx, priceIdx)
	}
}

func TestViewInheritanceManager_ResolveInheritance_SearchView(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	vim := NewViewInheritanceManager(pool)
	modelName := uniqueViewTestName("crm.lead.search")
	baseExtID := uniqueViewTestName("view_lead_search")
	childExtID := uniqueViewTestName("view_lead_search_inherit")

	baseViewID := createTestView(t, pool, ctx, modelName, "search", `
		<search string="Search Leads">
			<field name="name"/>
			<filter name="my_leads" string="My Leads"/>
		</search>
	`, nil, "crm", baseExtID)

	_ = createTestView(t, pool, ctx, modelName, "search", `
		<xpath expr="//filter[@name='my_leads']" position="after">
			<filter name="unassigned" string="Unassigned Leads"/>
		</xpath>
	`, &baseViewID, "crm_custom", childExtID)

	err := vim.ResolveInheritance(ctx)
	if err != nil {
		t.Fatalf("Failed to resolve search view inheritance: %v", err)
	}

	mergedArch := combinedArchForTest(t, ctx, pool, baseViewID)

	if !strings.Contains(mergedArch, `name="unassigned"`) {
		t.Errorf("Merged search view should contain unassigned filter, got: %s", mergedArch)
	}
}

// Resolving the same inheritance chain repeatedly must be idempotent: the
// module-loaded arch of every view stays byte-identical and the combined arch
// stays stable. Resolution is often re-run on module install/upgrade, so
// writing the merged text back into the parent would grow the arch without
// bound.
func TestViewInheritanceManager_ResolveInheritance_Idempotent(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	vim := NewViewInheritanceManager(pool)
	modelName := uniqueViewTestName("res.partner.idempotent")

	baseArch := `<form><sheet><field name="name"/></sheet></form>`
	childArch := `<xpath expr="//field[@name='name']" position="after"><field name="phone"/></xpath>`
	grandchildArch := `<xpath expr="//field[@name='phone']" position="after"><field name="mobile"/></xpath>`

	baseID := createTestView(t, pool, ctx, modelName, "form", baseArch, nil, "base", uniqueViewTestName("view_idem_base"))
	childID := createTestView(t, pool, ctx, modelName, "form", childArch, &baseID, "module_a", uniqueViewTestName("view_idem_child"))
	grandchildID := createTestView(t, pool, ctx, modelName, "form", grandchildArch, &childID, "module_b", uniqueViewTestName("view_idem_grandchild"))

	storedArch := func(id int) string {
		t.Helper()
		var arch string
		if err := pool.QueryRow(ctx, `SELECT arch FROM ir_ui_view WHERE id = $1`, id).Scan(&arch); err != nil {
			t.Fatalf("failed to read stored arch for view %d: %v", id, err)
		}
		return arch
	}

	pristine := map[int]string{
		baseID:       baseArch,
		childID:      childArch,
		grandchildID: grandchildArch,
	}

	firstCombined := combinedArchForTest(t, ctx, pool, baseID)

	for run := 1; run <= 2; run++ {
		if err := vim.ResolveInheritance(ctx); err != nil {
			t.Fatalf("ResolveInheritance run %d failed: %v", run, err)
		}
		for id, want := range pristine {
			if got := storedArch(id); got != want {
				t.Fatalf("run %d changed the stored arch of view %d:\nwant %q\ngot  %q", run, id, want, got)
			}
		}
		if combined := combinedArchForTest(t, ctx, pool, baseID); combined != firstCombined {
			t.Fatalf("run %d changed the combined arch:\nfirst %q\nafter %q", run, firstCombined, combined)
		}
	}

	if !containsField(firstCombined, "mobile") {
		t.Fatalf("combined arch must include the grandchild modification, got: %s", firstCombined)
	}
	if containsField(storedArch(baseID), "mobile") {
		t.Fatalf("base stored arch leaked the grandchild modification: %s", storedArch(baseID))
	}
}

// --- Unit Tests for MergeView and Position Modifications ---

func TestViewInheritanceManager_MergeView_Replace(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	vim := NewViewInheritanceManager(pool)

	parentArch := `
		<form>
			<field name="name"/>
			<field name="email"/>
		</form>
	`

	childArch := `
		<xpath expr="//field[@name='email']" position="replace">
			<field name="email" required="1"/>
		</xpath>
	`

	merged, err := vim.mergeView(parentArch, childArch, 1)
	if err != nil {
		t.Fatalf("Failed to merge view: %v", err)
	}

	// Check that email field was replaced with required version
	if !containsString(merged, `required="1"`) {
		t.Error("Merged view should contain required attribute")
	}

	// Check that name field still exists
	if !containsField(merged, "name") {
		t.Error("Merged view should still contain name field")
	}
}

func TestViewInheritanceManager_MergeView_Inside(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	vim := NewViewInheritanceManager(pool)

	parentArch := `
		<form>
			<sheet>
				<group name="main_group"/>
			</sheet>
		</form>
	`

	childArch := `
		<xpath expr="//group[@name='main_group']" position="inside">
			<field name="name"/>
			<field name="email"/>
		</xpath>
	`

	merged, err := vim.mergeView(parentArch, childArch, 1)
	if err != nil {
		t.Fatalf("Failed to merge view: %v", err)
	}

	// Check that both fields exist inside the group
	if !containsField(merged, "name") || !containsField(merged, "email") {
		t.Errorf("Merged view should contain name and email inside group, got:\n%s", merged)
	}
}

func TestViewInheritanceManager_MergeView_After(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	vim := NewViewInheritanceManager(pool)

	parentArch := `
		<form>
			<field name="name"/>
			<field name="email"/>
		</form>
	`

	childArch := `
		<xpath expr="//field[@name='name']" position="after">
			<field name="phone"/>
		</xpath>
	`

	merged, err := vim.mergeView(parentArch, childArch, 1)
	if err != nil {
		t.Fatalf("Failed to merge view: %v", err)
	}

	// Verify order: name, phone, email
	nameIndex := findFieldIndex(merged, "name")
	phoneIndex := findFieldIndex(merged, "phone")
	emailIndex := findFieldIndex(merged, "email")

	if nameIndex == -1 || phoneIndex == -1 || emailIndex == -1 {
		t.Error("All fields should exist in merged view")
	}

	if !(nameIndex < phoneIndex && phoneIndex < emailIndex) {
		t.Errorf("Incorrect field order. Expected: name < phone < email, got: name=%d, phone=%d, email=%d",
			nameIndex, phoneIndex, emailIndex)
	}
}

func TestViewInheritanceManager_MergeView_Before(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	vim := NewViewInheritanceManager(pool)

	parentArch := `
		<form>
			<field name="email"/>
		</form>
	`

	childArch := `
		<xpath expr="//field[@name='email']" position="before">
			<field name="name"/>
		</xpath>
	`

	merged, err := vim.mergeView(parentArch, childArch, 1)
	if err != nil {
		t.Fatalf("Failed to merge view: %v", err)
	}

	// Verify order: name, email
	nameIndex := findFieldIndex(merged, "name")
	emailIndex := findFieldIndex(merged, "email")

	if nameIndex == -1 || emailIndex == -1 {
		t.Error("Both fields should exist in merged view")
	}

	if nameIndex >= emailIndex {
		t.Errorf("Name should come before email. name=%d, email=%d", nameIndex, emailIndex)
	}
}

func TestViewInheritanceManager_MergeView_MultipleModifications(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	vim := NewViewInheritanceManager(pool)

	parentArch := `
		<form>
			<header>
				<button name="action_draft" string="Draft"/>
			</header>
			<sheet>
				<group name="contact_group">
					<field name="name"/>
					<field name="email"/>
				</group>
			</sheet>
		</form>
	`

	childArch := `
		<odoo>
			<xpath expr="//button[@name='action_draft']" position="after">
				<button name="action_confirm" string="Confirm" class="btn-primary"/>
			</xpath>
			<xpath expr="//field[@name='name']" position="after">
				<field name="title"/>
			</xpath>
			<xpath expr="//field[@name='email']" position="replace">
				<field name="email" required="1"/>
			</xpath>
		</odoo>
	`

	merged, err := vim.mergeView(parentArch, childArch, 1)
	if err != nil {
		t.Fatalf("Failed to merge multiple modifications: %v", err)
	}

	if !strings.Contains(merged, `name="action_confirm"`) {
		t.Error("Expected action_confirm button in merged view")
	}
	if !containsField(merged, "title") {
		t.Error("Expected title field in merged view")
	}
	if !strings.Contains(merged, `required="1"`) {
		t.Error("Expected email field to have required=\"1\" in merged view")
	}

	// Verify order of fields
	nameIdx := findFieldIndex(merged, "name")
	titleIdx := findFieldIndex(merged, "title")
	emailIdx := findFieldIndex(merged, "email")

	if !(nameIdx < titleIdx && titleIdx < emailIdx) {
		t.Errorf("Expected name < title < email, got %d, %d, %d", nameIdx, titleIdx, emailIdx)
	}
}

func TestViewInheritanceManager_MergeView_FieldSyntax(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	vim := NewViewInheritanceManager(pool)

	parentArch := `
		<form>
			<field name="name"/>
			<field name="phone"/>
		</form>
	`

	// Using direct field modification syntax: <field name="..." position="...">
	childArch := `
		<field name="name" position="after">
			<field name="email"/>
		</field>
	`

	merged, err := vim.mergeView(parentArch, childArch, 1)
	if err != nil {
		t.Fatalf("Failed to merge view using field syntax: %v", err)
	}

	nameIdx := findFieldIndex(merged, "name")
	emailIdx := findFieldIndex(merged, "email")
	phoneIdx := findFieldIndex(merged, "phone")

	if !(nameIdx < emailIdx && emailIdx < phoneIdx) {
		t.Errorf("Expected name < email < phone, got name=%d, email=%d, phone=%d", nameIdx, emailIdx, phoneIdx)
	}
}

func TestViewInheritanceManager_MergeView_ErrorCases(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	vim := NewViewInheritanceManager(pool)

	parentArch := `<form><field name="name"/></form>`

	t.Run("non-existent target node", func(t *testing.T) {
		childArch := `<xpath expr="//field[@name='nonexistent']" position="after"><field name="code"/></xpath>`
		_, err := vim.mergeView(parentArch, childArch, 1)
		if err == nil {
			t.Error("Expected error when target node does not exist")
		}
	})

	t.Run("unsupported xpath expression", func(t *testing.T) {
		childArch := `<xpath expr="//div[contains(@class,'foo')]" position="replace"><div/></xpath>`
		_, err := vim.mergeView(parentArch, childArch, 1)
		if err == nil {
			t.Error("Expected error for unsupported xpath expression")
		}
	})

	t.Run("invalid position", func(t *testing.T) {
		childArch := `<xpath expr="//field[@name='name']" position="invalid_position"><field name="code"/></xpath>`
		_, err := vim.mergeView(parentArch, childArch, 1)
		if err == nil {
			t.Error("Expected error for invalid position")
		}
	})
}

// --- Tree Building and Graph Tests ---

func TestViewInheritanceManager_BuildInheritanceTree(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	vim := NewViewInheritanceManager(pool)

	t.Run("valid single parent-child tree", func(t *testing.T) {
		parentID := createTestView(t, pool, ctx, "res.partner", "form", "<form><field name=\"name\"/></form>", nil, "base", uniqueViewTestName("view_parent"))
		childID := createTestView(t, pool, ctx, "res.partner", "form", "<form><field name=\"email\"/></form>", &parentID, "custom", uniqueViewTestName("view_child"))

		nodes, err := vim.loadInheritanceGraph(ctx)
		if err != nil {
			t.Fatalf("Failed to load inheritance graph: %v", err)
		}

		if nodes[parentID] == nil || nodes[childID] == nil {
			t.Fatal("Parent and child nodes must exist in graph")
		}

		rootNodes, err := vim.buildInheritanceTree(ctx, nodes)
		if err != nil {
			t.Fatalf("Failed to build inheritance tree: %v", err)
		}

		foundParent := false
		for _, root := range rootNodes {
			if root.ViewID == parentID {
				foundParent = true
				if len(root.Children) != 1 {
					t.Errorf("Parent should have 1 child, got %d", len(root.Children))
				}
				if root.Children[0].ViewID != childID {
					t.Errorf("Child view ID mismatch: got %d, expected %d", root.Children[0].ViewID, childID)
				}
			}
		}
		if !foundParent {
			t.Error("Parent should be a root node in tree")
		}
	})

	t.Run("missing parent error", func(t *testing.T) {
		nonExistentParentID := 99999999
		nodes := map[int]*InheritanceNode{
			100: {
				ViewID:    100,
				Model:     "res.partner",
				InheritID: &nonExistentParentID,
			},
		}

		_, err := vim.buildInheritanceTree(ctx, nodes)
		if err == nil {
			t.Error("Expected error when parent view does not exist in nodes map")
		}
		if !strings.Contains(err.Error(), "parent view 99999999 not found for view 100") {
			t.Errorf("Expected descriptive error message, got: %v", err)
		}
	})

	t.Run("empty nodes map", func(t *testing.T) {
		nodes := make(map[int]*InheritanceNode)
		rootNodes, err := vim.buildInheritanceTree(ctx, nodes)
		if err != nil {
			t.Fatalf("buildInheritanceTree() error = %v", err)
		}
		if len(rootNodes) != 0 {
			t.Errorf("Expected 0 root nodes for empty map, got %d", len(rootNodes))
		}
	})
}

func TestViewInheritanceManager_ParseInheritanceModifications(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	vim := NewViewInheritanceManager(pool)

	tests := []struct {
		name      string
		childArch string
		expected  int
	}{
		{
			name: "xpath modification",
			childArch: `
				<xpath expr="//field[@name='name']" position="after">
					<field name="phone"/>
				</xpath>
			`,
			expected: 1,
		},
		{
			name: "field modification",
			childArch: `
				<field name="name" position="after">
					<field name="phone"/>
				</field>
			`,
			expected: 1,
		},
		{
			name: "multiple modifications",
			childArch: `
				<xpath expr="//field[@name='name']" position="after">
					<field name="phone"/>
				</xpath>
				<xpath expr="//field[@name='email']" position="after">
					<field name="website"/>
				</xpath>
			`,
			expected: 2,
		},
		{
			name: "odoo wrapper",
			childArch: `
				<odoo>
					<xpath expr="//field[@name='name']" position="after">
						<field name="phone"/>
					</xpath>
				</odoo>
			`,
			expected: 1,
		},
		{
			name: "mixed xpath and field modifications",
			childArch: `
				<xpath expr="//field[@name='name']" position="after">
					<field name="phone"/>
				</xpath>
				<field name="email" position="replace">
					<field name="email" required="1"/>
				</field>
			`,
			expected: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mods, err := vim.parseInheritanceModifications(tt.childArch)
			if err != nil {
				t.Fatalf("Failed to parse modifications: %v", err)
			}

			if len(mods) != tt.expected {
				t.Errorf("Expected %d modifications, got %d", tt.expected, len(mods))
			}
		})
	}
}

func TestViewInheritanceManager_FindFieldEnd(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	vim := NewViewInheritanceManager(pool)

	tests := []struct {
		name       string
		xml        string
		startIndex int
		wantEnd    int
	}{
		{
			name:       "self-closing field without space",
			xml:        `<form><field name="name"/></form>`,
			startIndex: 6,
			wantEnd:    26,
		},
		{
			name:       "self-closing field with space",
			xml:        `<form><field name="name" /></form>`,
			startIndex: 6,
			wantEnd:    27,
		},
		{
			name:       "field with closing tag",
			xml:        `<form><field name="name">content</field></form>`,
			startIndex: 6,
			wantEnd:    40,
		},
		{
			name:       "no closing found fallback",
			xml:        `<form><field name="name">`,
			startIndex: 6,
			wantEnd:    25,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := vim.findFieldEnd(tt.xml, tt.startIndex)
			if got != tt.wantEnd {
				t.Errorf("findFieldEnd() = %d, want %d", got, tt.wantEnd)
			}
		})
	}
}

func TestViewInheritanceManager_ExtractFieldName(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	vim := NewViewInheritanceManager(pool)

	tests := []struct {
		name         string
		fieldElement string
		wantName     string
	}{
		{
			name:         "simple field",
			fieldElement: `<field name="test_field"/>`,
			wantName:     "test_field",
		},
		{
			name:         "field with other attributes",
			fieldElement: `<field name="user_id" class="oe_edit_only" required="1"/>`,
			wantName:     "user_id",
		},
		{
			name:         "no name attribute",
			fieldElement: `<field class="test"/>`,
			wantName:     "",
		},
		{
			name:         "malformed name attribute",
			fieldElement: `<field name="incomplete`,
			wantName:     "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := vim.extractFieldName(tt.fieldElement)
			if got != tt.wantName {
				t.Errorf("extractFieldName() = %q, want %q", got, tt.wantName)
			}
		})
	}
}

func TestViewInheritanceManager_ApplyFieldModification_Details(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	vim := NewViewInheritanceManager(pool)

	t.Run("single quotes in parent field attribute", func(t *testing.T) {
		parentXML := `<form><field name='user_id'/></form>`
		res, err := vim.applyFieldModification(parentXML, "user_id", "after", `<field name="company_id"/>`)
		if err != nil {
			t.Fatalf("applyFieldModification() error = %v", err)
		}
		if !containsField(res, "company_id") {
			t.Errorf("expected company_id in result: %s", res)
		}
	})

	t.Run("inside position on self-closing field", func(t *testing.T) {
		parentXML := `<form><field name="order_lines"/></form>`
		res, err := vim.applyFieldModification(parentXML, "order_lines", "inside", `<tree><field name="product_id"/></tree>`)
		if err != nil {
			t.Fatalf("applyFieldModification() error = %v", err)
		}
		expectedSnippet := `<field name="order_lines"><tree><field name="product_id"/></tree></field>`
		if !strings.Contains(res, expectedSnippet) {
			t.Errorf("expected %q in result: %s", expectedSnippet, res)
		}
	})

	t.Run("before position with empty content", func(t *testing.T) {
		parentXML := `<form><field name="name"/></form>`
		res, err := vim.applyFieldModification(parentXML, "name", "before", "")
		if err != nil {
			t.Fatalf("applyFieldModification() error = %v", err)
		}
		if res != parentXML {
			t.Errorf("expected unchanged XML for empty before content, got %s", res)
		}
	})

	t.Run("unknown position returns error", func(t *testing.T) {
		parentXML := `<form><field name="name"/></form>`
		_, err := vim.applyFieldModification(parentXML, "name", "unsupported", `<field name="test"/>`)
		if err == nil {
			t.Error("expected error for unknown position")
		}
	})

	t.Run("field not found returns error", func(t *testing.T) {
		parentXML := `<form><field name="name"/></form>`
		_, err := vim.applyFieldModification(parentXML, "nonexistent", "after", `<field name="test"/>`)
		if err == nil {
			t.Error("expected error when target field is not found")
		}
	})
}

func TestViewInheritanceManager_ParseInheritanceModifications_DataWrappers(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	vim := NewViewInheritanceManager(pool)

	t.Run("odoo and data wrappers", func(t *testing.T) {
		childArch := `<odoo>
			<data>
				<xpath expr="//field[@name='email']" position="after">
					<field name="phone"/>
				</xpath>
				<field name="notes" position="before">
					<field name="summary"/>
				</field>
			</data>
		</odoo>`

		mods, err := vim.parseInheritanceModifications(childArch)
		if err != nil {
			t.Fatalf("Failed to parse modifications: %v", err)
		}
		if len(mods) != 2 {
			t.Fatalf("Expected 2 modifications, got %d", len(mods))
		}
		if mods[0].XPath != "//field[@name='email']" || mods[0].Position != "after" {
			t.Errorf("Unexpected mod 0: %+v", mods[0])
		}
		if mods[1].XPath != "//field[@name='notes']" || mods[1].Position != "before" {
			t.Errorf("Unexpected mod 1: %+v", mods[1])
		}
	})

	t.Run("data wrapper only", func(t *testing.T) {
		childArch := `<data>
			<xpath expr="//field[@name='name']" position="replace">
				<field name="display_name"/>
			</xpath>
		</data>`

		mods, err := vim.parseInheritanceModifications(childArch)
		if err != nil {
			t.Fatalf("Failed to parse modifications: %v", err)
		}
		if len(mods) != 1 {
			t.Fatalf("Expected 1 modification, got %d", len(mods))
		}
		if mods[0].XPath != "//field[@name='name']" || mods[0].Position != "replace" {
			t.Errorf("Unexpected mod: %+v", mods[0])
		}
	})
}
