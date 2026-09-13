package models

import (
	"context"
	"fmt"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/google/uuid"
)

// registerAttachmentMethods registers the ir.attachment methods the reference
// exposes over execute_kw. generate_access_token is the "share this file"
// secret: the reference assigns each attachment a UUID, keeps an existing
// token on a second call, and returns the list of tokens, one per id.
func registerAttachmentMethods(dbPool *db.Pool, reg *registry.Registry) {
	methodRegistry := registry.GetMethodRegistry()

	methodRegistry.Register("ir.attachment", "generate_access_token", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		return generateAttachmentAccessTokens(ctx, poolFor(ctx, dbPool), ids)
	})
}

func generateAttachmentAccessTokens(ctx context.Context, dbPool *db.Pool, ids []int64) (interface{}, error) {
	tokens := make([]interface{}, 0, len(ids))
	for _, id := range ids {
		var existing *string
		if err := dbPool.QueryRow(ctx, "SELECT access_token FROM ir_attachment WHERE id = $1", id).Scan(&existing); err != nil {
			return nil, fmt.Errorf("failed to read attachment %d: %w", id, err)
		}
		token := uuid.NewString()
		if existing != nil && *existing != "" {
			token = *existing
		} else if _, err := dbPool.Exec(ctx, "UPDATE ir_attachment SET access_token = $1 WHERE id = $2", token, id); err != nil {
			return nil, fmt.Errorf("failed to set access token on attachment %d: %w", id, err)
		}
		tokens = append(tokens, token)
	}
	return tokens, nil
}
