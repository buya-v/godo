package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/odoo-core/platform/internal/auth"
	"github.com/rs/zerolog/log"
)

// AuthMiddleware provides basic authentication middleware
// For now, it's a placeholder - full implementation will check JWT tokens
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
			// For now, allow requests without auth (development mode)
			// In production, this should return 401
			c.Set("uid", int64(1)) // Default user ID
			c.Next()
			return
		}

		// Check if it's a Bearer token
		parts := strings.Split(authHeader, " ")
		if len(parts) != 2 || parts[0] != "Bearer" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid authorization header"})
			c.Abort()
			return
		}

		token := parts[1]
		
		// Validate JWT token
		claims, err := auth.ValidateToken(token)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid token: " + err.Error()})
			c.Abort()
			return
		}
		
		c.Set("uid", claims.UserID)
		c.Set("login", claims.Login)
		c.Set("email", claims.Email)
		c.Set("token", token)
		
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
				} else {
					// Invalid token - don't set user ID, let security middleware handle it
					// This prevents unauthorized access
					log.Warn().Err(err).Msg("Invalid token")
					c.Set("uid", int64(0))
				}
			} else {
				// Invalid auth header format - no user
				c.Set("uid", int64(0))
			}
		} else {
			// No auth header - default to admin for development (but this should be changed in production)
			// For now, we'll use 0 to force proper authentication
			c.Set("uid", int64(0))
		}
		c.Next()
	}
}

