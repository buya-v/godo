package operations

import (
	"context"
	"testing"

	"godo/internal/orm/registry"
	"godo/internal/testutil"
)

// TestMany2manyIntegration tests many2many operations with real database
func TestMany2manyIntegration(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create junction table for testing
	_, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS test_m2m_rel (
			first_id INTEGER NOT NULL,
			second_id INTEGER NOT NULL,
			PRIMARY KEY (first_id, second_id)
		)
	`)
	if err != nil {
		t.Fatalf("Failed to create junction table: %v", err)
	}

	// Test addMany2manyRelation
	t.Run("addMany2manyRelation", func(t *testing.T) {
		err := addMany2manyRelation(ctx, pool, "test_m2m_rel", "model1", "model2", 1, 10)
		if err != nil {
			t.Errorf("addMany2manyRelation failed: %v", err)
		}

		// Verify insertion
		var count int
		pool.QueryRow(ctx, `SELECT COUNT(*) FROM test_m2m_rel WHERE first_id = 1 AND second_id = 10`).Scan(&count)
		if count != 1 {
			t.Errorf("Expected 1 relation, got %d", count)
		}
	})

	// Test duplicate handling (ON CONFLICT DO NOTHING)
	t.Run("addMany2manyRelation duplicate", func(t *testing.T) {
		// Adding same relation again should not error
		err := addMany2manyRelation(ctx, pool, "test_m2m_rel", "model1", "model2", 1, 10)
		if err != nil {
			t.Errorf("addMany2manyRelation duplicate should not error: %v", err)
		}

		// Should still be only 1 record
		var count int
		pool.QueryRow(ctx, `SELECT COUNT(*) FROM test_m2m_rel WHERE first_id = 1 AND second_id = 10`).Scan(&count)
		if count != 1 {
			t.Errorf("Expected 1 relation after duplicate, got %d", count)
		}
	})

	// Test removeMany2manyRelation
	t.Run("removeMany2manyRelation", func(t *testing.T) {
		// First add a relation to remove
		_, err := pool.Exec(ctx, `INSERT INTO test_m2m_rel (first_id, second_id) VALUES (2, 20) ON CONFLICT DO NOTHING`)
		if err != nil {
			t.Fatalf("Failed to insert test data: %v", err)
		}

		err = removeMany2manyRelation(ctx, pool, "test_m2m_rel", 2, 20)
		if err != nil {
			t.Errorf("removeMany2manyRelation failed: %v", err)
		}

		// Verify removal
		var count int
		pool.QueryRow(ctx, `SELECT COUNT(*) FROM test_m2m_rel WHERE first_id = 2 AND second_id = 20`).Scan(&count)
		if count != 0 {
			t.Errorf("Expected 0 relations after removal, got %d", count)
		}
	})

	// Test removeMany2manyRelation on non-existent (should not error)
	t.Run("removeMany2manyRelation non-existent", func(t *testing.T) {
		err := removeMany2manyRelation(ctx, pool, "test_m2m_rel", 999, 999)
		if err != nil {
			t.Errorf("removeMany2manyRelation on non-existent should not error: %v", err)
		}
	})

	// Test replaceMany2manyRelations
	t.Run("replaceMany2manyRelations", func(t *testing.T) {
		// Add some initial relations
		_, err := pool.Exec(ctx, `INSERT INTO test_m2m_rel (first_id, second_id) VALUES (3, 30), (3, 31), (3, 32) ON CONFLICT DO NOTHING`)
		if err != nil {
			t.Fatalf("Failed to insert test data: %v", err)
		}

		// Replace with new set
		err = replaceMany2manyRelations(ctx, pool, "test_m2m_rel", "model1", "model2", 3, []int64{40, 41})
		if err != nil {
			t.Errorf("replaceMany2manyRelations failed: %v", err)
		}

		// Verify old relations removed
		var count int
		pool.QueryRow(ctx, `SELECT COUNT(*) FROM test_m2m_rel WHERE first_id = 3 AND second_id IN (30, 31, 32)`).Scan(&count)
		if count != 0 {
			t.Errorf("Expected 0 old relations, got %d", count)
		}

		// Verify new relations added
		pool.QueryRow(ctx, `SELECT COUNT(*) FROM test_m2m_rel WHERE first_id = 3 AND second_id IN (40, 41)`).Scan(&count)
		if count != 2 {
			t.Errorf("Expected 2 new relations, got %d", count)
		}
	})

	// Test replaceMany2manyRelations with empty list (clear all)
	t.Run("replaceMany2manyRelations clear all", func(t *testing.T) {
		// Add some relations first
		_, err := pool.Exec(ctx, `INSERT INTO test_m2m_rel (first_id, second_id) VALUES (4, 40), (4, 41) ON CONFLICT DO NOTHING`)
		if err != nil {
			t.Fatalf("Failed to insert test data: %v", err)
		}

		// Replace with empty list
		err = replaceMany2manyRelations(ctx, pool, "test_m2m_rel", "model1", "model2", 4, []int64{})
		if err != nil {
			t.Errorf("replaceMany2manyRelations clear all failed: %v", err)
		}

		// Verify all relations removed
		var count int
		pool.QueryRow(ctx, `SELECT COUNT(*) FROM test_m2m_rel WHERE first_id = 4`).Scan(&count)
		if count != 0 {
			t.Errorf("Expected 0 relations after clear, got %d", count)
		}
	})
}

// TestMany2manyWithAlternateColumns tests junction tables with id1/id2 columns
func TestMany2manyWithAlternateColumns(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create junction table with alternate column names
	_, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS test_m2m_alt_rel (
			id1 INTEGER NOT NULL,
			id2 INTEGER NOT NULL,
			PRIMARY KEY (id1, id2)
		)
	`)
	if err != nil {
		t.Fatalf("Failed to create junction table: %v", err)
	}

	t.Run("operations with id1/id2 columns", func(t *testing.T) {
		// Add relation
		err := addMany2manyRelation(ctx, pool, "test_m2m_alt_rel", "model1", "model2", 1, 10)
		if err != nil {
			t.Errorf("addMany2manyRelation with id1/id2 failed: %v", err)
		}

		// Verify
		var count int
		pool.QueryRow(ctx, `SELECT COUNT(*) FROM test_m2m_alt_rel WHERE id1 = 1 AND id2 = 10`).Scan(&count)
		if count != 1 {
			t.Errorf("Expected 1 relation, got %d", count)
		}

		// Remove relation
		err = removeMany2manyRelation(ctx, pool, "test_m2m_alt_rel", 1, 10)
		if err != nil {
			t.Errorf("removeMany2manyRelation with id1/id2 failed: %v", err)
		}

		pool.QueryRow(ctx, `SELECT COUNT(*) FROM test_m2m_alt_rel WHERE id1 = 1 AND id2 = 10`).Scan(&count)
		if count != 0 {
			t.Errorf("Expected 0 relations after removal, got %d", count)
		}
	})
}

