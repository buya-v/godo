-- ACT-001: the installer's uninstall used to delete menus only by the window
-- action they point at, so a module's root menu and its action-less submenus
-- survived, lost their ir_model_data rows when those were cleared, and stayed
-- behind as unowned duplicates; every reinstall added another set.
--
-- The shape left on disk is therefore: a root menu with no ir_model_data row
-- whose name matches a root menu the same module still owns by xmlid, plus the
-- same-named root's unowned descendants.
--
-- This is deliberately conservative: a root menu is only removed when another
-- root menu of the same name IS owned, so a genuinely hand-created root menu
-- that never had an external ID is left alone; and a root whose subtree holds
-- any menu that IS owned by an external ID is left alone too, because
-- ir_ui_menu.parent_id is ON DELETE CASCADE and deleting the root would take
-- that owned menu with it.
WITH RECURSIVE owned_roots AS (
    SELECT DISTINCT m.name
    FROM ir_ui_menu m
    JOIN ir_model_data d
      ON d.model = 'ir.ui.menu' AND d.res_id = m.id
    WHERE m.parent_id IS NULL
),
candidate_roots AS (
    -- Unowned roots that duplicate an owned root's name.
    SELECT m.id
    FROM ir_ui_menu m
    WHERE m.parent_id IS NULL
      AND m.name IN (SELECT name FROM owned_roots)
      AND NOT EXISTS (
          SELECT 1 FROM ir_model_data d
          WHERE d.model = 'ir.ui.menu' AND d.res_id = m.id
      )
),
candidate_trees AS (
    SELECT id AS root_id, id FROM candidate_roots
    UNION
    SELECT t.root_id, c.id
    FROM ir_ui_menu c
    JOIN candidate_trees t ON c.parent_id = t.id
),
safe_roots AS (
    -- Only roots whose whole subtree is unowned: the cascade would delete an
    -- owned descendant along with its root.
    SELECT r.id
    FROM candidate_roots r
    WHERE NOT EXISTS (
        SELECT 1
        FROM candidate_trees t
        JOIN ir_model_data d ON d.model = 'ir.ui.menu' AND d.res_id = t.id
        WHERE t.root_id = r.id
    )
),
doomed AS (
    SELECT id FROM safe_roots
    UNION
    -- Their descendants that carry no external ID (a module-loaded child always
    -- has one, so an unowned child under an unowned root is a leftover too).
    SELECT c.id
    FROM ir_ui_menu c
    JOIN doomed p ON c.parent_id = p.id
    WHERE NOT EXISTS (
        SELECT 1 FROM ir_model_data d
        WHERE d.model = 'ir.ui.menu' AND d.res_id = c.id
    )
)
DELETE FROM ir_ui_menu
WHERE id IN (SELECT id FROM doomed);
