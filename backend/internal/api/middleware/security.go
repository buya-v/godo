package middleware

import (
	"github.com/gin-gonic/gin"
	"github.com/odoo-core/platform/internal/security"
	"github.com/rs/zerolog/log"
)

// SecurityMiddleware adds security context to requests
func SecurityMiddleware(securityService *security.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		
		// Add security service to context
		ctx = security.WithSecurityService(ctx, securityService)
		
		// Get user ID from auth middleware
		uid, exists := c.Get("uid")
		if exists {
			if userID, ok := uid.(int64); ok && userID > 0 {
				log.Debug().Int64("user_id", userID).Str("path", c.Request.URL.Path).Msg("Setting security context")
				ctx = security.WithUserID(ctx, userID)
				
				// Get user groups
				groups, err := securityService.GetUserGroups(ctx, userID)
				if err == nil {
					log.Debug().Int64("user_id", userID).Strs("groups", groups).Msg("User groups loaded")
					ctx = security.WithUserGroups(ctx, groups)
				} else {
					log.Warn().Err(err).Int64("user_id", userID).Msg("Failed to get user groups")
				}
				
				// Check if user is superuser (from database)
				isSuperuser, err := securityService.IsUserSuperuser(ctx, userID)
				if err == nil && isSuperuser {
					log.Debug().Int64("user_id", userID).Msg("User is superuser")
					ctx = security.WithSuperuser(ctx, true)
				}
			} else {
				// Invalid or missing user ID - set to 0 (no access)
				log.Debug().Interface("uid", uid).Msg("Invalid user ID, setting to 0")
				ctx = security.WithUserID(ctx, 0)
			}
		} else {
			// No user ID set - set to 0 (no access)
			log.Debug().Msg("No user ID in context, setting to 0")
			ctx = security.WithUserID(ctx, 0)
		}
		
		// Update request context
		c.Request = c.Request.WithContext(ctx)
		
		c.Next()
	}
}

