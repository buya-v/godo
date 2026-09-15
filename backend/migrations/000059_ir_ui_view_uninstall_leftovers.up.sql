-- VIEW-002: remove the duplicate ir_ui_view rows left by earlier module
-- reinstalls.
--
-- Before the uninstall fix in this change, removeModuleData deleted a module's
-- ir_model_data rows without deleting views whose model was not named after the
-- module (accounting's account.journal list, inventory's stock.warehouse list).
-- The view lost its external ID; the module's own reinstalled row kept one. A
-- view with no ir_model_data row whose (model, type, name) matches a view that
-- does have one is therefore a leftover, and it ties the module's own row on
-- priority, so a query that resolves a view by name can serve the leftover
-- rather than the module's row.
--
-- Delete every such leftover, and first any view that inherits from one
-- (inherit_id). The child is selected explicitly rather than left to the
-- inherit_id ON DELETE CASCADE, and its inherit_id is not re-pointed at the
-- surviving twin: the child is a descendant of a leaked row, not of the
-- module's own row, so there is nothing to keep.

WITH RECURSIVE owned AS (
    SELECT DISTINCT v.model, v.type, v.name
    FROM ir_ui_view v
    JOIN ir_model_data d ON d.model = 'ir.ui.view' AND d.res_id = v.id
),
leftovers AS (
    SELECT v.id
    FROM ir_ui_view v
    WHERE NOT EXISTS (
        SELECT 1 FROM ir_model_data d
        WHERE d.model = 'ir.ui.view' AND d.res_id = v.id
    )
    AND EXISTS (
        SELECT 1 FROM owned o
        WHERE o.model = v.model AND o.type = v.type AND o.name = v.name
    )
),
doomed AS (
    SELECT id FROM leftovers
    UNION
    SELECT c.id
    FROM ir_ui_view c
    JOIN doomed p ON c.inherit_id = p.id
)
DELETE FROM ir_ui_view WHERE id IN (SELECT id FROM doomed);
