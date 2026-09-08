package operations

import (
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
	ctxB := env.WithEnv(ctx, env.New(ctx, pool, userID).WithCompany(companyB))
	if _, err := ReadOne(ctxB, pool, reg, partnerModel, partnerTable, partnerB, nil); err != nil {
		t.Fatalf("read of company-B partner under company-B env should succeed: %v", err)
	}
	if _, err := ReadOne(ctxB, pool, reg, partnerModel, partnerTable, partnerA, nil); err == nil {
		t.Fatal("read of company-A partner under company-B env must be out of scope")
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
