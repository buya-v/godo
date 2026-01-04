---
paths: "backend/migrations/*.sql,backend/modules/**/migrations/*.sql"
---

# SQL Migration Rules

## Migration Files
- Format: `NNNNNN_description.up.sql` and `NNNNNN_description.down.sql`
- Number sequentially (000001, 000002, etc.)
- Keep migrations small and focused
- NEVER modify migrations after they've been applied to any environment

## Table Naming
- Use snake_case for table and column names
- Model `ir.ui.menu` -> table `ir_ui_menu`
- Many2many relation tables: `<model1>_<model2>_rel`

## Common Patterns

### Create Table
```sql
CREATE TABLE IF NOT EXISTS table_name (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    description TEXT,
    active BOOLEAN DEFAULT TRUE,
    sequence INTEGER DEFAULT 10,
    parent_id INTEGER REFERENCES table_name(id) ON DELETE SET NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_table_name_active ON table_name(active);
CREATE INDEX idx_table_name_parent ON table_name(parent_id);
```

### Add Column
```sql
ALTER TABLE table_name
    ADD COLUMN IF NOT EXISTS new_column VARCHAR(255);
```

### Add Foreign Key
```sql
ALTER TABLE child_table
    ADD CONSTRAINT fk_child_parent
    FOREIGN KEY (parent_id) REFERENCES parent_table(id)
    ON DELETE CASCADE;
```

### Many2many Relation Table
```sql
CREATE TABLE IF NOT EXISTS model1_model2_rel (
    model1_id INTEGER NOT NULL REFERENCES model1(id) ON DELETE CASCADE,
    model2_id INTEGER NOT NULL REFERENCES model2(id) ON DELETE CASCADE,
    PRIMARY KEY (model1_id, model2_id)
);

CREATE INDEX idx_model1_model2_rel_m1 ON model1_model2_rel(model1_id);
CREATE INDEX idx_model1_model2_rel_m2 ON model1_model2_rel(model2_id);
```

## Down Migrations
- Always provide reversible migrations when possible
- Use `DROP TABLE IF EXISTS` for safety
- Use `ALTER TABLE ... DROP COLUMN IF EXISTS`

## Security Data
```sql
-- Access rights
INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink)
VALUES ('access_model_group',
    (SELECT id FROM ir_model WHERE model = 'model.name'),
    (SELECT id FROM res_groups WHERE name = 'Group Name'),
    true, true, true, false
);

-- Record rules
INSERT INTO ir_rule (name, model_id, domain_force, global)
VALUES ('rule_name',
    (SELECT id FROM ir_model WHERE model = 'model.name'),
    '[["user_id", "=", user.id]]',
    false
);
```

## Reserved Words
Quote reserved words in PostgreSQL:
- `"limit"` (not limit)
- `"user"` (not user)
- `"order"` (not order)
