package compatdiff

import (
	"context"
	"fmt"
	"sort"
	"testing"
	"time"
)

// TestDifferentialArrayStoredMany2manyMenuGroups covers ORM-005's array-stored
// many2many write path against the pinned Odoo 18 reference.
//
// ir.ui.menu.groups_id is the one many2many godo keeps in an INTEGER[] column
// on the model's own row (registry.Field.SetArrayStored) instead of a junction
// table. Odoo keeps it in ir_ui_menu_group_rel, so the storage differs on
// purpose; what must match is the observable behaviour of the Odoo commands:
// create/write with (6, 0, ids), (3, id), (4, id) and (5,) followed by a read.
// Both systems seed two groups and one menu, run the same command sequence, and
// compare the group ids each read returns (resolved per side, since the two
// databases have unrelated ids). The read shape itself is not compared -- the
// reference may answer id pairs where godo answers ids -- only the identities.
func TestDifferentialArrayStoredMany2manyMenuGroups(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_DB", "godo_ref")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	version, err := pinnedReferenceVersion(refURL)
	if err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping array-stored many2many differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}
	t.Logf("pinned Odoo reference reachable at %s (server_version=%q)", refURL, version)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	t.Logf("godo backend reachable at %s (admin login ok)", godoURL)
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Fatalf("failed to authenticate to pinned Odoo reference: %v", err)
	}

	const marker = "ZQ7ORM005"
	var (
		godoMenu, odooMenu     int64
		godoGroupA, godoGroupB int64
		odooGroupA, odooGroupB int64
	)
	// The tracked ids are removed explicitly because the reference's
	// ir.ui.menu search is visibility-filtered and does not surface a menu
	// with no action, so a marker search there would leave the menu behind.
	// The marker sweep is kept as a fallback for a run that was interrupted
	// after creating a record but before recording its id. Menus reference the
	// groups, so both menus go before any group. Cleanup runs with a fresh
	// context because the deferred cancel above has already canceled h.ctx.
	t.Cleanup(func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		for _, menu := range []struct {
			side string
			id   int64
		}{{"godo", godoMenu}, {"reference", odooMenu}} {
			if menu.id > 0 {
				h.deleteModelRPC(t, menu.side, "ir.ui.menu", menu.id)
			}
		}
		for _, group := range []struct {
			side string
			id   int64
		}{{"godo", godoGroupA}, {"godo", godoGroupB}, {"reference", odooGroupA}, {"reference", odooGroupB}} {
			if group.id > 0 {
				h.deleteModelRPC(t, group.side, "res.groups", group.id)
			}
		}
		for _, side := range []string{"godo", "reference"} {
			for _, menuID := range h.searchIDsModel(t, side, "ir.ui.menu", nameMarkerDomain(marker)) {
				h.deleteModelRPC(t, side, "ir.ui.menu", menuID)
			}
			for _, groupID := range h.searchIDsModel(t, side, "res.groups", nameMarkerDomain(marker)) {
				h.deleteModelRPC(t, side, "res.groups", groupID)
			}
		}
	})

	stamp := time.Now().UnixNano()
	createGroup := func(side, suffix string) int64 {
		return h.createModelRPC(t, side, "res.groups", map[string]interface{}{
			"name": fmt.Sprintf("%s-G%s-%d", marker, suffix, stamp),
		})
	}
	godoGroupA, odooGroupA = createGroup("godo", "A"), createGroup("reference", "A")
	godoGroupB, odooGroupB = createGroup("godo", "B"), createGroup("reference", "B")

	// Create with (6, 0, ids) writes the array column on godo; the reference
	// writes the junction. The read must expose both seeded groups.
	godoMenu = h.createModelRPC(t, "godo", "ir.ui.menu", map[string]interface{}{
		"name":      fmt.Sprintf("%s-Menu-%d", marker, stamp),
		"groups_id": []interface{}{[]interface{}{6, 0, []interface{}{godoGroupA, godoGroupB}}},
	})
	odooMenu = h.createModelRPC(t, "reference", "ir.ui.menu", map[string]interface{}{
		"name":      fmt.Sprintf("%s-Menu-%d", marker, stamp),
		"groups_id": []interface{}{[]interface{}{6, 0, []interface{}{odooGroupA, odooGroupB}}},
	})

	steps := []struct {
		name     string
		command  []interface{}
		expected func(a, b int64) []int64
	}{
		{"create (6,0,ids)", nil, func(a, b int64) []int64 { return []int64{a, b} }},
		{"write (3,id)", []interface{}{3, godoGroupA}, func(a, b int64) []int64 { return []int64{b} }},
		{"write (4,id)", []interface{}{4, godoGroupA}, func(a, b int64) []int64 { return []int64{a, b} }},
		{"write (4,id) again", []interface{}{4, godoGroupA}, func(a, b int64) []int64 { return []int64{a, b} }},
		{"write (5,)", []interface{}{5}, func(a, b int64) []int64 { return []int64{} }},
	}

	for _, step := range steps {
		if step.command != nil {
			h.writeModelRPC(t, "godo", "ir.ui.menu", godoMenu, map[string]interface{}{"groups_id": []interface{}{step.command}})
			// The reference uses its own id for the same logical group; the
			// (3,)/(4,) commands name the group created on each side.
			odooCommand := append([]interface{}{}, step.command...)
			switch step.command[0] {
			case 3, 4:
				if step.command[1] == godoGroupA {
					odooCommand[1] = odooGroupA
				} else if step.command[1] == godoGroupB {
					odooCommand[1] = odooGroupB
				}
			}
			h.writeModelRPC(t, "reference", "ir.ui.menu", odooMenu, map[string]interface{}{"groups_id": []interface{}{odooCommand}})
		}

		godoWant := step.expected(godoGroupA, godoGroupB)
		odooWant := step.expected(odooGroupA, odooGroupB)
		godoGot := h.menuGroupIDs(t, "godo", godoMenu)
		odooGot := h.menuGroupIDs(t, "reference", odooMenu)
		if !equalInt64Set(godoGot, godoWant) {
			t.Errorf("%s: godo groups_id = %v, want %v", step.name, godoGot, godoWant)
		}
		if !equalInt64Set(odooGot, odooWant) {
			t.Errorf("%s: reference groups_id = %v, want %v", step.name, odooGot, odooWant)
		}
		if len(godoGot) != len(odooGot) {
			t.Errorf("%s: divergent group count: godo %v vs reference %v", step.name, godoGot, odooGot)
		}
	}

	// Deleting a group must drop it from the menu's groups_id on both systems:
	// the reference's ir_ui_menu_group_rel row cascades on delete, while godo
	// keeps the id in an INTEGER[] with no foreign key and has to scrub it.
	// Relink both groups first, then delete one and compare the read.
	h.writeModelRPC(t, "godo", "ir.ui.menu", godoMenu, map[string]interface{}{"groups_id": []interface{}{[]interface{}{6, 0, []interface{}{godoGroupA, godoGroupB}}}})
	h.writeModelRPC(t, "reference", "ir.ui.menu", odooMenu, map[string]interface{}{"groups_id": []interface{}{[]interface{}{6, 0, []interface{}{odooGroupA, odooGroupB}}}})
	if got := h.menuGroupIDs(t, "godo", godoMenu); !equalInt64Set(got, []int64{godoGroupA, godoGroupB}) {
		t.Fatalf("godo relink before delete = %v, want [%d %d]", got, godoGroupA, godoGroupB)
	}
	if got := h.menuGroupIDs(t, "reference", odooMenu); !equalInt64Set(got, []int64{odooGroupA, odooGroupB}) {
		t.Fatalf("reference relink before delete = %v, want [%d %d]", got, odooGroupA, odooGroupB)
	}

	h.deleteModelRPC(t, "godo", "res.groups", godoGroupB)
	h.deleteModelRPC(t, "reference", "res.groups", odooGroupB)
	// Both groups are gone, so clear the tracked ids and keep cleanup from
	// trying to delete them a second time.
	godoGroupB, odooGroupB = 0, 0
	godoAfter := h.menuGroupIDs(t, "godo", godoMenu)
	odooAfter := h.menuGroupIDs(t, "reference", odooMenu)
	if !equalInt64Set(godoAfter, []int64{godoGroupA}) {
		t.Errorf("after deleting a linked group, godo groups_id = %v, want [%d]", godoAfter, godoGroupA)
	}
	if !equalInt64Set(odooAfter, []int64{odooGroupA}) {
		t.Errorf("after deleting a linked group, reference groups_id = %v, want [%d]", odooAfter, odooGroupA)
	}
	if len(godoAfter) != len(odooAfter) {
		t.Errorf("divergent group count after delete: godo %v vs reference %v", godoAfter, odooAfter)
	}
}

