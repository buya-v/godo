package operations

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/buya-v/godo/internal/security"
)

// These tests exercise the two-company adversarial flow at the ORM boundary: a
// non-superuser member of companyA who already knows the id of a company-B
// (or shared/NULL) record must still be confined to their membership set when
// mutating the record directly, without first going through a scoped read.

func TestWriteRejectsCrossCompanyTarget(t *testing.T) {
	ctx, pool, _, reg, _, _, partnerModel, partnerTable, _, companyB, _, _, partnerB := setupCompanyIsolationTest(t)

	err := Write(ctx, pool, reg, nil, nil, partnerModel, partnerTable, []int64{partnerB}, map[string]interface{}{"name": "Hijacked"})
	if err == nil {
		t.Fatalf("expected write to a company-B partner (company %d outside membership) to fail", companyB)
	}
	if !strings.Contains(err.Error(), "access denied: company") {
		t.Fatalf("expected company membership error, got: %v", err)
	}

	// The rejected write must not have modified the record.
	var name string
	if err := pool.QueryRow(context.Background(), fmt.Sprintf("SELECT name FROM %s WHERE id = $1", partnerTable), partnerB).Scan(&name); err != nil {
		t.Fatalf("query partner: %v", err)
	}
	if name != "Partner B" {
		t.Fatalf("cross-company write must not modify the record, got name %q", name)
	}
}

func TestWriteAllowsOwnCompanyAndSharedTarget(t *testing.T) {
	ctx, pool, _, reg, _, _, partnerModel, partnerTable, _, _, _, partnerA, _ := setupCompanyIsolationTest(t)

	if err := Write(ctx, pool, reg, nil, nil, partnerModel, partnerTable, []int64{partnerA}, map[string]interface{}{"name": "Partner A Updated"}); err != nil {
		t.Fatalf("write to an own-company partner should succeed, got: %v", err)
	}

	// A shared/neutral record (company_id NULL) is exempt from membership scoping.
	var sharedID int64
	if err := pool.QueryRow(context.Background(), fmt.Sprintf("INSERT INTO %s (name, company_id) VALUES ($1, NULL) RETURNING id", partnerTable), "Shared Partner").Scan(&sharedID); err != nil {
		t.Fatalf("seed shared partner: %v", err)
	}
	if err := Write(ctx, pool, reg, nil, nil, partnerModel, partnerTable, []int64{sharedID}, map[string]interface{}{"name": "Shared Updated"}); err != nil {
		t.Fatalf("write to a shared (NULL-company) partner should succeed, got: %v", err)
	}

	var name string
	if err := pool.QueryRow(context.Background(), fmt.Sprintf("SELECT name FROM %s WHERE id = $1", partnerTable), partnerA).Scan(&name); err != nil {
		t.Fatalf("query partner A: %v", err)
	}
	if name != "Partner A Updated" {
		t.Fatalf("expected own-company write to be applied, got name %q", name)
	}
}

func TestWriteAllowsTargetInAnyAllowedCompany(t *testing.T) {
	ctx, pool, _, reg, _, _, partnerModel, partnerTable, companyA, companyB, userID, _, partnerB := setupCompanyIsolationTest(t)
	grantBothCompanies(t, ctx, userID, companyA, companyB)

	if err := Write(ctx, pool, reg, nil, nil, partnerModel, partnerTable, []int64{partnerB}, map[string]interface{}{"name": "Partner B Updated"}); err != nil {
		t.Fatalf("write to a partner of any explicitly allowed company should succeed, got: %v", err)
	}

	var name string
	if err := pool.QueryRow(context.Background(), fmt.Sprintf("SELECT name FROM %s WHERE id = $1", partnerTable), partnerB).Scan(&name); err != nil {
		t.Fatalf("query partner B: %v", err)
	}
	if name != "Partner B Updated" {
		t.Fatalf("expected multi-company member write to be applied, got name %q", name)
	}
}

func TestUnlinkRejectsCrossCompanyTarget(t *testing.T) {
	ctx, pool, _, reg, _, _, partnerModel, partnerTable, _, companyB, _, _, partnerB := setupCompanyIsolationTest(t)

	err := Unlink(ctx, pool, reg, nil, partnerModel, partnerTable, []int64{partnerB})
	if err == nil {
		t.Fatalf("expected unlink of a company-B partner (company %d outside membership) to fail", companyB)
	}
	if !strings.Contains(err.Error(), "access denied: company") {
		t.Fatalf("expected company membership error, got: %v", err)
	}

	// The rejected unlink must not have removed the record.
	var count int
	if err := pool.QueryRow(context.Background(), fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE id = $1", partnerTable), partnerB).Scan(&count); err != nil {
		t.Fatalf("count partner B: %v", err)
	}
	if count != 1 {
		t.Fatalf("cross-company unlink must not delete the record, %d rows remain", count)
	}
}

func TestUnlinkAllowsOwnCompanyAndSharedTarget(t *testing.T) {
	ctx, pool, _, reg, _, _, partnerModel, partnerTable, _, _, _, partnerA, _ := setupCompanyIsolationTest(t)

	var sharedID int64
	if err := pool.QueryRow(context.Background(), fmt.Sprintf("INSERT INTO %s (name, company_id) VALUES ($1, NULL) RETURNING id", partnerTable), "Shared Partner").Scan(&sharedID); err != nil {
		t.Fatalf("seed shared partner: %v", err)
	}

	if err := Unlink(ctx, pool, reg, nil, partnerModel, partnerTable, []int64{partnerA}); err != nil {
		t.Fatalf("unlink of an own-company partner should succeed, got: %v", err)
	}
	if err := Unlink(ctx, pool, reg, nil, partnerModel, partnerTable, []int64{sharedID}); err != nil {
		t.Fatalf("unlink of a shared (NULL-company) partner should succeed, got: %v", err)
	}

	var count int
	if err := pool.QueryRow(context.Background(), fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE id IN ($1, $2)", partnerTable), partnerA, sharedID).Scan(&count); err != nil {
		t.Fatalf("count removed partners: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected own-company and shared unlinks to delete the records, %d remain", count)
	}
}

func TestWriteAndUnlinkAllowSuperuserCrossCompany(t *testing.T) {
	ctx, pool, _, reg, _, _, partnerModel, partnerTable, _, _, _, _, partnerB := setupCompanyIsolationTest(t)
	ctx = security.WithSuperuser(ctx, true)

	if err := Write(ctx, pool, reg, nil, nil, partnerModel, partnerTable, []int64{partnerB}, map[string]interface{}{"name": "Super Updated"}); err != nil {
		t.Fatalf("superuser write to a cross-company partner should succeed, got: %v", err)
	}
	if err := Unlink(ctx, pool, reg, nil, partnerModel, partnerTable, []int64{partnerB}); err != nil {
		t.Fatalf("superuser unlink of a cross-company partner should succeed, got: %v", err)
	}

	var count int
	if err := pool.QueryRow(context.Background(), fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE id = $1", partnerTable), partnerB).Scan(&count); err != nil {
		t.Fatalf("count partner B: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected superuser unlink to delete the cross-company record, %d rows remain", count)
	}
}
