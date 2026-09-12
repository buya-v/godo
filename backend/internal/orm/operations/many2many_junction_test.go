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

// ir.ui.menu.groups_id is declared array-stored (SetArrayStored), not a
// junction: godo keeps it in ir_ui_menu.groups_id INTEGER[]. Before this, a
// create/write of any Odoo command failed with "stored as an array column"
// because there was no array store; the read path already read the column.
// This test drives every command the task names against that column and reads
// it back through the same Read used by JSON-RPC.
func TestIntegration_ArrayStoredMany2manyMenuGroups(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	reg := registry.NewRegistry()
	for _, model := range []*registry.Model{
		registry.NewModel("res.groups", "res_groups", "Groups", "", map[string]*registry.Field{
			"name": registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		}),
		registry.NewModel("ir.ui.menu", "ir_ui_menu", "UI Menu", "", map[string]*registry.Field{
			"name":      registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
			"parent_id": registry.NewField("parent_id", "many2one", "Parent", false, false, true, "ir.ui.menu", "", "", "", nil),
			"action":    registry.NewField("action", "char", "Action", false, false, true, "", "", "", "", nil),
			"sequence":  registry.NewField("sequence", "integer", "Sequence", false, false, true, "", "", "", "", nil),
			"active":    registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
			"groups_id": registry.NewField("groups_id", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil).SetArrayStored(),
		}),
	} {
		if err := reg.Register(model); err != nil {
			t.Fatalf("register %s: %v", model.Name(), err)
		}
	}

	stamp := time.Now().UnixNano()
	var groupA, groupB int64
	for i, target := range []*int64{&groupA, &groupB} {
		if err := pool.QueryRow(ctx, "INSERT INTO res_groups (name) VALUES ($1) RETURNING id", fmt.Sprintf("array-%d-%d", stamp, i)).Scan(target); err != nil {
			t.Fatalf("seed group: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM res_groups WHERE id IN ($1, $2)", groupA, groupB)
	})

	readBack := func(menuID int64) []int64 {
		t.Helper()
		records, err := Read(ctx, pool, reg, "ir.ui.menu", "ir_ui_menu", []int64{menuID}, []string{"groups_id"})
		if err != nil || len(records) != 1 {
			t.Fatalf("read groups_id: %v (%d records)", err, len(records))
		}
		ids, ok := records[0]["groups_id"].([]int64)
		if !ok {
			t.Fatalf("groups_id = %#v, want []int64", records[0]["groups_id"])
		}
		out := append([]int64{}, ids...)
		sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
		return out
	}
	column := func(menuID int64) []int64 {
		t.Helper()
		var ids []int64
		if err := pool.QueryRow(ctx, "SELECT groups_id FROM ir_ui_menu WHERE id = $1", menuID).Scan(&ids); err != nil {
			t.Fatalf("read array column: %v", err)
		}
		return ids
	}
	write := func(menuID int64, command []interface{}) error {
		return Write(ctx, pool, reg, nil, nil, "ir.ui.menu", "ir_ui_menu", []int64{menuID}, map[string]interface{}{"groups_id": []interface{}{command}})
	}

	// create with (6, 0, ids) writes the array column, and a read returns it.
	menuID, err := Create(ctx, pool, reg, nil, nil, "ir.ui.menu", "ir_ui_menu", map[string]interface{}{
		"name":      fmt.Sprintf("ZQ7 array menu %d", stamp),
		"groups_id": []interface{}{[]interface{}{6, 0, []interface{}{groupA, groupB}}},
	})
	if err != nil {
		t.Fatalf("create with groups_id: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM ir_ui_menu WHERE id = $1", menuID)
	})
	if got := readBack(menuID); !reflect.DeepEqual(got, []int64{groupA, groupB}) {
		t.Fatalf("create (6,0,ids) read back %v, want [%d %d]", got, groupA, groupB)
	}
	if got := column(menuID); !reflect.DeepEqual(got, []int64{groupA, groupB}) {
		t.Fatalf("create (6,0,ids) column = %v, want [%d %d]", got, groupA, groupB)
	}

	// (3, id) removes one id from the array.
	if err := write(menuID, []interface{}{3, groupA}); err != nil {
		t.Fatalf("unlink command: %v", err)
	}
	if got := readBack(menuID); !reflect.DeepEqual(got, []int64{groupB}) {
		t.Fatalf("after (3, id) read back %v, want [%d]", got, groupB)
	}

	// (4, id) adds it back, and is a no-op when already present.
	if err := write(menuID, []interface{}{4, groupA}); err != nil {
		t.Fatalf("link command: %v", err)
	}
	if got := readBack(menuID); !reflect.DeepEqual(got, []int64{groupA, groupB}) {
		t.Fatalf("after (4, id) read back %v, want [%d %d]", got, groupA, groupB)
	}
	if err := write(menuID, []interface{}{4, groupA}); err != nil {
		t.Fatalf("repeated link command: %v", err)
	}
	if got := readBack(menuID); !reflect.DeepEqual(got, []int64{groupA, groupB}) {
		t.Fatalf("after a repeated (4, id) read back %v, want [%d %d]", got, groupA, groupB)
	}

	// (5,) clears the array entirely, and the empty value reads as [].
	if err := write(menuID, []interface{}{5}); err != nil {
		t.Fatalf("clear command: %v", err)
	}
	if got := readBack(menuID); len(got) != 0 {
		t.Fatalf("after (5,) read back %v, want none", got)
	}
	if got := column(menuID); len(got) != 0 {
		t.Fatalf("after (5,) column = %v, want none", got)
	}

	// A link to a group that does not exist fails instead of storing a
	// dangling id.
	if err := write(menuID, []interface{}{4, int64(2147483000)}); err == nil || !strings.Contains(err.Error(), "res_groups") {
		t.Fatalf("linking a missing group: got %v, want an error naming res_groups", err)
	}

	// A menu created with no groups_id reads as [] rather than null.
	emptyMenu, err := Create(ctx, pool, reg, nil, nil, "ir.ui.menu", "ir_ui_menu", map[string]interface{}{
		"name": fmt.Sprintf("ZQ7 empty array menu %d", stamp),
	})
	if err != nil {
		t.Fatalf("create without groups_id: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM ir_ui_menu WHERE id = $1", emptyMenu)
	})
	records, err := Read(ctx, pool, reg, "ir.ui.menu", "ir_ui_menu", []int64{emptyMenu}, []string{"groups_id"})
	if err != nil || len(records) != 1 {
		t.Fatalf("read empty groups_id: %v (%d records)", err, len(records))
	}
	if value, present := records[0]["groups_id"]; !present {
		t.Fatal("an empty groups_id is missing from the read")
	} else if ids, ok := value.([]int64); !ok || len(ids) != 0 {
		t.Fatalf("an empty groups_id reads as %#v, want []", value)
	}
}

