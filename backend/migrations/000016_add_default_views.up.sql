-- Add default list views with optional columns for main models

-- Partners list view with optional columns
INSERT INTO ir_ui_view (model, type, name, arch, priority, active, created_at, updated_at) VALUES
('res.partner', 'list', 'Partners List', '
<list>
    <field name="name"/>
    <field name="email"/>
    <field name="phone" optional="show"/>
    <field name="city" optional="show"/>
    <field name="country" optional="hide"/>
    <field name="is_company" optional="show"/>
    <field name="active" optional="hide"/>
    <field name="created_at" optional="hide"/>
    <field name="updated_at" optional="hide"/>
</list>
', 10, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);

-- Users list view with optional columns
INSERT INTO ir_ui_view (model, type, name, arch, priority, active, created_at, updated_at) VALUES
('res.users', 'list', 'Users List', '
<list>
    <field name="name"/>
    <field name="login"/>
    <field name="email"/>
    <field name="active" optional="show"/>
    <field name="is_superuser" optional="show"/>
    <field name="created_at" optional="hide"/>
    <field name="updated_at" optional="hide"/>
</list>
', 10, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);

-- Products list view with optional columns
INSERT INTO ir_ui_view (model, type, name, arch, priority, active, created_at, updated_at) VALUES
('product.product', 'list', 'Products List', '
<list>
    <field name="name"/>
    <field name="default_code" optional="show"/>
    <field name="list_price"/>
    <field name="standard_price" optional="show"/>
    <field name="type" optional="show"/>
    <field name="active" optional="hide"/>
    <field name="categ_id" optional="hide"/>
    <field name="created_at" optional="hide"/>
    <field name="updated_at" optional="hide"/>
</list>
', 10, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);

-- Companies list view with optional columns
INSERT INTO ir_ui_view (model, type, name, arch, priority, active, created_at, updated_at) VALUES
('res.company', 'list', 'Companies List', '
<list>
    <field name="name"/>
    <field name="email" optional="show"/>
    <field name="phone" optional="show"/>
    <field name="website" optional="hide"/>
    <field name="currency_id" optional="hide"/>
    <field name="active" optional="hide"/>
    <field name="created_at" optional="hide"/>
    <field name="updated_at" optional="hide"/>
</list>
', 10, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);

-- Groups list view with optional columns
INSERT INTO ir_ui_view (model, type, name, arch, priority, active, created_at, updated_at) VALUES
('res.groups', 'list', 'Groups List', '
<list>
    <field name="name"/>
    <field name="category_id" optional="show"/>
    <field name="comment" optional="hide"/>
    <field name="created_at" optional="hide"/>
    <field name="updated_at" optional="hide"/>
</list>
', 10, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);

-- Access Rights list view with optional columns
INSERT INTO ir_ui_view (model, type, name, arch, priority, active, created_at, updated_at) VALUES
('ir.model.access', 'list', 'Access Rights List', '
<list>
    <field name="name"/>
    <field name="model_id"/>
    <field name="group_id"/>
    <field name="perm_read"/>
    <field name="perm_write"/>
    <field name="perm_create"/>
    <field name="perm_unlink"/>
    <field name="active" optional="hide"/>
    <field name="created_at" optional="hide"/>
    <field name="updated_at" optional="hide"/>
</list>
', 10, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);

-- Menus list view with optional columns
INSERT INTO ir_ui_view (model, type, name, arch, priority, active, created_at, updated_at) VALUES
('ir.ui.menu', 'list', 'Menus List', '
<list>
    <field name="name"/>
    <field name="parent_id" optional="show"/>
    <field name="sequence" optional="show"/>
    <field name="action_id" optional="show"/>
    <field name="active" optional="hide"/>
    <field name="created_at" optional="hide"/>
    <field name="updated_at" optional="hide"/>
</list>
', 10, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
