package security

import (
	"context"
	"sync"

	"github.com/buya-v/godo/internal/config"
)

// FieldAccessRight represents a field-level access right
type FieldAccessRight struct {
	ID        int64
	Model     string
	FieldName string
	Group     string
	Read      bool
	Write     bool
	Create    bool
	Active    bool
}

// FieldAccessChecker checks field-level access rights
type FieldAccessChecker struct {
	rights       map[string]map[string][]*FieldAccessRight // model -> field -> rights
	DefaultAllow bool                                      // Decides a field with no rows; see FieldAccessDefaultAllow
	mu           sync.RWMutex
}

// FieldAccessDefaultAllow returns the configured policy for a field that has
// no ir.model.fields.access row: config.Security.FieldAccessDefaultAllow
// (security.field_access_default_allow / FIELD_ACCESS_DEFAULT_ALLOW). The
// owner's default (2026-12-08) is true in every mode -- allow unless
// restricted: such a field is accessible whenever the model ACL allows the
// model, and rows restrict. Development mode does not change it. Before a
// config is loaded (unit tests) the owner's default applies.
func FieldAccessDefaultAllow() bool {
	if cfg := config.GetOrNil(); cfg != nil {
		return cfg.Security.FieldAccessDefaultAllow
	}
	return true
}

// NewFieldAccessChecker creates an empty field access checker with the
// configured default policy (FieldAccessDefaultAllow). Every checker the
// security service builds -- NewService, LoadFieldAccessRights, Reload -- comes
// from here, so no load path can substitute another default.
func NewFieldAccessChecker() *FieldAccessChecker {
	return &FieldAccessChecker{
		rights:       make(map[string]map[string][]*FieldAccessRight),
		DefaultAllow: FieldAccessDefaultAllow(),
	}
}

// AddRight adds a field access right
func (fac *FieldAccessChecker) AddRight(right *FieldAccessRight) {
	if fac == nil || right == nil {
		return
	}
	fac.mu.Lock()
	defer fac.mu.Unlock()

	if fac.rights == nil {
		fac.rights = make(map[string]map[string][]*FieldAccessRight)
	}
	if fac.rights[right.Model] == nil {
		fac.rights[right.Model] = make(map[string][]*FieldAccessRight)
	}
	if fac.rights[right.Model][right.FieldName] == nil {
		fac.rights[right.Model][right.FieldName] = []*FieldAccessRight{}
	}
	fac.rights[right.Model][right.FieldName] = append(fac.rights[right.Model][right.FieldName], right)
}

// Clear clears all registered field access rights
func (fac *FieldAccessChecker) Clear() {
	if fac == nil {
		return
	}
	fac.mu.Lock()
	defer fac.mu.Unlock()
	fac.rights = make(map[string]map[string][]*FieldAccessRight)
}

// HasRules returns true if any field access rules exist for the model and field
func (fac *FieldAccessChecker) HasRules(model string, fieldName string) bool {
	if fac == nil {
		return false
	}
	fac.mu.RLock()
	defer fac.mu.RUnlock()

	if fac.rights == nil {
		return false
	}
	modelRights, modelExists := fac.rights[model]
	if !modelExists {
		return false
	}
	fieldRights, fieldExists := modelRights[fieldName]
	return fieldExists && len(fieldRights) > 0
}

// GetRights returns a copy of all rights for the given model and field
func (fac *FieldAccessChecker) GetRights(model string, fieldName string) []*FieldAccessRight {
	if fac == nil {
		return nil
	}
	fac.mu.RLock()
	defer fac.mu.RUnlock()

	if fac.rights == nil {
		return nil
	}
	modelRights, modelExists := fac.rights[model]
	if !modelExists {
		return nil
	}
	fieldRights, fieldExists := modelRights[fieldName]
	if !fieldExists {
		return nil
	}
	result := make([]*FieldAccessRight, len(fieldRights))
	copy(result, fieldRights)
	return result
}

