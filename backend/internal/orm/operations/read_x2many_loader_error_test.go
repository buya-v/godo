package operations

import (
	"context"
	"strings"
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// These tests pin TECH-004e: Read used to discard the x2many loaders' errors
// (`one2manyData, _ := ...`), so a genuine loader failure rendered as a record
// whose relation was silently empty. The parent model is mapped onto an
// existing table so the failure comes from the relation loader and not from
// the parent SELECT.

func TestReadReportsOne2manyLoaderFailure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	var parentID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM res_partner ORDER BY id LIMIT 1`).Scan(&parentID); err != nil {
		t.Skipf("no res_partner row available to read: %v", err)
	}

	reg := registry.NewRegistry()
	parentFields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"line_ids": registry.NewField("line_ids", "one2many", "Lines", false, false, false, "test.zq7child", "", "", "", nil),
	}
	reg.Register(registry.NewModel("test.zq7parent", "res_partner", "ZQ7 Parent", "base", parentFields))

	// The relation model is registered, but its table does not exist, so the
	// loader's query fails.
	childFields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"line_id": registry.NewField("line_id", "many2one", "Parent", false, false, false, "test.zq7parent", "", "", "", nil),
	}
	reg.Register(registry.NewModel("test.zq7child", "zq7_missing_child_table", "ZQ7 Child", "base", childFields))

	_, err := Read(ctx, pool, reg, "test.zq7parent", "res_partner", []int64{parentID}, nil)
	if err == nil {
		t.Fatal("Read silently returned an empty one2many for a missing relation table; want a loader error")
	}
	if !strings.Contains(err.Error(), "failed to load one2many") {
		t.Fatalf("Read error = %v; want it to name the one2many loader failure", err)
	}
}

func TestReadReportsMany2manyLoaderFailure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	var parentID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM res_partner ORDER BY id LIMIT 1`).Scan(&parentID); err != nil {
		t.Skipf("no res_partner row available to read: %v", err)
	}

	reg := registry.NewRegistry()
	parentFields := map[string]*registry.Field{
		"id": registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"tag_ids": registry.NewField("tag_ids", "many2many", "Tags", false, false, false, "test.zq7tag", "", "", "", nil).
			SetRelationTable("zq7_missing_junction_table", "first_id", "second_id"),
	}
	reg.Register(registry.NewModel("test.zq7parentm2m", "res_partner", "ZQ7 Parent M2M", "base", parentFields))

	// The junction table of the declared relation does not exist, so the
	// loader's query fails.
	tagFields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
	}
	reg.Register(registry.NewModel("test.zq7tag", "zq7_missing_tag_table", "ZQ7 Tag", "base", tagFields))

	_, err := Read(ctx, pool, reg, "test.zq7parentm2m", "res_partner", []int64{parentID}, nil)
	if err == nil {
		t.Fatal("Read silently returned an empty many2many for a missing junction table; want a loader error")
	}
	if !strings.Contains(err.Error(), "failed to load many2many") {
		t.Fatalf("Read error = %v; want it to name the many2many loader failure", err)
	}
}
