-- Remove timestamp indexes

-- User timestamps
DROP INDEX IF EXISTS idx_res_users_updated_at;
DROP INDEX IF EXISTS idx_res_users_created_at;
DROP INDEX IF EXISTS idx_res_users_company_id;

-- Partner timestamps
DROP INDEX IF EXISTS idx_res_partner_updated_at;
DROP INDEX IF EXISTS idx_res_partner_created_at;

-- Product timestamps
DROP INDEX IF EXISTS idx_product_product_updated_at;
DROP INDEX IF EXISTS idx_product_product_created_at;

-- Menu ordering
DROP INDEX IF EXISTS idx_ir_ui_menu_sequence;
DROP INDEX IF EXISTS idx_ir_ui_menu_parent_sequence;

-- View ordering
DROP INDEX IF EXISTS idx_ir_ui_view_priority;
DROP INDEX IF EXISTS idx_ir_ui_view_model_type;

-- Access control
DROP INDEX IF EXISTS idx_ir_model_access_model_active;
DROP INDEX IF EXISTS idx_ir_rule_model_global;

-- Company filtering
DROP INDEX IF EXISTS idx_res_partner_company_active;

-- CRM indexes
DROP INDEX IF EXISTS idx_crm_lead_updated_at;
DROP INDEX IF EXISTS idx_crm_lead_created_at;
DROP INDEX IF EXISTS idx_crm_lead_stage;

-- Sales indexes
DROP INDEX IF EXISTS idx_sale_order_updated_at;
DROP INDEX IF EXISTS idx_sale_order_created_at;
DROP INDEX IF EXISTS idx_sale_order_state;
DROP INDEX IF EXISTS idx_sale_order_partner;

-- Project indexes
DROP INDEX IF EXISTS idx_project_task_updated_at;
DROP INDEX IF EXISTS idx_project_task_created_at;
DROP INDEX IF EXISTS idx_project_task_stage;
DROP INDEX IF EXISTS idx_project_task_project;

-- Inventory indexes
DROP INDEX IF EXISTS idx_stock_move_updated_at;
DROP INDEX IF EXISTS idx_stock_move_state;

-- Translation indexes
DROP INDEX IF EXISTS idx_ir_translation_lang_model;
DROP INDEX IF EXISTS idx_ir_translation_updated_at;
