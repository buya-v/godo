package operations

import (
	"context"
	"errors"
	"testing"

	"github.com/buya-v/godo/internal/orm/env"
)

// ApplyAllowedCompanyScope is the ORM half of SEC-004: it validates a
// JSON-RPC context.allowed_company_ids against the caller's memberships and,
// when valid, records it as the environment's explicit read scope so a read
// answers for every company in the list rather than the single current one.
func TestApplyAllowedCompanyScopeSetsExplicitScope(t *testing.T) {
	ctx := context.Background()
	envObj := env.New(ctx, nil, 7).WithOrganisation(3).WithOrganisations([]int64{3, 4})
	ctx = env.WithEnv(ctx, envObj)

	scoped, err := ApplyAllowedOrganisationScope(ctx, []int64{4, 3})
	if err != nil {
		t.Fatalf("allowed companies must be accepted: %v", err)
	}
	got := mustEnv(t, scoped)
	scope := got.OrganisationScope()
	if len(scope) != 2 || scope[0] != 4 || scope[1] != 3 {
		t.Fatalf("CompanyScope = %v, want [4 3]", scope)
	}
	if got.Organisation() != 3 {
		t.Fatalf("the current company must be unchanged, got %d", got.Organisation())
	}
}

func TestApplyAllowedCompanyScopeRejectsForeignCompany(t *testing.T) {
	ctx := context.Background()
	ctx = env.WithEnv(ctx, env.New(ctx, nil, 7).WithOrganisation(3).WithOrganisations([]int64{3, 4}))

	_, err := ApplyAllowedOrganisationScope(ctx, []int64{3, 9})
	var classified *ClassifiedError
	if !errors.As(err, &classified) {
		t.Fatalf("expected a ClassifiedError, got %T: %v", err, err)
	}
	if classified.Class != OdooAccessError {
		t.Fatalf("class = %q, want %q", classified.Class, OdooAccessError)
	}
}

func TestApplyAllowedCompanyScopeSuperuserMayNameAnyCompany(t *testing.T) {
	ctx := context.Background()
	ctx = env.WithEnv(ctx, env.New(ctx, nil, 1).Sudo().WithOrganisation(3))

	scoped, err := ApplyAllowedOrganisationScope(ctx, []int64{3, 99})
	if err != nil {
		t.Fatalf("a superuser may name any company: %v", err)
	}
	scope := mustEnv(t, scoped).OrganisationScope()
	if len(scope) != 2 || scope[0] != 3 || scope[1] != 99 {
		t.Fatalf("CompanyScope = %v, want [3 99]", scope)
	}
}

func TestApplyAllowedCompanyScopeEmptyListLeavesContextAlone(t *testing.T) {
	ctx := context.Background()
	ctx = env.WithEnv(ctx, env.New(ctx, nil, 7).WithOrganisation(3))

	same, err := ApplyAllowedOrganisationScope(ctx, nil)
	if err != nil {
		t.Fatalf("an absent scope must not error: %v", err)
	}
	if scope := mustEnv(t, same).OrganisationScope(); scope != nil {
		t.Fatalf("CompanyScope = %v, want nil (single-company fallback still applies)", scope)
	}
}

func TestApplyAllowedCompanyScopeWithoutEnvironmentIsInert(t *testing.T) {
	ctx := context.Background()
	if _, err := ApplyAllowedOrganisationScope(ctx, []int64{1}); err != nil {
		t.Fatalf("no environment means nothing to scope: %v", err)
	}
}

func TestApplyAllowedCompanyScopeCopiesInput(t *testing.T) {
	ctx := context.Background()
	ctx = env.WithEnv(ctx, env.New(ctx, nil, 7).WithOrganisation(3).WithOrganisations([]int64{3, 4}))

	ids := []int64{3, 4}
	scoped, err := ApplyAllowedOrganisationScope(ctx, ids)
	if err != nil {
		t.Fatalf("scope: %v", err)
	}
	ids[0] = 99
	if scope := mustEnv(t, scoped).OrganisationScope(); scope[0] != 3 {
		t.Fatalf("mutating the caller's slice changed the scope: %v", scope)
	}
}

func mustEnv(t *testing.T, ctx context.Context) *env.Environment {
	t.Helper()
	envObj, ok := env.FromContext(ctx)
	if !ok || envObj == nil {
		t.Fatal("context lost its environment")
	}
	return envObj
}
