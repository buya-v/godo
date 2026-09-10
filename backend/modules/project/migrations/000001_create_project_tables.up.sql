-- Project Module Tables

-- Project Table
CREATE TABLE IF NOT EXISTS project_project (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    partner_id INTEGER REFERENCES res_partner(id) ON DELETE SET NULL,
    user_id INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    date_start DATE,
    date_end DATE,
    active BOOLEAN DEFAULT TRUE,
    description TEXT,
    color INTEGER DEFAULT 0,
    company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_project_project_partner ON project_project(partner_id);
CREATE INDEX IF NOT EXISTS idx_project_project_user ON project_project(user_id);
CREATE INDEX IF NOT EXISTS idx_project_project_active ON project_project(active);
CREATE INDEX IF NOT EXISTS idx_project_project_company ON project_project(company_id);

-- Project Task Stage Table
CREATE TABLE IF NOT EXISTS project_task_stage (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    sequence INTEGER DEFAULT 10,
    fold BOOLEAN DEFAULT FALSE,
    project_id INTEGER REFERENCES project_project(id) ON DELETE SET NULL,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_project_task_stage_project ON project_task_stage(project_id);
CREATE INDEX IF NOT EXISTS idx_project_task_stage_sequence ON project_task_stage(sequence);

-- Project Task Table
CREATE TABLE IF NOT EXISTS project_task (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    project_id INTEGER NOT NULL REFERENCES project_project(id) ON DELETE CASCADE,
    stage_id INTEGER REFERENCES project_task_stage(id) ON DELETE SET NULL,
    user_id INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    partner_id INTEGER REFERENCES res_partner(id) ON DELETE SET NULL,
    date_start DATE,
    date_end DATE,
    date_deadline DATE,
    progress INTEGER DEFAULT 0,
    allocated_hours NUMERIC(10, 2) DEFAULT 0.0,
    priority VARCHAR(20) DEFAULT 'normal',
    sequence INTEGER DEFAULT 10,
    state VARCHAR(20) DEFAULT 'normal',
    description TEXT,
    active BOOLEAN DEFAULT TRUE,
    color INTEGER DEFAULT 0,
    company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_project_task_project ON project_task(project_id);
CREATE INDEX IF NOT EXISTS idx_project_task_stage ON project_task(stage_id);
CREATE INDEX IF NOT EXISTS idx_project_task_user ON project_task(user_id);
CREATE INDEX IF NOT EXISTS idx_project_task_deadline ON project_task(date_deadline);
CREATE INDEX IF NOT EXISTS idx_project_task_priority ON project_task(priority);
CREATE INDEX IF NOT EXISTS idx_project_task_active ON project_task(active);
CREATE INDEX IF NOT EXISTS idx_project_task_company ON project_task(company_id);

-- Insert default stages (global, not project-specific)
INSERT INTO project_task_stage (name, sequence, fold) VALUES
    ('New', 1, FALSE),
    ('In Progress', 2, FALSE),
    ('Done', 3, TRUE),
    ('Cancelled', 4, TRUE)
ON CONFLICT DO NOTHING;