// Check checks if a user has permission on a field
func (fac *FieldAccessChecker) Check(ctx context.Context, model string, fieldName string, permission Permission, userID int64, groups []string) (bool, error) {
	if fac == nil {
		return false, nil
	}
	fac.mu.RLock()
	defer fac.mu.RUnlock()

	if fac.rights == nil {
		return fac.DefaultAllow, nil
	}

	// Check if there are any field-level restrictions for this model/field
	modelRights, modelExists := fac.rights[model]
	if !modelExists {
		// No field-level restrictions for this model - use default policy
		return fac.DefaultAllow, nil
	}

	fieldRights, fieldExists := modelRights[fieldName]
	if !fieldExists {
		// No restrictions for this specific field - use default policy
		return fac.DefaultAllow, nil
	}

	// Create a set for efficient group lookup
	userGroups := make(map[string]struct{}, len(groups))
	for _, g := range groups {
		userGroups[g] = struct{}{}
	}

	// Check if user is in any group with the required permission
	for _, right := range fieldRights {
		if !right.Active {
			continue
		}

		// A rule applies if it's global (no group) or if the user is in the rule's group
		ruleApplies := right.Group == ""
		if !ruleApplies {
			if _, ok := userGroups[right.Group]; ok {
				ruleApplies = true
			}
		}

		if !ruleApplies {
			continue
		}

		// If rule applies, check if it grants permission
		switch permission {
		case PermRead:
			if right.Read {
				return true, nil
			}
		case PermWrite:
			if right.Write {
				return true, nil
			}
		case PermCreate:
			if right.Create {
				return true, nil
			}
		}
	}

	// No applicable rule grants permission - deny access
	return false, nil
}

// CheckRead checks read permission on a field
func (fac *FieldAccessChecker) CheckRead(ctx context.Context, model string, fieldName string, userID int64, groups []string) (bool, error) {
	return fac.Check(ctx, model, fieldName, PermRead, userID, groups)
}

// CheckWrite checks write permission on a field
func (fac *FieldAccessChecker) CheckWrite(ctx context.Context, model string, fieldName string, userID int64, groups []string) (bool, error) {
	return fac.Check(ctx, model, fieldName, PermWrite, userID, groups)
}

// CheckCreate checks create permission on a field
func (fac *FieldAccessChecker) CheckCreate(ctx context.Context, model string, fieldName string, userID int64, groups []string) (bool, error) {
	return fac.Check(ctx, model, fieldName, PermCreate, userID, groups)
}

// GetAccessibleFields returns a list of fields that the user can access with the given permission
func (fac *FieldAccessChecker) GetAccessibleFields(ctx context.Context, model string, permission Permission, userID int64, groups []string, allFields []string) ([]string, error) {
	if fac == nil {
		return nil, nil
	}
	if len(allFields) == 0 {
		return []string{}, nil
	}
	fac.mu.RLock()
	defer fac.mu.RUnlock()

	if fac.rights == nil {
		if fac.DefaultAllow {
			return allFields, nil
		}
		return []string{}, nil
	}

	// If no field-level restrictions exist for this model, use default policy
	modelRights, modelExists := fac.rights[model]
	if !modelExists {
		if fac.DefaultAllow {
			return allFields, nil
		}
		return []string{}, nil
	}

	// Create a set for efficient group lookup
	userGroups := make(map[string]struct{}, len(groups))
	for _, g := range groups {
		userGroups[g] = struct{}{}
	}

	accessibleFields := []string{}

	for _, fieldName := range allFields {
		fieldRights, fieldExists := modelRights[fieldName]
		if !fieldExists {
			// No restrictions for this field - use default policy
			if fac.DefaultAllow {
				accessibleFields = append(accessibleFields, fieldName)
			}
			continue
		}

		// Check if any rule grants permission
		hasPermission := false
		for _, right := range fieldRights {
			if !right.Active {
				continue
			}

			ruleApplies := right.Group == ""
			if !ruleApplies {
				if _, ok := userGroups[right.Group]; ok {
					ruleApplies = true
				}
			}

			if !ruleApplies {
				continue
			}

			switch permission {
			case PermRead:
				if right.Read {
					hasPermission = true
					break
				}
			case PermWrite:
				if right.Write {
					hasPermission = true
					break
				}
			case PermCreate:
				if right.Create {
					hasPermission = true
					break
				}
			}
		}

		if hasPermission {
			accessibleFields = append(accessibleFields, fieldName)
		}
	}

	return accessibleFields, nil
}
