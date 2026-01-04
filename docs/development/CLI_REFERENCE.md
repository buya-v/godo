# Godo CLI Reference

The `godo` CLI provides commands for database management, module operations, scaffolding, and testing.

## Installation

```bash
cd backend
go build -o godo ./cmd/godo

# Or install globally
go install ./cmd/godo
```

## Commands Overview

```
godo <command> [arguments]

Commands:
  version     Show version information
  migrate     Database migrations
  module      Module management
  model       Add models to modules
  field       Add fields to models
  scaffold    Create new modules
  test        Run tests
  db          Database operations
  user        User management
  shell       Interactive shell
```

---

## version

Display version information.

```bash
godo version
```

**Output:**
```
godo version 1.0.0
```

---

## migrate

Manage database migrations.

### migrate up

Run pending migrations.

```bash
# Run all pending migrations
godo migrate up

# Run specific migration
godo migrate up 000005_add_users.up.sql
```

**Output:**
```
Running migration: 000005_add_users.up.sql
✓ Migration 000005_add_users.up.sql applied successfully
```

### migrate down

Rollback a migration.

```bash
godo migrate down 000005_add_users
```

**Output:**
```
Rolling back migration: 000005_add_users.down.sql
✓ Migration rolled back successfully
```

### migrate status

Show migration status.

```bash
godo migrate status
```

**Output:**
```
Migration Status:
------------------------------------------------------------
Migration                                Status
------------------------------------------------------------
000001_init.up.sql                       Applied
000002_add_partners.up.sql               Applied
000003_add_products.up.sql               Pending
```

### migrate create

Create new migration files.

```bash
# Core migration
godo migrate create add_invoices

# Module-specific migration
godo migrate create add_taxes --module sales
```

**Output:**
```
✓ Migration files created:
  - ./backend/migrations/000006_add_invoices.up.sql
  - ./backend/migrations/000006_add_invoices.down.sql

Next steps:
  1. Edit 000006_add_invoices.up.sql with your SQL statements
  2. Edit 000006_add_invoices.down.sql with rollback statements
  3. Run 'godo migrate up' to apply
```

---

## module

Manage Godo modules.

### module list

List all available modules.

```bash
godo module list
```

**Output:**
```
Available Modules:
------------------------------------------------------------
Name         Version   Installed   Description
------------------------------------------------------------
base         1.0.0     Yes         Core module
product      1.0.0     Yes         Product management
crm          1.0.0     No          Customer Relationship Management
```

### module install

Install a module.

```bash
godo module install crm
```

**Output:**
```
Installing module: crm
  - Checking dependencies...
  - Running migrations...
  - Loading views...
  - Setting up access rights...
✓ Module 'crm' installed successfully
```

### module uninstall

Uninstall a module.

```bash
godo module uninstall crm
```

### module update

Update a module (reloads views and data).

```bash
godo module update crm
```

---

## scaffold

Create a new module from template.

```bash
godo scaffold <module_name> [options]
```

### Options

| Option | Description |
|--------|-------------|
| `--display-name` | Human-readable name |
| `--author` | Module author |
| `--description` | Module description |
| `--depends` | Comma-separated dependencies |

### Examples

```bash
# Basic scaffold
godo scaffold sales

# With options
godo scaffold sales \
  --display-name "Sales Management" \
  --author "My Company" \
  --description "Manage sales orders and invoices" \
  --depends "base,product"
```

**Output:**
```
✓ Module 'sales' created successfully at modules/sales

Next steps:
  1. Edit modules/sales/__manifest__.json to configure your module
  2. Add models in modules/sales/models/
  3. Add views in modules/sales/data/views.xml
  4. Run 'godo module install sales' to install
```

**Created Structure:**
```
modules/sales/
├── __manifest__.json
├── sales.go
├── models/
│   └── models.go
├── data/
│   └── views.xml
├── migrations/
│   ├── 000001_create_tables.up.sql
│   └── 000001_create_tables.down.sql
└── static/
    └── .gitkeep
```

---

## model

Add a model to an existing module.

```bash
godo model add <module> <model_name> [options]
```

### Options

| Option | Description |
|--------|-------------|
| `--table` | Custom table name |
| `--label` | Display label |

### Examples

```bash
# Add order model to sales module
godo model add sales order

# With custom table name
godo model add sales order_line --table sale_order_line --label "Order Lines"
```

**Output:**
```
✓ Model 'sale.order' added to module 'sales'
  - Created models/sale_order_model.go
  - Created migration 000002_add_sale_order.up.sql
  - Updated data/views.xml
```

---

## field

Add a field to an existing model.

```bash
godo field add <module> <model> <field_name> <field_type> [options]
```

### Field Types

| Type | Description |
|------|-------------|
| `char` | String (max 255) |
| `text` | Long text |
| `integer` | Integer number |
| `float` | Decimal number |
| `boolean` | True/false |
| `date` | Date only |
| `datetime` | Date and time |
| `selection` | Dropdown choices |
| `many2one` | Foreign key |
| `one2many` | Reverse relation |
| `many2many` | Many-to-many |

### Options

| Option | Description |
|--------|-------------|
| `--label` | Field display label |
| `--required` | Make field required |
| `--readonly` | Make field readonly |
| `--relation` | Related model (for relational fields) |
| `--selection` | JSON selection options |

### Examples

