package security

import (
	"context"
)

// Permission represents a permission type
type Permission string

const (
	PermRead   Permission = "read"
	PermWrite  Permission = "write"
	PermCreate Permission = "create"
	PermUnlink Permission = "unlink"
)

// AccessRight represents an access right definition
type AccessRight struct {
	ID       int64
	Model    string
	Group    string
	Read     bool
	Write    bool
	Create   bool
	Unlink   bool
	Active   bool
}

// AccessChecker checks access rights
type AccessChecker struct {
	rights map[string][]*AccessRight // model -> rights
}

// NewAccessChecker creates a new access checker
func NewAccessChecker() *AccessChecker {
	return &AccessChecker{
		rights: make(map[string][]*AccessRight),
	}
}

// AddRight adds an access right
func (ac *AccessChecker) AddRight(right *AccessRight) {
	if ac.rights[right.Model] == nil {
		ac.rights[right.Model] = []*AccessRight{}
	}
	ac.rights[right.Model] = append(ac.rights[right.Model], right)
}

// Check checks if a user has permission
func (ac *AccessChecker) Check(ctx context.Context, model string, permission Permission, userID int64, groups []string) (bool, error) {
	rights := ac.rights[model]
	if len(rights) == 0 {
		// No rights defined - default policy: deny access (secure by default)
		// Only allow if explicitly granted
		return false, nil
	}
	
	// Check if user is in any group with the required permission
	for _, right := range rights {
		if !right.Active {
			continue
		}
		
		// Check if user is in the group
		userInGroup := false
		for _, group := range groups {
			if group == right.Group {
				userInGroup = true
				break
			}
		}
		
		if !userInGroup {
			continue
		}
		
		// Check permission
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
		case PermUnlink:
			if right.Unlink {
				return true, nil
			}
		}
	}
	
	return false, nil
}

// CheckRead checks read permission
func (ac *AccessChecker) CheckRead(ctx context.Context, model string, userID int64, groups []string) (bool, error) {
	return ac.Check(ctx, model, PermRead, userID, groups)
}

// CheckWrite checks write permission
func (ac *AccessChecker) CheckWrite(ctx context.Context, model string, userID int64, groups []string) (bool, error) {
	return ac.Check(ctx, model, PermWrite, userID, groups)
}

// CheckCreate checks create permission
func (ac *AccessChecker) CheckCreate(ctx context.Context, model string, userID int64, groups []string) (bool, error) {
	return ac.Check(ctx, model, PermCreate, userID, groups)
}

// CheckUnlink checks unlink permission
func (ac *AccessChecker) CheckUnlink(ctx context.Context, model string, userID int64, groups []string) (bool, error) {
	return ac.Check(ctx, model, PermUnlink, userID, groups)
}

