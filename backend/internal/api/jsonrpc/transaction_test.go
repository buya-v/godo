package jsonrpc

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/constraint"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// Each JSON-RPC call is one transaction, as in the reference: a call that
// fails part-way must leave nothing behind.
func TestIntegration_CallThatFailsPartWayLeavesNothing(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	reg := registry.NewRegistry()
	for _, model := range []*registry.Model{
		registry.NewModel("res.groups", "res_groups", "Groups", "", map[string]*registry.Field{
			"name": registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		}),
		registry.NewModel("res.users", "res_users", "Users", "", map[string]*registry.Field{
			"name":      registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
			"login":     registry.NewField("login", "char", "Login", true, false, true, "", "", "", "", nil),
			"active":    registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
			"groups_id": registry.NewField("groups_id", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil).SetRelationTable("res_groups_users_rel", "uid", "gid"),
		}),
	} {
		if err := reg.Register(model); err != nil {
			t.Fatalf("register %s: %v", model.Name(), err)
		}
	}
	const missingGroup = int64(2147483000)
	stamp := time.Now().UnixNano()

	t.Run("a create whose many2many link fails keeps no row", func(t *testing.T) {
		login := fmt.Sprintf("tx_create_%d", stamp)
		_, err := executeInTransaction(ctx, pool, reg, nil, modelCall{Model: "res.users", Method: "create", Args: []interface{}{
			map[string]interface{}{"name": "Tx User", "login": login, "active": true,
				"groups_id": []interface{}{[]interface{}{4, missingGroup}}},
		}})
		if err == nil {
			t.Fatal("linking a missing group succeeded")
		}
		var rows int
		if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE login = $1", login).Scan(&rows); err != nil {
			t.Fatalf("count users: %v", err)
		}
		if rows != 0 {
			_, _ = pool.Exec(ctx, "DELETE FROM res_users WHERE login = $1", login)
			t.Fatalf("the failed create left %d user row(s) behind", rows)
		}
	})

	t.Run("a write that fails after updating the rows rolls the update back", func(t *testing.T) {
		var ids []interface{}
		for i := 0; i < 2; i++ {
			var id int64
			if err := pool.QueryRow(ctx, "INSERT INTO res_users (name, login, active) VALUES ('Before', $1, TRUE) RETURNING id",
				fmt.Sprintf("tx_write_%d_%d", stamp, i)).Scan(&id); err != nil {
				t.Fatalf("seed user: %v", err)
			}
			ids = append(ids, id)
			t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM res_users WHERE id = $1", id) })
		}
		// The scalar UPDATE covers both rows before the link to a missing
		// group fails on the first of them.
		_, err := executeInTransaction(ctx, pool, reg, nil, modelCall{Model: "res.users", Method: "write", Args: []interface{}{
			ids, map[string]interface{}{"name": "After", "groups_id": []interface{}{[]interface{}{4, missingGroup}}},
		}})
		if err == nil {
			t.Fatal("linking a missing group succeeded")
		}
		var renamed int
		if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE id = ANY($1) AND name = 'After'", []int64{ids[0].(int64), ids[1].(int64)}).Scan(&renamed); err != nil {
			t.Fatalf("count renamed: %v", err)
		}
		if renamed != 0 {
			t.Fatalf("the failed write renamed %d of 2 users", renamed)
		}
	})

	t.Run("a successful call commits", func(t *testing.T) {
		login := fmt.Sprintf("tx_ok_%d", stamp)
		result, err := executeInTransaction(ctx, pool, reg, nil, modelCall{Model: "res.users", Method: "create", Args: []interface{}{
			map[string]interface{}{"name": "Tx Ok", "login": login, "active": true},
		}})
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM res_users WHERE login = $1", login) })
		var id int64
		if err := pool.QueryRow(ctx, "SELECT id FROM res_users WHERE login = $1", login).Scan(&id); err != nil || id != result.(int64) {
			t.Fatalf("the committed row is not visible outside the call: id %d, result %v, err %v", id, result, err)
		}
	})
}

// A JSON-RPC call enforces the constraints registered on the server's
// validator. Each call used to build a fresh validator with none of them.
func TestIntegration_CallEnforcesRegisteredConstraints(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	reg := registry.NewRegistry()
	if err := reg.Register(registry.NewModel("res.users", "res_users", "Users", "", map[string]*registry.Field{
		"name":   registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"login":  registry.NewField("login", "char", "Login", true, false, true, "", "", "", "", nil),
		"active": registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
	})); err != nil {
		t.Fatalf("register res.users: %v", err)
	}
	validator := constraint.NewValidator(pool)
	validator.AddConstraint("res.users", &constraint.Constraint{
		Name: "no_forbidden_name", Type: constraint.TypePython, Model: "res.users", Fields: []string{"name"},
		CheckFunc: func(ctx context.Context, dbPool *db.Pool, values map[string]interface{}) error {
			if values["name"] == "Forbidden" {
				return fmt.Errorf("the name Forbidden is not allowed")
			}
			return nil
		},
	})

	login := fmt.Sprintf("tx_constraint_%d", time.Now().UnixNano())
	_, err := executeInTransaction(ctx, pool, reg, validator, modelCall{Model: "res.users", Method: "create", Args: []interface{}{
		map[string]interface{}{"name": "Forbidden", "login": login, "active": true},
	}})
	if err == nil {
		_, _ = pool.Exec(ctx, "DELETE FROM res_users WHERE login = $1", login)
		t.Fatal("a create violating a registered constraint succeeded")
	}
	var rows int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE login = $1", login).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("the refused create left %d row(s) (err %v)", rows, err)
	}
}
