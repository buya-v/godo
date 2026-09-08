-- Performance indexes for timestamp-based sorting and pagination
-- These indexes dramatically improve ORDER BY performance for common pagination patterns

-- User timestamps (most frequently queried)
CREATE INDEX IF NOT EXISTS idx_res_users_updated_at ON res_users(updated_at DESC) WHERE active = TRUE;
CREATE INDEX IF NOT EXISTS idx_res_users_created_at ON res_users(created_at DESC) WHERE active = TRUE;
CREATE INDEX IF NOT EXISTS idx_res_users_company_id ON res_users(company_id) WHERE active = TRUE;

-- Partner timestamps
CREATE INDEX IF NOT EXISTS idx_res_partner_updated_at ON res_partner(updated_at DESC) WHERE active = TRUE;
CREATE INDEX IF NOT EXISTS idx_res_partner_created_at ON res_partner(created_at DESC) WHERE active = TRUE;

-- Product timestamps (high-volume table)
CREATE INDEX IF NOT EXISTS idx_product_product_updated_at ON product_product(updated_at DESC) WHERE active = TRUE;
CREATE INDEX IF NOT EXISTS idx_product_product_created_at ON product_product(created_at DESC) WHERE active = TRUE;

-- Menu sequence for navigation ordering
CREATE INDEX IF NOT EXISTS idx_ir_ui_menu_sequence ON ir_ui_menu(sequence);
CREATE INDEX IF NOT EXISTS idx_ir_ui_menu_parent_sequence ON ir_ui_menu(parent_id, sequence);

-- View ordering
CREATE INDEX IF NOT EXISTS idx_ir_ui_view_priority ON ir_ui_view(priority);
CREATE INDEX IF NOT EXISTS idx_ir_ui_view_model_type ON ir_ui_view(model, type);

-- Access control composite indexes
CREATE INDEX IF NOT EXISTS idx_ir_model_access_model_active ON ir_model_access(model_id) WHERE active = TRUE;
CREATE INDEX IF NOT EXISTS idx_ir_rule_model_global ON ir_rule(model_id, global) WHERE active = TRUE;

-- Company filtering (common join pattern)
CREATE INDEX IF NOT EXISTS idx_res_partner_company_active ON res_partner(company_id) WHERE active = TRUE;

-- CRM lead/opportunity tables if they exist
DO $$
BEGIN
    IF EXISTS (SELECT FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'crm_lead') THEN
        CREATE INDEX IF NOT EXISTS idx_crm_lead_updated_at ON crm_lead(updated_at DESC) WHERE active = TRUE;
        CREATE INDEX IF NOT EXISTS idx_crm_lead_created_at ON crm_lead(created_at DESC) WHERE active = TRUE;
        CREATE INDEX IF NOT EXISTS idx_crm_lead_stage ON crm_lead(stage_id) WHERE active = TRUE;
    END IF;
END $$;

-- Sales order tables if they exist
DO $$
BEGIN
    IF EXISTS (SELECT FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'sale_order') THEN
        CREATE INDEX IF NOT EXISTS idx_sale_order_updated_at ON sale_order(updated_at DESC);
        CREATE INDEX IF NOT EXISTS idx_sale_order_created_at ON sale_order(created_at DESC);
        CREATE INDEX IF NOT EXISTS idx_sale_order_state ON sale_order(state);
        CREATE INDEX IF NOT EXISTS idx_sale_order_partner ON sale_order(partner_id);
    END IF;
END $$;

-- Project task tables if they exist
DO $$
BEGIN
    IF EXISTS (SELECT FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'project_task') THEN
        CREATE INDEX IF NOT EXISTS idx_project_task_updated_at ON project_task(updated_at DESC);
        CREATE INDEX IF NOT EXISTS idx_project_task_created_at ON project_task(created_at DESC);
        CREATE INDEX IF NOT EXISTS idx_project_task_stage ON project_task(stage_id);
        CREATE INDEX IF NOT EXISTS idx_project_task_project ON project_task(project_id);
    END IF;
END $$;

-- Inventory tables if they exist
DO $$
BEGIN
    IF EXISTS (SELECT FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'stock_move') THEN
        CREATE INDEX IF NOT EXISTS idx_stock_move_updated_at ON stock_move(updated_at DESC);
        CREATE INDEX IF NOT EXISTS idx_stock_move_state ON stock_move(state);
    END IF;
END $$;

-- Translation table for i18n lookups
DO $$
BEGIN
    IF EXISTS (SELECT FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'ir_translation') THEN
        IF EXISTS (SELECT FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'ir_translation' AND column_name = 'model') THEN
            CREATE INDEX IF NOT EXISTS idx_ir_translation_lang_model ON ir_translation(lang, model);
        END IF;
        CREATE INDEX IF NOT EXISTS idx_ir_translation_updated_at ON ir_translation(updated_at DESC);
    END IF;
END $$;
