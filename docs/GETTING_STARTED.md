# Getting Started with Godo

godo is a modern business suite built with Go and React, aimed at public bodies, NGOs and cooperatives. Read [PRODUCT_SCOPE.md](PRODUCT_SCOPE.md) first for what it is and what is in scope. It is pre-release and not production-ready; this guide is for development.

## Prerequisites

- Go (version in `backend/go.mod`)
- Node.js 18+
- PostgreSQL 15+
- Docker & Docker Compose (recommended)

## Quick Start with Docker

The fastest way to get Godo running:

```bash
# Clone the repository
git clone https://github.com/your-org/godo.git
cd godo

# Start all services
docker compose up -d

# View logs
docker compose logs -f backend
```

The application will be available at:
- Frontend: http://localhost:4000
- Backend API: http://localhost:8081
- Health check: http://localhost:8081/health
- PostgreSQL: localhost:5434 (user, password and database `godo`); Redis: localhost:6380

The compose stack runs in development mode (`GODO_DEV=1`) and must not be exposed. Its ports are bound to 127.0.0.1. These logins exist only in development mode:
- **Admin**: login `admin`, password `admin`
- **Test user**: login `test`, password `test` (limited permissions)

## Production first run

Outside development mode the server is secure by default and needs explicit configuration:

1. **Set `SECRET_KEY`** (or `JWT_SECRET`) to a strong random value (for example `openssl rand -hex 32`). A missing, empty or published-default value makes the server exit at startup. In development mode a random key is used per process, so tokens do not survive a restart.
2. **Admin password.** On the first run the `admin` user is created with the password from `GODO_ADMIN_PASSWORD` (at least 12 characters; a shorter value stops the start). If it is unset, a one-time password is generated and logged once at warn level: read it from the log, log in and change it. The password is stored hashed. If an `admin` with the dev password `admin` already exists (database seeded in development mode), the password is rotated from `GODO_ADMIN_PASSWORD`, or the start is refused when it is unset.
3. **No `test`/`test`.** The test user is never created outside development mode; a dev-seeded `test` user with password `test` is deactivated at startup.
4. **Development mode is off** unless one of `GODO_DEV=1`, `DEVELOPMENT`, `GO_ENV=development` or `GODO_TEST=1` is set. Never set `GODO_TEST=1` in production: it enables development mode. Setting `GO_ENV=production` forces it off.
5. **Sessions.** After upgrading to this release every existing login token is rejected once, so users log in again. Logging out ends the user's sessions on every device, and changes to a user's groups, Organisations, active flag or password take effect immediately.
6. **Field access** is allow-unless-restricted by default (`FIELD_ACCESS_DEFAULT_ALLOW=true`); set it to `false` to deny fields that have no access row.
7. Do not use the compose file for production; it runs in development mode. See [SECURITY.md](SECURITY.md) for the full checklist.

## Local Development Setup

### Backend

```bash
cd backend

# Install dependencies
go mod download

# Set environment variables (or use .env file)
# (PostgreSQL and Redis from the compose file: postgres and redis services)
export DB_HOST=localhost
export DB_PORT=5434
export DB_USER=godo
export DB_PASSWORD=godo
export DB_NAME=godo
export REDIS_HOST=localhost
export REDIS_PORT=6380
export GODO_DEV=1

# Start the server (applies pending migrations at startup; listens on :8080)
go run ./cmd/server
```

### Frontend

```bash
cd frontend

# Install dependencies
npm install

# Start development server (port 4000), proxied to the host backend
VITE_PROXY_TARGET=http://localhost:8080 npm run dev
```

## Project Structure

```
godo/
├── backend/
│   ├── cmd/
│   │   ├── server/      # Main API server
│   │   └── godo/        # CLI tool
│   ├── internal/
│   │   ├── api/         # REST & JSON-RPC handlers
│   │   ├── auth/        # Authentication (JWT)
│   │   ├── db/          # Database connection
│   │   ├── i18n/        # Internationalization
│   │   ├── models/      # Bootstrap & core models
│   │   ├── modules/     # Module system
│   │   ├── orm/         # ORM operations
│   │   └── security/    # Access control
│   ├── migrations/      # Database migrations
│   └── modules/         # Business modules
│       ├── base/        # Core module
│       ├── product/     # Product management
│       └── crm/         # Customer relationship management
├── frontend/
│   ├── src/
│   │   ├── components/  # React components
│   │   ├── pages/       # Page components
│   │   ├── services/    # API services
│   │   ├── store/       # Redux store
│   │   └── views/       # View types (list, form, kanban, etc.)
│   └── e2e/             # Playwright tests
└── docs/                # Documentation
```