// TestLoadMany2manyField tests loading many2many relations
func TestLoadMany2manyField(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()

	// Create junction table (drop first to ensure clean state)
	_, err := pool.Exec(ctx, `DROP TABLE IF EXISTS "res_users_res_groups_groups_ids_rel"`)
	if err != nil {
		t.Fatalf("Failed to drop junction table: %v", err)
	}
	_, err = pool.Exec(ctx, `
		CREATE TABLE "res_users_res_groups_groups_ids_rel" (
			first_id INTEGER NOT NULL,
			second_id INTEGER NOT NULL,
			PRIMARY KEY (first_id, second_id)
		)
	`)
	if err != nil {
		t.Fatalf("Failed to create junction table: %v", err)
	}

	// Insert test relations
	_, err = pool.Exec(ctx, `INSERT INTO "res_users_res_groups_groups_ids_rel" (first_id, second_id) VALUES (1, 100), (1, 101), (1, 102)`)
	if err != nil {
		t.Fatalf("Failed to insert test data: %v", err)
	}

	// Create field definition (name, typ, description, required, readonly, store, relation, index, help, compute, depends)
	field := registry.NewField("groups_ids", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil)

	// Test loadMany2manyField
	relatedIDs, err := loadMany2manyField(ctx, pool, "res.users", "groups_ids", field, 1)
	if err != nil {
		t.Errorf("loadMany2manyField failed: %v", err)
	}

	if len(relatedIDs) != 3 {
		t.Errorf("Expected 3 related IDs, got %d", len(relatedIDs))
	}

	// Verify IDs
	expected := map[int64]bool{100: true, 101: true, 102: true}
	for _, id := range relatedIDs {
		if !expected[id] {
			t.Errorf("Unexpected ID %d in result", id)
		}
	}

	// Test with non-existent record
	relatedIDs, err = loadMany2manyField(ctx, pool, "res.users", "groups_ids", field, 9999)
	if err != nil {
		t.Errorf("loadMany2manyField for non-existent should not error: %v", err)
	}
	if len(relatedIDs) != 0 {
		t.Errorf("Expected 0 related IDs for non-existent record, got %d", len(relatedIDs))
	}

	_ = reg // Avoid unused warning
}

