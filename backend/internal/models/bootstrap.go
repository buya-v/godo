package models

import (
	"context"
	"fmt"

	"github.com/odoo-core/platform/internal/db"
	"github.com/odoo-core/platform/internal/orm/operations"
	dom "github.com/odoo-core/platform/internal/orm/domain"
)

// BootstrapDefaultUser creates a default admin user if it doesn't exist
func BootstrapDefaultUser(ctx context.Context, dbPool *db.Pool) error {
	// Check if admin user exists
	domain := dom.Domain{
		[]interface{}{"login", "=", "admin"},
	}
	
	ids, err := operations.Search(ctx, dbPool, "res.users", "res_users", domain, 1, 0, "")
	if err != nil {
		return fmt.Errorf("failed to search for admin user: %w", err)
	}
	
	// If admin user exists, skip creation
	if len(ids) > 0 {
		return nil
	}
	
	// Create default admin user
	values := map[string]interface{}{
		"name":         "Administrator",
		"login":        "admin",
		"password":     "admin", // Plain text for development
		"email":        "admin@example.com",
		"active":       true,
		"is_superuser": true, // Set as superuser
	}
	
	id, err := operations.Create(ctx, dbPool, nil, nil, nil, "res.users", "res_users", values) // No registry, recomputeMgr, or constraint validator during bootstrap
	if err != nil {
		return fmt.Errorf("failed to create admin user: %w", err)
	}
	
	fmt.Printf("✅ Created default admin user (ID: %d, Login: admin, Password: admin)\n", id)
	return nil
}

