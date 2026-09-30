-- ORM-001e: user-facing "Company" terminology becomes "Organisation".
--
-- Labels and display copy only. No identifier, table, column, model, relation
-- or API field is renamed -- `res.company`, the res_company table, company_id,
-- company_ids, allowed_company_ids and every FK column stay exactly as they
-- are, because they are the Odoo wire contract.
--
-- Three ir_ui_view rows (Companies List/Form/Search) are seeded into an
-- installed database by core migrations 000016 and 000056, not by a data file,
-- so editing the module XML cannot reach them. One ir_ui_menu and two
-- ir_actions_act_window rows are seeded from data/menus.xml and
-- data/actions.xml; the data loader only reads those on install, so the same
-- rewrite is applied here for an already-installed base module.
--
-- The res.company list/form views also quote the old term inside their stored
-- arch string; rewrite those too. The match is the quoted attribute value, so
-- `string="Company Information"` is deliberately NOT touched.

-- ir_model.name is also seeded from the registry on install and is only
-- inserted (ON CONFLICT DO NOTHING) afterwards, so an installed database keeps
-- the old label unless it is rewritten here.
UPDATE ir_model SET name = 'Organisations' WHERE model = 'res.company' AND name = 'Companies';
UPDATE ir_ui_menu SET name = 'Organisations' WHERE name = 'Companies';
UPDATE ir_actions_act_window SET name = 'Organisations' WHERE name = 'Companies';
UPDATE ir_ui_view SET name = 'Organisations List'
    WHERE model = 'res.company' AND type = 'list' AND name = 'Companies List';
UPDATE ir_ui_view SET name = 'Organisations Form'
    WHERE model = 'res.company' AND type = 'form' AND name = 'Companies Form';
UPDATE ir_ui_view SET name = 'Organisations Search'
    WHERE model = 'res.company' AND type = 'search' AND name = 'Companies Search';
UPDATE ir_ui_view SET arch = replace(arch, 'string="Search Companies"', 'string="Search Organisations"')
    WHERE model = 'res.company';
UPDATE ir_ui_view SET arch = replace(arch, 'string="Companies"', 'string="Organisations"')
    WHERE model = 'res.company';
UPDATE ir_ui_view SET arch = replace(arch, 'string="Company"', 'string="Organisation"')
    WHERE model = 'res.company';
