# Module Development Guide

This guide covers everything you need to know to develop modules for Godo.

## Module Structure

A Godo module follows this structure:

```
modules/mymodule/
├── __manifest__.json      # Module metadata
├── mymodule.go           # Go package entry point
├── models/               # Model definitions
│   ├── model_one.go
│   └── model_two.go
├── data/                 # XML data files
│   └── views.xml         # Views, menus, actions, access rights
├── migrations/           # Database migrations
│   ├── 000001_init.up.sql
│   └── 000001_init.down.sql
├── static/               # Static assets (CSS, JS, images)
│   ├── css/
│   └── js/
└── post_install.go       # Optional post-install hook
```

## The Manifest File

The `__manifest__.json` defines module metadata:

```json
{
  "name": "My Module",
  "version": "1.0.0",
  "author": "Your Company",
  "description": "Short description of what this module does",
  "category": "Sales",
  "depends": ["base", "product"],
  "data": [
    "data/views.xml",
    "data/demo_data.xml"
  ],
  "auto_install": false,
  "installable": true,
  "application": true,
  "icon": "shopping-cart",
  "website": "https://your-company.com"
}
```

### Manifest Fields

| Field | Type | Description |
|-------|------|-------------|
| `name` | string | Display name |
| `version` | string | Semantic version |
| `author` | string | Author/company name |
| `description` | string | Module description |
| `category` | string | Category for grouping |
| `depends` | array | Required modules |
| `data` | array | Data files to load |
| `auto_install` | bool | Auto-install when dependencies met |
| `installable` | bool | Can be installed |
| `application` | bool | Is a main application |
| `icon` | string | Icon name (Lucide icons) |
| `website` | string | Project website |

## Defining Models

Models are defined using the registry pattern.

### Basic Model

```go
package models

import "godo/internal/orm/registry"

func init() {
    fields := map[string]*registry.Field{
        "id":         registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
        "name":       registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
        "active":     registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
        "created_at": registry.NewField("created_at", "datetime", "Created At", false, true, false, "", "", "", "", nil),
        "updated_at": registry.NewField("updated_at", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
    }

    if err := registry.GetRegistry().Register(
        registry.NewModel("mymodule.record", "mymodule_record", "My Records", "", fields),
    ); err != nil {
        panic(err)
    }
}
```

### Field Definition

```go
registry.NewField(
    name,           // Field name (snake_case)
    fieldType,      // Type: char, text, integer, float, boolean, date, datetime, selection, many2one, one2many, many2many
    label,          // Display label
    required,       // Is required
    readonly,       // Is readonly
    store,          // Store in database (false for computed)
    relation,       // Related model for relational fields
    selection,      // Selection options (JSON string)
    compute,        // Compute method name
    depends,        // Comma-separated dependency fields
    dependsList,    // Dependency fields as slice
)
```

### Field Types in Detail

#### Char and Text

```go
// Short string (max 255 chars)
"name": registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),

// Long text
"description": registry.NewField("description", "text", "Description", false, false, false, "", "", "", "", nil),

// With translation support
"name": registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil).SetTranslate(true),
```

#### Numeric Fields

```go
// Integer
"quantity": registry.NewField("quantity", "integer", "Quantity", false, false, false, "", "", "", "", nil),

// Float/Decimal
"price": registry.NewField("price", "float", "Price", false, false, false, "", "", "", "", nil),
```

#### Date and DateTime

```go
// Date only
"date_of_birth": registry.NewField("date_of_birth", "date", "Date of Birth", false, false, false, "", "", "", "", nil),

// Date and time
"scheduled_date": registry.NewField("scheduled_date", "datetime", "Scheduled Date", false, false, false, "", "", "", "", nil),
```

#### Boolean

```go
"active": registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
"is_company": registry.NewField("is_company", "boolean", "Is Company", false, false, false, "", "", "", "", nil),
```

#### Selection