// TestHandleMany2manyFieldsIntegration tests the full HandleMany2manyFields workflow
func TestHandleMany2manyFieldsIntegration(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()

	// Create junction table
	_, err := pool.Exec(ctx, `
		DROP TABLE IF EXISTS "res_users_res_groups_groups_ids_rel";
		CREATE TABLE "res_users_res_groups_groups_ids_rel" (
			first_id INTEGER NOT NULL,
			second_id INTEGER NOT NULL,
			PRIMARY KEY (first_id, second_id)
		)
	`)
	if err != nil {
		t.Fatalf("Failed to create junction table: %v", err)
	}

	// Register test models with many2many field
	// NewField params: name, typ, description, required, readonly, store, relation, index, help, compute, depends
	reg.Clear()
	userFields := map[string]*registry.Field{
		"id":         registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":       registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"groups_ids": registry.NewField("groups_ids", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil),
	}
	if err := reg.Register(registry.NewModel("res.users", "res_users", "Users", "", userFields)); err != nil {
		t.Fatalf("Failed to register res.users: %v", err)
	}

	groupFields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
	}
	if err := reg.Register(registry.NewModel("res.groups", "res_groups", "Groups", "", groupFields)); err != nil {
		t.Fatalf("Failed to register res.groups: %v", err)
	}

	// Test with replace command [[6, 0, [1, 2, 3]]]
	t.Run("replace command", func(t *testing.T) {
		values := map[string]interface{}{
			"name":       "Test User",
			"groups_ids": []interface{}{[]interface{}{6, 0, []interface{}{1, 2, 3}}},
		}

		result, err := HandleMany2manyFields(ctx, pool, reg, "res.users", 1, values)
		if err != nil {
			t.Errorf("HandleMany2manyFields failed: %v", err)
		}

		// groups_ids should be removed from result
		if _, ok := result["groups_ids"]; ok {
			t.Error("groups_ids should be removed from result")
		}

		// name should remain
		if result["name"] != "Test User" {
			t.Errorf("Expected name 'Test User', got %v", result["name"])
		}

		// Verify relations in database
		var count int
		pool.QueryRow(ctx, `SELECT COUNT(*) FROM "res_users_res_groups_groups_ids_rel" WHERE first_id = 1`).Scan(&count)
		if count != 3 {
			t.Errorf("Expected 3 relations, got %d", count)
		}
	})

	// Test with add command [[4, id]]
	t.Run("add command", func(t *testing.T) {
		values := map[string]interface{}{
			"groups_ids": []interface{}{[]interface{}{4, 10}},
		}

		_, err := HandleMany2manyFields(ctx, pool, reg, "res.users", 2, values)
		if err != nil {
			t.Errorf("HandleMany2manyFields add failed: %v", err)
		}

		// Verify relation added
		var count int
		pool.QueryRow(ctx, `SELECT COUNT(*) FROM "res_users_res_groups_groups_ids_rel" WHERE first_id = 2 AND second_id = 10`).Scan(&count)
		if count != 1 {
			t.Errorf("Expected 1 relation, got %d", count)
		}
	})

	// Test with remove command [[5, id]]
	t.Run("remove command", func(t *testing.T) {
		// First add a relation
		_, err := pool.Exec(ctx, `INSERT INTO "res_users_res_groups_groups_ids_rel" (first_id, second_id) VALUES (3, 30) ON CONFLICT DO NOTHING`)
		if err != nil {
			t.Fatalf("Failed to insert test data: %v", err)
		}

		values := map[string]interface{}{
			"groups_ids": []interface{}{[]interface{}{5, 30}},
		}

		_, err = HandleMany2manyFields(ctx, pool, reg, "res.users", 3, values)
		if err != nil {
			t.Errorf("HandleMany2manyFields remove failed: %v", err)
		}

		// Verify relation removed
		var count int
		pool.QueryRow(ctx, `SELECT COUNT(*) FROM "res_users_res_groups_groups_ids_rel" WHERE first_id = 3 AND second_id = 30`).Scan(&count)
		if count != 0 {
			t.Errorf("Expected 0 relations, got %d", count)
		}
	})
}

