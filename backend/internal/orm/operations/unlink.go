package operations

import (
	"context"
	"fmt"
	"strings"

	"github.com/odoo-core/platform/internal/db"
	"github.com/odoo-core/platform/internal/db/query"
	"github.com/odoo-core/platform/internal/security"
)

// Unlink deletes records
func Unlink(ctx context.Context, dbPool *db.Pool, model string, table string, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}

	// Check unlink permission
	securityService, hasSecurity := security.FromContext(ctx)
	if hasSecurity && !security.IsSuperuser(ctx) {
		userID, _ := security.GetUserID(ctx)
		hasAccess, err := securityService.CheckAccess(ctx, model, security.PermUnlink, userID)
		if err != nil {
			return fmt.Errorf("failed to check access: %w", err)
		}
		if !hasAccess {
			return fmt.Errorf("access denied: no unlink permission on model %s", model)
		}
	}

	// Build DELETE query
	builder := query.NewBuilder(table)

	// Add WHERE clause for IDs
	placeholders := make([]string, len(ids))
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = id
	}
	builder.Where(fmt.Sprintf("id IN (%s)", strings.Join(placeholders, ", ")), args...)

	// Build query
	sql, queryArgs := builder.BuildDelete()

	// Execute query
	_, err := dbPool.Exec(ctx, sql, queryArgs...)
	if err != nil {
		return fmt.Errorf("failed to delete records: %w", err)
	}

	// TODO: Handle cascade deletes
	// TODO: Check foreign key constraints
	return nil
}

// UnlinkOne deletes a single record
func UnlinkOne(ctx context.Context, dbPool *db.Pool, model string, table string, id int64) error {
	return Unlink(ctx, dbPool, model, table, []int64{id})
}

// CanUnlink checks if records can be deleted
func CanUnlink(ctx context.Context, model string, ids []int64) (bool, error) {
	// TODO: Implement checks
	// - Check for dependent records
	// - Check for constraints
	// - Check permissions
	return true, nil
}

