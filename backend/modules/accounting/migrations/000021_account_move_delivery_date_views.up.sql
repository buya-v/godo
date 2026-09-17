-- APP-ACC-001m follow-up: the served account.move form must name
-- delivery_date now that 000020 stores it.
--
-- VIEW-001 requires every field the pinned Odoo 18 reference view shows that
-- godo also registers to appear in godo's arch, and the reference form shows
-- Delivery Date. The form row is owned by modules/accounting/data/views.xml
-- (loaded as module asset 'view_account_move_form'), which now names the field
-- too; this updates an already-installed database whose row predates that
-- edit, inserting the field beside the other order-carried values. A different
-- account.move view another module or user added is left alone.
--
-- Only the visible field is added: show_delivery_date and the inverse
-- write-back path are not implemented and stay open.
UPDATE ir_ui_view
SET arch = replace(arch,
        '<field name="incoterm_location"/>',
        '<field name="incoterm_location"/><field name="delivery_date"/>'),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.move' AND type = 'form'
  AND position('<field name="delivery_date"' in arch) = 0
  AND position('<field name="incoterm_location"/>' in arch) > 0;
