package operations

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// A many2many field that declares its junction must be written and read
// through exactly that table. res.users.groups_id is stored in
// res_groups_users_rel(uid, gid), which the inferred name
// res_users_res_groups_groups_id_rel never matched: a JSON-RPC create or write
// of groups_id reported success and linked nothing.
func TestIntegration_DeclaredMany2manyJunction(t *testing.T) {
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
			"password":  registry.NewField("password", "char", "Password", false, false, true, "", "", "", "", nil),
			"active":    registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
			"groups_id": registry.NewField("groups_id", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil).SetRelationTable("res_groups_users_rel", "uid", "gid"),
		}),
	} {
		if err := reg.Register(model); err != nil {
			t.Fatalf("register %s: %v", model.Name(), err)
		}
	}

	stamp := time.Now().UnixNano()
	var groupA, groupB int64
	for i, target := range []*int64{&groupA, &groupB} {
		if err := pool.QueryRow(ctx, "INSERT INTO res_groups (name) VALUES ($1) RETURNING id", fmt.Sprintf("junction-%d-%d", stamp, i)).Scan(target); err != nil {
			t.Fatalf("seed group: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM res_groups WHERE id IN ($1, $2)", groupA, groupB)
	})

	userID, err := Create(ctx, pool, reg, nil, nil, "res.users", "res_users", map[string]interface{}{
		"name": "Junction User", "login": fmt.Sprintf("junction_%d", stamp), "active": true,
		"groups_id": []interface{}{[]interface{}{6, 0, []interface{}{groupA, groupB}}},
	})
	if err != nil {
		t.Fatalf("create with groups_id: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM res_groups_users_rel WHERE uid = $1", userID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM res_users WHERE id = $1", userID)
	})

	linked := func() []int64 {
		t.Helper()
		rows, err := pool.Query(ctx, "SELECT gid FROM res_groups_users_rel WHERE uid = $1 AND gid IN ($2, $3) ORDER BY gid", userID, groupA, groupB)
		if err != nil {
			t.Fatalf("query links: %v", err)
		}
		defer rows.Close()
		ids := []int64{}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				t.Fatalf("scan link: %v", err)
			}
			ids = append(ids, id)
		}
		return ids
	}
	readBack := func() []int64 {
		t.Helper()
		records, err := Read(ctx, pool, reg, "res.users", "res_users", []int64{userID}, []string{"groups_id"})
		if err != nil || len(records) != 1 {
			t.Fatalf("read groups_id: %v (%d records)", err, len(records))
		}
		ids, _ := records[0]["groups_id"].([]int64)
		out := append([]int64{}, ids...)
		sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
		return out
	}
	write := func(command []interface{}) error {
		return Write(ctx, pool, reg, nil, nil, "res.users", "res_users", []int64{userID}, map[string]interface{}{"groups_id": []interface{}{command}})
	}
	both := []int64{groupA, groupB}

	if got := linked(); !reflect.DeepEqual(got, both) {
		t.Fatalf("create stored links %v, want %v", got, both)
	}
	if got := readBack(); !reflect.DeepEqual(got, both) {
		t.Fatalf("read groups_id = %v, want %v", got, both)
	}

	if err := write([]interface{}{3, groupA}); err != nil {
		t.Fatalf("unlink command: %v", err)
	}
	if got := linked(); !reflect.DeepEqual(got, []int64{groupB}) {
		t.Fatalf("after (3, A) links are %v, want [%d]", got, groupB)
	}
	if err := write([]interface{}{4, groupA}); err != nil {
		t.Fatalf("link command: %v", err)
	}
	if got := linked(); !reflect.DeepEqual(got, both) {
		t.Fatalf("after (4, A) links are %v, want %v", got, both)
	}
	// Linking an already linked group is a no-op, and unlinking a group that
	// is not linked is not an error.
	if err := write([]interface{}{4, groupA}); err != nil {
		t.Fatalf("repeated link command: %v", err)
	}
	if got := linked(); !reflect.DeepEqual(got, both) {
		t.Fatalf("after a repeated (4, A) links are %v, want %v", got, both)
	}
	if err := write([]interface{}{3, int64(2147483000)}); err != nil {
		t.Fatalf("unlinking a group that is not linked: %v", err)
	}
	if err := write([]interface{}{5}); err != nil {
		t.Fatalf("clear command: %v", err)
	}
	if got := linked(); len(got) != 0 {
		t.Fatalf("after (5,) links are %v, want none", got)
	}
	// An empty many2many reads as [] in the reference, not as a missing key.
	records, err := Read(ctx, pool, reg, "res.users", "res_users", []int64{userID}, []string{"groups_id"})
	if err != nil || len(records) != 1 {
		t.Fatalf("read after clear: %v (%d records)", err, len(records))
	}
	if value, present := records[0]["groups_id"]; !present {
		t.Fatal("an empty groups_id is missing from the read")
	} else if ids, ok := value.([]int64); !ok || len(ids) != 0 {
		t.Fatalf("an empty groups_id reads as %#v, want []", value)
	}

	// A link to a group that does not exist fails the write instead of being
	// logged and dropped.
	err = write([]interface{}{4, int64(2147483000)})
	if err == nil || !strings.Contains(err.Error(), "res_groups_users_rel") {
		t.Fatalf("linking a missing group: got %v, want an error naming res_groups_users_rel", err)
	}
}
