package operations

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
	"github.com/buya-v/godo/internal/testutil"
)

// setupRelationCompanyTest builds an isolated, security-enabled environment for
// exercising company isolation on x2many relation operations: two companies, a
// non-superuser member of companyA only, and company-aware order/tag/line models
// wired through a many2many (order.tag_ids) and a one2many (order.line_ids).
func setupRelationCompanyTest(t *testing.T) (ctx context.Context, pool *db.Pool, reg *registry.Registry, orderModel, orderTable, tagModel, tagTable, lineModel, lineTable, junctionTable string, companyA, companyB, userID, orderID, tagA, tagB, lineA, lineB int64) {
	t.Helper()

	base := context.Background()
	pool = testutil.SharedTestDB(t)
	service := security.NewService(pool)

	suffix := fmt.Sprintf("%d_%d_%d", os.Getpid(), time.Now().UnixNano(), testutil.UniqueID())
	orderModel = fmt.Sprintf("x.order_ci_%s", suffix)
	tagModel = fmt.Sprintf("x.tag_ci_%s", suffix)
	lineModel = fmt.Sprintf("x.line_ci_%s", suffix)
	orderTable = fmt.Sprintf("x_order_ci_%s", suffix)
	tagTable = fmt.Sprintf("x_tag_ci_%s", suffix)
	lineTable = fmt.Sprintf("x_line_ci_%s", suffix)
	junctionTable = fmt.Sprintf("%s_%s_tag_ids_rel", orderTable, tagTable)

	if err := pool.QueryRow(base, "INSERT INTO res_company (name, active) VALUES ($1, TRUE) RETURNING id", "rc_a_"+suffix).Scan(&companyA); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(base, "INSERT INTO res_company (name, active) VALUES ($1, TRUE) RETURNING id", "rc_b_"+suffix).Scan(&companyB); err != nil {
		t.Fatal(err)
	}

	if err := pool.QueryRow(base,
		"INSERT INTO res_users (name, login, password, active, is_superuser, company_id, lang, tz) VALUES ($1,$2,$3,TRUE,FALSE,$4,'en_US','UTC') RETURNING id",
		"RC User", "rc_user_"+suffix, "x", companyA).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := service.SetUserOrganisations(base, userID, []int64{companyA}); err != nil {
		t.Fatal(err)
	}

	var groupID int64
	if err := pool.QueryRow(base, "INSERT INTO res_groups (name, comment) VALUES ($1, $2) RETURNING id", "rc_group_"+suffix, "relation company isolation").Scan(&groupID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(base, "INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)", userID, groupID); err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{orderModel, tagModel, lineModel} {
		var modelID int64
		if err := pool.QueryRow(base, "INSERT INTO ir_model (model, name, state) VALUES ($1, $2, 'manual') RETURNING id", m, m).Scan(&modelID); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(base,
			"INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active) VALUES ($1,$2,$3,TRUE,TRUE,TRUE,TRUE,TRUE)",
			"rc_access_"+m, modelID, groupID); err != nil {
			t.Fatal(err)
		}
	}
	if err := service.LoadAccessRights(base); err != nil {
		t.Fatal(err)
	}

	reg = registry.NewRegistry()
	if err := reg.Register(registry.NewModel(orderModel, orderTable, "Order", "", map[string]*registry.Field{
		"name":       registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"company_id": registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", nil),
		"tag_ids":    registry.NewField("tag_ids", "many2many", "Tags", false, false, false, tagModel, "", "", "", nil).SetRelationTable(junctionTable, "first_id", "second_id"),
		"line_ids":   registry.NewField("line_ids", "one2many", "Lines", false, false, false, lineModel, "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(registry.NewModel(tagModel, tagTable, "Tag", "", map[string]*registry.Field{
		"name":       registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"company_id": registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(registry.NewModel(lineModel, lineTable, "Line", "", map[string]*registry.Field{
		"name":       registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"company_id": registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", nil),
		"line_id":    registry.NewField("line_id", "many2one", "Order", false, false, true, orderModel, "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}

	_, _ = pool.Exec(base, fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", orderTable))
	_, _ = pool.Exec(base, fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", tagTable))
	_, _ = pool.Exec(base, fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", lineTable))
	_, _ = pool.Exec(base, fmt.Sprintf(`DROP TABLE IF EXISTS "%s" CASCADE`, junctionTable))

	if _, err := pool.Exec(base, fmt.Sprintf(`CREATE TABLE %s (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		company_id INTEGER,
		create_date TIMESTAMP DEFAULT NOW(),
		write_date TIMESTAMP DEFAULT NOW()
	)`, orderTable)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(base, fmt.Sprintf(`CREATE TABLE %s (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		company_id INTEGER,
		create_date TIMESTAMP DEFAULT NOW(),
		write_date TIMESTAMP DEFAULT NOW()
	)`, tagTable)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(base, fmt.Sprintf(`CREATE TABLE %s (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		company_id INTEGER,
		line_id INTEGER,
		create_date TIMESTAMP DEFAULT NOW(),
		write_date TIMESTAMP DEFAULT NOW()
	)`, lineTable)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(base, fmt.Sprintf(`CREATE TABLE "%s" (
		first_id INTEGER NOT NULL,
		second_id INTEGER NOT NULL,
		PRIMARY KEY (first_id, second_id)
	)`, junctionTable)); err != nil {
		t.Fatal(err)
	}

	if err := pool.QueryRow(base, fmt.Sprintf("INSERT INTO %s (name, company_id) VALUES ($1, $2) RETURNING id", tagTable), "Tag A", companyA).Scan(&tagA); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(base, fmt.Sprintf("INSERT INTO %s (name, company_id) VALUES ($1, $2) RETURNING id", tagTable), "Tag B", companyB).Scan(&tagB); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(base, fmt.Sprintf("INSERT INTO %s (name, company_id) VALUES ($1, $2) RETURNING id", lineTable), "Line A", companyA).Scan(&lineA); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(base, fmt.Sprintf("INSERT INTO %s (name, company_id) VALUES ($1, $2) RETURNING id", lineTable), "Line B", companyB).Scan(&lineB); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(base, fmt.Sprintf("INSERT INTO %s (name, company_id) VALUES ($1, $2) RETURNING id", orderTable), "Order", companyA).Scan(&orderID); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		clean := context.Background()
		_, _ = pool.Exec(clean, fmt.Sprintf(`DROP TABLE IF EXISTS "%s" CASCADE`, junctionTable))
		_, _ = pool.Exec(clean, fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", orderTable))
		_, _ = pool.Exec(clean, fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", tagTable))
		_, _ = pool.Exec(clean, fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", lineTable))
		_, _ = pool.Exec(clean, "DELETE FROM ir_model WHERE model = $1 OR model = $2 OR model = $3", orderModel, tagModel, lineModel)
		_, _ = pool.Exec(clean, "DELETE FROM res_groups WHERE id = $1", groupID)
		_, _ = pool.Exec(clean, "DELETE FROM res_users WHERE id = $1", userID)
		_, _ = pool.Exec(clean, "DELETE FROM res_company WHERE id IN ($1, $2)", companyA, companyB)
	})

	ctx = security.WithSecurityService(base, service)
	ctx = security.WithUserID(ctx, userID)
	ctx = env.WithEnv(ctx, env.New(ctx, pool, userID).WithOrganisation(companyA))
	return ctx, pool, reg, orderModel, orderTable, tagModel, tagTable, lineModel, lineTable, junctionTable, companyA, companyB, userID, orderID, tagA, tagB, lineA, lineB
}

func TestMany2manyAddRejectsCrossCompany(t *testing.T) {
	ctx, pool, reg, orderModel, _, _, _, _, _, _, _, _, _, orderID, _, tagB, _, _ := setupRelationCompanyTest(t)

	_, err := HandleMany2manyFields(ctx, pool, reg, orderModel, orderID, map[string]interface{}{
		"tag_ids": []interface{}{[]interface{}{4, tagB}},
	})
	if err == nil {
		t.Fatalf("expected many2many add of a cross-company tag to fail")
	}
	if !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("expected company membership error, got: %v", err)
	}
}

func TestMany2manyAddAllowsOwnCompany(t *testing.T) {
	ctx, pool, reg, orderModel, _, _, _, _, _, junctionTable, _, _, _, orderID, tagA, _, _, _ := setupRelationCompanyTest(t)

	if _, err := HandleMany2manyFields(ctx, pool, reg, orderModel, orderID, map[string]interface{}{
		"tag_ids": []interface{}{[]interface{}{4, tagA}},
	}); err != nil {
		t.Fatalf("many2many add of an own-company tag should succeed, got: %v", err)
	}

	var count int
	if err := pool.QueryRow(context.Background(), fmt.Sprintf(`SELECT COUNT(*) FROM "%s" WHERE first_id = $1 AND second_id = $2`, junctionTable), orderID, tagA).Scan(&count); err != nil {
		t.Fatalf("count relation: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 relation row, got %d", count)
	}
}

func TestMany2manyReplaceRejectsCrossCompany(t *testing.T) {
	ctx, pool, reg, orderModel, _, _, _, _, _, _, _, _, _, orderID, tagA, tagB, _, _ := setupRelationCompanyTest(t)

	_, err := HandleMany2manyFields(ctx, pool, reg, orderModel, orderID, map[string]interface{}{
		"tag_ids": []interface{}{[]interface{}{6, 0, []interface{}{tagA, tagB}}},
	})
	if err == nil {
		t.Fatalf("expected many2many replace with a cross-company tag to fail")
	}
	if !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("expected company membership error, got: %v", err)
	}
}

func TestOne2manyLinkRejectsCrossCompany(t *testing.T) {
	ctx, pool, reg, orderModel, _, _, _, _, _, _, _, _, _, orderID, _, _, _, lineB := setupRelationCompanyTest(t)

	_, err := HandleOne2manyFields(ctx, pool, reg, nil, nil, orderModel, orderID, map[string]interface{}{
		"line_ids": []interface{}{[]interface{}{4, lineB}},
	})
	if err == nil {
		t.Fatalf("expected one2many link of a cross-company line to fail")
	}
	if !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("expected company membership error, got: %v", err)
	}
}

func TestOne2manyLinkAllowsOwnCompany(t *testing.T) {
	ctx, pool, reg, orderModel, _, _, _, _, lineTable, _, _, _, _, orderID, _, _, lineA, _ := setupRelationCompanyTest(t)

	if _, err := HandleOne2manyFields(ctx, pool, reg, nil, nil, orderModel, orderID, map[string]interface{}{
		"line_ids": []interface{}{[]interface{}{4, lineA}},
	}); err != nil {
		t.Fatalf("one2many link of an own-company line should succeed, got: %v", err)
	}

	var linked int64
	if err := pool.QueryRow(context.Background(), fmt.Sprintf("SELECT line_id FROM %s WHERE id = $1", lineTable), lineA).Scan(&linked); err != nil {
		t.Fatalf("query linked line: %v", err)
	}
	if linked != orderID {
		t.Fatalf("expected line %d to be linked to order %d, got %d", lineA, orderID, linked)
	}
}

// grantBothCompanies adds companyB to the non-superuser's explicit membership so
// the membership guard passes and the parent/child company-match guard becomes
// the only thing that can reject a cross-company link.
func grantBothCompanies(t *testing.T, ctx context.Context, userID, companyA, companyB int64) {
	t.Helper()
	service, ok := security.FromContext(ctx)
	if !ok {
		t.Fatal("security service missing from context")
	}
	if err := service.SetUserOrganisations(context.Background(), userID, []int64{companyA, companyB}); err != nil {
		t.Fatal(err)
	}
}

func TestMany2manyAddRejectsCompanyMismatch(t *testing.T) {
	ctx, pool, reg, orderModel, _, _, _, _, _, _, companyA, companyB, userID, orderID, _, tagB, _, _ := setupRelationCompanyTest(t)
	grantBothCompanies(t, ctx, userID, companyA, companyB)

	_, err := HandleMany2manyFields(ctx, pool, reg, orderModel, orderID, map[string]interface{}{
		"tag_ids": []interface{}{[]interface{}{4, tagB}},
	})
	if err == nil {
		t.Fatalf("expected many2many add of a mismatched-company tag to fail")
	}
	if !strings.Contains(err.Error(), "company mismatch") {
		t.Fatalf("expected company mismatch error, got: %v", err)
	}
}

func TestMany2manyReplaceRejectsCompanyMismatch(t *testing.T) {
	ctx, pool, reg, orderModel, _, _, _, _, _, _, companyA, companyB, userID, orderID, tagA, tagB, _, _ := setupRelationCompanyTest(t)
	grantBothCompanies(t, ctx, userID, companyA, companyB)

	_, err := HandleMany2manyFields(ctx, pool, reg, orderModel, orderID, map[string]interface{}{
		"tag_ids": []interface{}{[]interface{}{6, 0, []interface{}{tagA, tagB}}},
	})
	if err == nil {
		t.Fatalf("expected many2many replace with a mismatched-company tag to fail")
	}
	if !strings.Contains(err.Error(), "company mismatch") {
		t.Fatalf("expected company mismatch error, got: %v", err)
	}
}

func TestOne2manyLinkRejectsCompanyMismatch(t *testing.T) {
	ctx, pool, reg, orderModel, _, _, _, _, _, _, companyA, companyB, userID, orderID, _, _, _, lineB := setupRelationCompanyTest(t)
	grantBothCompanies(t, ctx, userID, companyA, companyB)

	_, err := HandleOne2manyFields(ctx, pool, reg, nil, nil, orderModel, orderID, map[string]interface{}{
		"line_ids": []interface{}{[]interface{}{4, lineB}},
	})
	if err == nil {
		t.Fatalf("expected one2many link of a mismatched-company line to fail")
	}
	if !strings.Contains(err.Error(), "company mismatch") {
		t.Fatalf("expected company mismatch error, got: %v", err)
	}
}

func TestOne2manyUnlinkDetachesOwnCompany(t *testing.T) {
	ctx, pool, reg, orderModel, _, _, _, _, lineTable, _, _, _, _, orderID, _, _, lineA, _ := setupRelationCompanyTest(t)

	// Link lineA directly to bypass the ORM and build the linked fixture.
	if _, err := pool.Exec(context.Background(), fmt.Sprintf("UPDATE %s SET line_id = $1 WHERE id = $2", lineTable), orderID, lineA); err != nil {
		t.Fatal(err)
	}

	if _, err := HandleOne2manyFields(ctx, pool, reg, nil, nil, orderModel, orderID, map[string]interface{}{
		"line_ids": []interface{}{[]interface{}{3, lineA}},
	}); err != nil {
		t.Fatalf("one2many unlink of an own-company line should succeed, got: %v", err)
	}

	var linked *int64
	if err := pool.QueryRow(context.Background(), fmt.Sprintf("SELECT line_id FROM %s WHERE id = $1", lineTable), lineA).Scan(&linked); err != nil {
		t.Fatalf("query detached line: %v", err)
	}
	if linked != nil {
		t.Fatalf("expected line to be detached, got line_id=%d", *linked)
	}
}

func TestOne2manyUnlinkRejectsCrossCompany(t *testing.T) {
	ctx, pool, reg, orderModel, _, _, _, _, lineTable, _, _, _, _, orderID, _, _, _, lineB := setupRelationCompanyTest(t)

	// Build the inconsistent cross-company link directly, then confirm the
	// non-superuser cannot detach a line outside their membership.
	if _, err := pool.Exec(context.Background(), fmt.Sprintf("UPDATE %s SET line_id = $1 WHERE id = $2", lineTable), orderID, lineB); err != nil {
		t.Fatal(err)
	}

	_, err := HandleOne2manyFields(ctx, pool, reg, nil, nil, orderModel, orderID, map[string]interface{}{
		"line_ids": []interface{}{[]interface{}{3, lineB}},
	})
	if err == nil {
		t.Fatalf("expected one2many unlink of a cross-company line to fail")
	}
	if !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("expected company membership error, got: %v", err)
	}
}

func TestOne2manySetRejectsCompanyMismatch(t *testing.T) {
	ctx, pool, reg, orderModel, _, _, _, _, _, _, companyA, companyB, userID, orderID, _, _, _, lineB := setupRelationCompanyTest(t)
	grantBothCompanies(t, ctx, userID, companyA, companyB)

	_, err := HandleOne2manyFields(ctx, pool, reg, nil, nil, orderModel, orderID, map[string]interface{}{
		"line_ids": []interface{}{[]interface{}{6, 0, []interface{}{lineB}}},
	})
	if err == nil {
		t.Fatalf("expected one2many set with a mismatched-company line to fail")
	}
	if !strings.Contains(err.Error(), "company mismatch") {
		t.Fatalf("expected company mismatch error, got: %v", err)
	}
}

func TestMany2manyClearRejectsCrossCompany(t *testing.T) {
	ctx, pool, reg, orderModel, _, _, _, _, _, junctionTable, _, _, _, orderID, _, tagB, _, _ := setupRelationCompanyTest(t)

	// Build the inconsistent cross-company link directly, then confirm the
	// non-superuser cannot clear all many2many links while one points outside
	// their membership set.
	if _, err := pool.Exec(context.Background(), fmt.Sprintf(`INSERT INTO "%s" (first_id, second_id) VALUES ($1, $2)`, junctionTable), orderID, tagB); err != nil {
		t.Fatal(err)
	}

	_, err := HandleMany2manyFields(ctx, pool, reg, orderModel, orderID, map[string]interface{}{
		"tag_ids": []interface{}{[]interface{}{5, 0, 0}},
	})
	if err == nil {
		t.Fatalf("expected many2many clear with a cross-company tag link to fail")
	}
	if !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("expected company membership error, got: %v", err)
	}

	var count int
	if err := pool.QueryRow(context.Background(), fmt.Sprintf(`SELECT COUNT(*) FROM "%s" WHERE first_id = $1 AND second_id = $2`, junctionTable), orderID, tagB).Scan(&count); err != nil {
		t.Fatalf("count relation: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected the cross-company link to survive a rejected clear, got %d rows", count)
	}
}

func TestMany2manyClearAllowsOwnCompany(t *testing.T) {
	ctx, pool, reg, orderModel, _, _, _, _, _, junctionTable, _, _, _, orderID, tagA, _, _, _ := setupRelationCompanyTest(t)

	if _, err := HandleMany2manyFields(ctx, pool, reg, orderModel, orderID, map[string]interface{}{
		"tag_ids": []interface{}{[]interface{}{4, tagA}},
	}); err != nil {
		t.Fatalf("many2many add of an own-company tag should succeed, got: %v", err)
	}

	if _, err := HandleMany2manyFields(ctx, pool, reg, orderModel, orderID, map[string]interface{}{
		"tag_ids": []interface{}{[]interface{}{5, 0, 0}},
	}); err != nil {
		t.Fatalf("many2many clear of an own-company link should succeed, got: %v", err)
	}

	var count int
	if err := pool.QueryRow(context.Background(), fmt.Sprintf(`SELECT COUNT(*) FROM "%s" WHERE first_id = $1`, junctionTable), orderID).Scan(&count); err != nil {
		t.Fatalf("count remaining links: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected all many2many links to be cleared, got %d remaining", count)
	}
}

func TestMany2manyClearAllowsSuperuserCrossCompany(t *testing.T) {
	ctx, pool, reg, orderModel, _, _, _, _, _, junctionTable, _, _, _, orderID, _, tagB, _, _ := setupRelationCompanyTest(t)

	// A superuser bypasses membership isolation and may clear an inconsistent
	// cross-company link.
	if _, err := pool.Exec(context.Background(), fmt.Sprintf(`INSERT INTO "%s" (first_id, second_id) VALUES ($1, $2)`, junctionTable), orderID, tagB); err != nil {
		t.Fatal(err)
	}
	ctx = security.WithSuperuser(ctx, true)

	if _, err := HandleMany2manyFields(ctx, pool, reg, orderModel, orderID, map[string]interface{}{
		"tag_ids": []interface{}{[]interface{}{5, 0, 0}},
	}); err != nil {
		t.Fatalf("superuser many2many clear of a cross-company link should succeed, got: %v", err)
	}

	var count int
	if err := pool.QueryRow(context.Background(), fmt.Sprintf(`SELECT COUNT(*) FROM "%s" WHERE first_id = $1`, junctionTable), orderID).Scan(&count); err != nil {
		t.Fatalf("count remaining links: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected superuser clear to remove the cross-company link, got %d remaining", count)
	}
}

func TestOne2manySetReplacesLinks(t *testing.T) {
	ctx, pool, reg, orderModel, _, _, _, _, lineTable, _, companyA, _, _, orderID, _, _, lineA, _ := setupRelationCompanyTest(t)

	// A second own-company line lets us verify replace detaches the old link.
	var lineA2 int64
	if err := pool.QueryRow(context.Background(), fmt.Sprintf("INSERT INTO %s (name, company_id) VALUES ($1, $2) RETURNING id", lineTable), "Line A2", companyA).Scan(&lineA2); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), fmt.Sprintf("UPDATE %s SET line_id = $1 WHERE id = $2", lineTable), orderID, lineA); err != nil {
		t.Fatal(err)
	}

	if _, err := HandleOne2manyFields(ctx, pool, reg, nil, nil, orderModel, orderID, map[string]interface{}{
		"line_ids": []interface{}{[]interface{}{6, 0, []interface{}{lineA2}}},
	}); err != nil {
		t.Fatalf("one2many set with an own-company line should succeed, got: %v", err)
	}

	var oldLink *int64
	if err := pool.QueryRow(context.Background(), fmt.Sprintf("SELECT line_id FROM %s WHERE id = $1", lineTable), lineA).Scan(&oldLink); err != nil {
		t.Fatalf("query old line: %v", err)
	}
	if oldLink != nil {
		t.Fatalf("expected previously linked line to be detached, got line_id=%d", *oldLink)
	}
	var newLink int64
	if err := pool.QueryRow(context.Background(), fmt.Sprintf("SELECT line_id FROM %s WHERE id = $1", lineTable), lineA2).Scan(&newLink); err != nil {
		t.Fatalf("query new line: %v", err)
	}
	if newLink != orderID {
		t.Fatalf("expected new line to be linked to order %d, got %d", orderID, newLink)
	}
}
