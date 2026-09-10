package security

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/testutil"
)

// recordRulesTestCounter provides unique identifiers for test isolation
var recordRulesTestCounter int64

func TestApplyRecordRulesProducesParserCompatibleComposition(t *testing.T) {
	rc := NewRuleChecker()
	rc.AddRule(&RecordRule{
		Model:  "res.partner",
		Domain: dom.Domain{[]interface{}{"name", "=", "Scoped"}},
		Active: true,
		Global: true,
	})

	modified, err := rc.ApplyRules(context.Background(), "res.partner", dom.Domain{[]interface{}{"name", "=", "Scoped"}}, 2, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := dom.Parse(modified, "res_partner"); err != nil {
		t.Fatalf("composed record-rule domain must parse: %v", err)
	}
}

// uniqueRecordRulesModelName generates a unique model name for test isolation
func uniqueRecordRulesModelName(prefix string) string {
	return fmt.Sprintf("%s.%d.%d", prefix, time.Now().UnixNano(), atomic.AddInt64(&recordRulesTestCounter, 1))
}

func TestApplyRecordRules(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	service := NewService(pool)
	modelName := uniqueRecordRulesModelName("test.model")

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create test group
	var groupID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Test Group "+modelName, "Test group").Scan(&groupID)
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
	`, modelName, "Test Model", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}

	// Create record rule
	ruleName := "Test Rule " + modelName
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_rule (name, model_id, domain_force, active, global)
		VALUES ($1, $2, $3, $4, $5)
	`, ruleName, modelID, `[["active", "=", true]]`, true, false)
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

	// Apply record rules
	baseDomain := dom.Domain{}
	modifiedDomain, err := service.ApplyRecordRules(ctx, modelName, baseDomain, userID)
	if err != nil {
		t.Fatalf("Failed to apply record rules: %v", err)
	}

	// Domain should be modified
	if len(modifiedDomain) == 0 {
		t.Error("Record rule should modify domain")
	}
}

func TestApplyRecordRulesGlobal(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	service := NewService(pool)
	modelName := uniqueRecordRulesModelName("test.model2")

	// Create test user (no groups)
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create model entry
	var modelID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_model (model, name, state)
		VALUES ($1, $2, $3)
		RETURNING id
	`, modelName, "Test Model 2", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}

	// Create global record rule (applies to all users)
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_rule (name, model_id, domain_force, active, global)
		VALUES ($1, $2, $3, $4, $5)
	`, "Global Rule "+modelName, modelID, `[["active", "=", true]]`, true, true)
	if err != nil {
		t.Fatalf("Failed to create global record rule: %v", err)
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

	// Global rule should apply even without groups
	if len(modifiedDomain) == 0 {
		t.Error("Global record rule should modify domain")
	}
}

