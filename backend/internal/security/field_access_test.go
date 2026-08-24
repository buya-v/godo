package security

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/testutil"
)

// fieldAccessTestCounter provides unique identifiers for test isolation
var fieldAccessTestCounter int64

// uniqueFieldAccessModelName generates a unique model name for test isolation
func uniqueFieldAccessModelName(prefix string) string {
	return fmt.Sprintf("%s.%d.%d", prefix, time.Now().UnixNano(), atomic.AddInt64(&fieldAccessTestCounter, 1))
}

// ---------------------------------------------------------------------------
// Pure Unit Tests for FieldAccessChecker (in-memory, no DB required)
// ---------------------------------------------------------------------------

func TestFieldAccessChecker_Direct_BasicPermissions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	tests := []struct {
		name        string
		right       *FieldAccessRight
		userGroups  []string
		checkPerm   Permission
		wantAllowed bool
	}{
		{
			name: "Read allowed when Read perm true and group matches",
			right: &FieldAccessRight{
				Model: "res.partner", FieldName: "email", Group: "sales",
				Read: true, Write: false, Create: false, Active: true,
			},
			userGroups:  []string{"sales"},
			checkPerm:   PermRead,
			wantAllowed: true,
		},
		{
			name: "Write denied when Write perm false and group matches",
			right: &FieldAccessRight{
				Model: "res.partner", FieldName: "email", Group: "sales",
				Read: true, Write: false, Create: false, Active: true,
			},
			userGroups:  []string{"sales"},
			checkPerm:   PermWrite,
			wantAllowed: false,
		},
		{
			name: "Create denied when Create perm false and group matches",
			right: &FieldAccessRight{
				Model: "res.partner", FieldName: "email", Group: "sales",
				Read: true, Write: false, Create: false, Active: true,
			},
			userGroups:  []string{"sales"},
			checkPerm:   PermCreate,
			wantAllowed: false,
		},
		{
			name: "Write allowed when Write perm true and group matches",
			right: &FieldAccessRight{
				Model: "res.partner", FieldName: "phone", Group: "sales",
				Read: true, Write: true, Create: false, Active: true,
			},
			userGroups:  []string{"sales"},
			checkPerm:   PermWrite,
			wantAllowed: true,
		},
		{
			name: "Create allowed when Create perm true and group matches",
			right: &FieldAccessRight{
				Model: "res.partner", FieldName: "phone", Group: "sales",
				Read: true, Write: true, Create: true, Active: true,
			},
			userGroups:  []string{"sales"},
			checkPerm:   PermCreate,
			wantAllowed: true,
		},
		{
			name: "Read denied when user not in group",
			right: &FieldAccessRight{
				Model: "res.partner", FieldName: "salary", Group: "hr",
				Read: true, Write: true, Create: true, Active: true,
			},
			userGroups:  []string{"sales", "support"},
			checkPerm:   PermRead,
			wantAllowed: false,
		},
		{
			name: "Write denied when user not in group",
			right: &FieldAccessRight{
				Model: "res.partner", FieldName: "salary", Group: "hr",
				Read: true, Write: true, Create: true, Active: true,
			},
			userGroups:  []string{"sales"},
			checkPerm:   PermWrite,
			wantAllowed: false,
		},
		{
			name: "User with no groups is denied restricted field",
			right: &FieldAccessRight{
				Model: "res.partner", FieldName: "ssn", Group: "hr",
				Read: true, Write: false, Create: false, Active: true,
			},
			userGroups:  []string{},
			checkPerm:   PermRead,
			wantAllowed: false,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fac := NewFieldAccessChecker()
			fac.DefaultAllow = false
			fac.AddRight(tt.right)

			got, err := fac.Check(ctx, tt.right.Model, tt.right.FieldName, tt.checkPerm, 1, tt.userGroups)
			if err != nil {
				t.Fatalf("Check returned unexpected error: %v", err)
			}
			if got != tt.wantAllowed {
				t.Errorf("Check(%v) = %v, want %v", tt.checkPerm, got, tt.wantAllowed)
			}

			// Also verify helper methods
			switch tt.checkPerm {
			case PermRead:
				gotRead, err := fac.CheckRead(ctx, tt.right.Model, tt.right.FieldName, 1, tt.userGroups)
				if err != nil {
					t.Fatalf("CheckRead error: %v", err)
				}
				if gotRead != tt.wantAllowed {
					t.Errorf("CheckRead() = %v, want %v", gotRead, tt.wantAllowed)
				}
			case PermWrite:
				gotWrite, err := fac.CheckWrite(ctx, tt.right.Model, tt.right.FieldName, 1, tt.userGroups)
				if err != nil {
					t.Fatalf("CheckWrite error: %v", err)
				}
				if gotWrite != tt.wantAllowed {
					t.Errorf("CheckWrite() = %v, want %v", gotWrite, tt.wantAllowed)
				}
			case PermCreate:
				gotCreate, err := fac.CheckCreate(ctx, tt.right.Model, tt.right.FieldName, 1, tt.userGroups)
				if err != nil {
					t.Fatalf("CheckCreate error: %v", err)
				}
				if gotCreate != tt.wantAllowed {
					t.Errorf("CheckCreate() = %v, want %v", gotCreate, tt.wantAllowed)
				}
			}
		})
	}
}

