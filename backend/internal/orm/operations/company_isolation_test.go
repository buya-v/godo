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

// setupCompanyIsolationTest builds an isolated, security-enabled environment:
// two companies, one non-superuser member of companyA only, and a registry with
// a company-aware partner model plus a company-aware order model that references
// partners through a many2one field.
func setupCompanyIsolationTest(t *testing.T) (ctx context.Context, pool *db.Pool, service *security.Service, reg *registry.Registry, orderModel, orderTable, partnerModel, partnerTable string, companyA, companyB, userID, partnerA, partnerB int64) {
	t.Helper()

	base := context.Background()
	pool = testutil.SharedTestDB(t)
	service = security.NewService(pool)

	// A single, cross-process unique suffix keeps every fixture name (login,
	// model, table, company, group) collision-free across repeated test runs
	// against the shared persistent database.
	suffix := fmt.Sprintf("%d_%d_%d", os.Getpid(), time.Now().UnixNano(), testutil.UniqueID())
	partnerModel = fmt.Sprintf("x.partner_ci_%s", suffix)
	orderModel = fmt.Sprintf("x.order_ci_%s", suffix)
	partnerTable = fmt.Sprintf("x_partner_ci_%s", suffix)
	orderTable = fmt.Sprintf("x_order_ci_%s", suffix)

	// Two companies.
	if err := pool.QueryRow(base, "INSERT INTO res_company (name, active) VALUES ($1, TRUE) RETURNING id", "ci_a_"+suffix).Scan(&companyA); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(base, "INSERT INTO res_company (name, active) VALUES ($1, TRUE) RETURNING id", "ci_b_"+suffix).Scan(&companyB); err != nil {
		t.Fatal(err)
	}

	// A non-superuser member of companyA only.
	if err := pool.QueryRow(base,
		"INSERT INTO res_users (name, login, password, active, is_superuser, company_id, lang, tz) VALUES ($1,$2,$3,TRUE,FALSE,$4,'en_US','UTC') RETURNING id",
		"CI User", "ci_user_"+suffix, "x", companyA).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := service.SetUserOrganisations(base, userID, []int64{companyA}); err != nil {
		t.Fatal(err)
	}

	// Grant create/write/read on both models to a group the user belongs to.
	var groupID int64
	if err := pool.QueryRow(base, "INSERT INTO res_groups (name, comment) VALUES ($1, $2) RETURNING id", "ci_group_"+suffix, "company isolation").Scan(&groupID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(base, "INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)", userID, groupID); err != nil {
		t.Fatal(err)
	}

	for _, m := range []string{partnerModel, orderModel} {
		var modelID int64
		if err := pool.QueryRow(base, "INSERT INTO ir_model (model, name, state) VALUES ($1, $2, 'manual') RETURNING id", m, m).Scan(&modelID); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(base,
			"INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active) VALUES ($1,$2,$3,TRUE,TRUE,TRUE,TRUE,TRUE)",
			"ci_access_"+m, modelID, groupID); err != nil {
			t.Fatal(err)
		}
	}
	if err := service.LoadAccessRights(base); err != nil {
		t.Fatal(err)
	}

	reg = registry.NewRegistry()
	if err := reg.Register(registry.NewModel(partnerModel, partnerTable, "Partner", "", map[string]*registry.Field{
		"name":       registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"company_id": registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(registry.NewModel(orderModel, orderTable, "Order", "", map[string]*registry.Field{
		"name":       registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"company_id": registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", nil),
		"partner_id": registry.NewField("partner_id", "many2one", "Partner", false, false, true, partnerModel, "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}

	// Drop any stale tables from a previously interrupted run, then create fresh.
	_, _ = pool.Exec(base, fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", orderTable))
	_, _ = pool.Exec(base, fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", partnerTable))
	if _, err := pool.Exec(base, fmt.Sprintf(`CREATE TABLE %s (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		company_id INTEGER,
		create_date TIMESTAMP DEFAULT NOW(),
		write_date TIMESTAMP DEFAULT NOW()
	)`, partnerTable)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(base, fmt.Sprintf(`CREATE TABLE %s (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		company_id INTEGER,
		partner_id INTEGER,
		create_date TIMESTAMP DEFAULT NOW(),
		write_date TIMESTAMP DEFAULT NOW()
	)`, orderTable)); err != nil {
		t.Fatal(err)
	}

	// Seed one partner per company directly, bypassing the ORM so we can build
	// cross-company fixtures independently of the user's membership.
	if err := pool.QueryRow(base, fmt.Sprintf("INSERT INTO %s (name, company_id) VALUES ($1, $2) RETURNING id", partnerTable), "Partner A", companyA).Scan(&partnerA); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(base, fmt.Sprintf("INSERT INTO %s (name, company_id) VALUES ($1, $2) RETURNING id", partnerTable), "Partner B", companyB).Scan(&partnerB); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		clean := context.Background()
		_, _ = pool.Exec(clean, fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", orderTable))
		_, _ = pool.Exec(clean, fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", partnerTable))
		_, _ = pool.Exec(clean, "DELETE FROM ir_model WHERE model = $1 OR model = $2", partnerModel, orderModel)
		_, _ = pool.Exec(clean, "DELETE FROM res_groups WHERE id = $1", groupID)
		_, _ = pool.Exec(clean, "DELETE FROM res_users WHERE id = $1", userID)
		_, _ = pool.Exec(clean, "DELETE FROM res_company WHERE id IN ($1, $2)", companyA, companyB)
	})

	ctx = security.WithSecurityService(base, service)
	ctx = security.WithUserID(ctx, userID)
	ctx = env.WithEnv(ctx, env.New(ctx, pool, userID).WithOrganisation(companyA))
	return ctx, pool, service, reg, orderModel, orderTable, partnerModel, partnerTable, companyA, companyB, userID, partnerA, partnerB
}

func TestCreateRejectsCompanyOutsideMembership(t *testing.T) {
	ctx, pool, _, reg, orderModel, orderTable, _, _, companyA, companyB, _, _, _ := setupCompanyIsolationTest(t)

	if _, err := Create(ctx, pool, reg, nil, nil, orderModel, orderTable, map[string]interface{}{
		"name":       "Order X",
		"company_id": companyB,
	}); err == nil {
		t.Fatalf("expected create with company_id=%d (outside membership) to fail", companyB)
	} else if !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("expected company membership error, got: %v", err)
	}

	// Sanity: the same user can still create in their own company.
	if _, err := Create(ctx, pool, reg, nil, nil, orderModel, orderTable, map[string]interface{}{
		"name":       "Order Y",
		"company_id": companyA,
	}); err != nil {
		t.Fatalf("create in own company should succeed, got: %v", err)
	}
}

func TestCreateRejectsMismatchedMany2oneCompany(t *testing.T) {
	ctx, pool, _, reg, orderModel, orderTable, _, _, companyA, _, _, _, partnerB := setupCompanyIsolationTest(t)

	if _, err := Create(ctx, pool, reg, nil, nil, orderModel, orderTable, map[string]interface{}{
		"name":       "Order Z",
		"company_id": companyA,
		"partner_id": partnerB, // belongs to companyB
	}); err == nil {
		t.Fatal("expected create with mismatched partner company to fail")
	} else if !strings.Contains(err.Error(), "company mismatch") {
		t.Fatalf("expected company mismatch error, got: %v", err)
	}
}

func TestCreateAllowsMatchingCompanyAndAutoAssign(t *testing.T) {
	ctx, pool, _, reg, orderModel, orderTable, _, _, companyA, _, _, partnerA, _ := setupCompanyIsolationTest(t)

	// Explicit company that matches the target partner.
	explicitID, err := Create(ctx, pool, reg, nil, nil, orderModel, orderTable, map[string]interface{}{
		"name":       "Order 1",
		"company_id": companyA,
		"partner_id": partnerA,
	})
	if err != nil {
		t.Fatalf("create with matching company should succeed, got: %v", err)
	}
	if got := queryCompany(t, pool, orderTable, explicitID); got != companyA {
		t.Errorf("explicit company_id = %d, want %d", got, companyA)
	}

	// company_id auto-assigned from the environment (companyA) and still
	// consistent with the partner's company.
	autoID, err := Create(ctx, pool, reg, nil, nil, orderModel, orderTable, map[string]interface{}{
		"name":       "Order 2",
		"partner_id": partnerA,
	})
	if err != nil {
		t.Fatalf("create with auto-assigned company should succeed, got: %v", err)
	}
	if got := queryCompany(t, pool, orderTable, autoID); got != companyA {
		t.Errorf("auto-assigned company_id = %d, want %d", got, companyA)
	}
}

func queryCompany(t *testing.T, pool *db.Pool, table string, id int64) int64 {
	t.Helper()
	var companyID int64
	if err := pool.QueryRow(context.Background(), fmt.Sprintf("SELECT company_id FROM %s WHERE id = $1", table), id).Scan(&companyID); err != nil {
		t.Fatalf("query company_id: %v", err)
	}
	return companyID
}
