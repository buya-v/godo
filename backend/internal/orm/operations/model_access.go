package operations

import (
	"context"

	"github.com/buya-v/godo/internal/security"
)

// RequireModelAccess refuses a model operation when the caller's groups do not
// grant the requested model ACL, reporting the reference's AccessError class.
// It is the model-level counterpart of the field/record checks the ORM already
// performs, and is called by surfaces that do not reach the ORM through the
// REST handlers (which check the ACL themselves) -- notably the JSON-RPC
// dispatcher. Superusers and contexts with no security service are exempt.
func RequireModelAccess(ctx context.Context, model string, permission security.Permission) error {
	service, ok := security.FromContext(ctx)
	if !ok || security.IsSuperuser(ctx) {
		return nil
	}
	userID, _ := security.GetUserID(ctx)
	if userID <= 0 {
		return nil
	}
	allowed, err := service.CheckAccess(ctx, model, permission, userID)
	if err != nil {
		return err
	}
	if !allowed {
		return accessDenied("no %s permission on model %s", permission, model)
	}
	return nil
}
