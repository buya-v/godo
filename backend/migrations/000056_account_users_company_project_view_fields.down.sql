-- Revert VIEW-001 account.move/res.users/res.company/project.project gap fill.
-- The rows inserted under an explicit name are removed; the accounting,
-- project, core 000016/000039 rows updated by name are restored to the arch
-- that seeded them.

DELETE FROM ir_ui_view
WHERE model = 'account.move' AND type = 'search' AND name = 'account.move.search';

DELETE FROM ir_ui_view
WHERE model = 'res.users' AND type = 'search' AND name = 'Users Search';

DELETE FROM ir_ui_view
WHERE model = 'res.company' AND type = 'form' AND name = 'Companies Form';

DELETE FROM ir_ui_view
WHERE model = 'res.company' AND type = 'search' AND name = 'Companies Search';

DELETE FROM ir_ui_view
WHERE model = 'project.project' AND type = 'search' AND name = 'project.project.search';

UPDATE ir_ui_view
SET arch = '<list string="Journal Entries">
    <field name="date"/>
    <field name="name"/>
    <field name="ref"/>
    <field name="journal_id"/>
    <field name="partner_id"/>
    <field name="amount_total"/>
    <field name="state"/>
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
        </group>
    </sheet>
</form>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.move' AND type = 'form' AND name = 'account.move.form';

UPDATE ir_ui_view
SET arch = '<list>
    <field name="name"/>
    <field name="login"/>
    <field name="email"/>
    <field name="active" optional="show"/>
    <field name="is_superuser" optional="show"/>
    <field name="create_date" optional="hide"/>
    <field name="write_date" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.users' AND type = 'list' AND name = 'Users List';

UPDATE ir_ui_view
SET arch = '<form>
    <sheet>
        <group>
            <field name="login"/>
            <field name="email"/>
        </group>
    </sheet>
</form>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.users' AND type = 'form' AND name = 'Users Form';

UPDATE ir_ui_view
SET arch = '<list>
    <field name="name"/>
    <field name="email" optional="show"/>
    <field name="phone" optional="show"/>
    <field name="website" optional="hide"/>
    <field name="currency_id" optional="hide"/>
    <field name="active" optional="hide"/>
    <field name="create_date" optional="hide"/>
    <field name="write_date" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.company' AND type = 'list' AND name = 'Companies List';

UPDATE ir_ui_view
SET arch = '<list string="Projects">
    <field name="name"/>
    <field name="partner_id"/>
    <field name="user_id"/>
    <field name="date_start"/>
    <field name="date_end"/>
    <field name="active"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'project.project' AND type = 'list' AND name = 'project.project.list';