## CLI Tool (godo)

The `godo` CLI helps with common development tasks:

```bash
# Build the CLI
cd backend
go build -o godo ./cmd/godo

# Show help
./godo --help
```

### Common Commands

```bash
# Database migrations
./godo migrate up              # Run all pending migrations
./godo migrate status          # Show migration status
./godo migrate create add_xyz  # Create new migration

# Module management
./godo module list             # List available modules
./godo module install crm      # Install a module

# Scaffolding
./godo scaffold mymodule --display-name "My Module"  # Create new module
./godo model add mymodule lead                       # Add model to module
./godo field add mymodule lead phone char            # Add field to model

# Testing
./godo test -v                 # Run tests verbosely
./godo test -c                 # Run with coverage
./godo test --cover-html       # Generate HTML coverage report

# User management
./godo user create --login john --name "John Doe" --password secret

# Interactive shell
./godo shell
```

## API Overview

### REST API

Base URL: `http://localhost:8081/api/v1` (Docker) or `http://localhost:8080/api/v1` (server run on the host)

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/:model` | List records with pagination |
| GET | `/:model/:id` | Get single record |
| POST | `/:model` | Create record |
| PUT | `/:model/:id` | Update record |
| DELETE | `/:model/:id` | Delete record |
| POST | `/:model/search_read` | Search with domain |

### Authentication

```bash
# Login
curl -X POST http://localhost:8081/auth/login \
  -H "Content-Type: application/json" \
  -d '{"login": "admin", "password": "admin"}'

# Use the token
curl http://localhost:8081/api/v1/res.partner \
  -H "Authorization: Bearer <token>"
```

### Pagination

```bash
# List with pagination
curl "http://localhost:8081/api/v1/res.partner?limit=10&offset=0&include_total=true"

# Response includes pagination metadata
{
  "records": [...],
  "pagination": {
    "total": 100,
    "limit": 10,
    "offset": 0,
    "has_next": true,
    "has_prev": false
  }
}
```

### Search with Domain

```bash
# Search partners in specific country
curl -X POST http://localhost:8081/api/v1/res.partner/search_read \
  -H "Content-Type: application/json" \
  -d '{
    "domain": [["country_id", "=", 1]],
    "fields": ["name", "email", "phone"],
    "limit": 20
  }'
```

### JSON-RPC

```bash
curl -X POST http://localhost:8081/jsonrpc \
  -H "Content-Type: application/json" \
  -d '{
    "jsonrpc": "2.0",
    "method": "call",
    "params": {
      "model": "res.partner",
      "method": "search_read",
      "args": [[["active", "=", true]]],
      "kwargs": {"fields": ["name", "email"]}
    },
    "id": 1
  }'
```

## Creating a Module

### 1. Scaffold the Module

```bash
./godo scaffold sales --display-name "Sales" --author "Your Company"
```

This creates:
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

### 2. Define Models

Edit `modules/sales/models/models.go`:

```go
package models

import "godo/internal/orm/registry"