// TestProcessMany2manyFieldErrors tests error handling in processMany2manyField
func TestProcessMany2manyFieldErrors(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()

	// Register models
	// NewField params: name, typ, description, required, readonly, store, relation, index, help, compute, depends
	reg.Clear()
	userFields := map[string]*registry.Field{
		"id":         registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"groups_ids": registry.NewField("groups_ids", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil),
	}
	reg.Register(registry.NewModel("res.users", "res_users", "Users", "", userFields))

	groupFields := map[string]*registry.Field{
		"id": registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
	}
	reg.Register(registry.NewModel("res.groups", "res_groups", "Groups", "", groupFields))

	field := userFields["groups_ids"]

	t.Run("invalid command format", func(t *testing.T) {
		// Invalid value format
		err := processMany2manyField(ctx, pool, reg, "res.users", "groups_ids", field, 1, "invalid")
		if err == nil {
			t.Error("Expected error for invalid command format")
		}
	})

	t.Run("unknown command type", func(t *testing.T) {
		// Unknown command type 99
		err := processMany2manyField(ctx, pool, reg, "res.users", "groups_ids", field, 1,
			[]interface{}{[]interface{}{99, 1}})
		if err == nil {
			t.Error("Expected error for unknown command type")
		}
	})

	t.Run("add command missing id", func(t *testing.T) {
		// Add command with no ID
		err := processMany2manyField(ctx, pool, reg, "res.users", "groups_ids", field, 1,
			[]interface{}{[]interface{}{4}})
		if err == nil {
			t.Error("Expected error for add command missing id")
		}
	})

	t.Run("remove command missing id", func(t *testing.T) {
		// Remove command with no ID
		err := processMany2manyField(ctx, pool, reg, "res.users", "groups_ids", field, 1,
			[]interface{}{[]interface{}{5}})
		if err == nil {
			t.Error("Expected error for remove command missing id")
		}
	})

	t.Run("replace command missing ids array", func(t *testing.T) {
		// Replace command with missing ids array
		err := processMany2manyField(ctx, pool, reg, "res.users", "groups_ids", field, 1,
			[]interface{}{[]interface{}{6, 0}})
		if err == nil {
			t.Error("Expected error for replace command missing ids array")
		}
	})

	t.Run("field with no relation", func(t *testing.T) {
		// Field with empty relation
		badField := registry.NewField("bad_field", "many2many", "Bad", false, false, false, "", "", "", "", nil)
		err := processMany2manyField(ctx, pool, reg, "res.users", "bad_field", badField, 1,
			[]interface{}{[]interface{}{6, 0, []interface{}{1}}})
		if err == nil {
			t.Error("Expected error for field with no relation")
		}
	})
}

