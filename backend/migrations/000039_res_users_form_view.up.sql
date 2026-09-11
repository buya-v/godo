-- WEB-002: give res.users a form arch so a server onchange has a visible,
-- arch-backed browser path.
--
-- res.users.on_change_login already fills email from an email-shaped login,
-- but the model had only a list view. The generic form route renders no fields
-- without an arch, so the browser suite could observe the onchange request but
-- never its answer. Declaring the two fields the onchange reads and writes
-- makes the returned value land in a real input.
--
-- Guarded so re-running on a database that already carries the module's form
-- view does not create a duplicate.
INSERT INTO ir_ui_view (model, type, name, arch, priority, active, create_date, write_date)
SELECT 'res.users', 'form', 'Users Form',
'<form>
    <sheet>
        <group>
            <field name="login"/>
            <field name="email"/>
        </group>
    </sheet>
</form>', 10, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM ir_ui_view WHERE model = 'res.users' AND type = 'form'
);
