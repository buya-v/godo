package rest

import (
	"net/http"
	"strconv"

	"github.com/buya-v/godo/internal/security"
	"github.com/gin-gonic/gin"
)

// ListUserCompaniesAPI returns the companies allowed for a user. Only
// superusers may inspect or mutate another user's memberships.
func (r *Router) ListUserOrganisationsAPI(c *gin.Context) {
	targetID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || targetID <= 0 {
		r.respondWithError(c, http.StatusBadRequest, nil)
		return
	}
	service, ok := security.FromContext(c.Request.Context())
	if !ok || service == nil {
		r.respondWithError(c, http.StatusUnauthorized, nil)
		return
	}
	if !r.isSuperuser(c, service) {
		return
	}
	companies, err := service.ListUserOrganisations(c.Request.Context(), targetID)
	if err != nil {
		r.respondWithError(c, http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user_id": targetID, "company_ids": companies})
}

func (r *Router) SetUserOrganisationsAPI(c *gin.Context) {
	targetID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || targetID <= 0 {
		r.respondWithError(c, http.StatusBadRequest, nil)
		return
	}
	service, ok := security.FromContext(c.Request.Context())
	if !ok || service == nil {
		r.respondWithError(c, http.StatusUnauthorized, nil)
		return
	}
	if !r.isSuperuser(c, service) {
		return
	}
	var request struct {
		OrganisationIDs []int64 `json:"company_ids"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		r.respondWithError(c, http.StatusBadRequest, err)
		return
	}
	if err := service.SetUserOrganisations(c.Request.Context(), targetID, request.OrganisationIDs); err != nil {
		r.respondWithError(c, http.StatusBadRequest, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user_id": targetID, "company_ids": request.OrganisationIDs})
}

// isSuperuser reports whether the request caller is a superuser, writing an
// error response (and returning false) when the caller is anonymous, not a
// superuser, or the superuser check fails.
func (r *Router) isSuperuser(c *gin.Context, service *security.Service) bool {
	uid, ok := c.Get("uid")
	userID, valid := uid.(int64)
	if !ok || !valid {
		// The security middleware always sets uid, but guard against a
		// handler invoked without one in tests or future direct routing.
		r.respondWithError(c, http.StatusUnauthorized, nil)
		return false
	}
	if userID <= 0 {
		// Anonymous caller: the optional auth middleware maps a missing or
		// invalid token to uid 0, which is not a real database principal.
		r.respondWithError(c, http.StatusUnauthorized, nil)
		return false
	}
	superuser, err := service.IsUserSuperuser(c.Request.Context(), userID)
	if err != nil {
		r.respondWithError(c, http.StatusInternalServerError, err)
		return false
	}
	if !superuser {
		r.respondWithError(c, http.StatusForbidden, nil)
		return false
	}
	return true
}