```go
"state": registry.NewField("state", "selection", "Status", false, false, false, "",
    `[{"value": "draft", "label": "Draft"}, {"value": "confirmed", "label": "Confirmed"}, {"value": "done", "label": "Done"}]`,
    "", "", nil),

"priority": registry.NewField("priority", "selection", "Priority", false, false, false, "",
    `[{"value": "0", "label": "Low"}, {"value": "1", "label": "Medium"}, {"value": "2", "label": "High"}]`,
    "", "", nil),
```

#### Many2one (Foreign Key)

```go
// Reference to another model
"partner_id": registry.NewField("partner_id", "many2one", "Customer", false, false, false, "res.partner", "", "", "", nil),
"company_id": registry.NewField("company_id", "many2one", "Company", false, false, false, "res.company", "", "", "", nil),
"user_id": registry.NewField("user_id", "many2one", "Assigned To", false, false, false, "res.users", "", "", "", nil),
```

#### One2many (Reverse Relation)

```go
// Reverse of many2one - format: "related.model,foreign_key_field"
"line_ids": registry.NewField("line_ids", "one2many", "Order Lines", false, false, false, "sale.order.line,order_id", "", "", "", nil),
"activity_ids": registry.NewField("activity_ids", "one2many", "Activities", false, false, false, "crm.activity,lead_id", "", "", "", nil),
```

#### Many2many

```go
// Many-to-many relation
"tag_ids": registry.NewField("tag_ids", "many2many", "Tags", false, false, false, "crm.tag", "", "", "", nil),
"member_ids": registry.NewField("member_ids", "many2many", "Members", false, false, false, "res.users", "", "", "", nil),
```

### Computed Fields

Computed fields derive their value from other fields:

```go
// Computed field with dependencies
"display_name": registry.NewField("display_name", "char", "Display Name", false, true, false, "", "",
    "_compute_display_name", "name,code", []string{"name", "code"}),

"amount_total": registry.NewField("amount_total", "float", "Total Amount", false, true, false, "", "",
    "_compute_amount_total", "line_ids", []string{"line_ids"}),
```

Register the compute method:

```go
// In your module's init or post_install
func RegisterComputeMethods(pool *db.Pool, reg *registry.Registry) error {
    model, _ := reg.Get("sale.order")

    model.RegisterComputeMethod("_compute_amount_total", func(ctx context.Context, record map[string]interface{}) (interface{}, error) {
        // Calculate total from lines
        lines := record["line_ids"].([]interface{})
        var total float64
        for _, line := range lines {
            lineData := line.(map[string]interface{})
            total += lineData["price_subtotal"].(float64)
        }
        return total, nil
    })

    return nil
}
```

## Migrations

### Creating Migrations

Use the CLI:

```bash
./godo migrate create add_sale_tables --module sales
```

Or create manually in `modules/sales/migrations/`:

### Migration SQL

**000001_create_tables.up.sql:**
```sql
-- Create sale_order table
CREATE TABLE IF NOT EXISTS sale_order (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    partner_id INTEGER REFERENCES res_partner(id),
    user_id INTEGER REFERENCES res_users(id),
    company_id INTEGER REFERENCES res_company(id),
    date_order TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    amount_untaxed DECIMAL(15, 2) DEFAULT 0,
    amount_tax DECIMAL(15, 2) DEFAULT 0,
    amount_total DECIMAL(15, 2) DEFAULT 0,
    state VARCHAR(50) DEFAULT 'draft',
    note TEXT,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Create indexes
CREATE INDEX idx_sale_order_partner_id ON sale_order(partner_id);
CREATE INDEX idx_sale_order_user_id ON sale_order(user_id);
CREATE INDEX idx_sale_order_state ON sale_order(state);
CREATE INDEX idx_sale_order_date_order ON sale_order(date_order);

-- Create updated_at trigger
CREATE OR REPLACE FUNCTION update_sale_order_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = CURRENT_TIMESTAMP;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trigger_sale_order_updated_at
    BEFORE UPDATE ON sale_order
    FOR EACH ROW
    EXECUTE FUNCTION update_sale_order_updated_at();

-- Insert default data
INSERT INTO sale_order (name, state) VALUES ('SO001', 'draft')
ON CONFLICT DO NOTHING;
```

