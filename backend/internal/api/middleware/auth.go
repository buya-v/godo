package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/buya-v/godo/internal/auth"
	"github.com/buya-v/godo/internal/config"
	"github.com/rs/zerolog/log"
)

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