// nameMarkerDomain narrows a search to the records this test seeds.
func nameMarkerDomain(marker string) []interface{} {
	return []interface{}{[]interface{}{"name", "ilike", marker}}
}

// menuGroupIDs reads groups_id and resolves it to a sorted id list. The two
// systems may return bare ids or [id, display_name] pairs, so both shapes are
// accepted; otherwise only identities are compared.
func (h *diffHarness) menuGroupIDs(t *testing.T, side string, menuID int64) []int64 {
	t.Helper()
	record := h.readModelRPC(t, side, "ir.ui.menu", menuID, []interface{}{"groups_id"})
	ids := make([]int64, 0)
	switch list := record["groups_id"].(type) {
	case []interface{}:
		for _, item := range list {
			if pair, ok := item.([]interface{}); ok {
				if len(pair) > 0 {
					ids = append(ids, asInt64(pair[0]))
				}
				continue
			}
			ids = append(ids, asInt64(item))
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// equalInt64Set reports whether two id lists contain the same ids, ignoring
// order.
func equalInt64Set(got, want []int64) bool {
	got, want = append([]int64{}, got...), append([]int64{}, want...)
	sort.Slice(got, func(i, j int) bool { return got[i] < got[j] })
	sort.Slice(want, func(i, j int) bool { return want[i] < want[j] })
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
