package operations

import (
	"context"
	"testing"

	"godo/internal/orm/env"
	"godo/internal/orm/registry"
	"godo/internal/testutil"
)

// Helper to create simple fields
func newCharField(name string, required bool) *registry.Field {
	return registry.NewField(name, "char", name, required, false, true, "", "", "", "", nil)
}

func newOne2manyField(name, relation, field string) *registry.Field {
	return registry.NewField(name, "one2many", name, false, false, false, relation, "", "", "", nil)
}

func newMany2oneField(name, relation string) *registry.Field {
	// Assuming M2O fields are stored
	return registry.NewField(name, "many2one", name, false, false, true, relation, "", "", "", nil)
}

func newMany2manyField(name, relation, relTable, col1, col2 string) *registry.Field {
	return registry.NewField(name, "many2many", name, false, false, false, relation, "", "", "", nil)
}

func TestCreateWithOne2many(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Define Parent Model
	parentFields := map[string]*registry.Field{
		"name":       newCharField("name", true),
		"parent_ids": newOne2manyField("parent_ids", "test.child", "parent_id"),
	}
	parentModel := registry.NewModel("test.parent", "test_parent", "Test Parent", "manual", parentFields)
	reg.Register(parentModel)

	// Define Child Model
	childFields := map[string]*registry.Field{
		"name":      newCharField("name", true),
		"parent_id": newMany2oneField("parent_id", "test.parent"),
	}
	childModel := registry.NewModel("test.child", "test_child", "Test Child", "manual", childFields)
	reg.Register(childModel)

	// Create tables with cleanup
	_, err := pool.Exec(ctx, `
		DROP TABLE IF EXISTS test_child;
		DROP TABLE IF EXISTS test_parent;
		CREATE TABLE test_parent (id SERIAL PRIMARY KEY, name VARCHAR, created_at TIMESTAMP, updated_at TIMESTAMP);
		CREATE TABLE test_child (id SERIAL PRIMARY KEY, name VARCHAR, parent_id INTEGER, created_at TIMESTAMP, updated_at TIMESTAMP);
	`)
	if err != nil {
		t.Fatalf("Failed to create tables: %v", err)
	}

	// Create Parent with Children inline using Command format: [0, 0, values]
	values := map[string]interface{}{
		"name": "Parent 1",
		"parent_ids": []interface{}{
			[]interface{}{0, 0, map[string]interface{}{"name": "Child 1"}},
			[]interface{}{0, 0, map[string]interface{}{"name": "Child 2"}},
		},
	}

	id, err := Create(ctx, pool, reg, nil, nil, "test.parent", "test_parent", values)
	if err != nil {
		t.Fatalf("Failed to create parent with children: %v", err)
	}

	if id <= 0 {
		t.Errorf("Expected positive ID, got %d", id)
	}

	// Verify children were created
	rows, err := pool.Query(ctx, "SELECT name, parent_id FROM test_child WHERE parent_id = $1 ORDER BY name", id)
	if err != nil {
		t.Fatalf("Failed to query children: %v", err)
	}
	defer rows.Close()

	var count int
	for rows.Next() {
		var name string
		var parentID int64
		if err := rows.Scan(&name, &parentID); err != nil {
			t.Fatal(err)
		}
		if parentID != id {
			t.Errorf("Expected parent_id %d, got %d", id, parentID)
		}
		count++
	}

	if count != 2 {
		t.Errorf("Expected 2 children, got %d", count)
	}
}

