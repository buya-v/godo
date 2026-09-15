-- VIEW-001 conditional field visibility (part 2): 000057 removed invoice_date
-- and amount_residual from the account.move form because godo could not
-- evaluate the reference's invisible expressions. Invisible modifiers are now
-- served through the view API and evaluated by the form renderer, so restore
-- both fields with the pinned reference's conditions: invoice_date only for
-- customer invoices, customer refunds and customer receipts, and
-- amount_residual only once the entry left draft. This mirrors the module view
-- XML (backend/modules/accounting/data/views.xml) so a module reinstall and a
-- migrated database agree.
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
                <field name="invoice_date" invisible="move_type not in (''out_invoice'', ''out_refund'', ''out_receipt'')"/>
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
            <field name="amount_residual" invisible="state == ''draft''"/>
        </group>
    </sheet>
</form>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.move' AND type = 'form' AND name = 'account.move.form';
