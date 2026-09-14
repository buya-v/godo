-- VIEW-001: account.move, res.users, res.company and project.project's served
-- arches must show every registered field the pinned Odoo 18 reference view
-- also shows, and a list must show the reference's default-visible columns in
-- the same order.
--
-- The differential fixture (view_arch_account_users_company_project_differential_test.go)
-- compares the reference's list/form/search arch (get_views) against godo's
-- GET /api/v1/views/<model>/<type>. godo was missing registered reference
-- fields: account.move's list lacked invoice_date/move_type/invoice_origin,
-- its form lacked invoice_date/amount_residual, and it had no search arch;
-- res.users' list lacked lang and its form lacked name, and it had no search
-- arch; res.company had no form or search arch and its list showed email/phone
-- by default where the reference shows only name; project.project's list
-- showed name/date_start/date_end/active by default where the reference shows
-- only partner_id/user_id, and it had no search arch.
--
-- Only gaps are filled. Fields the reference shows that godo does not register
-- (account.move abnormal_*_warning, res.users login_date/share, res.company
-- child_ids/partner_id, project.project tag_ids/sale_line_id, ...) or that the
-- reference itself statically hides are deliberately not invented. The
-- account.move and project.project list/form rows are seeded by the accounting
-- and project modules, so they are updated by their exact seeded names and the
-- module view XML is updated alongside this migration for fresh installs; the
-- res.users/res.company rows come from core migration 000016 (the base module's
-- data/views.xml is not in its manifest, so it is never installed), so they are
-- updated by name here. List columns carry the reference's optional attributes
-- and order (get_views), so a column the reference hides by default is hidden
-- here too. Search (and res.company form) rows are inserted under explicit
-- names only when absent.

UPDATE ir_ui_view
SET arch = '<list string="Journal Entries">
    <field name="name"/>
    <field name="invoice_date" optional="show"/>
    <field name="move_type" optional="show"/>
    <field name="date" optional="hide"/>
    <field name="ref" optional="hide"/>
    <field name="journal_id" optional="hide"/>
    <field name="partner_id" optional="hide"/>
    <field name="invoice_origin" optional="hide"/>
    <field name="amount_total" optional="hide"/>
    <field name="state" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.move' AND type = 'list' AND name = 'account.move.list';

UPDATE ir_ui_view
SET arch = '<form string="Journal Entry">
    <header>
        <field name="state" widget="statusbar" statusbar_visible="draft,posted"/>
    </header>
    <sheet>
        <group>
            <group>
                <field name="name"/>
                <field name="date"/>
                <field name="invoice_date"/>
                <field name="journal_id"/>
            </group>
            <group>
                <field name="ref"/>
                <field name="partner_id"/>
                <field name="company_id"/>
            </group>
        </group>
        <notebook>
            <page string="Journal Items">
                <field name="line_ids">
                    <list editable="bottom">
                        <field name="account_id"/>
                        <field name="partner_id"/>
                        <field name="name"/>
                        <field name="debit"/>
                        <field name="credit"/>
                        <field name="balance"/>
                    </list>
                </field>
            </page>
        </notebook>
        <group class="oe_subtotal_footer">
            <field name="amount_total"/>
            <field name="amount_residual"/>
        </group>
    </sheet>
</form>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.move' AND type = 'form' AND name = 'account.move.form';

INSERT INTO ir_ui_view (model, type, name, arch, priority, active, create_date, write_date)
SELECT 'account.move', 'search', 'account.move.search',
'<search string="Search Journal Entries">
    <field name="name"/>
    <field name="ref"/>
    <field name="partner_id"/>
    <field name="journal_id"/>
    <field name="line_ids"/>
    <field name="amount_total"/>
    <field name="date"/>
</search>', 10, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM ir_ui_view
    WHERE model = 'account.move' AND type = 'search' AND name = 'account.move.search'
);

UPDATE ir_ui_view
SET arch = '<list>
    <field name="name"/>
    <field name="login"/>
    <field name="lang" optional="show"/>
    <field name="email" optional="hide"/>
    <field name="active" optional="hide"/>
    <field name="is_superuser" optional="hide"/>
    <field name="create_date" optional="hide"/>
    <field name="write_date" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.users' AND type = 'list' AND name = 'Users List';

UPDATE ir_ui_view
SET arch = '<form>
    <sheet>
        <group>
            <field name="name"/>
            <field name="login"/>
            <field name="email"/>
        </group>
    </sheet>
</form>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.users' AND type = 'form' AND name = 'Users Form';

INSERT INTO ir_ui_view (model, type, name, arch, priority, active, create_date, write_date)
SELECT 'res.users', 'search', 'Users Search',
'<search string="Search Users">
    <field name="name"/>
</search>', 10, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM ir_ui_view
    WHERE model = 'res.users' AND type = 'search' AND name = 'Users Search'
);

UPDATE ir_ui_view
SET arch = '<list>
    <field name="name"/>
    <field name="email" optional="hide"/>
    <field name="phone" optional="hide"/>
    <field name="website" optional="hide"/>
    <field name="currency_id" optional="hide"/>
    <field name="active" optional="hide"/>
    <field name="create_date" optional="hide"/>
    <field name="write_date" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.company' AND type = 'list' AND name = 'Companies List';

INSERT INTO ir_ui_view (model, type, name, arch, priority, active, create_date, write_date)
SELECT 'res.company', 'form', 'Companies Form',
'<form string="Company">
    <sheet>
        <group>
            <group string="Company">
                <field name="name"/>
                <field name="company_registry"/>
                <field name="vat"/>
            </group>
            <group string="Contact">
                <field name="email"/>
                <field name="phone"/>
                <field name="website"/>
                <field name="currency_id"/>
                <field name="logo" widget="image"/>
            </group>
        </group>
    </sheet>
</form>', 10, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM ir_ui_view
    WHERE model = 'res.company' AND type = 'form' AND name = 'Companies Form'
);

INSERT INTO ir_ui_view (model, type, name, arch, priority, active, create_date, write_date)
SELECT 'res.company', 'search', 'Companies Search',
'<search string="Search Companies">
    <field name="name"/>
</search>', 10, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM ir_ui_view
    WHERE model = 'res.company' AND type = 'search' AND name = 'Companies Search'
);

UPDATE ir_ui_view
SET arch = '<list string="Projects">
    <field name="display_name"/>
    <field name="partner_id"/>
    <field name="user_id"/>
    <field name="name" optional="hide"/>
    <field name="date_start" optional="hide"/>
    <field name="date_end" optional="hide"/>
    <field name="active" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'project.project' AND type = 'list' AND name = 'project.project.list';

INSERT INTO ir_ui_view (model, type, name, arch, priority, active, create_date, write_date)
SELECT 'project.project', 'search', 'project.project.search',
'<search string="Search Projects">
    <field name="name"/>
    <field name="partner_id"/>
    <field name="user_id"/>
</search>', 10, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM ir_ui_view
    WHERE model = 'project.project' AND type = 'search' AND name = 'project.project.search'
);
