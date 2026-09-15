package operations

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/buya-v/godo/internal/security"
)

// TestRecordRulesEnforcedOnReadWriteUnlink is the SEC-002c regression: a rule
// that hides a record from a group must refuse the by-id Read, Write and Unlink
// paths, not only Search/Count/ReadGroup. It keeps the company scope untouched
// (the fixture's user and records share companyA) and checks the superuser
// exemption, matching RequireModelAccess.
func TestRecordRulesEnforcedOnReadWriteUnlink(t *testing.T) {
	ctx, pool, service, reg, orderModel, orderTable, _, _, companyA, _, userID, partnerA, partnerB := setupCompanyIsolationTest(t)

	base := context.Background()
	var visibleID, hiddenID int64
	if err := pool.QueryRow(base,
		fmt.Sprintf("INSERT INTO %s (name, company_id, partner_id) VALUES ('visible', $1, $2) RETURNING id", orderTable), companyA, partnerA).Scan(&visibleID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(base,
		fmt.Sprintf("INSERT INTO %s (name, company_id, partner_id) VALUES ('hidden', $1, $2) RETURNING id", orderTable), companyA, partnerB).Scan(&hiddenID); err != nil {
		t.Fatal(err)
	}

	var modelID, groupID, ruleID int64
	if err := pool.QueryRow(base, "SELECT id FROM ir_model WHERE model = $1", orderModel).Scan(&modelID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(base, "SELECT gid FROM res_groups_users_rel WHERE uid = $1", userID).Scan(&groupID); err != nil {
		t.Fatal(err)
	}
	ruleDomain := fmt.Sprintf(`[["partner_id", "=", %d]]`, partnerA)
	if err := pool.QueryRow(base,
		"INSERT INTO ir_rule (name, model_id, domain_force, groups, active, global) VALUES ($1,$2,$3,$4,TRUE,FALSE) RETURNING id",
		"SEC-002c hidden test", modelID, ruleDomain, []int32{int32(groupID)}).Scan(&ruleID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(base, "INSERT INTO rule_group_rel (rule_id, group_id) VALUES ($1, $2)", ruleID, groupID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM ir_rule WHERE id = $1", ruleID)
	})
	if err := service.LoadRecordRules(base); err != nil {
		t.Fatal(err)
	}

	requireAccessError := func(label string, err error) {
		t.Helper()
		var classified *ClassifiedError
		if !errors.As(err, &classified) || classified.Class != OdooAccessError {
			t.Fatalf("%s: expected %s, got %T %v", label, OdooAccessError, err, err)
		}
	}

	// A hidden id is refused on read.
	if _, err := Read(ctx, pool, reg, orderModel, orderTable, []int64{hiddenID}, []string{"name"}); err == nil {
		t.Fatal("read hidden: expected AccessError, got nil")
	} else {
		requireAccessError("read hidden", err)
	}

	// A hidden id is refused on write and the row is untouched.
	if err := Write(ctx, pool, reg, nil, nil, orderModel, orderTable, []int64{hiddenID}, map[string]interface{}{"name": "changed"}); err == nil {
		t.Fatal("write hidden: expected AccessError, got nil")
	} else {
		requireAccessError("write hidden", err)
	}
	var name string
	if err := pool.QueryRow(base, fmt.Sprintf("SELECT name FROM %s WHERE id = $1", orderTable), hiddenID).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "hidden" {
		t.Fatalf("hidden row was modified to %q by a refused write", name)
	}

	// A hidden id is refused on unlink and the row survives.
	if err := Unlink(ctx, pool, reg, nil, orderModel, orderTable, []int64{hiddenID}); err == nil {
		t.Fatal("unlink hidden: expected AccessError, got nil")
	} else {
		requireAccessError("unlink hidden", err)
	}
	var count int
	if err := pool.QueryRow(base, fmt.Sprintf("SELECT count(*) FROM %s WHERE id = $1", orderTable), hiddenID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("hidden row count = %d after a refused unlink, want 1", count)
	}

	// A visible id is read, written and unlinked normally.
	rows, err := Read(ctx, pool, reg, orderModel, orderTable, []int64{visibleID}, []string{"name"})
	if err != nil {
		t.Fatalf("read visible: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("read visible returned %d rows, want 1", len(rows))
	}
	if err := Write(ctx, pool, reg, nil, nil, orderModel, orderTable, []int64{visibleID}, map[string]interface{}{"name": "visible2"}); err != nil {
		t.Fatalf("write visible: %v", err)
	}
	if err := Unlink(ctx, pool, reg, nil, orderModel, orderTable, []int64{visibleID}); err != nil {
		t.Fatalf("unlink visible: %v", err)
	}

	// The superuser exemption matches RequireModelAccess: the rule is bypassed.
	suCtx := security.WithSuperuser(ctx, true)
	if _, err := Read(suCtx, pool, reg, orderModel, orderTable, []int64{hiddenID}, []string{"name"}); err != nil {
		t.Fatalf("superuser read hidden: %v", err)
	}
	if err := Write(suCtx, pool, reg, nil, nil, orderModel, orderTable, []int64{hiddenID}, map[string]interface{}{"name": "hidden2"}); err != nil {
		t.Fatalf("superuser write hidden: %v", err)
	}
	if err := Unlink(suCtx, pool, reg, nil, orderModel, orderTable, []int64{hiddenID}); err != nil {
		t.Fatalf("superuser unlink hidden: %v", err)
	}
}
