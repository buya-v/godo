package operations

import (
	"context"
	"testing"

	"github.com/odoo-core/platform/internal/orm/computed"
	"github.com/odoo-core/platform/internal/orm/constraint"
	"github.com/odoo-core/platform/internal/orm/registry"
	"github.com/odoo-core/platform/internal/testutil"
)

func TestWrite(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	// Register test model manually to avoid import cycle
	reg.Register(&registry.Model{
		Name:  "res.users",
		Table: "res_users",
		Fields: map[string]*registry.Field{
			"id":     {Name: "id", Type: "integer"},
			"name":   {Name: "name", Type: "char"},
			"email":  {Name: "email", Type: "char"},
			"login":  {Name: "login", Type: "char"},
			"active": {Name: "active", Type: "boolean"},
		},
	})
	recomputeMgr := computed.NewRecomputeManager(pool)
	validator := constraint.NewValidator(pool)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Update user
	values := map[string]interface{}{
		"name":  "Updated Name",
		"email": "updated@example.com",
	}

	err := Write(ctx, pool, reg, recomputeMgr, validator, "res.users", "res_users", []int64{id}, values)
	if err != nil {
		t.Fatalf("Failed to write: %v", err)
	}

	// Verify update
	var name string
	var email string
	err = pool.QueryRow(ctx, "SELECT name, email FROM res_users WHERE id = $1", id).Scan(&name, &email)
	if err != nil {
		t.Fatalf("Failed to read updated user: %v", err)
	}

	if name != "Updated Name" {
		t.Errorf("Expected name 'Updated Name', got '%s'", name)
	}

	if email != "updated@example.com" {
		t.Errorf("Expected email 'updated@example.com', got '%s'", email)
	}
}

func TestWriteOne(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	// Register test model manually to avoid import cycle
	reg.Register(&registry.Model{
		Name:  "res.users",
		Table: "res_users",
		Fields: map[string]*registry.Field{
			"id":     {Name: "id", Type: "integer"},
			"name":   {Name: "name", Type: "char"},
			"email":  {Name: "email", Type: "char"},
			"login":  {Name: "login", Type: "char"},
			"active": {Name: "active", Type: "boolean"},
		},
	})
	recomputeMgr := computed.NewRecomputeManager(pool)
	validator := constraint.NewValidator(pool)

	// Create test user
	id := testutil.GetTestUserID(ctx, pool, t)

	// Update user
	values := map[string]interface{}{
		"name": "Single Update",
	}

	err := WriteOne(ctx, pool, reg, recomputeMgr, validator, "res.users", "res_users", id, values)
	if err != nil {
		t.Fatalf("Failed to write one: %v", err)
	}

	// Verify update
	var name string
	err = pool.QueryRow(ctx, "SELECT name FROM res_users WHERE id = $1", id).Scan(&name)
	if err != nil {
		t.Fatalf("Failed to read updated user: %v", err)
	}

	if name != "Single Update" {
		t.Errorf("Expected name 'Single Update', got '%s'", name)
	}
}

func TestWriteMultiple(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	// Register test model manually to avoid import cycle
	reg.Register(&registry.Model{
		Name:  "res.users",
		Table: "res_users",
		Fields: map[string]*registry.Field{
			"id":     {Name: "id", Type: "integer"},
			"name":   {Name: "name", Type: "char"},
			"email":  {Name: "email", Type: "char"},
			"login":  {Name: "login", Type: "char"},
			"active": {Name: "active", Type: "boolean"},
		},
	})
	recomputeMgr := computed.NewRecomputeManager(pool)
	validator := constraint.NewValidator(pool)

	// Create test users
	id1 := testutil.GetTestUserID(ctx, pool, t)
	id2 := testutil.GetTestUserID(ctx, pool, t)

	// Update multiple users
	values := map[string]interface{}{
		"active": false,
	}

	err := Write(ctx, pool, reg, recomputeMgr, validator, "res.users", "res_users", []int64{id1, id2}, values)
	if err != nil {
		t.Fatalf("Failed to write multiple: %v", err)
	}

	// Verify both were updated
	var active1, active2 bool
	err = pool.QueryRow(ctx, "SELECT active FROM res_users WHERE id = $1", id1).Scan(&active1)
	if err != nil {
		t.Fatalf("Failed to read user 1: %v", err)
	}

	err = pool.QueryRow(ctx, "SELECT active FROM res_users WHERE id = $1", id2).Scan(&active2)
	if err != nil {
		t.Fatalf("Failed to read user 2: %v", err)
	}

	if active1 != false {
		t.Error("User 1 should be inactive")
	}

	if active2 != false {
		t.Error("User 2 should be inactive")
	}
}

func TestWriteWithConstraints(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)
	reg := registry.GetRegistry()
	// Register test model manually to avoid import cycle
	reg.Register(&registry.Model{
		Name:  "res.users",
		Table: "res_users",
		Fields: map[string]*registry.Field{
			"id":     {Name: "id", Type: "integer"},
			"name":   {Name: "name", Type: "char"},
			"email":  {Name: "email", Type: "char"},
			"login":  {Name: "login", Type: "char"},
			"active": {Name: "active", Type: "boolean"},
		},
	})
	recomputeMgr := computed.NewRecomputeManager(pool)
	validator := constraint.NewValidator(pool)

	// Create two test users with different logins
	id1 := testutil.GetTestUserID(ctx, pool, t)
	id2 := testutil.GetTestUserID(ctx, pool, t)

	// Get login of user 2
	var login2 string
	err := pool.QueryRow(ctx, "SELECT login FROM res_users WHERE id = $1", id2).Scan(&login2)
	if err != nil {
		t.Fatalf("Failed to get login: %v", err)
	}

	// Add unique constraint
	validator.AddConstraint("res.users", &constraint.Constraint{
		Name:   "unique_login",
		Type:   constraint.TypeUnique,
		Fields: []string{"login"},
	})

	// Try to update user 1 with user 2's login (should fail)
	values := map[string]interface{}{
		"login": login2,
	}

	err = Write(ctx, pool, reg, recomputeMgr, validator, "res.users", "res_users", []int64{id1}, values)
	if err == nil {
		t.Error("Expected error for duplicate login, got nil")
	}
}

