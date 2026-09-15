package operations

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/security"
	"github.com/buya-v/godo/internal/testutil"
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

// TestRecordRulesEnforcedOnCreate is the SEC-002d create regression: the
// reference checks a newly created record against the caller's record rules, so
// a create that falls outside them must be refused with AccessError and must
// leave no row committed, while a create inside the rules commits. Create runs
// the check on the pool the caller bound, so the test drives it through a
// transaction exactly as the REST and JSON-RPC layers do.
func TestRecordRulesEnforcedOnCreate(t *testing.T) {
	ctx, pool, service, reg, orderModel, orderTable, _, _, _, _, userID, partnerA, _ := setupCompanyIsolationTest(t)

	base := context.Background()
	suffix := fmt.Sprintf("%d_%d", os.Getpid(), time.Now().UnixNano())
	allowedName := "zq7_allowed_" + suffix
	deniedName := "zq7_denied_" + suffix

	var modelID, groupID, ruleID int64
	if err := pool.QueryRow(base, "SELECT id FROM ir_model WHERE model = $1", orderModel).Scan(&modelID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(base, "SELECT gid FROM res_groups_users_rel WHERE uid = $1", userID).Scan(&groupID); err != nil {
		t.Fatal(err)
	}
	ruleDomain := fmt.Sprintf(`[["name", "=", "%s"]]`, allowedName)
	if err := pool.QueryRow(base,
		"INSERT INTO ir_rule (name, model_id, domain_force, groups, active, global) VALUES ($1,$2,$3,$4,TRUE,FALSE) RETURNING id",
		"SEC-002d create test", modelID, ruleDomain, []int32{int32(groupID)}).Scan(&ruleID); err != nil {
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

	createInTx := func(values map[string]interface{}) error {
		tx, err := pool.BeginTx(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if _, err := Create(ctx, tx.Pool(), reg, nil, nil, orderModel, orderTable, values); err != nil {
			return err
		}
		return tx.Commit()
	}

	// A create outside the rule is refused and leaves no committed row.
	err := createInTx(map[string]interface{}{"name": deniedName, "partner_id": partnerA})
	if err == nil {
		t.Fatal("create outside rules: expected AccessError, got nil")
	}
	requireAccessError("create outside rules", err)
	var count int
	if err := pool.QueryRow(base, fmt.Sprintf("SELECT count(*) FROM %s WHERE name = $1", orderTable), deniedName).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("refused create left %d rows, want 0", count)
	}

	// A create inside the rule commits normally.
	if err := createInTx(map[string]interface{}{"name": allowedName, "partner_id": partnerA}); err != nil {
		t.Fatalf("create inside rules: %v", err)
	}
	if err := pool.QueryRow(base, fmt.Sprintf("SELECT count(*) FROM %s WHERE name = $1", orderTable), allowedName).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("allowed create committed %d rows, want 1", count)
	}
}

// TestRequireRecordRulesNoQueryForModelWithoutRules is the SEC-002d fast-path
// regression: RequireRecordRules must return before any query when the model
// carries no applicable rule, so a non-superuser Read/Write/Unlink on a model
// with no ir.rule does not pay the existence and rule-evaluation queries.
func TestRequireRecordRulesNoQueryForModelWithoutRules(t *testing.T) {
	var mu sync.Mutex
	var queries []string
	pool := testutil.SharedTestDBWithQueryObserver(t, func(sql string) {
		mu.Lock()
		queries = append(queries, sql)
		mu.Unlock()
	})
	base := context.Background()

	service := security.NewService(pool)
	if err := service.LoadRecordRules(base); err != nil {
		t.Fatal(err)
	}

	suffix := fmt.Sprintf("%d_%d", os.Getpid(), time.Now().UnixNano())
	model := "x.norule_" + suffix
	table := "x_norule_" + suffix

	var userID int64
	if err := pool.QueryRow(base,
		"INSERT INTO res_users (name, login, password, active, is_superuser, company_id, lang, tz) SELECT $1, $2, 'x', TRUE, FALSE, id, 'en_US', 'UTC' FROM res_company ORDER BY id LIMIT 1 RETURNING id",
		"ZQ7 no-rule user", "zq7_norule_"+suffix).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM res_users WHERE id = $1", userID)
	})

	// A real table makes the count meaningful: without the fast path
	// RequireRecordRules runs the existence query (and, when the id exists, the
	// id-only rule-scoped SELECT as well) against this table.
	if _, err := pool.Exec(base, fmt.Sprintf("CREATE TABLE %s (id SERIAL PRIMARY KEY)", table)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", table))
	})

	ctx := security.WithSecurityService(base, service)
	ctx = security.WithUserID(ctx, userID)

	mu.Lock()
	queries = nil
	mu.Unlock()
	if err := RequireRecordRules(ctx, pool, model, table, []int64{1}); err != nil {
		t.Fatalf("RequireRecordRules for a model with no rule: %v", err)
	}
	mu.Lock()
	got := len(queries)
	mu.Unlock()
	if got != 0 {
		t.Fatalf("RequireRecordRules issued %d queries for a model with no rule: %v", got, queries)
	}
}
