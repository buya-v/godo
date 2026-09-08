package operations

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/security"
)

// These tests exercise the multi-company invariant for direct many2one writes
// that keep a record in its current company (the write omits company_id): a
// non-superuser may only point a company-aware many2one at a target whose
// company is in their explicit membership set and matches the updated record's
// current company. This mirrors the create guard (which compares against the
// auto-assigned/new company) and the many2many/one2many relation-link guards.

// seedCompanyOrder inserts an order record directly, bypassing the ORM so the
// fixture can describe any (company, partner) combination independently of the
// caller's membership.
func seedCompanyOrder(t *testing.T, pool *db.Pool, orderTable string, name string, companyID, partnerID int64) int64 {
	t.Helper()
	base := context.Background()
	var id int64
	if partnerID > 0 {
		if err := pool.QueryRow(base, fmt.Sprintf("INSERT INTO %s (name, company_id, partner_id) VALUES ($1, $2, $3) RETURNING id", orderTable), name, companyID, partnerID).Scan(&id); err != nil {
			t.Fatalf("seed order: %v", err)
		}
	} else {
		if err := pool.QueryRow(base, fmt.Sprintf("INSERT INTO %s (name, company_id) VALUES ($1, $2) RETURNING id", orderTable), name, companyID).Scan(&id); err != nil {
			t.Fatalf("seed order: %v", err)
		}
	}
	return id
}

func orderPartner(t *testing.T, pool *db.Pool, orderTable string, orderID int64) int64 {
	t.Helper()
	var partnerID int64
	if err := pool.QueryRow(context.Background(), fmt.Sprintf("SELECT COALESCE(partner_id, 0) FROM %s WHERE id = $1", orderTable), orderID).Scan(&partnerID); err != nil {
		t.Fatalf("query order partner: %v", err)
	}
	return partnerID
}

func TestWriteMany2oneRejectsCrossCompanyTargetWithoutCompanyID(t *testing.T) {
	ctx, pool, _, reg, orderModel, orderTable, _, _, companyA, _, _, partnerA, partnerB := setupCompanyIsolationTest(t)

	orderA := seedCompanyOrder(t, pool, orderTable, "Order A", companyA, partnerA)

	err := Write(ctx, pool, reg, nil, nil, orderModel, orderTable, []int64{orderA}, map[string]interface{}{
		"partner_id": partnerB, // belongs to company B, outside the caller's membership
	})
	if err == nil {
		t.Fatal("expected a write pointing an own-company order at an out-of-membership partner to fail")
	}
	if !strings.Contains(err.Error(), "access denied: company") {
		t.Fatalf("expected company membership error, got: %v", err)
	}

	// The rejected write must not have modified the many2one column.
	if got := orderPartner(t, pool, orderTable, orderA); got != partnerA {
		t.Fatalf("rejected write must not change partner_id, got %d want %d", got, partnerA)
	}
}

func TestWriteMany2oneRejectsCompanyMismatchEvenWhenBothAllowed(t *testing.T) {
	ctx, pool, _, reg, orderModel, orderTable, _, _, companyA, companyB, userID, partnerA, partnerB := setupCompanyIsolationTest(t)
	grantBothCompanies(t, ctx, userID, companyA, companyB)

	orderA := seedCompanyOrder(t, pool, orderTable, "Order A", companyA, partnerA)

	err := Write(ctx, pool, reg, nil, nil, orderModel, orderTable, []int64{orderA}, map[string]interface{}{
		"partner_id": partnerB, // company B target on a company-A order is still a mismatch
	})
	if err == nil {
		t.Fatal("expected a many2one company-mismatch write to fail even when both companies are allowed")
	}
	if !strings.Contains(err.Error(), "company mismatch") {
		t.Fatalf("expected company mismatch error, got: %v", err)
	}

	if got := orderPartner(t, pool, orderTable, orderA); got != partnerA {
		t.Fatalf("rejected write must not change partner_id, got %d want %d", got, partnerA)
	}
}

func TestWriteMany2oneAllowsSameCompanyTargetWithoutCompanyID(t *testing.T) {
	ctx, pool, _, reg, orderModel, orderTable, _, _, companyA, _, _, partnerA, _ := setupCompanyIsolationTest(t)

	orderA := seedCompanyOrder(t, pool, orderTable, "Order A", companyA, 0)

	if err := Write(ctx, pool, reg, nil, nil, orderModel, orderTable, []int64{orderA}, map[string]interface{}{
		"partner_id": partnerA,
	}); err != nil {
		t.Fatalf("write of a matching-company partner should succeed, got: %v", err)
	}

	if got := orderPartner(t, pool, orderTable, orderA); got != partnerA {
		t.Fatalf("expected partner_id %d to be applied, got %d", partnerA, got)
	}
}

