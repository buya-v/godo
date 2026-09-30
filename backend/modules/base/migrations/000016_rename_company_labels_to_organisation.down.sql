-- Reverses 000016: restores the "Company" display copy on the seeded rows.
--
-- Like the up migration this touches display text only and leaves every
-- identifier untouched.

UPDATE ir_model SET name = 'Companies' WHERE model = 'res.company' AND name = 'Organisations';
UPDATE ir_ui_menu SET name = 'Companies' WHERE name = 'Organisations';
UPDATE ir_actions_act_window SET name = 'Companies' WHERE name = 'Organisations';
UPDATE ir_ui_view SET name = 'Companies List'
    WHERE model = 'res.company' AND type = 'list' AND name = 'Organisations List';
UPDATE ir_ui_view SET name = 'Companies Form'
    WHERE model = 'res.company' AND type = 'form' AND name = 'Organisations Form';
UPDATE ir_ui_view SET name = 'Companies Search'
    WHERE model = 'res.company' AND type = 'search' AND name = 'Organisations Search';
UPDATE ir_ui_view SET arch = replace(arch, 'string="Search Organisations"', 'string="Search Companies"')
    WHERE model = 'res.company';
UPDATE ir_ui_view SET arch = replace(arch, 'string="Organisations"', 'string="Companies"')
    WHERE model = 'res.company';
UPDATE ir_ui_view SET arch = replace(arch, 'string="Organisation"', 'string="Company"')
    WHERE model = 'res.company';
