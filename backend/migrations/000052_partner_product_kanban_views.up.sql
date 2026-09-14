-- VIEW-003: the pinned Odoo 18 reference serves a kanban arch for res.partner
-- and product.product; godo only had list/form/search. res.partner and
-- product.product views are not module XML -- their ir_ui_view rows come from
-- the core migrations (000016, 000041, 000042, 000045, 000051) -- so the two
-- kanban rows are inserted here. The product module's data/views.xml is not in
-- its manifest, so a product module view would never install; the row is
-- therefore owned by core migrations like the other product.product views.
--
-- The arches keep only fields godo registers. The reference names fields godo
-- does not register (avatar_128, image_128, category_id, function,
-- meeting_count, sale_order_count, activity_ids, color, is_favorite,
-- activity_state, lst_price) and mail-dependent widgets (kanban_activity); the
-- differential fixtures record those as reference-only. Both served kanban
-- field sets are pinned in internal/compatdiff (res.partner in
-- view_arch_differential_test.go, product.product in
-- view_arch_extended_differential_test.go) and both window actions advertise
-- the kanban mode (base/actions.xml, product/actions.xml).

INSERT INTO ir_ui_view (model, type, name, arch, priority, active, create_date, write_date)
SELECT 'res.partner', 'kanban', 'Partners Kanban',
'<kanban sample="1">
    <field name="is_company"/>
    <field name="active"/>
    <templates>
        <t t-name="card" class="flex-row">
            <widget name="web_ribbon" title="Archived" bg_color="text-bg-danger" invisible="active"/>
            <main class="ps-2 ps-md-0">
                <div class="mb-1">
                    <field name="display_name" class="mb-0 fw-bold fs-5"/>
                    <field t-if="record.parent_id.raw_value" class="text-muted" name="parent_id"/>
                </div>
                <div t-if="record.city.raw_value or record.country.raw_value">
                    <field name="city"/>
                    <span t-if="record.city.raw_value and record.country.raw_value">, </span>
                    <field name="country"/>
                </div>
                <field name="email" class="text-truncate"/>
                <footer><div>
                    <a t-if="record.opportunity_count.value" class="btn btn-sm btn-link smaller" name="action_view_opportunity" role="button" type="object">
                        <i class="fa fa-star me-1" aria-label="Opportunities" role="img" title="Opportunities"/>
                        <field name="opportunity_count"/>
                    </a>
                </div></footer>
            </main>
        </t>
    </templates>
</kanban>', 10, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM ir_ui_view
    WHERE model = 'res.partner' AND type = 'kanban' AND name = 'Partners Kanban'
);

INSERT INTO ir_ui_view (model, type, name, arch, priority, active, create_date, write_date)
SELECT 'product.product', 'kanban', 'Products Kanban',
'<kanban sample="1">
    <templates>
        <t t-name="card" class="row g-0">
            <main class="col-10 pe-2">
                <div class="d-flex mb-1 h5">
                    <field name="name"/>
                </div>
                <span t-if="record.default_code.value">
                    [<field name="default_code"/>]
                </span>
                <span>
                    Price: <field name="list_price"/>
                </span>
            </main>
        </t>
    </templates>
</kanban>', 10, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM ir_ui_view
    WHERE model = 'product.product' AND type = 'kanban' AND name = 'Products Kanban'
);
