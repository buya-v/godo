# Contributing to GODO

Thank you for your interest in contributing to GODO! This document provides guidelines and information for contributors. Read [docs/PRODUCT_SCOPE.md](docs/PRODUCT_SCOPE.md) first: it defines what godo is and what is out of scope. To report a vulnerability, see [SECURITY.md](SECURITY.md); do not open a public issue.

## Development Setup

### Prerequisites

- Go (version in `backend/go.mod`)
- Node.js 18+
- PostgreSQL 15+
- Docker & Docker Compose (optional, for containerized development)

### Getting Started

1. **Clone the repository**
   ```bash
   git clone https://github.com/buya-v/godo.git
   cd godo
   ```

2. **Set up the database**
   ```bash
   # Using Docker (PostgreSQL on localhost:5434, Redis on localhost:6380)
   docker compose up -d postgres redis

   # Or configure your local PostgreSQL and point the DB_* variables at it
   createdb godo
   ```

3. **Install backend dependencies**
   ```bash
   cd backend
   go mod download
   make install-tools  # Installs air, golangci-lint
   ```

4. **Install frontend dependencies**
   ```bash
   cd frontend
   npm install
   ```

5. **Migrations** are applied automatically when the server starts (run it from `backend/`). See [docs/GETTING_STARTED.md](docs/GETTING_STARTED.md) for the environment variables.

6. **Start development servers**
   ```bash
   # Backend with hot reload
   cd backend && make dev

   # Frontend (new terminal)
   cd frontend && npm run dev
   ```

## Project Structure

```
godo/
├── backend/
│   ├── cmd/
│   │   ├── server/     # Main server entry point
│   │   └── godo/       # CLI tool
│   ├── internal/
│   │   ├── api/        # REST and JSON-RPC handlers
│   │   ├── auth/       # Authentication
│   │   ├── config/     # Configuration
│   │   ├── db/         # Database pool
│   │   ├── i18n/       # Internationalization
│   │   ├── models/     # Core model bootstrapping
│   │   ├── modules/    # Module system
│   │   ├── orm/        # ORM implementation
│   │   └── security/   # Access control
│   ├── migrations/     # SQL migrations
│   └── modules/        # Built-in modules (base, product, crm)
├── frontend/
│   ├── src/
│   │   ├── components/ # Reusable UI components
│   │   ├── pages/      # Page components
│   │   ├── services/   # API clients
│   │   ├── store/      # Redux store
│   │   └── views/      # View renderers (list, form, calendar, etc.)
│   └── e2e/            # Playwright E2E tests
└── docs/               # Documentation
```

## Code Style

### Go

- Follow [Effective Go](https://go.dev/doc/effective_go)
- Use `gofmt` for formatting (run `make fmt`)
- Run linter before committing: `make lint`
- Keep functions focused and under 50 lines when possible
- Use meaningful variable names
- Add comments for exported functions and types

```go
// Good
func (s *Service) CheckAccess(ctx context.Context, userID int64, model string, perm Permission) error {
    // Implementation
}

// Avoid
func (s *Service) CA(c context.Context, u int64, m string, p Permission) error {
    // Implementation
}
```

### TypeScript/React

- Use functional components with hooks
- Use TypeScript for all new code
- Follow React naming conventions (PascalCase for components)
- Keep components focused on a single responsibility
- Use the existing services layer for API calls

```typescript
// Good
export function PartnerList(): JSX.Element {
  const { data, loading } = useApiQuery('res.partner', []);
  // ...
}

// Avoid
export function partnerlist() {
  // Direct fetch calls, no types
}
```

## Git Workflow

### Branch Naming

- `feature/description` - New features
- `fix/description` - Bug fixes
- `refactor/description` - Code refactoring
- `docs/description` - Documentation changes
- `test/description` - Test additions/changes

### Commit Messages

Follow [Conventional Commits](https://www.conventionalcommits.org/):

```
type(scope): description

[optional body]

[optional footer]
```

Types:
- `feat` - New feature
- `fix` - Bug fix
- `docs` - Documentation
- `refactor` - Code refactoring
- `test` - Adding tests
- `chore` - Build, CI, tooling

Examples:
```
feat(orm): add Many2many field support
fix(auth): handle expired JWT tokens gracefully
docs(api): add Python client examples
refactor(modules): simplify view inheritance logic
test(security): add record rules test coverage
```

### Pull Requests

1. Create a feature branch from `main`
2. Make your changes with clear, atomic commits
3. Run tests: `make test` (backend), `npm test` (frontend)
4. Run linter: `make lint` (backend)
5. Update documentation if needed
6. Submit PR with:
   - Clear description of changes
   - Link to related issue(s)
   - Screenshots for UI changes
   - Test plan

## Testing

### Backend Tests

```bash
cd backend

# Run all tests
make test

# Run with coverage
make test-cover

# Run specific package
make test-package PKG=./internal/orm/operations

# Run with race detector
make test-race
```

Test file naming: `*_test.go` in the same package

### Frontend Tests

```bash
cd frontend

# Unit/component tests
npm test

# E2E tests
npm run test:e2e
```

### Writing Tests

- Test public interfaces, not implementation details
- Use table-driven tests for multiple scenarios
- Mock external dependencies
- Test error conditions, not just happy paths

```go
func TestCheckAccess(t *testing.T) {
    tests := []struct {
        name    string
        userID  int64
        model   string
        perm    Permission
        wantErr bool
    }{
        {"admin has access", 1, "res.partner", PermRead, false},
        {"guest denied", 0, "res.partner", PermWrite, true},
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            err := service.CheckAccess(ctx, tt.userID, tt.model, tt.perm)
            if (err != nil) != tt.wantErr {
                t.Errorf("CheckAccess() error = %v, wantErr %v", err, tt.wantErr)
            }
        })
    }
}
```

## Module Development

See [docs/development/MODULE_DEVELOPMENT.md](docs/development/MODULE_DEVELOPMENT.md) for a comprehensive guide on:

- Creating new modules
- Defining models and fields
- Creating views (list, form, calendar)
- Setting up security (access rights, record rules)
- Using hooks (pre/post install, upgrade)
- Testing modules

## API Development

See [docs/api/API_REFERENCE.md](docs/api/API_REFERENCE.md) for:

- REST API endpoints
- JSON-RPC methods
- Authentication
- Error handling

## Reporting Issues

When reporting bugs, please include:

1. **Summary** - Brief description of the issue
2. **Steps to reproduce** - How to trigger the bug
3. **Expected behavior** - What should happen
4. **Actual behavior** - What actually happens
5. **Environment** - OS, Go version, Node version, browser
6. **Logs** - Relevant error messages or stack traces

## Feature Requests

For new features, please describe:

1. **Use case** - What problem does this solve?
2. **Proposed solution** - How should it work?
3. **Alternatives** - Other approaches considered
4. **Impact** - Who benefits from this?

## Code of Conduct

- Be respectful and inclusive
- Focus on constructive feedback
- Help others learn and grow
- Keep discussions technical and professional

## Questions?

- Open a GitHub issue for bugs or features
- Check existing documentation in `docs/`
- Review similar code in the codebase

Thank you for contributing!