func TestFieldAccessChecker_DefaultAllowPolicy(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("Model without any rules - DefaultAllow true allows all fields", func(t *testing.T) {
		t.Parallel()
		fac := NewFieldAccessChecker()
		fac.DefaultAllow = true

		// Check permission on unknown model
		for _, perm := range []Permission{PermRead, PermWrite, PermCreate} {
			allowed, err := fac.Check(ctx, "unknown.model", "some_field", perm, 1, []string{})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !allowed {
				t.Errorf("expected %v to be allowed under DefaultAllow=true", perm)
			}
		}

		allFields := []string{"field_a", "field_b", "field_c"}
		accessible, err := fac.GetAccessibleFields(ctx, "unknown.model", PermRead, 1, []string{}, allFields)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !reflect.DeepEqual(accessible, allFields) {
			t.Errorf("GetAccessibleFields = %v, want %v", accessible, allFields)
		}
	})

	t.Run("Model without any rules - DefaultAllow false denies all fields", func(t *testing.T) {
		t.Parallel()
		fac := NewFieldAccessChecker()
		fac.DefaultAllow = false

		for _, perm := range []Permission{PermRead, PermWrite, PermCreate} {
			allowed, err := fac.Check(ctx, "unknown.model", "some_field", perm, 1, []string{})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if allowed {
				t.Errorf("expected %v to be denied under DefaultAllow=false", perm)
			}
		}

		allFields := []string{"field_a", "field_b", "field_c"}
		accessible, err := fac.GetAccessibleFields(ctx, "unknown.model", PermRead, 1, []string{}, allFields)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(accessible) != 0 {
			t.Errorf("GetAccessibleFields = %v, want empty slice", accessible)
		}
	})

	t.Run("Model with rules for field_a only - field_b inherits DefaultAllow", func(t *testing.T) {
		t.Parallel()
		facAllow := NewFieldAccessChecker()
		facAllow.DefaultAllow = true
		facAllow.AddRight(&FieldAccessRight{
			Model: "res.partner", FieldName: "field_a", Group: "admin",
			Read: true, Write: true, Create: true, Active: true,
		})

		facDeny := NewFieldAccessChecker()
		facDeny.DefaultAllow = false
		facDeny.AddRight(&FieldAccessRight{
			Model: "res.partner", FieldName: "field_a", Group: "admin",
			Read: true, Write: true, Create: true, Active: true,
		})

		// For user with no groups checking unrestricted field_b:
		allowedUnderAllow, err := facAllow.CheckRead(ctx, "res.partner", "field_b", 1, []string{})
		if err != nil {
			t.Fatal(err)
		}
		if !allowedUnderAllow {
			t.Error("field_b without rules should be allowed when DefaultAllow=true")
		}

		allowedUnderDeny, err := facDeny.CheckRead(ctx, "res.partner", "field_b", 1, []string{})
		if err != nil {
			t.Fatal(err)
		}
		if allowedUnderDeny {
			t.Error("field_b without rules should be denied when DefaultAllow=false")
		}

		// Check GetAccessibleFields
		allFields := []string{"field_a", "field_b"}
		accessibleAllow, err := facAllow.GetAccessibleFields(ctx, "res.partner", PermRead, 1, []string{}, allFields)
		if err != nil {
			t.Fatal(err)
		}
		if len(accessibleAllow) != 1 || accessibleAllow[0] != "field_b" {
			t.Errorf("GetAccessibleFields with DefaultAllow=true got %v, want [field_b]", accessibleAllow)
		}

		accessibleDeny, err := facDeny.GetAccessibleFields(ctx, "res.partner", PermRead, 1, []string{}, allFields)
		if err != nil {
			t.Fatal(err)
		}
		if len(accessibleDeny) != 0 {
			t.Errorf("GetAccessibleFields with DefaultAllow=false got %v, want []", accessibleDeny)
		}
	})
}

