-- APP-ACC-001t: drop account.account's dead Odoo 15/16 type surface.
--
-- The pinned Odoo 18 reference (godo_ref_apps, fields_get of account.account)
-- has no account.account.type model and no user_type_id or internal_type
-- field: account_type, a stored selection with the 18-value vocabulary, replaced
-- all three. godo already serves account_type's semantics under the name
-- internal_type (APP-ACC-001q, migration 000022 mapped every stored row onto
-- that vocabulary), so this migration renames the column rather than moving
-- data and removes the superseded model.
--
-- No backfill from account_account_type is needed. Only the five seeded chart
-- accounts ever had a user_type_id, and each was inserted by migration 000004
-- with BOTH its own internal_type value and a user_type_id pointing at the
-- matching account_account_type row, so internal_type -- not the 15-row
-- account_account_type table -- is the source of every served type value.
-- (000004's subselects read account_account_type only to build user_type_id;
-- 000022 then mapped internal_type onto the reference vocabulary.) The 15 rows
-- still hold godo's older spellings, which appear nowhere in the reference's
-- 18 values, so copying them onto account_type would be wrong.
--
-- Idempotent: the rename is guarded and the drops use IF EXISTS, so a fresh
-- database (where the module migration creates account_type directly) and an
-- existing one both reach the same state.

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_schema = current_schema()
                 AND table_name = 'account_account'
                 AND column_name = 'internal_type')
       AND NOT EXISTS (SELECT 1 FROM information_schema.columns
                       WHERE table_schema = current_schema()
                         AND table_name = 'account_account'
                         AND column_name = 'account_type') THEN
        ALTER TABLE account_account RENAME COLUMN internal_type TO account_type;
    END IF;
END $$;

ALTER TABLE account_account DROP COLUMN IF EXISTS user_type_id;
DROP TABLE IF EXISTS account_account_type;

-- The seeded list and form arches in ir_ui_view still name the dropped fields.
-- Module data loading seeds a view once and does not rewrite its arch, so the
-- rows the module already installed must be rewritten here, matching
-- data/views.xml (the 000007 slice set the same precedent in reverse).
UPDATE ir_ui_view
SET arch = '<list string="Chart of Accounts">
    <field name="code"/>
    <field name="name"/>
    <field name="account_type"/>
    <field name="reconcile"/>
    <field name="company_id" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.account' AND type = 'list' AND name = 'account.account.list';

UPDATE ir_ui_view
SET arch = '<form string="Account">
    <sheet>
        <group>
            <group>
                <field name="code"/>
                <field name="name"/>
                <field name="account_type"/>
            </group>
            <group>
                <field name="reconcile"/>
                <field name="deprecated"/>
                <field name="company_id"/>
            </group>
        </group>
    </sheet>
</form>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.account' AND type = 'form' AND name = 'account.account.form';
