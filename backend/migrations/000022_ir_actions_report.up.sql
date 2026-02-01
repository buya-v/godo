-- Report actions table
CREATE TABLE IF NOT EXISTS ir_actions_report (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    model VARCHAR(255) NOT NULL,
    report_type VARCHAR(32) DEFAULT 'pdf' CHECK (report_type IN ('pdf', 'html', 'xlsx', 'csv', 'text')),
    report_name VARCHAR(255),
    template TEXT,
    print_report_name VARCHAR(255),
    multi BOOLEAN DEFAULT FALSE,
    attachment VARCHAR(255),
    binding_model VARCHAR(255),
    binding_type VARCHAR(32) DEFAULT 'report' CHECK (binding_type IN ('report', 'action')),
    active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Many2many relation for groups
CREATE TABLE IF NOT EXISTS ir_actions_report_groups_rel (
    report_id INTEGER NOT NULL REFERENCES ir_actions_report(id) ON DELETE CASCADE,
    group_id INTEGER NOT NULL REFERENCES res_groups(id) ON DELETE CASCADE,
    PRIMARY KEY (report_id, group_id)
);

-- Indexes
CREATE INDEX IF NOT EXISTS idx_ir_actions_report_model ON ir_actions_report(model);
CREATE INDEX IF NOT EXISTS idx_ir_actions_report_binding ON ir_actions_report(binding_model, binding_type);
CREATE INDEX IF NOT EXISTS idx_ir_actions_report_active ON ir_actions_report(active) WHERE active = TRUE;

COMMENT ON TABLE ir_actions_report IS 'Report actions for generating documents';
COMMENT ON COLUMN ir_actions_report.model IS 'Model to generate report for';
COMMENT ON COLUMN ir_actions_report.report_type IS 'Output format: pdf, html, xlsx, csv, text';
COMMENT ON COLUMN ir_actions_report.template IS 'Go template for report content';
COMMENT ON COLUMN ir_actions_report.multi IS 'Can print multiple records at once';
COMMENT ON COLUMN ir_actions_report.attachment IS 'Attachment filename pattern';
COMMENT ON COLUMN ir_actions_report.binding_model IS 'Model to bind action to';
COMMENT ON COLUMN ir_actions_report.binding_type IS 'How to bind: report or action';
