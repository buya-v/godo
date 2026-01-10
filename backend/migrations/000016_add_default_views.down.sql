-- Remove default views
DELETE FROM ir_ui_view WHERE model IN ('res.partner', 'res.users', 'product.product', 'res.company', 'res.groups', 'ir.model.access', 'ir.ui.menu') AND type = 'list';