// TestOne2manyIntegration tests one2many operations with real database
func TestOne2manyIntegration(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()

	// Create test tables
	// Note: Using "order_line_id" as the inverse field name (convention: order_line_ids -> order_line_id)
	_, err := pool.Exec(ctx, `
		DROP TABLE IF EXISTS test_order_line CASCADE;
		DROP TABLE IF EXISTS test_order CASCADE;
		CREATE TABLE test_order (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			created_at TIMESTAMP DEFAULT NOW(),
			updated_at TIMESTAMP DEFAULT NOW()
		);
		CREATE TABLE test_order_line (
			id SERIAL PRIMARY KEY,
			order_line_id INTEGER REFERENCES test_order(id) ON DELETE CASCADE,
			product_name VARCHAR(255),
			quantity INTEGER DEFAULT 1,
			created_at TIMESTAMP DEFAULT NOW(),
			updated_at TIMESTAMP DEFAULT NOW()
		);
	`)
	if err != nil {
		t.Fatalf("Failed to create test tables: %v", err)
	}

	// Register test models with one2many relationship
	// NewField params: name, typ, description, required, readonly, store, relation, index, help, compute, depends
	// Note: one2many convention is that "order_line_ids" maps to inverse "order_line_id"
	reg.Clear()
	orderFields := map[string]*registry.Field{
		"id":             registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":           registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"order_line_ids": registry.NewField("order_line_ids", "one2many", "Order Lines", false, false, false, "test.order.line", "", "", "", nil),
	}
	if err := reg.Register(registry.NewModel("test.order", "test_order", "Test Order", "", orderFields)); err != nil {
		t.Fatalf("Failed to register test.order: %v", err)
	}

	lineFields := map[string]*registry.Field{
		"id":             registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"order_line_id":  registry.NewField("order_line_id", "many2one", "Order", false, false, false, "test.order", "", "", "", nil),
		"product_name":   registry.NewField("product_name", "char", "Product", false, false, false, "", "", "", "", nil),
		"quantity":       registry.NewField("quantity", "integer", "Quantity", false, false, false, "", "", "", "", nil),
	}
	if err := reg.Register(registry.NewModel("test.order.line", "test_order_line", "Test Order Line", "", lineFields)); err != nil {
		t.Fatalf("Failed to register test.order.line: %v", err)
	}

	// Create a test order
	var orderID int64
	err = pool.QueryRow(ctx, `INSERT INTO test_order (name) VALUES ('Test Order') RETURNING id`).Scan(&orderID)
	if err != nil {
		t.Fatalf("Failed to create test order: %v", err)
	}

	// Test loadOne2manyField
	t.Run("loadOne2manyField empty", func(t *testing.T) {
		field := orderFields["order_line_ids"]
		records, err := loadOne2manyField(ctx, pool, reg, "test.order", "order_line_ids", field, orderID)
		if err != nil {
			t.Errorf("loadOne2manyField failed: %v", err)
		}

		if len(records) != 0 {
			t.Errorf("Expected 0 records, got %d", len(records))
		}
	})

	// Add order lines
	_, err = pool.Exec(ctx, `
		INSERT INTO test_order_line (order_line_id, product_name, quantity) VALUES
		($1, 'Product A', 5),
		($1, 'Product B', 10),
		($1, 'Product C', 15)
	`, orderID)
	if err != nil {
		t.Fatalf("Failed to create order lines: %v", err)
	}

	t.Run("loadOne2manyField with data", func(t *testing.T) {
		field := orderFields["order_line_ids"]
		records, err := loadOne2manyField(ctx, pool, reg, "test.order", "order_line_ids", field, orderID)
		if err != nil {
			t.Errorf("loadOne2manyField failed: %v", err)
		}

		if len(records) != 3 {
			t.Errorf("Expected 3 records, got %d", len(records))
		}

		// Verify record contents
		for _, rec := range records {
			if rec["product_name"] == nil {
				t.Error("Record missing product_name")
			}
			if rec["quantity"] == nil {
				t.Error("Record missing quantity")
			}
		}
	})

	t.Run("loadOne2manyField non-existent parent", func(t *testing.T) {
		field := orderFields["order_line_ids"]
		records, err := loadOne2manyField(ctx, pool, reg, "test.order", "order_line_ids", field, 99999)
		if err != nil {
			t.Errorf("loadOne2manyField for non-existent should not error: %v", err)
		}

		if len(records) != 0 {
			t.Errorf("Expected 0 records for non-existent parent, got %d", len(records))
		}
	})
}

