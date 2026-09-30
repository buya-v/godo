package inventory

import (
	"github.com/buya-v/godo/internal/orm/registry"
)

func init() {
	reg := registry.GetRegistry()

	// Stock Location model
	locationFields := map[string]*registry.Field{
		"name":          registry.NewField("name", "char", "Location Name", true, false, true, "", "", "", "", []string{}),
		"complete_name": registry.NewField("complete_name", "char", "Full Location Name", false, true, true, "", "", "", "", []string{}),
		// The reference calls the parent link location_id, not parent_id.
		"location_id": registry.NewField("location_id", "many2one", "Parent Location", false, false, true, "stock.location", "", "", "", []string{}),
		"usage": registry.NewField("usage", "selection", "Location Type", false, false, true, "", "", "", "", []string{}).
			SetSelection("supplier", "Vendor Location", "view", "View", "internal", "Internal Location", "customer", "Customer Location", "inventory", "Inventory Loss", "production", "Production", "transit", "Transit Location"),
		"active":      registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", []string{}),
		"company_id":  registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", []string{}),
	}
	locationModel := registry.NewModel("stock.location", "stock_location", "Stock Location", "inventory", locationFields)
	reg.Register(locationModel)

	// Stock Warehouse model
	warehouseFields := map[string]*registry.Field{
		"name":       registry.NewField("name", "char", "Warehouse Name", true, false, true, "", "", "", "", []string{}),
		"code":       registry.NewField("code", "char", "Short Name", true, false, true, "", "", "", "", []string{}),
		"company_id": registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", []string{}),
		"partner_id": registry.NewField("partner_id", "many2one", "Address", false, false, true, "res.partner", "", "", "", []string{}),
		"active":     registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", []string{}),
	}
	warehouseModel := registry.NewModel("stock.warehouse", "stock_warehouse", "Stock Warehouse", "inventory", warehouseFields)
	reg.Register(warehouseModel)

	// Stock Move model
	moveFields := map[string]*registry.Field{
		"name":             registry.NewField("name", "char", "Description", true, false, true, "", "", "", "", []string{}),
		"product_id":       registry.NewField("product_id", "many2one", "Product", true, false, true, "product.product", "", "", "", []string{}),
		"product_uom_qty":  registry.NewField("product_uom_qty", "float", "Demand", false, false, true, "", "", "", "", []string{}),
		"quantity":         registry.NewField("quantity", "float", "Quantity Done", false, false, true, "", "", "", "", []string{}),
		"location_id":      registry.NewField("location_id", "many2one", "Source Location", true, false, true, "stock.location", "", "", "", []string{}),
		"location_dest_id": registry.NewField("location_dest_id", "many2one", "Destination Location", true, false, true, "stock.location", "", "", "", []string{}),
		"date": registry.NewField("date", "datetime", "Date", false, false, true, "", "", "", "", []string{}),
		"state": registry.NewField("state", "selection", "Status", false, false, true, "", "", "", "", []string{}).
			SetSelection("draft", "New", "waiting", "Waiting Another Move", "confirmed", "Waiting Availability", "partially_available", "Partially Available", "assigned", "Available", "done", "Done", "cancel", "Cancelled"),
		"company_id":       registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", []string{}),
		"reference":        registry.NewField("reference", "char", "Reference", false, false, true, "", "", "", "", []string{}),
		// The transfer this move belongs to; move_ids on stock.picking is its
		// inverse. Optional: a move can still exist on its own, as every move in
		// godo did before pickings existed.
		"picking_id": registry.NewField("picking_id", "many2one", "Transfer", false, false, true, "stock.picking", "", "", "", []string{}),
		// A return move points back at the move it reverses.
		"origin_returned_move_id": registry.NewField("origin_returned_move_id", "many2one", "Original Move", false, false, true, "stock.move", "", "", "", []string{}),
		// sale_stock stamps a delivery move with the sale.order.line it
		// fulfils, which is what the line's qty_delivered reads. Declared here
		// because inventory does not depend on sales; the reference adds the
		// field in sale_stock. Its column is added by migration 000006, with
		// the sale_order_line foreign key guarded on that table existing.
		"sale_line_id": registry.NewField("sale_line_id", "many2one", "Sale Line", false, false, true, "sale.order.line", "", "", "", []string{}),
		// stock_account adds to_refund to stock.move: a return move that
		// refunds a delivered quantity subtracts from qty_delivered, one that
		// merely corrects stock does not. It is copy=True and defaults false,
		// so an ordinary move never lowers the delivered quantity.
		"to_refund": registry.NewField("to_refund", "boolean", "Update quantities on SO/PO", false, false, true, "", "", "", "", []string{}),
		// picked is the reference's "Picked" boolean. button_validate's
		// _pre_action_done_hook sets it on a transfer's moves when the transfer
		// has a nonzero quantity and none of its moves is picked, and
		// _check_backorder reads it: an open move that carries a demand and is
		// not picked asks for a backorder even when its quantity meets the
		// demand. Its column is added by migration 000012.
		"picked": registry.NewField("picked", "boolean", "Picked", false, false, true, "", "", "", "", []string{}),
	}
	moveModel := registry.NewModel("stock.move", "stock_move", "Stock Move", "inventory", moveFields)
	reg.Register(moveModel)

	// Stock Quant model (on-hand inventory)
	quantFields := map[string]*registry.Field{
		"product_id":        registry.NewField("product_id", "many2one", "Product", true, false, true, "product.product", "", "", "", []string{}),
		"location_id":       registry.NewField("location_id", "many2one", "Location", true, false, true, "stock.location", "", "", "", []string{}),
		"quantity":          registry.NewField("quantity", "float", "Quantity", false, false, true, "", "", "", "", []string{}),
		"reserved_quantity": registry.NewField("reserved_quantity", "float", "Reserved Quantity", false, false, true, "", "", "", "", []string{}),
		"company_id":        registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", []string{}),
	}
	quantModel := registry.NewModel("stock.quant", "stock_quant", "Stock Quant", "inventory", quantFields)
	reg.Register(quantModel)

	// Stock Picking Type: what kind of transfer a picking is. The reference
	// makes this required on every picking, so it has to exist before pickings
	// mean anything.
	pickingTypeFields := map[string]*registry.Field{
		"name":          registry.NewField("name", "char", "Operation Type", true, false, true, "", "", "", "", []string{}),
		"code":          registry.NewField("code", "selection", "Type of Operation", true, false, true, "", "", "", "", []string{}),
		"sequence_code": registry.NewField("sequence_code", "char", "Code", true, false, true, "", "", "", "", []string{}),
		"sequence":      registry.NewField("sequence", "integer", "Sequence", false, false, true, "", "", "", "", []string{}),
		// The reference numbers a transfer from its operation type's sequence
		// (picking_type_id.sequence_id.next_by_id()); the prefix carries the
		// warehouse code, so a delivery reads WH/OUT/00021. Column added by
		// migration 000007.
		"sequence_id":              registry.NewField("sequence_id", "many2one", "Sequence", false, false, true, "ir.sequence", "", "", "", []string{}),
		"warehouse_id":             registry.NewField("warehouse_id", "many2one", "Warehouse", false, false, true, "stock.warehouse", "", "", "", []string{}),
		"default_location_src_id":  registry.NewField("default_location_src_id", "many2one", "Default Source Location", false, false, true, "stock.location", "", "", "", []string{}),
		"default_location_dest_id": registry.NewField("default_location_dest_id", "many2one", "Default Destination Location", false, false, true, "stock.location", "", "", "", []string{}),
		"company_id":               registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", []string{}),
		"active":                   registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", []string{}),
		// The type a picking of this type returns to (delivery -> receipt).
		"return_picking_type_id": registry.NewField("return_picking_type_id", "many2one", "Return Type", false, false, true, "stock.picking.type", "", "", "", []string{}),
	}
	pickingTypeFields["code"].SetSelection(
		"incoming", "Receipt",
		"outgoing", "Delivery",
		"internal", "Internal Transfer",
	)
	reg.Register(registry.NewModel("stock.picking.type", "stock_picking_type", "Picking Type", "inventory", pickingTypeFields))

	// Stock Picking: the transfer document that groups stock moves. godo had
	// moves but nothing to group them into, so stock_move carried a free-text
	// `reference` where the reference model has a real picking_id link.
	pickingFields := map[string]*registry.Field{
		"name":   registry.NewField("name", "char", "Reference", true, false, true, "", "", "", "", []string{}),
		"origin": registry.NewField("origin", "char", "Source Document", false, false, true, "", "", "", "", []string{}),
		// sale_stock stamps the transfer with the sale.order that launched it.
		// The order name also stays in origin (the reference fills both); this
		// is the real many2one link APP-ACC-001k depends on. Declared here
		// because inventory does not depend on sales; the reference adds the
		// field in sale_stock. Its column and guarded foreign key are added by
		// migration 000013.
		"sale_id":          registry.NewField("sale_id", "many2one", "Sales Order", false, false, true, "sale.order", "", "", "", []string{}),
		"note":             registry.NewField("note", "text", "Notes", false, false, true, "", "", "", "", []string{}),
		"state":            registry.NewField("state", "selection", "Status", false, false, true, "", "", "", "", []string{}),
		"priority":         registry.NewField("priority", "selection", "Priority", false, false, true, "", "", "", "", []string{}),
		"picking_type_id":  registry.NewField("picking_type_id", "many2one", "Operation Type", true, false, true, "stock.picking.type", "", "", "", []string{}),
		"partner_id":       registry.NewField("partner_id", "many2one", "Contact", false, false, true, "res.partner", "", "", "", []string{}),
		"location_id":      registry.NewField("location_id", "many2one", "Source Location", true, false, true, "stock.location", "", "", "", []string{}),
		"location_dest_id": registry.NewField("location_dest_id", "many2one", "Destination Location", true, false, true, "stock.location", "", "", "", []string{}),
		"backorder_id":     registry.NewField("backorder_id", "many2one", "Back Order of", false, false, true, "stock.picking", "", "", "", []string{}),
		"user_id":          registry.NewField("user_id", "many2one", "Responsible", false, false, true, "res.users", "", "", "", []string{}),
		"company_id":       registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", []string{}),
		"scheduled_date":   registry.NewField("scheduled_date", "datetime", "Scheduled Date", false, false, true, "", "", "", "", []string{}),
		"date_deadline":    registry.NewField("date_deadline", "datetime", "Deadline", false, false, true, "", "", "", "", []string{}),
		"date_done":        registry.NewField("date_done", "datetime", "Effective Date", false, false, true, "", "", "", "", []string{}),
		// The inverse column is stock_move.picking_id, which the name-based
		// guess (move_ids -> move_id) would never find.
		"move_ids": registry.NewField("move_ids", "one2many", "Stock Moves", false, false, false, "stock.move", "", "", "", []string{}).SetRelationField("picking_id"),
		// The done picking this return was created from.
		"return_id": registry.NewField("return_id", "many2one", "Return of", false, false, true, "stock.picking", "", "", "", []string{}),
	}
	pickingFields["state"].SetSelection(
		"draft", "Draft",
		"waiting", "Waiting Another Operation",
		"confirmed", "Waiting",
		"assigned", "Ready",
		"done", "Done",
		"cancel", "Cancelled",
	)
	pickingFields["priority"].SetSelection(
		"0", "Normal",
		"1", "Urgent",
	)
	reg.Register(registry.NewModel("stock.picking", "stock_picking", "Transfer", "inventory", pickingFields))

	// Stock Return Picking Line: one line per move of the done picking, with
	// the quantity the operator wants back. Mirrors
	// stock.return.picking.line.
	returnLineFields := map[string]*registry.Field{
		"wizard_id":  registry.NewField("wizard_id", "many2one", "Wizard", false, false, true, "stock.return.picking", "", "", "", []string{}),
		"product_id": registry.NewField("product_id", "many2one", "Product", true, false, true, "product.product", "", "", "", []string{}),
		"move_id":    registry.NewField("move_id", "many2one", "Move", false, false, true, "stock.move", "", "", "", []string{}),
		"quantity":   registry.NewField("quantity", "float", "Quantity", false, false, true, "", "", "", "", []string{}),
		// Defaults true (stock_account): a wizard line refunds the delivered
		// quantity unless the operator clears it.
		"to_refund": registry.NewField("to_refund", "boolean", "Update quantities on SO/PO", false, false, true, "", "", "", "", []string{}),
	}
	reg.Register(registry.NewModel("stock.return.picking.line", "stock_return_picking_line", "Return Picking Line", "inventory", returnLineFields))

	// Stock Return Picking: the transient wizard that turns a done picking
	// into a return. product_return_moves is filled on create with one line
	// per returnable move, then action_create_returns builds the return.
	returnFields := map[string]*registry.Field{
		"picking_id":           registry.NewField("picking_id", "many2one", "Transfer", false, false, true, "stock.picking", "", "", "", []string{}),
		"company_id":           registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", []string{}),
		"product_return_moves": registry.NewField("product_return_moves", "one2many", "Moves", false, false, false, "stock.return.picking.line", "", "", "", []string{}).SetRelationField("wizard_id"),
	}
	reg.Register(registry.NewModel("stock.return.picking", "stock_return_picking", "Return Picking", "inventory", returnFields))

	// Stock Backorder Confirmation: the transient wizard button_validate opens
	// when an outgoing or internal transfer is only partly reserved. The
	// reference lets one wizard cover several transfers through a pick_ids
	// many2many; godo registers that same many2many and its junction table.
	// The reference's backorder_confirmation_line_ids one2many, its per-line
	// to_backorder flag and its show_transfers boolean are not modelled
	// (recorded divergence); the wizard's
	// process method (internal/models) completes the transfer and creates the
	// backorder, and its process_cancel_backorder choice validates the transfer
	// with what it reserved and creates none. The reference declares no
	// picking_id and no company_id on this model, so neither is registered.
	backorderFields := map[string]*registry.Field{
		"pick_ids": registry.NewField("pick_ids", "many2many", "Pick", false, false, true, "stock.picking", "", "", "", []string{}).
			SetRelationTable("stock_picking_backorder_rel", "stock_backorder_confirmation_id", "stock_picking_id"),
	}
	reg.Register(registry.NewModel("stock.backorder.confirmation", "stock_backorder_confirmation", "Backorder Confirmation", "inventory", backorderFields))
}
