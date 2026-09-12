package models

import (
	"context"
	"fmt"
	"strings"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/sequence"
)

// pickingTypeSequenceID returns the ir.sequence configured on an operation type
// (stock.picking.type.sequence_id), or 0 when the type has none.
func pickingTypeSequenceID(ctx context.Context, pool *db.Pool, typeID int64) (int64, error) {
	if typeID == 0 {
		return 0, nil
	}
	var sequenceID *int64
	if err := pool.QueryRow(ctx,
		`SELECT sequence_id FROM stock_picking_type WHERE id = $1`, typeID).Scan(&sequenceID); err != nil {
		return 0, fmt.Errorf("load sequence of picking type %d: %w", typeID, err)
	}
	if sequenceID == nil {
		return 0, nil
	}
	return *sequenceID, nil
}

// nextPickingName draws the next transfer reference from the operation type's
// ir.sequence, the reference's stock.picking._compute_name
// (picking_type_id.sequence_id.next_by_id()). It reports ok=false when the type
// has no sequence or the sequence service is not initialized, so callers can
// keep their fallback naming.
func nextPickingName(ctx context.Context, pool *db.Pool, typeID int64) (name string, ok bool, err error) {
	sequenceID, err := pickingTypeSequenceID(ctx, pool, typeID)
	if err != nil {
		return "", false, err
	}
	if sequenceID == 0 {
		return "", false, nil
	}
	service := sequence.GetSequenceServiceOrNil()
	if service == nil {
		return "", false, nil
	}
	name, err = service.NextByID(ctx, sequenceID)
	if err != nil {
		return "", false, fmt.Errorf("next name from sequence %d: %w", sequenceID, err)
	}
	return name, true, nil
}

// defaultStockPickingName fills stock.picking.name the way the reference's
// computed name does when a create supplies none: from the operation type's
// sequence. A provided name (including one that keeps the reference's '/' draft
// marker) is left untouched.
func defaultStockPickingName(ctx context.Context, pool *db.Pool, _ *registry.Registry, values map[string]interface{}) error {
	if name, ok := values["name"].(string); ok {
		name = strings.TrimSpace(name)
		if name != "" && name != "/" {
			return nil
		}
	}
	typeID := refIDOrZero(values["picking_type_id"])
	name, ok, err := nextPickingName(ctx, pool, typeID)
	if err != nil {
		return err
	}
	if ok {
		values["name"] = name
	}
	return nil
}

// registerPickingNameDefaults installs the stock.picking create default when
// that model exists.
func registerPickingNameDefaults(reg *registry.Registry) {
	if reg != nil && reg.Exists("stock.picking") {
		operations.RegisterCreateDefaults("stock.picking", defaultStockPickingName)
	}
}