**000001_create_tables.down.sql:**
```sql
DROP TABLE IF EXISTS sale_order CASCADE;
DROP FUNCTION IF EXISTS update_sale_order_updated_at();
```

## Views

Views are defined in XML and loaded from the `data/` directory.

### List View

```xml
<record id="sale_order_view_list" model="ir.ui.view">
    <field name="name">sale.order.list</field>
    <field name="model">sale.order</field>
    <field name="type">list</field>
    <field name="arch" type="xml">
        <list string="Sales Orders" default_order="date_order desc">
            <field name="name"/>
            <field name="partner_id"/>
            <field name="user_id"/>
            <field name="date_order"/>
            <field name="amount_total" sum="Total Amount"/>
            <field name="state"/>
        </list>
    </field>
</record>
```

#### List View Attributes

| Attribute | Description |
|-----------|-------------|
| `string` | View title |
| `default_order` | Default sort order |
| `editable` | "top" or "bottom" for inline editing |

#### Field Attributes in List

| Attribute | Description |
|-----------|-------------|
| `sum` | Show sum in footer |
| `avg` | Show average in footer |
| `widget` | Custom widget (e.g., "handle", "priority") |
| `invisible` | Hide column conditionally |

### Form View

```xml
<record id="sale_order_view_form" model="ir.ui.view">
    <field name="name">sale.order.form</field>
    <field name="model">sale.order</field>
    <field name="type">form</field>
    <field name="arch" type="xml">
        <form string="Sales Order">
            <header>
                <field name="state" widget="statusbar"/>
            </header>
            <sheet>
                <group>
                    <group string="Customer Information">
                        <field name="partner_id"/>
                        <field name="date_order"/>
                    </group>
                    <group string="Sales Information">
                        <field name="user_id"/>
                        <field name="company_id"/>
                    </group>
                </group>
                <notebook>
                    <page string="Order Lines">
                        <field name="line_ids">
                            <list editable="bottom">
                                <field name="product_id"/>
                                <field name="quantity"/>
                                <field name="price_unit"/>
                                <field name="price_subtotal"/>
                            </list>
                        </field>
                    </page>
                    <page string="Notes">
                        <field name="note"/>
                    </page>
                </notebook>
                <group>
                    <group>
                        <field name="amount_untaxed"/>
                        <field name="amount_tax"/>
                        <field name="amount_total"/>
                    </group>
                </group>
            </sheet>
        </form>
    </field>
</record>
```

### Kanban View

```xml
<record id="crm_lead_view_kanban" model="ir.ui.view">
    <field name="name">crm.lead.kanban</field>
    <field name="model">crm.lead</field>
    <field name="type">kanban</field>
    <field name="arch" type="xml">
        <kanban default_group_by="stage_id" default_order="probability desc">
            <field name="name"/>
            <field name="partner_id"/>
            <field name="expected_revenue"/>
            <field name="probability"/>
            <field name="user_id"/>
            <field name="stage_id"/>
        </kanban>
    </field>
</record>
```

## Menus and Actions

### Actions

```xml
<!-- Window Action -->
<record id="sale_order_action" model="ir.actions.act_window">
    <field name="name">Sales Orders</field>
    <field name="res_model">sale.order</field>
    <field name="view_mode">list,form,kanban</field>
    <field name="domain">[("state", "!=", "cancelled")]</field>
    <field name="context">{"default_state": "draft"}</field>
</record>
```

### Menus

```xml
<!-- Root Menu -->
<record id="sale_menu_root" model="ir.ui.menu">
    <field name="name">Sales</field>
    <field name="sequence">30</field>
</record>

<!-- Submenu -->
<record id="sale_menu_orders" model="ir.ui.menu">
    <field name="name">Orders</field>
    <field name="parent_id" ref="sale_menu_root"/>
    <field name="sequence">10</field>
</record>

<!-- Menu Item with Action -->
<record id="sale_menu_all_orders" model="ir.ui.menu">
    <field name="name">All Orders</field>
    <field name="parent_id" ref="sale_menu_orders"/>
    <field name="action">sale_order_action</field>
    <field name="sequence">10</field>
</record>
```

