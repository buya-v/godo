-- Revert VIEW-003 kanban rows added by 000052.
DELETE FROM ir_ui_view
WHERE (model = 'res.partner' AND type = 'kanban' AND name = 'Partners Kanban')
   OR (model = 'product.product' AND type = 'kanban' AND name = 'Products Kanban');
