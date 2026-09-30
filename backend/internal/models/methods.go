package models

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/sequence"
)

// RegisterMethods registers general model methods
func RegisterMethods(dbPool *db.Pool, reg *registry.Registry) error {
	methodRegistry := registry.GetMethodRegistry()

	registerCRMMethods(dbPool, reg)
	registerInventoryMethods(dbPool, reg)
	registerSaleInvoiceMethods(dbPool, reg)
	registerSaleCancelMethods(dbPool, reg)
	registerSaleOrderStockMethods(dbPool, reg)
	registerAccountMoveCancelMethods(dbPool, reg)
	registerAccountMovePostMethods(dbPool, reg)
	registerAccountMoveDeliveryDateMethods(dbPool, reg)
	registerAccountPaymentMethods(dbPool, reg)
	registerAccountPaymentRegisterMethods(dbPool, reg)
	if reg.Exists(accountMoveModel) {
		registerAccountMoveUnlinkPostDelete()
	}
	registerPickingNameDefaults(reg)
	registerAttachmentMethods(dbPool, reg)
	registerCronMethods(dbPool, reg)
	registerMailThreadMethods(dbPool, reg)
	registerBusPresenceMethods(dbPool, reg)

	// Register methods for sale.order
	if reg.Exists("sale.order") {
		methodRegistry.Register("sale.order", "action_confirm", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
			// action_confirm implementation
			// Set state to 'sale' (confirmed)
			if len(ids) == 0 {
				return nil, nil
			}

			// The reference's action_confirm writes
			// _prepare_confirmation_values: the state plus the confirmation
			// time as date_order, overwriting whatever the quotation carried.
			values := map[string]interface{}{
				"state":      "sale",
				"date_order": time.Now().UTC().Format("2006-01-02 15:04:05"),
			}

			err := operations.Write(ctx, poolFor(ctx, dbPool), reg, nil, nil, "sale.order", "sale_order", ids, values)
			if err != nil {
				return nil, fmt.Errorf("failed to confirm sale orders: %w", err)
			}

			// sale_stock: confirmation launches an outgoing delivery for every
			// non-service line, so the order picks up its picking_ids.
			if err := createSaleOrderDeliveries(ctx, poolFor(ctx, dbPool), reg, ids); err != nil {
				return nil, fmt.Errorf("failed to create sale order deliveries: %w", err)
			}

			return true, nil
		})

		methodRegistry.Register("sale.order", "action_cancel", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
			// action_cancel implementation
			if len(ids) == 0 {
				return nil, nil
			}
			pool := poolFor(ctx, dbPool)

			// The reference checks for a locked order first, before it decides
			// whether to show the cancel wizard, so a locked order is refused even
			// when disable_cancel_warning is set.
			locked, err := saleOrdersLocked(ctx, pool, ids)
			if err != nil {
				return nil, err
			}
			if locked {
				return nil, &operations.ClassifiedError{
					Class:   operations.OdooUserError,
					Message: "You cannot cancel a locked order. Please unlock it first.",
				}
			}

			// Core sale shows the cancel wizard for any non-draft order unless
			// the caller passes disable_cancel_warning; only the wizard's
			// confirm then writes state 'cancel'. A draft order (or any call
			// with the flag) cancels directly, which is also where sale_stock
			// cancels the order's transfers that are not done.
			if !saleCancelWarningDisabled(kwargs) {
				states, err := saleOrderStates(ctx, pool, ids)
				if err != nil {
					return nil, err
				}
				if saleOrderCancelWizardNeeded(states) {
					if err := saleOrderEnsureOne(ids); err != nil {
						return nil, err
					}
					return saleOrderCancelAction(ids[0]), nil
				}
			}

			return cancelSaleOrders(ctx, pool, reg, ids)
		})

		// Core sale's action_lock/action_unlock write the stored `locked` flag.
		// The reference methods return None, so these return a nil result rather
		// than true.
		methodRegistry.Register("sale.order", "action_lock", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
			if len(ids) == 0 {
				return nil, nil
			}
			if err := operations.Write(ctx, poolFor(ctx, dbPool), reg, nil, nil, "sale.order", "sale_order", ids,
				map[string]interface{}{"locked": true}); err != nil {
				return nil, fmt.Errorf("failed to lock sale orders: %w", err)
			}
			return nil, nil
		})

		methodRegistry.Register("sale.order", "action_unlock", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
			if len(ids) == 0 {
				return nil, nil
			}
			if err := operations.Write(ctx, poolFor(ctx, dbPool), reg, nil, nil, "sale.order", "sale_order", ids,
				map[string]interface{}{"locked": false}); err != nil {
				return nil, fmt.Errorf("failed to unlock sale orders: %w", err)
			}
			return nil, nil
		})
	}

	// Register methods for ir.sequence
	if reg.Exists("ir.sequence") {
		methodRegistry.Register("ir.sequence", "next_by_code", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
			seqService := sequence.GetSequenceServiceOrNil()
			if seqService == nil {
				return nil, fmt.Errorf("sequence service not initialized")
			}
			code := ""
			if len(args) > 0 {
				if c, ok := args[0].(string); ok {
					code = c
				}
			} else if kwargs != nil {
				if c, ok := kwargs["code"].(string); ok {
					code = c
				}
			}
			if code == "" {
				return nil, fmt.Errorf("sequence code is required")
			}
			var companyID *int64
			if kwargs != nil {
				if compID, ok := kwargs["company_id"].(float64); ok {
					id := int64(compID)
					companyID = &id
				} else if compID, ok := kwargs["company_id"].(int64); ok {
					companyID = &compID
				} else if compID, ok := kwargs["company_id"].(int); ok {
					id := int64(compID)
					companyID = &id
				}
			}
			number, err := seqService.NextByCodeForOrganisation(ctx, code, companyID)
			if err != nil {
				var notFound *sequence.SequenceNotFoundError
				if errors.As(err, &notFound) {
					// Odoo's next_by_code returns False for an unknown code.
					return false, nil
				}
				return nil, err
			}
			return number, nil
		})

		methodRegistry.Register("ir.sequence", "next_by_id", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
			seqService := sequence.GetSequenceServiceOrNil()
			if seqService == nil {
				return nil, fmt.Errorf("sequence service not initialized")
			}
			if len(ids) == 0 {
				return nil, fmt.Errorf("sequence id is required")
			}
			return seqService.NextByID(ctx, ids[0])
		})

		methodRegistry.Register("ir.sequence", "next", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
			seqService := sequence.GetSequenceServiceOrNil()
			if seqService == nil {
				return nil, fmt.Errorf("sequence service not initialized")
			}
			if len(ids) == 0 {
				return nil, fmt.Errorf("sequence id is required")
			}
			return seqService.NextByID(ctx, ids[0])
		})
	}

	return nil
}
