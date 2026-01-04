package security

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	dom "godo/internal/orm/domain"
	"godo/internal/testutil"
)

// recordRulesDomainTestCounter provides unique identifiers for test isolation
var recordRulesDomainTestCounter int64

// uniqueRRDModelName generates a unique model name for test isolation
func uniqueRRDModelName(prefix string) string {
	return fmt.Sprintf("%s.%d.%d", prefix, time.Now().UnixNano(), atomic.AddInt64(&recordRulesDomainTestCounter, 1))
}

// TestRecordRulesComplexDomain tests record rules with complex domain filtering
func TestRecordRulesComplexDomain(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	service := NewService(pool)
	modelName := uniqueRRDModelName("test.complex.domain")

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create test group
	var groupID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Complex Domain Group "+modelName, "Group for complex domain testing").Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create test group: %v", err)
	}

	// Assign user to group
	_, err = pool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (uid, gid)
		VALUES ($1, $2)
	`, userID, groupID)
	if err != nil {
		t.Fatalf("Failed to assign user to group: %v", err)
	}

	// Create model entry
	var modelID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO ir_model (model, name, state)
		VALUES ($1, $2, $3)
		RETURNING id
	`, modelName, "Test Model Complex Domain", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}

	// Create record rule with complex domain (AND conditions)
	ruleName := "Complex Domain Rule " + modelName
	complexDomain := `[["active", "=", true], ["state", "in", ["draft", "confirmed"]]]`
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_rule (name, model_id, domain, active, global)
		VALUES ($1, $2, $3, $4, $5)
	`, ruleName, modelID, complexDomain, true, false)
	if err != nil {
		t.Fatalf("Failed to create record rule: %v", err)
	}

	// Link rule to group
	var ruleID int64
	err = pool.QueryRow(ctx, `SELECT id FROM ir_rule WHERE name = $1`, ruleName).Scan(&ruleID)
	if err != nil {
		t.Fatalf("Failed to get rule ID: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO rule_group_rel (rule_id, group_id)
		VALUES ($1, $2)
	`, ruleID, groupID)
	if err != nil {
		t.Fatalf("Failed to link rule to group: %v", err)
	}

	// Load record rules
	err = service.LoadRecordRules(ctx)
	if err != nil {
		t.Fatalf("Failed to load record rules: %v", err)
	}

	// Apply record rules with empty base domain
	baseDomain := dom.Domain{}
	modifiedDomain, err := service.ApplyRecordRules(ctx, modelName, baseDomain, userID)
	if err != nil {
		t.Fatalf("Failed to apply record rules: %v", err)
	}

	// Domain should be modified
	if len(modifiedDomain) == 0 {
		t.Error("Complex domain record rule should modify domain")
	}
}

// TestRecordRulesDomainWithBaseDomain tests record rules with existing base domain
func TestRecordRulesDomainWithBaseDomain(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	service := NewService(pool)
	modelName := uniqueRRDModelName("test.base.domain")

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create test group
	var groupID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Base Domain Group "+modelName, "Group for base domain testing").Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create test group: %v", err)
	}

	// Assign user to group
	_, err = pool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (uid, gid)
		VALUES ($1, $2)
	`, userID, groupID)
	if err != nil {
		t.Fatalf("Failed to assign user to group: %v", err)
	}

	// Create model entry
	var modelID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO ir_model (model, name, state)
		VALUES ($1, $2, $3)
		RETURNING id
	`, modelName, "Test Model Base Domain", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}

	// Create record rule
	ruleName := "Base Domain Rule " + modelName
	ruleDomain := `[["active", "=", true]]`
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_rule (name, model_id, domain, active, global)
		VALUES ($1, $2, $3, $4, $5)
	`, ruleName, modelID, ruleDomain, true, false)
	if err != nil {
		t.Fatalf("Failed to create record rule: %v", err)
	}

	// Link rule to group
	var ruleID int64
	err = pool.QueryRow(ctx, `SELECT id FROM ir_rule WHERE name = $1`, ruleName).Scan(&ruleID)
	if err != nil {
		t.Fatalf("Failed to get rule ID: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO rule_group_rel (rule_id, group_id)
		VALUES ($1, $2)
	`, ruleID, groupID)
	if err != nil {
		t.Fatalf("Failed to link rule to group: %v", err)
	}

	// Load record rules
	err = service.LoadRecordRules(ctx)
	if err != nil {
		t.Fatalf("Failed to load record rules: %v", err)
	}

	// Apply record rules with base domain
	baseDomain := dom.Domain{[]interface{}{"name", "like", "test%"}}
	modifiedDomain, err := service.ApplyRecordRules(ctx, modelName, baseDomain, userID)
	if err != nil {
		t.Fatalf("Failed to apply record rules: %v", err)
	}

	// Domain should be modified (base domain AND rule domain)
	if len(modifiedDomain) == 0 {
		t.Error("Record rule should modify domain when base domain exists")
	}

	// The modified domain should contain both the base domain and rule domain
	if len(modifiedDomain) < len(baseDomain) {
		t.Error("Modified domain should contain base domain conditions")
	}
}

