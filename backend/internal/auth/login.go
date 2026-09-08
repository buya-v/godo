package auth

import (
	"context"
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

	// email is optional in Odoo (related to partner_id.email); a user created
	// without an email has a NULL row value and must still be able to log in.
	err := dbPool.QueryRow(ctx, `
		SELECT id, name, COALESCE(email, ''), password, active
		FROM res_users
		WHERE login = $1 AND active = true
		LIMIT 1
	`, login).Scan(&userID, &userName, &userEmail, &userPassword, &userActive)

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
