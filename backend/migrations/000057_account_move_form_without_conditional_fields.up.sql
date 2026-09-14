-- VIEW-001 review of 000056: the pinned reference declares invoice_date and
-- amount_residual on the account.move form, but only conditionally visible
-- (invoice_date only for customer invoices, refunds and receipts; amount_residual
-- hidden while the entry is a draft). godo's view API and form renderer do not
-- evaluate invisible expressions, so 000056 made both show on every entry,
-- including a new draft journal entry where the reference shows neither.
-- Restore the form without them until conditional visibility is supported
-- (queued); every other 000056 change stays.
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