// Unlinking a res.groups record must remove its id from every array-stored
// many2many that points at res.groups. The reference's ir_ui_menu_group_rel
// junction row cascades on delete, so a live read there drops the group; godo
// keeps ir.ui.menu.groups_id in an INTEGER[] with no foreign key, so the
// delete path has to scrub it explicitly or a menu keeps serving a dangling id.
func TestIntegration_UnlinkScrubsArrayStoredMany2many(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	reg := registry.NewRegistry()
	for _, model := range []*registry.Model{
		registry.NewModel("res.groups", "res_groups", "Groups", "", map[string]*registry.Field{
			"name": registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		}),
		registry.NewModel("ir.ui.menu", "ir_ui_menu", "UI Menu", "", map[string]*registry.Field{
			"name":      registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
			"parent_id": registry.NewField("parent_id", "many2one", "Parent", false, false, true, "ir.ui.menu", "", "", "", nil),
			"action":    registry.NewField("action", "char", "Action", false, false, true, "", "", "", "", nil),
			"sequence":  registry.NewField("sequence", "integer", "Sequence", false, false, true, "", "", "", "", nil),
			"active":    registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
			"groups_id": registry.NewField("groups_id", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil).SetArrayStored(),
		}),
	} {
		if err := reg.Register(model); err != nil {
			t.Fatalf("register %s: %v", model.Name(), err)
		}
	}

	stamp := time.Now().UnixNano()
	groups := make([]int64, 3)
	for i := range groups {
		if err := pool.QueryRow(ctx, "INSERT INTO res_groups (name) VALUES ($1) RETURNING id", fmt.Sprintf("scrub-%d-%d", stamp, i)).Scan(&groups[i]); err != nil {
			t.Fatalf("seed group: %v", err)
		}
	}
	groupA, groupB, groupC := groups[0], groups[1], groups[2]

	menus := make([]int64, 2)
	for i := range menus {
		if err := pool.QueryRow(ctx, "INSERT INTO ir_ui_menu (name, groups_id) VALUES ($1, $2) RETURNING id",
			fmt.Sprintf("ZQ7 scrub menu %d-%d", stamp, i), []int64{groupA, groupB}).Scan(&menus[i]); err != nil {
			t.Fatalf("seed menu: %v", err)
		}
	}
	menuBoth, menuBoth2 := menus[0], menus[1]
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM ir_ui_menu WHERE id = ANY($1::bigint[])", menus)
		_, _ = pool.Exec(context.Background(), "DELETE FROM res_groups WHERE id = ANY($1::bigint[])", groups)
	})

	readGroups := func(menuID int64) []int64 {
		t.Helper()
		records, err := Read(ctx, pool, reg, "ir.ui.menu", "ir_ui_menu", []int64{menuID}, []string{"groups_id"})
		if err != nil || len(records) != 1 {
			t.Fatalf("read groups_id: %v (%d records)", err, len(records))
		}
		ids, ok := records[0]["groups_id"].([]int64)
		if !ok {
			t.Fatalf("groups_id = %#v, want []int64", records[0]["groups_id"])
		}
		out := append([]int64{}, ids...)
		sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
		return out
	}

	if got := readGroups(menuBoth); !reflect.DeepEqual(got, []int64{groupA, groupB}) {
		t.Fatalf("seeded menu groups_id = %v, want [%d %d]", got, groupA, groupB)
	}

	// Unlinking one group removes only that id, from every menu holding it.
	if err := Unlink(ctx, pool, reg, nil, "res.groups", "res_groups", []int64{groupA}); err != nil {
		t.Fatalf("unlink group A: %v", err)
	}
	for _, menuID := range []int64{menuBoth, menuBoth2} {
		if got := readGroups(menuID); !reflect.DeepEqual(got, []int64{groupB}) {
			t.Fatalf("menu %d after deleting group A = %v, want [%d]", menuID, got, groupB)
		}
	}

	// A group no menu links is still removable and leaves the arrays alone.
	if err := Unlink(ctx, pool, reg, nil, "res.groups", "res_groups", []int64{groupC}); err != nil {
		t.Fatalf("unlink unlinked group C: %v", err)
	}
	if got := readGroups(menuBoth); !reflect.DeepEqual(got, []int64{groupB}) {
		t.Fatalf("after deleting unlinked group C = %v, want [%d]", got, groupB)
	}

	// Unlinking several groups at once scrubs all of their ids.
	if err := Unlink(ctx, pool, reg, nil, "res.groups", "res_groups", []int64{groupB}); err != nil {
		t.Fatalf("unlink group B: %v", err)
	}
	if got := readGroups(menuBoth); len(got) != 0 {
		t.Fatalf("menu groups_id after deleting every linked group = %v, want none", got)
	}
}
