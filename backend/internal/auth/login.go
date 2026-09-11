package auth

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/rs/zerolog/log"

	"github.com/buya-v/godo/internal/config"
	"github.com/buya-v/godo/internal/db"
)

// LoginRequest represents a login request
type LoginRequest struct {
	Login    string `json:"login" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// LoginResponse represents a login response
type LoginResponse struct {
	Token   string                 `json:"token"`
	UserID  int64                  `json:"user_id"`
	User    map[string]interface{} `json:"user"`
	Message string                 `json:"message"`
}

// Authenticate authenticates a user by login and password
// NOTE: This function bypasses security checks since it's used for authentication
func Authenticate(ctx context.Context, dbPool *db.Pool, login string, password string) (*LoginResponse, error) {
	// Use direct database query to bypass security checks
	// Login endpoint must be able to read users without authentication
	var userID int64
	var userName, userEmail, userPassword string
	var userActive bool
	var userCompanyID sql.NullInt64

	// email is optional in Odoo (related to partner_id.email); a user created
	// without an email has a NULL row value and must still be able to log in.
	err := dbPool.QueryRow(ctx, `
		SELECT id, name, COALESCE(email, ''), password, active, company_id
		FROM res_users
		WHERE login = $1 AND active = true
		LIMIT 1
	`, login).Scan(&userID, &userName, &userEmail, &userPassword, &userActive, &userCompanyID)

	if err != nil {
		return nil, fmt.Errorf("invalid login or password")
	}

	// Build user map for response (exclude password for security)
	user := map[string]interface{}{
		"id":     userID,
		"name":   userName,
		"email":  userEmail,
		"login":  login,
		"active": userActive,
	}

	// Company context: the user's default company and explicit memberships let
	// the frontend display the effective company instead of guessing from the
	// globally visible company list. A NULL default company is reported as null.
	if userCompanyID.Valid {
		user["company_id"] = userCompanyID.Int64
	} else {
		user["company_id"] = nil
	}
	user["company_ids"] = loadUserCompanyIDs(ctx, dbPool, userID)

	// Check if user is active (already checked in query, but double-check)
	if !userActive {
		return nil, fmt.Errorf("user account is inactive")
	}

	// Verify password
	if userPassword == "" {
		return nil, fmt.Errorf("invalid password format")
	}

	// Verify password
	// Check if password is hashed (starts with $argon2id$)
	valid := false
	if len(userPassword) > 0 && strings.HasPrefix(userPassword, "$argon2id$") {
		// Hashed password - verify it
		// Note: VerifyPassword(password, hash) - first param is plain password, second is hash
		var err error
		valid, err = VerifyPassword(password, userPassword)
		if err != nil {
			// Log error for debugging but don't expose it to user
			log.Error().Err(err).Str("user", login).Msg("Password verification error")
			valid = false
		}
	} else if config.GetOrNil() != nil && config.GetOrNil().Security.Development {
		// Plain text password (development mode) - compare directly
		log.Warn().Str("user", login).Msg("Plaintext password match attempted (development mode). Hash passwords for production.")
		valid = (userPassword == password)
	} else {
		// Plain text password but not in development mode - reject
		valid = false
	}

	if !valid {
		return nil, fmt.Errorf("invalid login or password")
	}

	// userID and email are already set from the query
	email := userEmail

	// Generate JWT token
	token, err := GenerateToken(userID, login, email)
	if err != nil {
		return nil, fmt.Errorf("failed to generate token: %w", err)
	}

	return &LoginResponse{
		Token:   token,
		UserID:  userID,
		User:    user,
		Message: "Login successful",
	}, nil
}

// loadUserCompanyIDs returns the explicit company memberships for a user, in a
// stable order. A lookup failure yields an empty list; the caller only uses
// this to scope the frontend company switcher, never for authorization.
func loadUserCompanyIDs(ctx context.Context, dbPool *db.Pool, userID int64) []int64 {
	ids := make([]int64, 0)
	rows, err := dbPool.Query(ctx, `
		SELECT company_id FROM res_users_company_rel
		WHERE user_id = $1
		ORDER BY company_id
	`, userID)
	if err != nil {
		log.Warn().Err(err).Int64("user_id", userID).Msg("Failed to load user company memberships")
		return ids
	}
	defer rows.Close()

	for rows.Next() {
		var companyID int64
		if err := rows.Scan(&companyID); err != nil {
			log.Warn().Err(err).Int64("user_id", userID).Msg("Failed to scan user company membership")
			return ids
		}
		ids = append(ids, companyID)
	}
	if err := rows.Err(); err != nil {
		log.Warn().Err(err).Int64("user_id", userID).Msg("Failed to iterate user company memberships")
	}
	return ids
}