func TestFieldAccessChecker_GlobalRules(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	fac := NewFieldAccessChecker()
	fac.DefaultAllow = false

	// Global rule (Group is empty string)
	fac.AddRight(&FieldAccessRight{
		Model:     "res.partner",
		FieldName: "public_note",
		Group:     "", // Global rule applies to everyone
		Read:      true,
		Write:     false,
		Create:    false,
		Active:    true,
	})

	// Add group-specific write permission
	fac.AddRight(&FieldAccessRight{
		Model:     "res.partner",
		FieldName: "public_note",
		Group:     "editors",
		Read:      true,
		Write:     true,
		Create:    true,
		Active:    true,
	})

	// User with no groups can read public_note via global rule, but cannot write
	canReadNoGroup, err := fac.CheckRead(ctx, "res.partner", "public_note", 1, []string{})
	if err != nil {
		t.Fatal(err)
	}
	if !canReadNoGroup {
		t.Error("User with no groups should be able to read field with global read rule")
	}

	canWriteNoGroup, err := fac.CheckWrite(ctx, "res.partner", "public_note", 1, []string{})
	if err != nil {
		t.Fatal(err)
	}
	if canWriteNoGroup {
		t.Error("User with no groups should NOT be able to write field with global read-only rule")
	}

	// User in editors group can read and write
	canReadEditor, err := fac.CheckRead(ctx, "res.partner", "public_note", 2, []string{"editors"})
	if err != nil {
		t.Fatal(err)
	}
	if !canReadEditor {
		t.Error("Editor should be able to read public_note")
	}

	canWriteEditor, err := fac.CheckWrite(ctx, "res.partner", "public_note", 2, []string{"editors"})
	if err != nil {
		t.Fatal(err)
	}
	if !canWriteEditor {
		t.Error("Editor should be able to write public_note")
	}
}

func TestFieldAccessChecker_InactiveRules(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	fac := NewFieldAccessChecker()
	fac.DefaultAllow = false

	// Inactive rule with full permissions
	fac.AddRight(&FieldAccessRight{
		Model:     "res.partner",
		FieldName: "tax_id",
		Group:     "accountants",
		Read:      true,
		Write:     true,
		Create:    true,
		Active:    false, // Inactive
	})

	// Inactive rule should be ignored
	canRead, err := fac.CheckRead(ctx, "res.partner", "tax_id", 1, []string{"accountants"})
	if err != nil {
		t.Fatal(err)
	}
	if canRead {
		t.Error("Inactive rule should not grant read permission")
	}

	canWrite, err := fac.CheckWrite(ctx, "res.partner", "tax_id", 1, []string{"accountants"})
	if err != nil {
		t.Fatal(err)
	}
	if canWrite {
		t.Error("Inactive rule should not grant write permission")
	}

	// Now add an active read-only rule
	fac.AddRight(&FieldAccessRight{
		Model:     "res.partner",
		FieldName: "tax_id",
		Group:     "accountants",
		Read:      true,
		Write:     false,
		Create:    false,
		Active:    true,
	})

	canReadActive, err := fac.CheckRead(ctx, "res.partner", "tax_id", 1, []string{"accountants"})
	if err != nil {
		t.Fatal(err)
	}
	if !canReadActive {
		t.Error("Active rule should grant read permission")
	}

	canWriteActive, err := fac.CheckWrite(ctx, "res.partner", "tax_id", 1, []string{"accountants"})
	if err != nil {
		t.Fatal(err)
	}
	if canWriteActive {
		t.Error("Write should still be denied since active rule has Write=false")
	}
}

