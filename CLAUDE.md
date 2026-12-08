# GODO Project

## Project Overview
GODO is a modern business suite written in Go: a fully open, single-binary-targeted suite for public bodies, NGOs and cooperatives, with cooperative and membership management as the flagship. It has a modular architecture (ORM, security, i18n, mail/realtime bus, workflow engine) and a React web client. The single binary is a target, not the current state. The project is pre-release and not production-ready.

Read these before planning work:
- `docs/PRODUCT_SCOPE.md`: what godo is, what is in and out of scope, definition of done, current gaps (authoritative).
- `docs/research/MARKET_ALTERNATIVES.md`: positioning evidence.
- `docs/completeness/REPORT.md`: dated measured state, including the open P0 security gaps.

User-facing text calls the scoping entity an **Organisation**. Wire identifiers such as `res.company`, `company_id` and `allowed_company_ids` keep their historical names (the data model's heritage is Odoo); renaming them needs an explicit owner decision.

## Tech Stack
- **Backend**: Go (version in `backend/go.mod`) with Gin web framework
- **Frontend**: React 18 + TypeScript + Material-UI + Vite
- **Database**: PostgreSQL 15+
- **Cache**: Redis 7+
- **Testing**: Go testing, Playwright (E2E)
- **Containerization**: Docker Compose

## Project Structure
```
godo/
├── backend/
│   ├── cmd/
│   │   ├── server/         # Main API server
│   │   └── godo/           # CLI tool
│   ├── internal/
│   │   ├── api/            # REST API (middleware, routes)
│   │   ├── auth/           # Authentication (JWT, password)
│   │   ├── db/             # Database connection pool
│   │   ├── i18n/           # Internationalization
│   │   ├── models/         # Core model definitions
│   │   ├── modules/        # Module system (discovery, install)
│   │   ├── orm/            # ORM (operations, fields, constraints)
│   │   ├── security/       # Access control, record rules
│   │   └── testutil/       # Test utilities
│   ├── migrations/         # SQL migrations
│   └── modules/            # Installable modules (base, product, crm)
├── frontend/
│   ├── src/
│   │   ├── components/     # Reusable React components
│   │   ├── pages/          # Page components
│   │   ├── views/          # View types (list, form, calendar, graph, pivot)
│   │   ├── services/       # API client
│   │   ├── store/          # Redux store
│   │   └── i18n/           # Translations
│   └── e2e/                # Playwright E2E tests
├── docs/                   # Documentation
└── docker-compose.yml      # Development environment
```

## Key Commands

### Development
```bash
# Start all services
docker compose up -d

# Rebuild backend after changes
docker compose build backend && docker compose restart backend

# View logs
docker compose logs -f backend

# Access database
docker exec -it godo-postgres psql -U godo -d godo
```

### Backend
```bash
cd backend

# Build
go build ./...

# Run tests
go test ./...

# Run specific test
go test -v ./internal/api/rest/... -run TestName

# Format code
gofmt -w .
```

### Frontend
```bash
cd frontend

# Install dependencies
npm install

# Run dev server (if not using Docker)
npm run dev

# Run E2E tests
npx playwright test

# Type check
npx tsc --noEmit
```

## Core Concepts

### Models
Models are defined in `backend/internal/models/` and registered in the ORM registry. Each model maps to a PostgreSQL table.

### Security
- **Access Rights** (`ir.model.access`): CRUD permissions per model per group
- **Record Rules** (`ir.rule`): Domain-based row-level security
- **Field Access** (`ir.model.fields.access`): Field-level permissions

### Modules
Modules in `backend/modules/` are self-contained features with:
- `__manifest__.json`: Metadata and dependencies
- `models/`: Model definitions
- `data/`: Seed data (XML/JSON)
- `views/`: View definitions

### Actions & Menus
- Window actions (`ir.actions.act_window`): Open model views
- Menus (`ir.ui.menu`): Navigation hierarchy linked to actions

## Coding Standards

### Go (Backend)
- Use explicit error handling, no panic for recoverable errors
- Follow Go naming conventions (camelCase for private, PascalCase for public)
- Add context.Context as first parameter for functions that do I/O
- Use zerolog for structured logging
- Write table-driven tests

### TypeScript (Frontend)
- Use explicit types, avoid `any`
- Use functional components with hooks
- Handle loading and error states in all API calls
- Use Material-UI components consistently

### Database
- Use migrations for schema changes (never modify production directly)
- Use transactions for multi-step operations
- Add indexes for frequently queried columns

## API Conventions
- Base URL: `/api/v1`
- Authentication: Bearer token in Authorization header
- Model operations: `POST /api/v1/:model/search_read`, `POST /api/v1/:model/create`, etc.
- Response format: `{ "records": [...], "count": N }` or `{ "error": "message" }`

## Do NOT
- Commit secrets or credentials
- Skip error handling
- Use `any` type in TypeScript
- Modify migrations after they've been applied
- Uninstall the base module
- Push directly to main without testing

## Testing Checklist
Before committing:
1. `go build ./...` passes
2. `go test ./...` passes (or relevant tests)
3. Frontend compiles without TypeScript errors
4. Manual testing of affected features

## Debugging Tips
- Backend logs: `docker compose logs -f backend`
- Database queries: Check `log.Debug()` output
- Frontend: Browser DevTools Network/Console tabs
- API testing: Use curl or the included test scripts
