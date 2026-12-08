package middleware

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/security"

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

				// Revocation check: one primary-key read of (active,
				// security_version) on every authenticated request, never
				// cached. A deleted or archived user, or a token issued before
				// the user's last revocation (group, superuser, active,
				// password or company change, logout), is refused. A failed
				// read refuses too: cached rights are never used unchecked.
				// The auth middlewares set "token" whenever uid came from a
				// bearer token; a token without the sv claim reads as 0.
				_, fromToken := c.Get("token")
				rawVersion, _ := c.Get(TokenSecurityVersionKey)
				tokenVersion, _ := rawVersion.(int64)
				state, stateErr := securityService.VerifySession(ctx, userID, fromToken, tokenVersion)
				if errors.Is(stateErr, security.ErrSessionRevoked) {
					log.Info().Int64("user_id", userID).Int64("token_sv", tokenVersion).Int64("current_sv", state.Version).
						Msg("Rejected a revoked session")
					c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Session is no longer valid"})
					return
				}
				if stateErr != nil {
					log.Error().Err(stateErr).Int64("user_id", userID).Str("path", c.Request.URL.Path).
						Msg("Failed to read user security state; refusing the request")
					c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "Unable to resolve user context"})
					return
				}
				// Group and user-info caches are keyed by this version.
				ctx = security.WithSecurityVersion(ctx, userID, state.Version)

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

				// Get cached user info (company, lang, tz, superuser) in single query
				userInfo, err := securityService.GetUserInfo(ctx, userID)
				if err != nil {
					// Fail closed. Without a trustworthy identity the default
					// company is unknown, and continuing degrades to an
					// environment with no company scope -- an unscoped read that
					// leaks every company's records. A transient database error
					// under load must not silently widen access.
					log.Error().Err(err).Int64("user_id", userID).Str("path", c.Request.URL.Path).
						Msg("Failed to resolve user info; refusing to build an unscoped environment")
					c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "Unable to resolve user context"})
					return
				}

				// Set superuser context
				if userInfo.IsSuperuser {
					log.Debug().Int64("user_id", userID).Msg("User is superuser (from cache)")
					ctx = security.WithSuperuser(ctx, true)
				}

				// Get company - check query parameter override first
				companyIDStr := c.Query("company_id")
				var companyID int64
				if companyIDStr != "" {
					if parsedID, parseErr := strconv.ParseInt(companyIDStr, 10, 64); parseErr == nil {
						companyID = parsedID
						if !userInfo.IsSuperuser {
							allowed, membershipErr := securityService.CanAccessOrganisation(ctx, userID, companyID)
							if membershipErr != nil || !allowed {
								log.Warn().Err(membershipErr).Int64("user_id", userID).Int64("requested_company", companyID).Int64("default_company", userInfo.OrganisationID).Msg("Rejected unauthorized company context override")
								companyID = userInfo.OrganisationID
							}
						}
					} else {
						// A malformed override is not a reason to drop the
						// company scope. Fall back to the caller's default
						// company instead of leaving the environment unscoped.
						log.Warn().Err(parseErr).Int64("user_id", userID).Str("requested_company", companyIDStr).Int64("default_company", userInfo.OrganisationID).Msg("Ignoring malformed company context override")
						companyID = userInfo.OrganisationID
					}
				} else {
					companyID = userInfo.OrganisationID
				}

				// Get language - check query parameter override first
				lang := c.Query("lang")
				if lang == "" {
					lang = userInfo.Lang
				}

				// Get timezone - check query parameter override first
				tz := c.Query("tz")
				if tz == "" {
					tz = userInfo.Tz
				}
				if tz == "" {
					tz = "UTC"
				}

				// Create environment with company, language, and timezone context
				envObj := env.New(ctx, dbPool, userID).WithContexts(map[string]interface{}{
					"uid": userID, "user_id": userID, "lang": lang, "tz": tz,
				}).WithLang(lang).WithTz(tz)
				if companyID > 0 {
					envObj = envObj.WithOrganisation(companyID).WithContext("company_id", companyID)
					log.Debug().Int64("user_id", userID).Int64("company_id", companyID).Str("lang", lang).Str("tz", tz).Msg("Company, language, and timezone context set")
				} else {
					log.Debug().Int64("user_id", userID).Str("lang", lang).Str("tz", tz).Msg("Language and timezone context set")
				}

				// Reflect superuser identity in the ORM environment.
				if userInfo.IsSuperuser {
					envObj = envObj.Sudo()
				}

				// Seed the allowed-company set so company-scoped reads can
				// evaluate access directly from the environment.
				if companies, err := securityService.ListUserOrganisations(ctx, userID); err == nil {
					envObj = envObj.WithOrganisations(companies)
				} else {
					log.Warn().Err(err).Int64("user_id", userID).Msg("Failed to list user companies")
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