func TestWriteMany2oneAllowsSharedTargetWithoutCompanyID(t *testing.T) {
	ctx, pool, _, reg, orderModel, orderTable, _, partnerTable, companyA, _, _, _, _ := setupCompanyIsolationTest(t)

	var sharedID int64
	if err := pool.QueryRow(context.Background(), fmt.Sprintf("INSERT INTO %s (name, company_id) VALUES ($1, NULL) RETURNING id", partnerTable), "Shared Partner").Scan(&sharedID); err != nil {
		t.Fatalf("seed shared partner: %v", err)
	}

	orderA := seedCompanyOrder(t, pool, orderTable, "Order A", companyA, 0)
	if err := Write(ctx, pool, reg, nil, nil, orderModel, orderTable, []int64{orderA}, map[string]interface{}{
		"partner_id": sharedID,
	}); err != nil {
		t.Fatalf("write of a shared (NULL-company) partner should succeed, got: %v", err)
	}

	if got := orderPartner(t, pool, orderTable, orderA); got != sharedID {
		t.Fatalf("expected partner_id %d to be applied, got %d", sharedID, got)
	}
}

func TestWriteMany2oneAllowsClearingTargetWithoutCompanyID(t *testing.T) {
	ctx, pool, _, reg, orderModel, orderTable, _, _, companyA, _, _, partnerA, _ := setupCompanyIsolationTest(t)

	orderA := seedCompanyOrder(t, pool, orderTable, "Order A", companyA, partnerA)
	if err := Write(ctx, pool, reg, nil, nil, orderModel, orderTable, []int64{orderA}, map[string]interface{}{
		"partner_id": nil,
	}); err != nil {
		t.Fatalf("clearing a many2one target should succeed, got: %v", err)
	}

	if got := orderPartner(t, pool, orderTable, orderA); got != 0 {
		t.Fatalf("expected partner_id to be cleared, got %d", got)
	}
}

func TestWriteMany2oneSuperuserMayPointAcrossCompanies(t *testing.T) {
	ctx, pool, _, reg, orderModel, orderTable, _, _, companyA, _, _, _, partnerB := setupCompanyIsolationTest(t)
	ctx = security.WithSuperuser(ctx, true)

	orderA := seedCompanyOrder(t, pool, orderTable, "Order A", companyA, 0)
	if err := Write(ctx, pool, reg, nil, nil, orderModel, orderTable, []int64{orderA}, map[string]interface{}{
		"partner_id": partnerB,
	}); err != nil {
		t.Fatalf("superuser write of a cross-company partner should succeed, got: %v", err)
	}

	if got := orderPartner(t, pool, orderTable, orderA); got != partnerB {
		t.Fatalf("expected superuser partner_id %d to be applied, got %d", partnerB, got)
	}
}

func TestWriteMany2oneWithCompanyMoveAllowsMatchingTarget(t *testing.T) {
	ctx, pool, _, reg, orderModel, orderTable, _, _, companyA, companyB, userID, partnerA, partnerB := setupCompanyIsolationTest(t)
	grantBothCompanies(t, ctx, userID, companyA, companyB)

	orderA := seedCompanyOrder(t, pool, orderTable, "Order A", companyA, partnerA)

	// Moving the record to company B together with a company-B partner stays legal.
	if err := Write(ctx, pool, reg, nil, nil, orderModel, orderTable, []int64{orderA}, map[string]interface{}{
		"company_id": companyB,
		"partner_id": partnerB,
	}); err != nil {
		t.Fatalf("write that moves the record to a matching company/partner should succeed, got: %v", err)
	}

	if got := queryCompany(t, pool, orderTable, orderA); got != companyB {
		t.Fatalf("expected record company_id %d after move, got %d", companyB, got)
	}
	if got := orderPartner(t, pool, orderTable, orderA); got != partnerB {
		t.Fatalf("expected partner_id %d after move, got %d", partnerB, got)
	}
}

func TestWriteMany2oneWithCompanyMoveRejectsMismatchedTarget(t *testing.T) {
	ctx, pool, _, reg, orderModel, orderTable, _, _, companyA, companyB, userID, partnerA, _ := setupCompanyIsolationTest(t)
	grantBothCompanies(t, ctx, userID, companyA, companyB)

	orderA := seedCompanyOrder(t, pool, orderTable, "Order A", companyA, partnerA)

	err := Write(ctx, pool, reg, nil, nil, orderModel, orderTable, []int64{orderA}, map[string]interface{}{
		"company_id": companyB,
		"partner_id": partnerA, // partnerA belongs to company A, not the new company B
	})
	if err == nil {
		t.Fatal("expected a write moving the record to company B with a company-A partner to fail")
	}
	if !strings.Contains(err.Error(), "company mismatch") {
		t.Fatalf("expected company mismatch error, got: %v", err)
	}

	if got := orderPartner(t, pool, orderTable, orderA); got != partnerA {
		t.Fatalf("rejected write must not change partner_id, got %d want %d", got, partnerA)
	}
}
