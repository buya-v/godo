package security

import (
	"context"
)

// ContextKey is a type for security context keys
type ContextKey string

const (
	KeySecurityService ContextKey = "security_service"
	KeyUserID          ContextKey = "user_id"
	KeyUserGroups      ContextKey = "user_groups"
	KeyIsSuperuser     ContextKey = "is_superuser"
)

// FromContext extracts security service from context
func FromContext(ctx context.Context) (*Service, bool) {
	service, ok := ctx.Value(KeySecurityService).(*Service)
	return service, ok
}

// WithSecurityService adds security service to context
func WithSecurityService(ctx context.Context, service *Service) context.Context {
	return context.WithValue(ctx, KeySecurityService, service)
}

// GetUserID extracts user ID from context
func GetUserID(ctx context.Context) (int64, bool) {
	uid, ok := ctx.Value(KeyUserID).(int64)
	return uid, ok
}

// WithUserID adds user ID to context
func WithUserID(ctx context.Context, userID int64) context.Context {
	return context.WithValue(ctx, KeyUserID, userID)
}

// GetUserGroups extracts user groups from context
func GetUserGroups(ctx context.Context) ([]string, bool) {
	groups, ok := ctx.Value(KeyUserGroups).([]string)
	return groups, ok
}

// WithUserGroups adds user groups to context
func WithUserGroups(ctx context.Context, groups []string) context.Context {
	return context.WithValue(ctx, KeyUserGroups, groups)
}

// IsSuperuser checks if context has superuser flag
func IsSuperuser(ctx context.Context) bool {
	su, ok := ctx.Value(KeyIsSuperuser).(bool)
	return ok && su
}

// WithSuperuser adds superuser flag to context
func WithSuperuser(ctx context.Context, su bool) context.Context {
	return context.WithValue(ctx, KeyIsSuperuser, su)
}