// TestRecordRulesMultipleGroups tests record rules with users in multiple groups
func TestRecordRulesMultipleGroups(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	service := NewService(pool)
	modelName := uniqueRRDModelName("test.multiple.groups")

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create two groups
	var group1ID, group2ID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Group 1 "+modelName, "First group").Scan(&group1ID)
	if err != nil {
		t.Fatalf("Failed to create group1: %v", err)
	}

	err = pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Group 2 "+modelName, "Second group").Scan(&group2ID)
	if err != nil {
		t.Fatalf("Failed to create group2: %v", err)
	}

	// Assign user to both groups
	_, err = pool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (uid, gid)
		VALUES ($1, $2), ($1, $3)
	`, userID, group1ID, group2ID)
	if err != nil {
		t.Fatalf("Failed to assign user to groups: %v", err)
	}

	// Create model entry
	var modelID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO ir_model (model, name, state)
		VALUES ($1, $2, $3)
		RETURNING id
	`, modelName, "Test Model Multiple Groups", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}

	// Create record rule for group1
	rule1Domain := `[["active", "=", true]]`
	var rule1ID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO ir_rule (name, model_id, domain, active, global)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, "Rule Group 1 "+modelName, modelID, rule1Domain, true, false).Scan(&rule1ID)
	if err != nil {
		t.Fatalf("Failed to create rule1: %v", err)
	}

	// Create record rule for group2
	rule2Domain := `[["state", "=", "draft"]]`
	var rule2ID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO ir_rule (name, model_id, domain, active, global)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, "Rule Group 2 "+modelName, modelID, rule2Domain, true, false).Scan(&rule2ID)
	if err != nil {
		t.Fatalf("Failed to create rule2: %v", err)
	}

	// Link rules to groups
	_, err = pool.Exec(ctx, `
		INSERT INTO rule_group_rel (rule_id, group_id)
		VALUES ($1, $2), ($3, $4)
	`, rule1ID, group1ID, rule2ID, group2ID)
	if err != nil {
		t.Fatalf("Failed to link rules to groups: %v", err)
	}

	// Load record rules
	err = service.LoadRecordRules(ctx)
	if err != nil {
		t.Fatalf("Failed to load record rules: %v", err)
	}

	// Apply record rules
	baseDomain := dom.Domain{}
	modifiedDomain, err := service.ApplyRecordRules(ctx, modelName, baseDomain, userID)
	if err != nil {
		t.Fatalf("Failed to apply record rules: %v", err)
	}

	// Domain should be modified (both rules should apply, combined with OR)
	if len(modifiedDomain) == 0 {
		t.Error("Multiple group rules should modify domain")
	}
}

// TestRecordRulesDomainOperators tests different domain operators in record rules
func TestRecordRulesDomainOperators(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	service := NewService(pool)
	modelName := uniqueRRDModelName("test.domain.operators")

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create test group
	var groupID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Domain Operators Group "+modelName, "Group for domain operators testing").Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create test group: %v", err)
	}

	// Assign user to group
	_, err = pool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (uid, gid)
		VALUES ($1, $2)
	`, userID, groupID)
	if err != nil {
		t.Fatalf("Failed to assign user to group: %v", err)
	}

	// Create model entry
	var modelID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO ir_model (model, name, state)
		VALUES ($1, $2, $3)
		RETURNING id
	`, modelName, "Test Model Domain Operators", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}

	// Test various domain operators
	testCases := []struct {
		name       string
		domain     string
		shouldWork bool
	}{
		{"Equal operator", `[["name", "=", "test"]]`, true},
		{"Not equal operator", `[["name", "!=", "excluded"]]`, true},
		{"Like operator", `[["name", "like", "test%"]]`, true},
		{"ILike operator", `[["name", "ilike", "TEST%"]]`, true},
		{"Greater than", `[["id", ">", 10]]`, true},
		{"Less than", `[["id", "<", 100]]`, true},
		{"In operator", `[["state", "in", ["draft", "confirmed"]]]`, true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Create record rule with specific domain
			ruleName := "Rule " + tc.name + " " + modelName
			var ruleID int64
			err := pool.QueryRow(ctx, `
				INSERT INTO ir_rule (name, model_id, domain, active, global)
				VALUES ($1, $2, $3, $4, $5)
				RETURNING id
			`, ruleName, modelID, tc.domain, true, false).Scan(&ruleID)
			if err != nil {
				t.Fatalf("Failed to create rule: %v", err)
			}

			// Link rule to group
			_, err = pool.Exec(ctx, `
				INSERT INTO rule_group_rel (rule_id, group_id)
				VALUES ($1, $2)
			`, ruleID, groupID)
			if err != nil {
				t.Fatalf("Failed to link rule to group: %v", err)
			}

			// Load record rules
			err = service.LoadRecordRules(ctx)
			if err != nil {
				t.Fatalf("Failed to load record rules: %v", err)
			}

			// Apply record rules
			baseDomain := dom.Domain{}
			modifiedDomain, err := service.ApplyRecordRules(ctx, modelName, baseDomain, userID)
			if err != nil {
				t.Fatalf("Failed to apply record rules: %v", err)
			}

			if tc.shouldWork && len(modifiedDomain) == 0 {
				t.Errorf("Record rule with %s should modify domain", tc.name)
			}

			// Clean up rule for next test case
			_, _ = pool.Exec(ctx, `DELETE FROM rule_group_rel WHERE rule_id = $1`, ruleID)
			_, _ = pool.Exec(ctx, `DELETE FROM ir_rule WHERE id = $1`, ruleID)
		})
	}
}

