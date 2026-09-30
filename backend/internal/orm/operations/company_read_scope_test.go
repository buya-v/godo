package operations

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/security"
)

// Direct reads by id must not bypass the company isolation that Search/Count/
// ReadGroup already enforce. A caller who knows the id of a cross-company
// record (REST GET /:model/:id, JSON-RPC read/web_read/name_get) must receive
// exactly what a scoped search would return: nothing for an out-of-scope id.
func TestReadScopedToCurrentCompanyMatchesSearch(t *testing.T) {
	ctx, pool, _, reg, _, _, partnerModel, partnerTable, companyA, _, _, partnerA, partnerB := setupCompanyIsolationTest(t)

	visible, err := Search(ctx, pool, partnerModel, partnerTable, dom.Domain{}, 0, 0, "")
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if !companyReadScopeContains(visible, partnerA) || companyReadScopeContains(visible, partnerB) {
		t.Fatalf("scoped search must surface only the company-A partner, got %v (A=%d B=%d)", visible, partnerA, partnerB)
	}

	if _, err := ReadOne(ctx, pool, reg, partnerModel, partnerTable, partnerA, nil); err != nil {
		t.Fatalf("read of own-company partner A (company %d) should succeed: %v", companyA, err)
	}

	if _, err := ReadOne(ctx, pool, reg, partnerModel, partnerTable, partnerB, nil); err == nil {
		t.Fatal("direct read of a company-B partner must not bypass company isolation")
	} else if !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected not-found for out-of-scope read, got: %v", err)
	}

	records, err := Read(ctx, pool, reg, partnerModel, partnerTable, []int64{partnerA, partnerB}, nil)
	if err != nil {
		t.Fatalf("batch read: %v", err)
	}
	if len(records) != 1 || extractRecordID(records[0]["company_id"]) != companyA {
		t.Fatalf("batch read must return only the company-A record, got %v", records)
	}
}

// A member of multiple companies is still confined to the environment company:
// switching the context to the other company is what unlocks its records.
func TestReadScopeFollowsEnvironmentCompanySwitch(t *testing.T) {
	ctx, pool, _, reg, _, _, partnerModel, partnerTable, companyA, companyB, userID, partnerA, partnerB := setupCompanyIsolationTest(t)
	grantBothCompanies(t, ctx, userID, companyA, companyB)

	// Environment company A: partner B is out of scope despite the membership.
	if _, err := ReadOne(ctx, pool, reg, partnerModel, partnerTable, partnerA, nil); err != nil {
		t.Fatalf("read of company-A partner under company-A env should succeed: %v", err)
	}
	if _, err := ReadOne(ctx, pool, reg, partnerModel, partnerTable, partnerB, nil); err == nil {
		t.Fatal("read of company-B partner under company-A env must be out of scope")
	}

	// Environment company B: the same user can now read partner B, and partner
	// A falls out of scope.
	ctxB := env.WithEnv(ctx, env.New(ctx, pool, userID).WithOrganisation(companyB))
	if _, err := ReadOne(ctxB, pool, reg, partnerModel, partnerTable, partnerB, nil); err != nil {
		t.Fatalf("read of company-B partner under company-B env should succeed: %v", err)
	}
	if _, err := ReadOne(ctxB, pool, reg, partnerModel, partnerTable, partnerA, nil); err == nil {
		t.Fatal("read of company-A partner under company-B env must be out of scope")
	}
}

// SEC-004: an explicit allowed_company_ids read scope (Environment.WithCompanyScope)
// widens a multi-company user's reads to every company in the list, not just the
// single environment company. Both a scoped search and a direct batch read must
// honour it, and the read must not merely return the environment company's rows.
func TestReadScopeAllowsEveryCompanyInExplicitScope(t *testing.T) {
	ctx, pool, _, reg, _, _, partnerModel, partnerTable, companyA, companyB, userID, partnerA, partnerB := setupCompanyIsolationTest(t)
	grantBothCompanies(t, ctx, userID, companyA, companyB)

	scoped := env.WithEnv(ctx, env.New(ctx, pool, userID).
		WithOrganisation(companyA).
		WithOrganisations([]int64{companyA, companyB}).
		WithOrganisationScope([]int64{companyA, companyB}))

	visible, err := Search(scoped, pool, partnerModel, partnerTable, dom.Domain{}, 0, 0, "")
	if err != nil {
		t.Fatalf("scoped search: %v", err)
	}
	if !companyReadScopeContains(visible, partnerA) || !companyReadScopeContains(visible, partnerB) {
		t.Fatalf("multi-company search scope = %v, want both A (%d) and B (%d)", visible, partnerA, partnerB)
	}

	records, err := Read(scoped, pool, reg, partnerModel, partnerTable, []int64{partnerA, partnerB}, nil)
	if err != nil {
		t.Fatalf("multi-company batch read: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("multi-company batch read returned %d records, want both companies' rows", len(records))
	}
}

// Superusers keep the same read-time company scope as searches do (they switch
// companies through the context). When no environment company is set, the read
// stays unscoped so global/bootstrap flows are unaffected.
func TestSuperuserReadRespectsEnvCompanyScope(t *testing.T) {
	ctx, pool, _, reg, _, _, partnerModel, partnerTable, _, _, _, partnerA, partnerB := setupCompanyIsolationTest(t)
	ctx = security.WithSuperuser(ctx, true)

	// Superuser in company-A context cannot read partner B by id.
	if _, err := ReadOne(ctx, pool, reg, partnerModel, partnerTable, partnerB, nil); err == nil {
		t.Fatal("superuser direct read of a cross-context company partner must stay scoped")
	} else if !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected not-found for out-of-scope superuser read, got: %v", err)
	}
	if _, err := ReadOne(ctx, pool, reg, partnerModel, partnerTable, partnerA, nil); err != nil {
		t.Fatalf("superuser read of in-context partner A should succeed: %v", err)
	}

	// Without an environment company there is nothing to scope against.
	unscoped := env.WithEnv(ctx, env.New(ctx, pool, 1))
	for _, want := range []int64{partnerA, partnerB} {
		if _, err := ReadOne(unscoped, pool, reg, partnerModel, partnerTable, want, nil); err != nil {
			t.Fatalf("unscoped superuser read of partner %d should succeed: %v", want, err)
		}
	}
}

