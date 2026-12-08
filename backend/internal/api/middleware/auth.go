package middleware

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/buya-v/godo/internal/auth"
	"github.com/buya-v/godo/internal/config"
	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/security"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog/log"
)

// TokenSecurityVersionKey is the gin context key holding the "sv" claim of the
// request's bearer token. The auth middlewares set it together with "uid" and
// "token"; SecurityMiddleware compares it with the user's current
// security_version.
const TokenSecurityVersionKey = security.TokenSecurityVersionKey

// AuthMiddleware provides basic authentication middleware
func AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Skip authentication for health check and API info
		path := c.Request.URL.Path
		if path == "/health" || path == "/api/v1" || path == "/api/v1/" {
			c.Next()
			return
		}

		// Get authorization header
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			// Require authentication - return 401 Unauthorized
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Authorization header required"})
			return
		}

		// Check if it's a Bearer token
		parts := strings.Split(authHeader, " ")
		if len(parts) != 2 || parts[0] != "Bearer" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid authorization header"})
			return
		}

		token := parts[1]

		// Validate JWT token
		claims, err := auth.ValidateToken(token)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid token: " + err.Error()})
			return
		}

		c.Set("uid", claims.UserID)
		c.Set("login", claims.Login)
		c.Set("email", claims.Email)
		c.Set("token", token)
		c.Set(TokenSecurityVersionKey, claims.SecurityVersion)

		c.Next()
	}
}

// OptionalAuthMiddleware allows requests with or without authentication
// IMPORTANT: Only sets default user ID 1 for unauthenticated requests
// Authenticated requests MUST have valid JWT tokens with correct user IDs
func OptionalAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Skip auth for login endpoint
		if c.Request.URL.Path == "/auth/login" {
			c.Next()
			return
		}

		authHeader := c.GetHeader("Authorization")
		if authHeader != "" {
			parts := strings.Split(authHeader, " ")
			if len(parts) == 2 && parts[0] == "Bearer" {
				// Try to validate token
				claims, err := auth.ValidateToken(parts[1])
				if err == nil {
					// Valid token - use the actual user ID from token
					log.Debug().Int64("user_id", claims.UserID).Str("login", claims.Login).Msg("Authenticated user")
					c.Set("uid", claims.UserID)
					c.Set("login", claims.Login)
					c.Set("email", claims.Email)
					c.Set("token", parts[1])
					c.Set(TokenSecurityVersionKey, claims.SecurityVersion)
				} else {
					// Invalid token - don't set user ID, let security middleware handle it
					// This prevents unauthorized access
					log.Warn().Err(err).Msg("Invalid token in optional auth")
					c.Set("uid", int64(0))
				}
			} else {
				// Invalid auth header format - no user
				c.Set("uid", int64(0))
			}
		} else {
			// No auth header - set uid to 0 (unauthenticated)
			// uid=0 has no groups and no access rights, enforcing proper authentication
			c.Set("uid", int64(0))

			// In production, log unauthenticated requests for auditing
			if cfg := config.GetOrNil(); cfg != nil && !cfg.Security.Development {
				log.Info().
					Str("path", c.Request.URL.Path).
					Str("method", c.Request.Method).
					Str("ip", c.ClientIP()).
					Msg("Unauthenticated request in production")
			}
		}
		c.Next()
	}
}

// LoginHandler authenticates a login/password pair and issues a token that
// carries the user's security_version (claim "sv").
//
// The version is read before the password is checked. If the user is revoked
// in between (a password change, a group change), the token carries the older
// value and is rejected on its first use: the race fails closed. audit may be
// nil.
func LoginHandler(dbPool *db.Pool, audit *security.AuditLogger) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			Login    string `json:"login" binding:"required"`
			Password string `json:"password" binding:"required"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Invalid request: %v", err)})
			return
		}
		ctx := c.Request.Context()
		logFailure := func() {
			if audit != nil {
				audit.LogLogin(ctx, 0, false, c.ClientIP(), c.Request.UserAgent())
			}
		}

		var versionUserID, version int64
		err := dbPool.QueryRow(ctx,
			`SELECT id, security_version FROM res_users WHERE login = $1 AND active = true LIMIT 1`,
			req.Login).Scan(&versionUserID, &version)
		known := err == nil
		if err != nil && !errors.Is(err, pgx.ErrNoRows) && !errors.Is(err, sql.ErrNoRows) {
			log.Error().Err(err).Msg("Login: failed to read the user's security version")
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Unable to authenticate right now"})
			return
		}

		resp, err := auth.Authenticate(ctx, dbPool, req.Login, req.Password)
		if err != nil {
			logFailure()
			c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
			return
		}
		if !known || resp.UserID != versionUserID {
			// The login now names a different (or no) user than the one whose
			// version was read: refuse rather than stamp the wrong version.
			logFailure()
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid login or password"})
			return
		}

		email, _ := resp.User["email"].(string)
		token, err := auth.GenerateTokenWithVersion(resp.UserID, req.Login, email, version)
		if err != nil {
			log.Error().Err(err).Int64("user_id", resp.UserID).Msg("Login: failed to sign token")
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate token"})
			return
		}
		resp.Token = token

		if audit != nil {
			audit.LogLogin(ctx, resp.UserID, true, c.ClientIP(), c.Request.UserAgent())
		}
		c.JSON(http.StatusOK, resp)
	}
}

// LogoutHandler revokes every token issued to the caller so far by bumping
// their security_version. It runs behind SecurityMiddleware, so a revoked or
// invalid token never reaches it as a user. A failed bump is reported, not
// hidden: telling a user they are logged out while their token still works
// would be the replay this exists to stop. audit may be nil.
func LogoutHandler(securityService *security.Service, audit *security.AuditLogger) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		userID, _ := security.GetUserID(ctx)
		if userID > 0 {
			if err := securityService.RevokeUserSessions(ctx, userID); err != nil {
				log.Error().Err(err).Int64("user_id", userID).Msg("Logout: failed to revoke the user's tokens")
				c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Logout failed; the session was not revoked"})
				return
			}
			if audit != nil {
				audit.LogLogout(ctx, userID, c.ClientIP(), c.Request.UserAgent())
			}
		}
		c.JSON(http.StatusOK, gin.H{"message": "Logged out successfully"})
	}
}