func TestFieldAccessChecker_MultipleGroupsCombination(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	fac := NewFieldAccessChecker()
	fac.DefaultAllow = false

	// Group 1 (sales): Read=true, Write=false, Create=false
	fac.AddRight(&FieldAccessRight{
		Model:     "crm.lead",
		FieldName: "revenue",
		Group:     "sales",
		Read:      true,
		Write:     false,
		Create:    false,
		Active:    true,
	})

	// Group 2 (managers): Read=false, Write=true, Create=false
	fac.AddRight(&FieldAccessRight{
		Model:     "crm.lead",
		FieldName: "revenue",
		Group:     "managers",
		Read:      false,
		Write:     true,
		Create:    false,
		Active:    true,
	})

	// Group 3 (executives): Read=true, Write=true, Create=true
	fac.AddRight(&FieldAccessRight{
		Model:     "crm.lead",
		FieldName: "revenue",
		Group:     "executives",
		Read:      true,
		Write:     true,
		Create:    true,
		Active:    true,
	})

	testCases := []struct {
		name       string
		groups     []string
		wantRead   bool
		wantWrite  bool
		wantCreate bool
	}{
		{
			name:       "Sales only: Read only",
			groups:     []string{"sales"},
			wantRead:   true,
			wantWrite:  false,
			wantCreate: false,
		},
		{
			name:       "Managers only: Write only",
			groups:     []string{"managers"},
			wantRead:   false,
			wantWrite:  true,
			wantCreate: false,
		},
		{
			name:       "Sales + Managers combined: Read + Write (union)",
			groups:     []string{"sales", "managers"},
			wantRead:   true,
			wantWrite:  true,
			wantCreate: false,
		},
		{
			name:       "Executives only: Full access",
			groups:     []string{"executives"},
			wantRead:   true,
			wantWrite:  true,
			wantCreate: true,
		},
		{
			name:       "Other group: No access",
			groups:     []string{"marketing"},
			wantRead:   false,
			wantWrite:  false,
			wantCreate: false,
		},
		{
			name:       "No groups: No access",
			groups:     []string{},
			wantRead:   false,
			wantWrite:  false,
			wantCreate: false,
		},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			readAllowed, err := fac.CheckRead(ctx, "crm.lead", "revenue", 1, tc.groups)
			if err != nil {
				t.Fatalf("CheckRead error: %v", err)
			}
			if readAllowed != tc.wantRead {
				t.Errorf("CheckRead = %v, want %v", readAllowed, tc.wantRead)
			}

			writeAllowed, err := fac.CheckWrite(ctx, "crm.lead", "revenue", 1, tc.groups)
			if err != nil {
				t.Fatalf("CheckWrite error: %v", err)
			}
			if writeAllowed != tc.wantWrite {
				t.Errorf("CheckWrite = %v, want %v", writeAllowed, tc.wantWrite)
			}

			createAllowed, err := fac.CheckCreate(ctx, "crm.lead", "revenue", 1, tc.groups)
			if err != nil {
				t.Fatalf("CheckCreate error: %v", err)
			}
			if createAllowed != tc.wantCreate {
				t.Errorf("CheckCreate = %v, want %v", createAllowed, tc.wantCreate)
			}
		})
	}
}

func TestFieldAccessChecker_GetAccessibleFields(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	fac := NewFieldAccessChecker()
	fac.DefaultAllow = true

	// Setup rights on model "hr.employee"
	// 1. "name" has global read/write
	fac.AddRight(&FieldAccessRight{
		Model: "hr.employee", FieldName: "name", Group: "",
		Read: true, Write: true, Create: true, Active: true,
	})
	// 2. "salary" is HR read/write, Manager read-only
	fac.AddRight(&FieldAccessRight{
		Model: "hr.employee", FieldName: "salary", Group: "hr",
		Read: true, Write: true, Create: true, Active: true,
	})
	fac.AddRight(&FieldAccessRight{
		Model: "hr.employee", FieldName: "salary", Group: "managers",
		Read: true, Write: false, Create: false, Active: true,
	})
	// 3. "ssn" is HR read-only
	fac.AddRight(&FieldAccessRight{
		Model: "hr.employee", FieldName: "ssn", Group: "hr",
		Read: true, Write: false, Create: false, Active: true,
	})
	// 4. "notes" has no rules defined -> unrestricted (inherits DefaultAllow = true)

	allFields := []string{"name", "salary", "ssn", "notes"}

	tests := []struct {
		name       string
		permission Permission
		groups     []string
		wantFields []string
	}{
		{
			name:       "Employee (no groups) - Read",
			permission: PermRead,
			groups:     []string{},
			wantFields: []string{"name", "notes"},
		},
		{
			name:       "Employee (no groups) - Write",
			permission: PermWrite,
			groups:     []string{},
			wantFields: []string{"name", "notes"},
		},
		{
			name:       "Manager - Read",
			permission: PermRead,
			groups:     []string{"managers"},
			wantFields: []string{"name", "salary", "notes"},
		},
		{
			name:       "Manager - Write",
			permission: PermWrite,
			groups:     []string{"managers"},
			wantFields: []string{"name", "notes"},
		},
		{
			name:       "HR - Read",
			permission: PermRead,
			groups:     []string{"hr"},
			wantFields: []string{"name", "salary", "ssn", "notes"},
		},
		{
			name:       "HR - Write",
			permission: PermWrite,
			groups:     []string{"hr"},
			wantFields: []string{"name", "salary", "notes"},
		},
		{
			name:       "Empty allFields returns empty slice",
			permission: PermRead,
			groups:     []string{"hr"},
			wantFields: []string{},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			inputFields := allFields
			if len(tt.wantFields) == 0 && tt.name == "Empty allFields returns empty slice" {
				inputFields = []string{}
			}

			got, err := fac.GetAccessibleFields(ctx, "hr.employee", tt.permission, 1, tt.groups, inputFields)
			if err != nil {
				t.Fatalf("GetAccessibleFields error: %v", err)
			}

			// Sort both for comparison
			sort.Strings(got)
			sortedWant := make([]string, len(tt.wantFields))
			copy(sortedWant, tt.wantFields)
			sort.Strings(sortedWant)

			if !reflect.DeepEqual(got, sortedWant) {
				t.Errorf("GetAccessibleFields = %v, want %v", got, sortedWant)
			}
		})
	}
}