## Access Control

### Access Rights (ir.model.access)

Define CRUD permissions:

```xml
<!-- Full access for managers -->
<record id="access_sale_order_manager" model="ir.model.access">
    <field name="name">sale.order manager access</field>
    <field name="model_id" ref="model_sale_order"/>
    <field name="group_id" ref="group_sale_manager"/>
    <field name="perm_read">1</field>
    <field name="perm_write">1</field>
    <field name="perm_create">1</field>
    <field name="perm_unlink">1</field>
</record>

<!-- Read-only for users -->
<record id="access_sale_order_user" model="ir.model.access">
    <field name="name">sale.order user access</field>
    <field name="model_id" ref="model_sale_order"/>
    <field name="group_id" ref="group_sale_user"/>
    <field name="perm_read">1</field>
    <field name="perm_write">0</field>
    <field name="perm_create">0</field>
    <field name="perm_unlink">0</field>
</record>
```

### Record Rules (ir.rule)

Filter records based on user:

```xml
<!-- Users only see their own orders -->
<record id="rule_sale_order_own" model="ir.rule">
    <field name="name">Users see own orders</field>
    <field name="model_id" ref="model_sale_order"/>
    <field name="domain">[("user_id", "=", user.id)]</field>
    <field name="group_id" ref="group_sale_user"/>
</record>

<!-- Managers see all orders in their company -->
<record id="rule_sale_order_company" model="ir.rule">
    <field name="name">Managers see company orders</field>
    <field name="model_id" ref="model_sale_order"/>
    <field name="domain">[("company_id", "=", user.company_id)]</field>
    <field name="group_id" ref="group_sale_manager"/>
</record>
```

## Post-Install Hooks

Run code after module installation:

```go
// post_install.go
package sales

import (
    "context"
    "godo/internal/db"
    "godo/internal/orm/registry"
)

func PostInstall(ctx context.Context, pool *db.Pool, reg *registry.Registry) error {
    // Create default data
    _, err := pool.Exec(ctx, `
        INSERT INTO sale_team (name, active)
        VALUES ('Default Team', true)
        ON CONFLICT DO NOTHING
    `)
    if err != nil {
        return err
    }

    // Register compute methods
    // ...

    return nil
}
```

## Static Assets

Place CSS, JS, and images in `static/`:

```
modules/sales/static/
├── css/
│   └── sales.css
├── js/
│   └── sales.js
└── img/
    └── logo.png
```

Access via: `/static/sales/css/sales.css`

## Testing

Create tests in your module:

```go
// models/sale_order_test.go
package models

import (
    "testing"
    "godo/internal/testutil"
)

func TestSaleOrderCreate(t *testing.T) {
    ctx, pool := testutil.SetupTestDB(t)
    defer testutil.CleanupTestDB(t, pool)

    // Create a sale order
    result, err := operations.Create(ctx, pool, reg, "sale.order", map[string]interface{}{
        "name": "SO001",
        "partner_id": 1,
    })

    if err != nil {
        t.Fatalf("Failed to create order: %v", err)
    }

    // Verify
    if result["name"] != "SO001" {
        t.Errorf("Expected name SO001, got %v", result["name"])
    }
}
```

Run tests:

```bash
./godo test --module sales
```

## Best Practices

1. **Naming Conventions**
   - Models: `module.model` (e.g., `sale.order`)
   - Tables: `module_model` (e.g., `sale_order`)
   - Fields: `snake_case`

2. **Dependencies**
   - Always declare dependencies in manifest
   - Avoid circular dependencies

3. **Migrations**
   - Always provide down migration
   - Use `IF NOT EXISTS` for idempotency
   - Add indexes for foreign keys

4. **Security**
   - Define access rights for all models
   - Use record rules for multi-tenancy
   - Never trust client input

5. **Performance**
   - Use computed fields wisely (they add overhead)
   - Index frequently queried fields
   - Use `fields` parameter in search_read
