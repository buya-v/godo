package operations

import (
	"context"

	"github.com/buya-v/godo/internal/db"
)

// RequireReadable returns an AccessError when a read withheld records that
// exist: Read drops ids outside the caller's company scope, so a read of
// another company's record answered [] (or only the permitted rows of a mixed
// batch). The reference's read raises AccessError for the whole call instead,
// which is what an Odoo client expects to handle. Ids that do not exist at
// all are left to the caller's existing handling.
func RequireReadable(ctx context.Context, dbPool *db.Pool, model, table string, ids []int64, records []map[string]interface{}) error {
	returned := make(map[int64]bool, len(records))
	for _, record := range records {
		if id, ok := recordID(record); ok {
			returned[id] = true
		}
	}
	var withheld []int64
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if !returned[id] && !seen[id] {
			withheld = append(withheld, id)
		}
		seen[id] = true
	}
	if len(withheld) == 0 {
		return nil
	}
	existing, err := ExistingIDs(ctx, dbPool, table, withheld)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		return accessDenied("you are not allowed to read %s records %v", model, existing)
	}
	return nil
}