func TestFieldAccessChecker_UnsupportedPermission(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	fac := NewFieldAccessChecker()
	fac.DefaultAllow = false
	fac.AddRight(&FieldAccessRight{
		Model:     "res.partner",
		FieldName: "email",
		Group:     "sales",
		Read:      true,
		Write:     true,
		Create:    true,
		Active:    true,
	})

	// Field access checks do not support PermUnlink or custom permissions
	allowed, err := fac.Check(ctx, "res.partner", "email", PermUnlink, 1, []string{"sales"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if allowed {
		t.Error("PermUnlink should not be granted on field access check")
	}

	allowedCustom, err := fac.Check(ctx, "res.partner", "email", Permission("unknown"), 1, []string{"sales"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if allowedCustom {
		t.Error("Unknown permission should not be granted on field access check")
	}

	fields, err := fac.GetAccessibleFields(ctx, "res.partner", PermUnlink, 1, []string{"sales"}, []string{"email"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fields) != 0 {
		t.Errorf("PermUnlink should not match any field rights, got %v", fields)
	}
}

func TestFieldAccessChecker_ConcurrentAccess(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	fac := NewFieldAccessChecker()
	fac.DefaultAllow = true

	// Prepopulate some rights
	for i := 0; i < 10; i++ {
		fac.AddRight(&FieldAccessRight{
			Model:     "test.concurrency",
			FieldName: fmt.Sprintf("field_%d", i),
			Group:     "test_group",
			Read:      true,
			Write:     i%2 == 0,
			Create:    i%3 == 0,
			Active:    true,
		})
	}

	var wg sync.WaitGroup
	workers := 20
	iterations := 100

	// Concurrent readers and writers
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			for it := 0; it < iterations; it++ {
				fieldName := fmt.Sprintf("field_%d", it%10)

				// Concurrent read check
				_, _ = fac.CheckRead(ctx, "test.concurrency", fieldName, int64(workerID), []string{"test_group"})
				_, _ = fac.CheckWrite(ctx, "test.concurrency", fieldName, int64(workerID), []string{"test_group"})
				_, _ = fac.CheckCreate(ctx, "test.concurrency", fieldName, int64(workerID), []string{"test_group"})
				_, _ = fac.GetAccessibleFields(ctx, "test.concurrency", PermRead, int64(workerID), []string{"test_group"}, []string{"field_0", "field_1", "field_2"})

				// Occasional concurrent AddRight
				if it%10 == 0 {
					fac.AddRight(&FieldAccessRight{
						Model:     "test.concurrency",
						FieldName: fmt.Sprintf("dynamic_field_%d_%d", workerID, it),
						Group:     "dynamic_group",
						Read:      true,
						Write:     true,
						Active:    true,
					})
				}
			}
		}(w)
	}

	wg.Wait()
}

// ---------------------------------------------------------------------------
// Database Integration Tests for Service Field Access Methods
// ---------------------------------------------------------------------------

func TestFieldAccessChecker_Integration(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dbPool := testutil.SharedTestDB(t)

	partnerModel := uniqueFieldAccessModelName("res.partner")
	userModel := uniqueFieldAccessModelName("res.users")
	suffix := fmt.Sprintf("_%d", time.Now().UnixNano())

	// Create test models
	var partnerModelID, userModelID int64
	err := dbPool.QueryRow(ctx, `
		INSERT INTO ir_model (name, model, state) VALUES
		($1, $2, 'manual')
		RETURNING id
	`, "Partner "+suffix, partnerModel).Scan(&partnerModelID)
	if err != nil {
		t.Fatalf("Failed to create partner model: %v", err)
	}

	err = dbPool.QueryRow(ctx, `
		INSERT INTO ir_model (name, model, state) VALUES
		($1, $2, 'manual')
		RETURNING id
	`, "User "+suffix, userModel).Scan(&userModelID)
	if err != nil {
		t.Fatalf("Failed to create user model: %v", err)
	}

	// Create test groups with unique names
	var salesGroupID, supportGroupID int64
	err = dbPool.QueryRow(ctx, `
		INSERT INTO res_groups (name) VALUES ($1) RETURNING id
	`, "Sales"+suffix).Scan(&salesGroupID)
	if err != nil {
		t.Fatalf("Failed to create Sales group: %v", err)
	}

	err = dbPool.QueryRow(ctx, `
		INSERT INTO res_groups (name) VALUES ($1) RETURNING id
	`, "Support"+suffix).Scan(&supportGroupID)
	if err != nil {
		t.Fatalf("Failed to create Support group: %v", err)
	}

	// Create field-level access rights
	_, err = dbPool.Exec(ctx, `
		INSERT INTO ir_model_fields_access (model_id, field_name, group_id, perm_read, perm_write, perm_create, active)
		VALUES
		($1, 'email', $2, true, false, false, true),
		($1, 'phone', $2, true, true, true, true),
		($1, 'email', $3, false, false, false, true)
	`, partnerModelID, salesGroupID, supportGroupID)
	if err != nil {
		t.Fatalf("Failed to create field access rights: %v", err)
	}

	// Create security service and load field access rights
	service := NewService(dbPool)
	if err := service.LoadFieldAccessRights(ctx); err != nil {
		t.Fatalf("Failed to load field access rights: %v", err)
	}

	// Create a test user in Sales group
	testUserID := testutil.GetTestUserID(ctx, dbPool, t)

	// Add user to Sales group
	_, err = dbPool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (gid, uid)
		VALUES ($1, $2)
	`, salesGroupID, testUserID)
	if err != nil {
		t.Fatalf("Failed to add user to Sales group: %v", err)
	}

	// Test 1: Sales group can read email field
	hasAccess, err := service.CheckFieldAccess(ctx, partnerModel, "email", PermRead, testUserID)
	if err != nil {
		t.Fatalf("Failed to check field access: %v", err)
	}
	if !hasAccess {
		t.Error("Expected Sales group to have read access to email field")
	}

	// Test 2: Sales group cannot write email field
	hasAccess, err = service.CheckFieldAccess(ctx, partnerModel, "email", PermWrite, testUserID)
	if err != nil {
		t.Fatalf("Failed to check field access: %v", err)
	}
	if hasAccess {
		t.Error("Expected Sales group to NOT have write access to email field")
	}

	// Create another test user in Support group
	testUser2ID := testutil.GetTestUserID(ctx, dbPool, t)

	// Add user to Support group
	_, err = dbPool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (gid, uid)
		VALUES ($1, $2)
	`, supportGroupID, testUser2ID)
	if err != nil {
		t.Fatalf("Failed to add user to Support group: %v", err)
	}

	// Test 3: Support group cannot read email field
	hasAccess, err = service.CheckFieldAccess(ctx, partnerModel, "email", PermRead, testUser2ID)
	if err != nil {
		t.Fatalf("Failed to check field access: %v", err)
	}
	if hasAccess {
		t.Error("Expected Support group to NOT have read access to email field")
	}

	// Test 4: Sales group can read, write, and create phone field
	hasAccess, err = service.CheckFieldAccess(ctx, partnerModel, "phone", PermRead, testUserID)
	if err != nil {
		t.Fatalf("Failed to check field access: %v", err)
	}
	if !hasAccess {
		t.Error("Expected Sales group to have read access to phone field")
	}

	hasAccess, err = service.CheckFieldAccess(ctx, partnerModel, "phone", PermWrite, testUserID)
	if err != nil {
		t.Fatalf("Failed to check field access: %v", err)
	}
	if !hasAccess {
		t.Error("Expected Sales group to have write access to phone field")
	}

	hasAccess, err = service.CheckFieldAccess(ctx, partnerModel, "phone", PermCreate, testUserID)
	if err != nil {
		t.Fatalf("Failed to check field access: %v", err)
	}
	if !hasAccess {
		t.Error("Expected Sales group to have create access to phone field")
	}

	// Test 5: Field without restrictions should be accessible (default permissive in dev/test)
	hasAccess, err = service.CheckFieldAccess(ctx, partnerModel, "name", PermRead, testUserID)
	if err != nil {
		t.Fatalf("Failed to check field access: %v", err)
	}
	if !hasAccess {
		t.Error("Expected field without restrictions to be accessible")
	}

	// Test 6: Get accessible fields
	allFields := []string{"name", "email", "phone", "address"}
	accessibleFields, err := service.GetAccessibleFields(ctx, partnerModel, PermRead, testUserID, allFields)
	if err != nil {
		t.Fatalf("Failed to get accessible fields: %v", err)
	}

	expectedFields := map[string]bool{
		"name":    true,
		"email":   true,
		"phone":   true,
		"address": true, // No restriction, so accessible
	}

	for _, field := range accessibleFields {
		if !expectedFields[field] {
			t.Errorf("Unexpected accessible field: %s", field)
		}
		delete(expectedFields, field)
	}

	for field := range expectedFields {
		t.Errorf("Expected accessible field not found: %s", field)
	}
}

func TestFieldAccessWithSuperuser(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dbPool := testutil.SharedTestDB(t)

	service := NewService(dbPool)

	// Create a context with superuser flag
	superCtx := WithSuperuser(ctx, true)

	// Superuser should have access to all fields regardless of userID
	hasAccess, err := service.CheckFieldAccess(superCtx, "res.partner", "email", PermRead, 99999)
	if err != nil {
		t.Fatalf("Failed to check field access: %v", err)
	}
	if !hasAccess {
		t.Error("Expected superuser to have read access to all fields")
	}

	hasWriteAccess, err := service.CheckFieldAccess(superCtx, "res.partner", "email", PermWrite, 99999)
	if err != nil {
		t.Fatalf("Failed to check field access: %v", err)
	}
	if !hasWriteAccess {
		t.Error("Expected superuser to have write access to all fields")
	}

	allFields := []string{"id", "name", "email", "secret_field"}
	accessible, err := service.GetAccessibleFields(superCtx, "res.partner", PermRead, 99999, allFields)
	if err != nil {
		t.Fatalf("Failed to get accessible fields: %v", err)
	}
	if !reflect.DeepEqual(accessible, allFields) {
		t.Errorf("Expected superuser to receive all fields, got %v, want %v", accessible, allFields)
	}
}

func TestFieldAccessWithInvalidUser(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dbPool := testutil.SharedTestDB(t)

	service := NewService(dbPool)

	invalidUserIDs := []int64{0, -1, -999}
	for _, invalidUID := range invalidUserIDs {
		// CheckFieldAccess should deny invalid user ID
		hasAccess, err := service.CheckFieldAccess(ctx, "res.partner", "email", PermRead, invalidUID)
		if err != nil {
			t.Fatalf("Failed to check field access for invalid user %d: %v", invalidUID, err)
		}
		if hasAccess {
			t.Errorf("Expected invalid user %d to be denied field access", invalidUID)
		}

		// GetAccessibleFields should return empty slice for invalid user ID
		accessible, err := service.GetAccessibleFields(ctx, "res.partner", PermRead, invalidUID, []string{"name", "email"})
		if err != nil {
			t.Fatalf("Failed to get accessible fields for invalid user %d: %v", invalidUID, err)
		}
		if len(accessible) != 0 {
			t.Errorf("Expected empty accessible fields for invalid user %d, got %v", invalidUID, accessible)
		}
	}
}

func TestFieldAccess_ServiceReload(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dbPool := testutil.SharedTestDB(t)

	modelName := uniqueFieldAccessModelName("test.reload")
	suffix := fmt.Sprintf("_%d", time.Now().UnixNano())

	// Create model
	var modelID int64
	err := dbPool.QueryRow(ctx, `
		INSERT INTO ir_model (name, model, state) VALUES
		($1, $2, 'manual') RETURNING id
	`, "Reload "+suffix, modelName).Scan(&modelID)
	if err != nil {
		t.Fatalf("Failed to create model: %v", err)
	}

	// Create group
	var groupID int64
	err = dbPool.QueryRow(ctx, `
		INSERT INTO res_groups (name) VALUES ($1) RETURNING id
	`, "ReloadGroup"+suffix).Scan(&groupID)
	if err != nil {
		t.Fatalf("Failed to create group: %v", err)
	}

	// Create user in group
	userID := testutil.GetTestUserID(ctx, dbPool, t)
	_, err = dbPool.Exec(ctx, `
		INSERT INTO res_groups_users_rel (gid, uid) VALUES ($1, $2)
	`, groupID, userID)
	if err != nil {
		t.Fatalf("Failed to add user to group: %v", err)
	}

	// Initially: Field access right with read=true, write=false
	var rightID int64
	err = dbPool.QueryRow(ctx, `
		INSERT INTO ir_model_fields_access (model_id, field_name, group_id, perm_read, perm_write, perm_create, active)
		VALUES ($1, 'status', $2, true, false, false, true)
		RETURNING id
	`, modelID, groupID).Scan(&rightID)
	if err != nil {
		t.Fatalf("Failed to insert field access right: %v", err)
	}

	service := NewService(dbPool)
	if err := service.LoadFieldAccessRights(ctx); err != nil {
		t.Fatalf("Failed to load field access rights: %v", err)
	}

	// Verify initial state: read=true, write=false
	canRead, err := service.CheckFieldAccess(ctx, modelName, "status", PermRead, userID)
	if err != nil || !canRead {
		t.Fatalf("Expected read=true initially, got %v, err: %v", canRead, err)
	}
	canWrite, err := service.CheckFieldAccess(ctx, modelName, "status", PermWrite, userID)
	if err != nil || canWrite {
		t.Fatalf("Expected write=false initially, got %v, err: %v", canWrite, err)
	}

	// Update DB record to grant write permission
	_, err = dbPool.Exec(ctx, `
		UPDATE ir_model_fields_access
		SET perm_write = true
		WHERE id = $1
	`, rightID)
	if err != nil {
		t.Fatalf("Failed to update field access right: %v", err)
	}

	// Reload service
	if err := service.Reload(ctx); err != nil {
		t.Fatalf("Failed to reload service: %v", err)
	}

	// Verify updated state: write=true
	canWriteAfterReload, err := service.CheckFieldAccess(ctx, modelName, "status", PermWrite, userID)
	if err != nil {
		t.Fatalf("CheckFieldAccess error after reload: %v", err)
	}
	if !canWriteAfterReload {
		t.Error("Expected write=true after service reload")
	}
}

func TestFieldAccessChecker_NilSafety(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	var nilFac *FieldAccessChecker

	// Calling AddRight with nil receiver or nil right should not panic
	nilFac.AddRight(nil)
	nilFac.AddRight(&FieldAccessRight{Model: "m", FieldName: "f"})

	fac := NewFieldAccessChecker()
	fac.AddRight(nil)

	// Calling Clear, HasRules, GetRights on nil receiver
	nilFac.Clear()
	if nilFac.HasRules("m", "f") {
		t.Error("expected false for HasRules on nil receiver")
	}
	if nilFac.GetRights("m", "f") != nil {
		t.Error("expected nil for GetRights on nil receiver")
	}

	// Calling Check on nil receiver
	allowed, err := nilFac.Check(ctx, "m", "f", PermRead, 1, nil)
	if err != nil || allowed {
		t.Errorf("expected false, nil on nil receiver, got %v, %v", allowed, err)
	}

	// Calling GetAccessibleFields on nil receiver
	fields, err := nilFac.GetAccessibleFields(ctx, "m", PermRead, 1, nil, []string{"f"})
	if err != nil || fields != nil {
		t.Errorf("expected nil, nil on nil receiver, got %v, %v", fields, err)
	}

	// Uninitialized struct (rights == nil)
	uninitFac := &FieldAccessChecker{DefaultAllow: true}
	uninitFac.AddRight(&FieldAccessRight{Model: "m", FieldName: "f", Read: true, Active: true})
	allowedUninit, err := uninitFac.CheckRead(ctx, "m", "f", 1, nil)
	if err != nil || !allowedUninit {
		t.Errorf("expected true for uninit struct after AddRight, got %v, %v", allowedUninit, err)
	}

	uninitEmpty := &FieldAccessChecker{DefaultAllow: true}
	allowedEmpty, err := uninitEmpty.CheckRead(ctx, "m", "f", 1, nil)
	if err != nil || !allowedEmpty {
		t.Errorf("expected DefaultAllow=true for empty uninit struct, got %v, %v", allowedEmpty, err)
	}
	accFields, err := uninitEmpty.GetAccessibleFields(ctx, "m", PermRead, 1, nil, []string{"f"})
	if err != nil || len(accFields) != 1 {
		t.Errorf("expected [f] for empty uninit struct with DefaultAllow=true, got %v, %v", accFields, err)
	}
}

func TestFieldAccessChecker_Clear_HasRules_GetRights(t *testing.T) {
	t.Parallel()

	fac := NewFieldAccessChecker()
	fac.DefaultAllow = false

	if fac.HasRules("res.partner", "name") {
		t.Error("expected HasRules=false initially")
	}
	if rights := fac.GetRights("res.partner", "name"); rights != nil {
		t.Errorf("expected nil rights initially, got %v", rights)
	}

	right1 := &FieldAccessRight{
		Model:     "res.partner",
		FieldName: "name",
		Group:     "sales",
		Read:      true,
		Write:     true,
		Active:    true,
	}
	fac.AddRight(right1)

	if !fac.HasRules("res.partner", "name") {
		t.Error("expected HasRules=true after AddRight")
	}
	if fac.HasRules("res.partner", "other") {
		t.Error("expected HasRules=false for other field")
	}
	if fac.HasRules("other.model", "name") {
		t.Error("expected HasRules=false for other model")
	}

	rights := fac.GetRights("res.partner", "name")
	if len(rights) != 1 || rights[0].Group != "sales" {
		t.Errorf("unexpected rights returned: %v", rights)
	}

	// Verify mutating returned slice doesn't mutate internal slice
	rights[0] = nil
	freshRights := fac.GetRights("res.partner", "name")
	if len(freshRights) != 1 || freshRights[0] == nil {
		t.Error("expected fresh rights to remain intact")
	}

	// Test Clear
	fac.Clear()
	if fac.HasRules("res.partner", "name") {
		t.Error("expected HasRules=false after Clear()")
	}
	if fac.GetRights("res.partner", "name") != nil {
		t.Error("expected nil rights after Clear()")
	}
}


