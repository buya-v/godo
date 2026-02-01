package operations

import (
	"context"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
)

// EnsureOne searches for records matching a domain and ensures exactly one record exists
// Returns the single record ID, or an error if 0 or multiple records are found
func EnsureOne(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, model string, table string, domain dom.Domain) (int64, error) {
	// Check read permission
	securityService, hasSecurity := security.FromContext(ctx)
	if hasSecurity && !security.IsSuperuser(ctx) {
		userID, _ := security.GetUserID(ctx)
		hasAccess, err := securityService.CheckAccess(ctx, model, security.PermRead, userID)
		if err != nil {
			return 0, fmt.Errorf("failed to check access: %w", err)
		}
		if !hasAccess {
			return 0, fmt.Errorf("access denied: no read permission on model %s", model)
		}
	}

	// Search for records matching the domain (limit to 2 to detect multiple matches efficiently)
	ids, err := Search(ctx, dbPool, model, table, domain, 2, 0, "")
	if err != nil {
		return 0, fmt.Errorf("failed to search records: %w", err)
	}

	switch len(ids) {
	case 0:
		return 0, fmt.Errorf("expected singleton: %s() must return exactly one record (got 0)", model)
	case 1:
		return ids[0], nil
	default:
		return 0, fmt.Errorf("expected singleton: %s() must return exactly one record (got %d)", model, len(ids))
	}
}

// EnsureOneRead searches for records matching a domain, ensures exactly one exists, and reads it
// Returns the single record, or an error if 0 or multiple records are found
func EnsureOneRead(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, model string, table string, domain dom.Domain, fields []string) (map[string]interface{}, error) {
	id, err := EnsureOne(ctx, dbPool, reg, model, table, domain)
	if err != nil {
		return nil, err
	}

	record, err := ReadOne(ctx, dbPool, reg, model, table, id, fields)
	if err != nil {
		return nil, fmt.Errorf("failed to read record: %w", err)
	}

	return record, nil
}