func TestCreateWithMany2many(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Tag model
	tagFields := map[string]*registry.Field{
		"name": newCharField("name", true),
	}
	tagModel := registry.NewModel("test.tag", "test_tag", "Test Tag", "manual", tagFields)
	reg.Register(tagModel)

	// Post model
	postFields := map[string]*registry.Field{
		"name":    newCharField("name", true),
		"tag_ids": newMany2manyField("tag_ids", "test.tag", "test_post_test_tag_rel", "post_id", "tag_id"),
	}
	postModel := registry.NewModel("test.post", "test_post", "Test Post", "manual", postFields)
	reg.Register(postModel)

	// Create tables with cleanup
	_, err := pool.Exec(ctx, `
		DROP TABLE IF EXISTS test_post_test_tag_tag_ids_rel;
		DROP TABLE IF EXISTS test_post;
		DROP TABLE IF EXISTS test_tag;
		CREATE TABLE test_tag (id SERIAL PRIMARY KEY, name VARCHAR, created_at TIMESTAMP, updated_at TIMESTAMP);
		CREATE TABLE test_post (id SERIAL PRIMARY KEY, name VARCHAR, created_at TIMESTAMP, updated_at TIMESTAMP);
		-- Table name must match convention: model1_model2_field_rel
		CREATE TABLE test_post_test_tag_tag_ids_rel (first_id INTEGER, second_id INTEGER, CONSTRAINT pk_rel PRIMARY KEY (first_id, second_id));
	`)
	if err != nil {
		t.Fatalf("Failed to create tables: %v", err)
	}

	// Create Tags first
	tag1ID, _ := Create(ctx, pool, reg, nil, nil, "test.tag", "test_tag", map[string]interface{}{"name": "Tag 1"})
	tag2ID, _ := Create(ctx, pool, reg, nil, nil, "test.tag", "test_tag", map[string]interface{}{"name": "Tag 2"})

	// Create Post with existing Tags using Command format: [6, 0, IDs]
	values := map[string]interface{}{
		"name": "Post 1",
		"tag_ids": []interface{}{
			[]interface{}{6, 0, []interface{}{tag1ID, tag2ID}},
		},
	}

	id, err := Create(ctx, pool, reg, nil, nil, "test.post", "test_post", values)
	if err != nil {
		t.Fatalf("Failed to create post with tags: %v", err)
	}

	// Verify relation
	rows, err := pool.Query(ctx, "SELECT second_id FROM test_post_test_tag_tag_ids_rel WHERE first_id = $1", id)
	if err != nil {
		t.Fatalf("Failed to query m2m rel: %v", err)
	}
	defer rows.Close()

	var count int
	for rows.Next() {
		count++
	}
	if count != 2 {
		t.Errorf("Expected 2 tags linked, got %d", count)
	}
}

func TestCreateWithCompanyAssignment(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	// Model with company_id
	docFields := map[string]*registry.Field{
		"name":       newCharField("name", true),
		"company_id": newMany2oneField("company_id", "res.company"),
	}
	docModel := registry.NewModel("test.doc", "test_doc", "Test Doc", "manual", docFields)
	reg.Register(docModel)

	_, err := pool.Exec(ctx, `
		DROP TABLE IF EXISTS test_doc;
		CREATE TABLE test_doc (id SERIAL PRIMARY KEY, name VARCHAR, company_id INTEGER, created_at TIMESTAMP, updated_at TIMESTAMP)
	`)
	if err != nil {
		t.Fatalf("Failed to create table: %v", err)
	}

	// Mock Env with Company ID using env.New signature: New(ctx, db, uid)
	// Company is set via WithCompany(id)
	envObj := env.New(ctx, pool, 100)
	envObj = envObj.WithCompany(1)
	ctxWithEnv := env.WithEnv(ctx, envObj)

	values := map[string]interface{}{
		"name": "My Doc",
	}

	id, err := Create(ctxWithEnv, pool, reg, nil, nil, "test.doc", "test_doc", values)
	if err != nil {
		t.Fatalf("Failed to create doc: %v", err)
	}

	// Verify company_id was set
	var companyID int
	err = pool.QueryRow(ctx, "SELECT company_id FROM test_doc WHERE id = $1", id).Scan(&companyID)
	if err != nil {
		t.Fatalf("Failed to query doc: %v", err)
	}

	if companyID != 1 {
		t.Errorf("Expected company_id 1, got %d", companyID)
	}
}