func companyReadScopeContains(ids []int64, want int64) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

// The reference's multi-company rules admit a record with no company next to
// the caller's own company's records; a restricted user reads a shared
// contact. Search and a direct read must both surface it.
func TestSharedRecordVisibleToScopedSearchAndRead(t *testing.T) {
	ctx, pool, _, reg, _, _, partnerModel, partnerTable, _, _, _, partnerA, partnerB := setupCompanyIsolationTest(t)

	var shared int64
	if err := pool.QueryRow(ctx, "INSERT INTO "+partnerTable+" (name, company_id) VALUES ('Shared', NULL) RETURNING id").Scan(&shared); err != nil {
		t.Fatalf("seed shared partner: %v", err)
	}

	visible, err := Search(ctx, pool, partnerModel, partnerTable, dom.Domain{}, 0, 0, "")
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if !companyReadScopeContains(visible, partnerA) || !companyReadScopeContains(visible, shared) || companyReadScopeContains(visible, partnerB) {
		t.Fatalf("scoped search = %v, want partner A (%d) and the shared partner (%d) but not B (%d)", visible, partnerA, shared, partnerB)
	}
	if _, err := ReadOne(ctx, pool, reg, partnerModel, partnerTable, shared, nil); err != nil {
		t.Fatalf("read of the shared partner: %v", err)
	}
}

// A non-superuser's read always carries id, even when the requested field list
// does not name it; the field-access filter used to strip it.
func TestNonSuperuserReadKeepsID(t *testing.T) {
	ctx, pool, _, reg, _, _, partnerModel, partnerTable, _, _, _, partnerA, _ := setupCompanyIsolationTest(t)

	records, err := Read(ctx, pool, reg, partnerModel, partnerTable, []int64{partnerA}, []string{"name"})
	if err != nil || len(records) != 1 {
		t.Fatalf("read: %v (%d records)", err, len(records))
	}
	if id, ok := recordID(records[0]); !ok || id != partnerA {
		t.Fatalf("read with fields [name] returned %v, want id %d present", records[0], partnerA)
	}
}

// RequireReadable turns a withheld-but-existing record into the reference's
// AccessError, and leaves a fully returned read alone.
func TestRequireReadableReportsWithheldRecords(t *testing.T) {
	ctx, pool, _, reg, _, _, partnerModel, partnerTable, _, _, _, partnerA, partnerB := setupCompanyIsolationTest(t)

	ids := []int64{partnerA, partnerB}
	records, err := Read(ctx, pool, reg, partnerModel, partnerTable, ids, []string{"name"})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	err = RequireReadable(ctx, pool, partnerModel, partnerTable, ids, records)
	var classified *ClassifiedError
	if !errors.As(err, &classified) || classified.Class != OdooAccessError || !strings.Contains(err.Error(), fmt.Sprint(partnerB)) {
		t.Fatalf("got %v, want an AccessError naming partner B (%d)", err, partnerB)
	}

	own, err := Read(ctx, pool, reg, partnerModel, partnerTable, []int64{partnerA}, []string{"name"})
	if err != nil {
		t.Fatalf("read own: %v", err)
	}
	if err := RequireReadable(ctx, pool, partnerModel, partnerTable, []int64{partnerA}, own); err != nil {
		t.Fatalf("a fully returned read was refused: %v", err)
	}
	// An id that does not exist is not an access problem.
	if err := RequireReadable(ctx, pool, partnerModel, partnerTable, []int64{2147483000}, nil); err != nil {
		t.Fatalf("a missing id was reported as an access error: %v", err)
	}
}
