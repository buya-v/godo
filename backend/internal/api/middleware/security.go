package middleware

import (
	"database/sql"
	"strconv"

	"godo/internal/db"
	"godo/internal/orm/company"
	"godo/internal/orm/env"
	"godo/internal/security"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
)

// SecurityMiddleware adds security context to requests
func SecurityMiddleware(securityService *security.Service, dbPool interface{}) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()

		// Add security service to context
		ctx = security.WithSecurityService(ctx, securityService)

		// Get user ID from auth middleware
		uid, exists := c.Get("uid")
		var userID int64
		if exists {
			if uidVal, ok := uid.(int64); ok && uidVal > 0 {
				userID = uidVal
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

				// Check if user is superuser from database
				isSuperuser, err := securityService.IsUserSuperuser(ctx, userID)
				if err == nil && isSuperuser {
					log.Debug().Int64("user_id", userID).Msg("User is superuser (from database)")
					ctx = security.WithSuperuser(ctx, true)
				} else if err != nil {
					log.Warn().Err(err).Int64("user_id", userID).Msg("Failed to check superuser status")
				}

				// Get user's company and language, set in environment
				// Check if company is in query parameter (for company switching)
				companyIDStr := c.Query("company_id")
				var companyID int64
				if companyIDStr != "" {
					// Parse company ID from query parameter
					if parsedID, err := strconv.ParseInt(companyIDStr, 10, 64); err == nil {
						companyID = parsedID
					}
				} else {
					// Get user's default company
					if db, ok := dbPool.(*db.Pool); ok {
						userCompanyID, err := company.GetUserCompany(ctx, db, userID)
						if err == nil {
							companyID = userCompanyID
						}
					}
				}

				// Get user's language
				// Check if language is in query parameter (for language switching)
				lang := c.Query("lang")
				if lang == "" {
					// Get user's default language from database
					if db, ok := dbPool.(*db.Pool); ok {
						var userLang sql.NullString
						err := db.QueryRow(ctx, `
							SELECT lang
							FROM res_users
							WHERE id = $1
						`, userID).Scan(&userLang)
						if err == nil && userLang.Valid && userLang.String != "" {
							lang = userLang.String
						} else {
							lang = "en_US" // Default language
						}
					} else {
						lang = "en_US"
					}
				}

				// Create environment with company and language context
				envObj := env.New(ctx, dbPool, userID).WithLang(lang)
				if companyID > 0 {
					envObj = envObj.WithCompany(companyID)
					log.Debug().Int64("user_id", userID).Int64("company_id", companyID).Str("lang", lang).Msg("Company and language context set")
				} else {
					log.Debug().Int64("user_id", userID).Str("lang", lang).Msg("Language context set")
				}
				ctx = env.WithEnv(ctx, envObj)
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
