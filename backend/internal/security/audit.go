package security

import (
	"context"
	"fmt"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/rs/zerolog/log"
)

// AuditEvent represents a security audit event
type AuditEvent struct {
	ID         int64
	UserID     int64
	Action     string // "login", "logout", "permission_check", "access_denied", etc.
	Model      string
	RecordID   *int64
	Permission string
	Result     string // "allowed", "denied", "error"
	IPAddress  string
	UserAgent  string
	Details    string
	CreatedAt  time.Time
}

// AuditLogger logs security events
type AuditLogger struct {
	dbPool  *db.Pool
	enabled bool
}

// NewAuditLogger creates a new audit logger
func NewAuditLogger(dbPool *db.Pool, enabled bool) *AuditLogger {
	return &AuditLogger{
		dbPool:  dbPool,
		enabled: enabled,
	}
}

// Log logs an audit event
func (al *AuditLogger) Log(ctx context.Context, event AuditEvent) {
	if !al.enabled {
		return
	}

	// Log to structured logger
	log.Info().
		Int64("user_id", event.UserID).
		Str("action", event.Action).
		Str("model", event.Model).
		Str("permission", event.Permission).
		Str("result", event.Result).
		Str("ip", event.IPAddress).
		Msg("Security audit event")

	// Store in database if table exists
	al.storeInDatabase(ctx, event)
}

// storeInDatabase stores audit event in database
func (al *AuditLogger) storeInDatabase(ctx context.Context, event AuditEvent) {
	// Check if audit_log table exists
	var exists bool
	err := al.dbPool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT FROM information_schema.tables 
			WHERE table_schema = 'public' 
			AND table_name = 'security_audit_log'
		)
	`).Scan(&exists)

	if err != nil || !exists {
		// Table doesn't exist, skip database storage
		return
	}

	// Insert audit event.
	//
	// created_at, NOT create_date. security_audit_log is deliberately excluded
	// from the Odoo audit-column convention (see migration 000034): it is
	// godo-only security infrastructure written through this struct rather than
	// the ORM, so Odoo naming buys it nothing, and migration 000004 already
	// indexes created_at.
	//
	// The sweep that renamed created_at -> create_date across the codebase
	// caught this statement even though the table was excluded from the schema
	// change, so every audit write failed with SQLSTATE 42703 for a while. The
	// failure is caught and logged as a warning below rather than returned, so
	// nothing surfaced it. Do not "fix" this back to create_date without also
	// renaming the column and its index.
	_, err = al.dbPool.Exec(ctx, `
		INSERT INTO security_audit_log (
			user_id, action, model, record_id, permission, result,
			ip_address, user_agent, details, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`, event.UserID, event.Action, event.Model, event.RecordID, event.Permission,
		event.Result, event.IPAddress, event.UserAgent, event.Details, time.Now().UTC())

	if err != nil {
		log.Warn().Err(err).Msg("Failed to store audit event in database")
	}
}

// LogPermissionCheck logs a permission check event
func (al *AuditLogger) LogPermissionCheck(ctx context.Context, userID int64, model string, permission Permission, allowed bool, ipAddress, userAgent string) {
	result := "denied"
	if allowed {
		result = "allowed"
	}

	al.Log(ctx, AuditEvent{
		UserID:     userID,
		Action:     "permission_check",
		Model:      model,
		Permission: string(permission),
		Result:     result,
		IPAddress:  ipAddress,
		UserAgent:  userAgent,
		CreatedAt:  time.Now().UTC(),
	})
}

// LogAccessDenied logs an access denied event
func (al *AuditLogger) LogAccessDenied(ctx context.Context, userID int64, model string, permission Permission, ipAddress, userAgent string) {
	al.Log(ctx, AuditEvent{
		UserID:     userID,
		Action:     "access_denied",
		Model:      model,
		Permission: string(permission),
		Result:     "denied",
		IPAddress:  ipAddress,
		UserAgent:  userAgent,
		Details:    fmt.Sprintf("Access denied: %s on %s", permission, model),
		CreatedAt:  time.Now().UTC(),
	})
}

// LogLogin logs a login event
func (al *AuditLogger) LogLogin(ctx context.Context, userID int64, success bool, ipAddress, userAgent string) {
	action := "login_failed"
	result := "denied"
	if success {
		action = "login"
		result = "allowed"
	}

	al.Log(ctx, AuditEvent{
		UserID:    userID,
		Action:    action,
		Result:    result,
		IPAddress: ipAddress,
		UserAgent: userAgent,
		CreatedAt: time.Now().UTC(),
	})
}

// LogLogout logs a logout event
func (al *AuditLogger) LogLogout(ctx context.Context, userID int64, ipAddress, userAgent string) {
	al.Log(ctx, AuditEvent{
		UserID:    userID,
		Action:    "logout",
		Result:    "allowed",
		IPAddress: ipAddress,
		UserAgent: userAgent,
		CreatedAt: time.Now().UTC(),
	})
}