// TestLoadOne2manyFieldErrors tests error handling
func TestLoadOne2manyFieldErrors(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()

	// Register partial models to test error cases
	// NewField params: name, typ, description, required, readonly, store, relation, index, help, compute, depends
	reg.Clear()
	orderFields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"bad_ids":  registry.NewField("bad_ids", "one2many", "Bad", false, false, false, "", "", "", "", nil),     // No relation
		"fake_ids": registry.NewField("fake_ids", "one2many", "Fake", false, false, false, "fake.model", "", "", "", nil), // Non-existent model
	}
	reg.Register(registry.NewModel("test.order", "test_order", "Test Order", "", orderFields))

	t.Run("field with no relation", func(t *testing.T) {
		field := orderFields["bad_ids"]
		_, err := loadOne2manyField(ctx, pool, reg, "test.order", "bad_ids", field, 1)
		if err == nil {
			t.Error("Expected error for field with no relation")
		}
	})

	t.Run("relation model not found", func(t *testing.T) {
		field := orderFields["fake_ids"]
		_, err := loadOne2manyField(ctx, pool, reg, "test.order", "fake_ids", field, 1)
		if err == nil {
			t.Error("Expected error for non-existent relation model")
		}
	})
}

// TestProcessMany2manyFieldIDTypes tests handling of different ID types
func TestProcessMany2manyFieldIDTypes(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()

	// Create junction table
	_, err := pool.Exec(ctx, `
		DROP TABLE IF EXISTS "type_test_res_groups_groups_ids_rel";
		CREATE TABLE "type_test_res_groups_groups_ids_rel" (
			first_id INTEGER NOT NULL,
			second_id INTEGER NOT NULL,
			PRIMARY KEY (first_id, second_id)
		)
	`)
	if err != nil {
		t.Fatalf("Failed to create junction table: %v", err)
	}

	// Register models
	// NewField params: name, typ, description, required, readonly, store, relation, index, help, compute, depends
	reg.Clear()
	userFields := map[string]*registry.Field{
		"id":         registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"groups_ids": registry.NewField("groups_ids", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil),
	}
	reg.Register(registry.NewModel("type_test", "type_test", "Type Test", "", userFields))

	groupFields := map[string]*registry.Field{
		"id": registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
	}
	reg.Register(registry.NewModel("res.groups", "res_groups", "Groups", "", groupFields))

	field := userFields["groups_ids"]

	// Test with float64 IDs (common when parsing JSON)
	t.Run("float64 IDs", func(t *testing.T) {
		err := processMany2manyField(ctx, pool, reg, "type_test", "groups_ids", field, 100,
			[]interface{}{[]interface{}{6, 0, []interface{}{float64(1), float64(2), float64(3)}}})
		if err != nil {
			t.Errorf("processMany2manyField with float64 IDs failed: %v", err)
		}
	})

	// Test with int64 IDs
	t.Run("int64 IDs", func(t *testing.T) {
		err := processMany2manyField(ctx, pool, reg, "type_test", "groups_ids", field, 101,
			[]interface{}{[]interface{}{6, 0, []interface{}{int64(10), int64(20)}}})
		if err != nil {
			t.Errorf("processMany2manyField with int64 IDs failed: %v", err)
		}
	})

	// Test with mixed ID types
	t.Run("mixed ID types", func(t *testing.T) {
		err := processMany2manyField(ctx, pool, reg, "type_test", "groups_ids", field, 102,
			[]interface{}{[]interface{}{6, 0, []interface{}{int(1), int64(2), float64(3)}}})
		if err != nil {
			t.Errorf("processMany2manyField with mixed ID types failed: %v", err)
		}
	})
}