func TestApplyRecordRulesMultipleRules(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	service := NewService(pool)
	modelName := uniqueRecordRulesModelName("test.model3")

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create test group
	var groupID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Test Group "+modelName, "Test group").Scan(&groupID)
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
	`, modelName, "Test Model 3", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}

	// Create multiple record rules
	rule1Name := "Rule 1 " + modelName
	rule2Name := "Rule 2 " + modelName
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_rule (name, model_id, domain_force, active, global)
		VALUES
			($1, $2, $3, $4, $5),
			($6, $2, $7, $8, $9)
	`, rule1Name, modelID, `[["active", "=", true]]`, true, false,
		rule2Name, `[["state", "=", "draft"]]`, true, false)
	if err != nil {
		t.Fatalf("Failed to create record rules: %v", err)
	}

	// Link rules to group
	var rule1ID, rule2ID int64
	err = pool.QueryRow(ctx, `SELECT id FROM ir_rule WHERE name = $1`, rule1Name).Scan(&rule1ID)
	if err != nil {
		t.Fatalf("Failed to get rule 1 ID: %v", err)
	}

	err = pool.QueryRow(ctx, `SELECT id FROM ir_rule WHERE name = $1`, rule2Name).Scan(&rule2ID)
	if err != nil {
		t.Fatalf("Failed to get rule 2 ID: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO rule_group_rel (rule_id, group_id)
		VALUES ($1, $2), ($3, $2)
	`, rule1ID, groupID, rule2ID)
	if err != nil {
		t.Fatalf("Failed to link rules to group: %v", err)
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

	// Multiple rules should be combined with OR
	if len(modifiedDomain) == 0 {
		t.Error("Multiple record rules should modify domain")
	}
}

func TestApplyRecordRulesInactive(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	service := NewService(pool)
	modelName := uniqueRecordRulesModelName("test.model4")

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create test group
	var groupID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Test Group "+modelName, "Test group").Scan(&groupID)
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
	`, modelName, "Test Model 4", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}

	// Create inactive record rule
	ruleName := "Inactive Rule " + modelName
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_rule (name, model_id, domain_force, active, global)
		VALUES ($1, $2, $3, $4, $5)
	`, ruleName, modelID, `[["active", "=", true]]`, false, false)
	if err != nil {
		t.Fatalf("Failed to create inactive record rule: %v", err)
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

	// Apply record rules
	baseDomain := dom.Domain{}
	modifiedDomain, err := service.ApplyRecordRules(ctx, modelName, baseDomain, userID)
	if err != nil {
		t.Fatalf("Failed to apply record rules: %v", err)
	}

	// Inactive rule should not modify domain
	if len(modifiedDomain) != 0 {
		t.Error("Inactive record rule should not modify domain")
	}
}

func TestApplyRecordRulesSuperuser(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	service := NewService(pool)
	modelName := uniqueRecordRulesModelName("test.model5")

	// Create admin user (ID 1)
	userID := int64(1)

	// Create model entry
	var modelID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_model (model, name, state)
		VALUES ($1, $2, $3)
		RETURNING id
	`, modelName, "Test Model 5", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}

	// Create record rule
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_rule (name, model_id, domain_force, active, global)
		VALUES ($1, $2, $3, $4, $5)
	`, "Test Rule "+modelName, modelID, `[["active", "=", true]]`, true, false)
	if err != nil {
		t.Fatalf("Failed to create record rule: %v", err)
	}

	// Load record rules
	err = service.LoadRecordRules(ctx)
	if err != nil {
		t.Fatalf("Failed to load record rules: %v", err)
	}

	// Apply record rules (superuser should bypass)
	baseDomain := dom.Domain{}
	modifiedDomain, err := service.ApplyRecordRules(ctx, modelName, baseDomain, userID)
	if err != nil {
		t.Fatalf("Failed to apply record rules: %v", err)
	}

	// Superuser should get original domain (no modification)
	if len(modifiedDomain) != len(baseDomain) {
		t.Error("Superuser should bypass record rules")
	}
}

func TestApplyRecordRulesNoRules(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	service := NewService(pool)
	modelName := uniqueRecordRulesModelName("test.model6")

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create model entry
	var modelID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_model (model, name, state)
		VALUES ($1, $2, $3)
		RETURNING id
	`, modelName, "Test Model 6", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}

	// Load record rules (no rules defined)
	err = service.LoadRecordRules(ctx)
	if err != nil {
		t.Fatalf("Failed to load record rules: %v", err)
	}

	// Apply record rules
	baseDomain := dom.Domain{[]interface{}{"name", "=", "test"}}
	modifiedDomain, err := service.ApplyRecordRules(ctx, modelName, baseDomain, userID)
	if err != nil {
		t.Fatalf("Failed to apply record rules: %v", err)
	}

	// Domain should remain unchanged if no rules apply
	if len(modifiedDomain) != len(baseDomain) {
		t.Error("Domain should remain unchanged when no rules apply")
	}
}

func TestApplyRecordRulesWithBaseDomain(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	service := NewService(pool)
	modelName := uniqueRecordRulesModelName("test.model7")

	// Create test user
	userID := testutil.GetTestUserID(ctx, pool, t)

	// Create test group
	var groupID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment)
		VALUES ($1, $2)
		RETURNING id
	`, "Test Group "+modelName, "Test group").Scan(&groupID)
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
	`, modelName, "Test Model 7", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}

	// Create record rule
	ruleName := "Test Rule " + modelName
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_rule (name, model_id, domain_force, active, global)
		VALUES ($1, $2, $3, $4, $5)
	`, ruleName, modelID, `[["active", "=", true]]`, true, false)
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
	baseDomain := dom.Domain{[]interface{}{"name", "=", "test"}}
	modifiedDomain, err := service.ApplyRecordRules(ctx, modelName, baseDomain, userID)
	if err != nil {
		t.Fatalf("Failed to apply record rules: %v", err)
	}

	// Domain should be modified (base domain AND rule domain)
	if len(modifiedDomain) == 0 {
		t.Error("Record rule should modify domain when base domain exists")
	}
}

func TestLoadRecordRules(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	service := NewService(pool)
	modelName := uniqueRecordRulesModelName("test.model8")

	// Create model entry
	var modelID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_model (model, name, state)
		VALUES ($1, $2, $3)
		RETURNING id
	`, modelName, "Test Model 8", "manual").Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model entry: %v", err)
	}

	// Create global record rule
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_rule (name, model_id, domain_force, active, global)
		VALUES ($1, $2, $3, $4, $5)
	`, "Global Rule "+modelName, modelID, `[["active", "=", true]]`, true, true)
	if err != nil {
		t.Fatalf("Failed to create record rule: %v", err)
	}

	// Load record rules
	err = service.LoadRecordRules(ctx)
	if err != nil {
		t.Fatalf("Failed to load record rules: %v", err)
	}

	// Load should succeed without error
}
