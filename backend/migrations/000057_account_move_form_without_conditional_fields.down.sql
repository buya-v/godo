-- Revert 000057: put back 000056's account.move form arch.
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