```bash
# Add simple char field
godo field add sales order customer_ref char --label "Customer Reference"

# Add required field
godo field add sales order payment_term char --required

# Add many2one field
godo field add sales order warehouse_id many2one --relation "stock.warehouse" --label "Warehouse"

# Add selection field
godo field add sales order priority selection \
  --selection '[{"value":"low","label":"Low"},{"value":"high","label":"High"}]'
```

**Output:**
```
✓ Field 'customer_ref' added to model 'sale.order'
  - Updated models/sale_order_model.go
  - Created migration 000003_add_customer_ref.up.sql
```

---

## test

Run tests with optional coverage.

```bash
godo test [options] [packages...]
```

### Options

| Option | Description |
|--------|-------------|
| `-v` | Verbose output |
| `-c`, `--coverage` | Run with coverage |
| `--cover-html` | Generate HTML coverage report |
| `--race` | Enable race detector |
| `--functional` | Run functional tests |
| `--module` | Test specific module |

### Examples

```bash
# Run all tests
godo test

# Verbose with coverage
godo test -v -c

# Generate HTML report
godo test --cover-html

# Test specific package
godo test ./internal/orm/operations/...

# Run functional tests
godo test --functional

# Test specific module
godo test --module crm
```

**Output:**
```
Running tests...
=== RUN   TestCreate
--- PASS: TestCreate (0.05s)
=== RUN   TestRead
--- PASS: TestRead (0.03s)

PASS
coverage: 78.5% of statements
ok      godo/internal/orm/operations    0.234s
```

---

## db

Database operations.

### db reset

Reset the database (drop and recreate all tables).

```bash
godo db reset
```

**Warning:** This will delete all data!

**Output:**
```
⚠️  This will delete all data in the database.
Are you sure? (y/N): y
Dropping all tables...
Running migrations...
✓ Database reset complete
```

### db seed

Load seed/demo data.

```bash
godo db seed
```

---

## user

User management commands.

### user create

Create a new user.

```bash
godo user create [options]
```

### Options

| Option | Description |
|--------|-------------|
| `--login` | Login username (required) |
| `--name` | Display name (required) |
| `--password` | Password (required) |
| `--email` | Email address |
| `--admin` | Create as admin user |

### Examples

```bash
# Create regular user
godo user create --login john --name "John Doe" --password secret123

# Create admin user
godo user create --login admin2 --name "Admin User" --password admin123 --admin

# With email
godo user create --login jane --name "Jane Smith" --password pass123 --email jane@example.com
```

**Output:**
```
✓ User 'john' created successfully
  ID: 5
  Login: john
  Name: John Doe
```

### user list

List all users.

```bash
godo user list
```

### user reset-password

Reset a user's password.

```bash
godo user reset-password --login john --password newpassword
```

---

## shell

Start an interactive shell for database queries and ORM operations.

```bash
godo shell
```

**Interactive Shell:**
```
godo shell v1.0.0
Type 'help' for available commands, 'exit' to quit.

godo> SELECT * FROM res_partner LIMIT 5;
+----+-------------+------------------+
| id | name        | email            |
+----+-------------+------------------+
| 1  | Admin       | admin@godo.local |
| 2  | Test User   | test@godo.local  |
+----+-------------+------------------+

godo> .models
Available models: res.partner, res.users, res.company, product.product...

godo> .search res.partner [["active", "=", true]]
Found 25 records

godo> exit
Goodbye!
```

### Shell Commands

| Command | Description |
|---------|-------------|
| `.models` | List all registered models |
| `.search <model> <domain>` | Search records |
| `.read <model> <id>` | Read a record |
| `.create <model> <json>` | Create a record |
| `.help` | Show help |
| `.exit` or `exit` | Exit shell |

---

## Environment Variables

The CLI respects these environment variables:

| Variable | Description | Default |
|----------|-------------|---------|
| `DB_HOST` | Database host | `localhost` |
| `DB_PORT` | Database port | `5432` |
| `DB_USER` | Database user | `godo` |
| `DB_PASSWORD` | Database password | `godo` |
| `DB_NAME` | Database name | `godo` |
| `DB_SSLMODE` | SSL mode | `disable` |
| `LOG_LEVEL` | Log level | `info` |

You can also use a `.env` file in the project root.

---

## Exit Codes

| Code | Description |
|------|-------------|
| 0 | Success |
| 1 | General error |
| 2 | Invalid arguments |
| 3 | Database connection error |
| 4 | Migration error |

---

## Examples Workflow

### Creating a New Module End-to-End

```bash
# 1. Scaffold the module
godo scaffold invoicing --display-name "Invoicing" --depends "base,sales"

# 2. Add models
godo model add invoicing invoice
godo model add invoicing invoice_line

# 3. Add fields
godo field add invoicing invoice partner_id many2one --relation "res.partner" --required
godo field add invoicing invoice date_invoice date --required
godo field add invoicing invoice amount_total float --readonly

godo field add invoicing invoice_line invoice_id many2one --relation "invoicing.invoice" --required
godo field add invoicing invoice_line product_id many2one --relation "product.product"
godo field add invoicing invoice_line quantity float --required
godo field add invoicing invoice_line price_unit float --required

# 4. Run migrations
godo migrate up

# 5. Install the module
godo module install invoicing

# 6. Create a test user
godo user create --login invoicer --name "Invoice Manager" --password invoice123

# 7. Run tests
godo test --module invoicing
```