func init() {
    saleOrderFields := map[string]*registry.Field{
        "id":          registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
        "name":        registry.NewField("name", "char", "Order Reference", true, false, false, "", "", "", "", nil),
        "partner_id":  registry.NewField("partner_id", "many2one", "Customer", true, false, false, "res.partner", "", "", "", nil),
        "date_order":  registry.NewField("date_order", "datetime", "Order Date", true, false, false, "", "", "", "", nil),
        "amount_total": registry.NewField("amount_total", "float", "Total", false, true, false, "", "", "_compute_amount", "line_ids", []string{"line_ids"}),
        "state":       registry.NewField("state", "selection", "Status", false, false, false, "", "", "", "", nil),
        "line_ids":    registry.NewField("line_ids", "one2many", "Order Lines", false, false, false, "sale.order.line,order_id", "", "", "", nil),
        "created_at":  registry.NewField("created_at", "datetime", "Created At", false, true, false, "", "", "", "", nil),
        "updated_at":  registry.NewField("updated_at", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
    }
    if err := registry.GetRegistry().Register(
        registry.NewModel("sale.order", "sale_order", "Sales Orders", "", saleOrderFields),
    ); err != nil {
        panic(err)
    }
}
```

### 3. Create Migration

Edit `modules/sales/migrations/000001_create_tables.up.sql`:

```sql
CREATE TABLE IF NOT EXISTS sale_order (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    partner_id INTEGER REFERENCES res_partner(id),
    date_order TIMESTAMP WITH TIME ZONE NOT NULL,
    amount_total DECIMAL(15, 2) DEFAULT 0,
    state VARCHAR(50) DEFAULT 'draft',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_sale_order_partner_id ON sale_order(partner_id);
CREATE INDEX idx_sale_order_state ON sale_order(state);
```

### 4. Define Views

Edit `modules/sales/data/views.xml`:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<data>
    <record id="sale_order_view_list" model="ir.ui.view">
        <field name="name">sale.order.list</field>
        <field name="model">sale.order</field>
        <field name="type">list</field>
        <field name="arch" type="xml">
            <list string="Sales Orders" default_order="date_order desc">
                <field name="name"/>
                <field name="partner_id"/>
                <field name="date_order"/>
                <field name="amount_total" sum="Total"/>
                <field name="state"/>
            </list>
        </field>
    </record>

    <!-- Menu -->
    <record id="sale_menu_root" model="ir.ui.menu">
        <field name="name">Sales</field>
        <field name="sequence">30</field>
    </record>

    <!-- Action -->
    <record id="sale_order_action" model="ir.actions.act_window">
        <field name="name">Sales Orders</field>
        <field name="res_model">sale.order</field>
        <field name="view_mode">list,form</field>
    </record>

    <!-- Access Rights -->
    <record id="access_sale_order_all" model="ir.model.access">
        <field name="name">sale.order full access</field>
        <field name="model_id" ref="model_sale_order"/>
        <field name="perm_read">1</field>
        <field name="perm_write">1</field>
        <field name="perm_create">1</field>
        <field name="perm_unlink">1</field>
    </record>
</data>
```

### 5. Install the Module

```bash
./godo module install sales
```

## Field Types

| Type | Description | Example |
|------|-------------|---------|
| `char` | String (max 255) | `name`, `email` |
| `text` | Long text | `description`, `notes` |
| `integer` | Integer | `sequence`, `quantity` |
| `float` | Decimal | `price`, `amount` |
| `boolean` | True/False | `active`, `is_company` |
| `date` | Date only | `date_of_birth` |
| `datetime` | Date and time | `created_at` |
| `selection` | Dropdown | `state`, `type` |
| `many2one` | Foreign key | `partner_id` |
| `one2many` | Reverse relation | `order_line_ids` |
| `many2many` | M2M relation | `tag_ids` |

## Security

### Access Rights

Control CRUD permissions per model:

```xml
<record id="access_model_user" model="ir.model.access">
    <field name="name">model access for users</field>
    <field name="model_id" ref="model_sale_order"/>
    <field name="group_id" ref="group_sale_user"/>
    <field name="perm_read">1</field>
    <field name="perm_write">1</field>
    <field name="perm_create">1</field>
    <field name="perm_unlink">0</field>
</record>
```

### Record Rules

Filter records based on user context:

```xml
<record id="rule_own_leads" model="ir.rule">
    <field name="name">Users see own leads</field>
    <field name="model_id" ref="model_crm_lead"/>
    <field name="domain">[("user_id", "=", user.id)]</field>
</record>
```

## Testing

```bash
# Run all tests
./godo test

# Run with coverage
./godo test -c

# Run specific package
go test ./internal/orm/operations/... -v

# Frontend E2E tests
cd frontend
npx playwright test
```

## Environment Variables

| Variable | Description | Default |
|----------|-------------|---------|
| `DB_HOST` | Database host | `localhost` |
| `DB_PORT` | Database port | `5432` |
| `DB_USER` | Database user | `godo` |
| `DB_PASSWORD` | Database password | `godo` |
| `DB_NAME` | Database name | `godo` |
| `SECRET_KEY` (or `JWT_SECRET`) | JWT signing secret. Required outside development mode (the server refuses to start without a non-default value); in development mode a random per-process key is used | none |
| `GODO_ADMIN_PASSWORD` | Initial `admin` password on first run outside development mode (min. 12 characters) | generated once, logged |
| `FIELD_ACCESS_DEFAULT_ALLOW` | Policy for fields with no field-access row | `true` |
| `SERVER_PORT` | API server port | `8080` |
| `LOG_LEVEL` | Log level | `info` |
| `LOG_FORMAT` | Log format (json/text) | `json` |

## Next Steps

- Read the [Module Development Guide](./development/MODULE_DEVELOPMENT.md)
- Explore the [API Reference](./api/API_REFERENCE.md)
- Read the [Product Scope](./PRODUCT_SCOPE.md) and the [completeness review](./completeness/REPORT.md)
- See [Testing Guide](./testing/README_TESTING.md)
