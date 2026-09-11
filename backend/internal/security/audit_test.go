package security

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/testutil"
)

// TestIntegration_AuditLogStampsUTC verifies that the security audit log stores
// created_at in UTC. The test host runs at +08:00, so a local time.Now() would
// land eight hours ahead of the reference UTC stamp.
func TestIntegration_AuditLogStampsUTC(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// security_audit_log is godo-only security infrastructure and, unlike the
	// ORM tables, is not part of testutil's shared schema. Mirror production
	// migration 000003 so the database write path is actually exercised.
	if _, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS security_audit_log (
			id SERIAL PRIMARY KEY,
			user_id INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
			action VARCHAR(50) NOT NULL,
			model VARCHAR(255),
			record_id INTEGER,
			permission VARCHAR(50),
			result VARCHAR(20) NOT NULL,
			ip_address VARCHAR(45),
			user_agent TEXT,
			details TEXT,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)
	`); err != nil {
		t.Fatalf("create security_audit_log: %v", err)
	}

	userID := testutil.GetTestUserID(ctx, pool, t)
	action := fmt.Sprintf("utc_audit_%d", time.Now().UnixNano())
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM security_audit_log WHERE action = $1", action)
	})

	logger := NewAuditLogger(pool, true)
	logger.Log(ctx, AuditEvent{
		UserID:     userID,
		Action:     action,
		Model:      "res.partner",
		Permission: "read",
		Result:     "allowed",
	})

	var stored time.Time
	if err := pool.QueryRow(ctx,
		"SELECT created_at FROM security_audit_log WHERE action = $1 ORDER BY id DESC LIMIT 1", action,
	).Scan(&stored); err != nil {
		t.Fatalf("read audit stamp: %v", err)
	}

	// The column is naive; read its wall clock as UTC.
	wall := time.Date(stored.Year(), stored.Month(), stored.Day(), stored.Hour(), stored.Minute(), stored.Second(), stored.Nanosecond(), time.UTC)
	nowUTC := time.Now().UTC()
	if diff := nowUTC.Sub(wall); diff < -time.Minute || diff > time.Minute {
		t.Errorf("security_audit_log.created_at = %s, want within a minute of the UTC time %s", wall, nowUTC)
	}
}
