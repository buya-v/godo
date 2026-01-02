# godo Improvement Plan

Based on comprehensive codebase review. Last updated: January 2025.

## Current Status: 85% Core Platform Complete

### Completed Features
- User/Group management with permissions
- Model-level CRUD with access rights
- Field-level access control
- Record rules (domain-based filtering)
- One2many/Many2many relational fields
- Computed fields with dependency tracking
- View inheritance with XPath
- Module system with discovery/installation
- i18n translations and locale formatting
- Multi-company support
- Audit logging
- CSV export
- E2E test suite

---

## Priority 1: Core Platform Polish (1-2 weeks)

### 1.1 Field-Level Permissions Enforcement
**Status:** Schema exists, needs full enforcement
**Files:** `backend/internal/security/field_access.go`

- [ ] Ensure field filtering in all Read operations
- [ ] Block writes to restricted fields
- [ ] Add field permission checks in API responses
- [ ] Unit tests for field access scenarios

### 1.2 Enhanced i18n Features
**Status:** Basic translations work, formatting partial
**Files:** `backend/internal/i18n/`, `frontend/src/i18n/`

- [ ] Date/time formatting per locale
- [ ] Number/currency formatting
- [ ] Translation management UI
- [ ] Missing translation fallback handling

### 1.3 Static Asset Handling
**Status:** Module structure exists, not loaded
**Files:** `backend/internal/modules/loader.go`

- [ ] Load CSS/JS from module `static/` directories
- [ ] Asset bundling for production
- [ ] Cache headers for static files

---

## Priority 2: Developer Experience (2-4 weeks)

### 2.1 CLI Enhancements
**Status:** Basic scaffold exists
**Files:** `backend/cmd/godo/`

- [ ] `godo model add <name>` - Add model to existing module
- [ ] `godo field add <model> <field>` - Add field to model
- [ ] `godo migrate create <name>` - Create migration file
- [ ] `godo test` - Run tests with coverage
- [ ] Interactive prompts for scaffold options

### 2.2 Development Server
- [ ] Hot reload for backend code changes
- [ ] Auto-migration on model changes
- [ ] Debug mode with verbose SQL logging
- [ ] Request/response inspector

### 2.3 Documentation
- [ ] Getting started guide
- [ ] Module development tutorial
- [ ] API client examples (Python, JS)
- [ ] Deployment guide (Docker, Kubernetes)

---

## Priority 3: Additional Modules (1-2 months)

### 3.1 CRM Module
**Depends on:** base
- [ ] `res.partner` enhancements (contacts, companies)
- [ ] Lead/opportunity pipeline
- [ ] Activity tracking
- [ ] Email integration hooks

### 3.2 Sales Module
**Depends on:** base, product, crm
- [ ] Sales orders
- [ ] Quotations
- [ ] Pricing rules
- [ ] Discounts

### 3.3 Inventory Module
**Depends on:** base, product
- [ ] Stock locations
- [ ] Stock moves
- [ ] Inventory adjustments
- [ ] Warehouse operations

### 3.4 Accounting Module (Basic)
**Depends on:** base
- [ ] Chart of accounts
- [ ] Journal entries
- [ ] Invoicing
- [ ] Payment tracking

---

## Priority 4: Enterprise Features (2-3 months)

### 4.1 Workflow Engine
- [ ] State machine for records
- [ ] Approval workflows
- [ ] Email notifications
- [ ] Scheduled actions

### 4.2 Advanced Reporting
- [ ] Report builder UI
- [ ] PDF generation
- [ ] Scheduled reports
- [ ] Dashboard widgets

### 4.3 Integration APIs
- [ ] Webhook system (outgoing)
- [ ] Webhook receivers (incoming)
- [ ] OAuth2 provider
- [ ] REST API versioning

### 4.4 Data Import/Export
- [ ] CSV/Excel import wizard
- [ ] Field mapping UI
- [ ] Duplicate detection
- [ ] Batch processing

---

## Technical Debt

### Code Quality
- [ ] Increase test coverage to 80%+
- [ ] Add benchmarks for critical paths
- [ ] Profile memory usage under load
- [ ] Document internal APIs

### Performance
- [ ] Query optimization (N+1 issues)
- [ ] Redis caching for frequent queries
- [ ] Connection pool tuning
- [ ] Lazy loading for large datasets

### Security
- [ ] CSRF tokens for state-changing operations
- [ ] Rate limiting refinement
- [ ] SQL injection audit
- [ ] Secrets management review

---

## Architecture Decisions

### Confirmed Patterns
- **ORM:** Custom implementation (no third-party)
- **API:** REST + JSON-RPC dual protocol
- **Auth:** JWT with configurable expiry
- **Frontend:** React + Redux + Material-UI
- **Database:** PostgreSQL only (no multi-DB)

### Open Questions
- WebSocket for real-time updates vs SSE
- GraphQL support (future consideration)
- Multi-tenant architecture (schema vs row-level)
- Plugin marketplace infrastructure

---

## Quick Wins (Can do anytime)

1. **Add health check details** - DB connection, Redis, memory stats
2. **Improve error messages** - Include field names in validation errors
3. **Add request ID** - For log correlation
4. **Pagination metadata** - Total count, has_next, has_prev
5. **Bulk operation limits** - Prevent accidental mass updates
6. **API response compression** - gzip for large responses

---

## Metrics to Track

| Metric | Current | Target |
|--------|---------|--------|
| Backend test coverage | ~60% | 80% |
| E2E test count | 13 specs | 30 specs |
| API response time (p95) | TBD | <100ms |
| Build time | TBD | <30s |
| Docker image size | TBD | <100MB |

---

## Next Actions

1. Complete field-level permission enforcement
2. Add i18n date/number formatting
3. Create CRM module scaffold
4. Write getting started documentation
5. Set up CI/CD with GitHub Actions
