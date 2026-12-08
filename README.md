# godo

godo is a **modern business suite written in Go**: a fully open, single-binary-targeted suite for public bodies, NGOs and cooperatives. Cooperative and membership management is the flagship; contacts, CRM, sales, inventory, invoicing, project and mail/discuss are built to serve those organisations, on one shared contact, product and organisation model.

**Status: pre-release.** godo is under active development and is **not production-ready**. There are no versioned releases, a number of P0 security gaps are open (unauthenticated translation API, default logins, and others), and the cooperative flagship is today a data-entry register rather than a full cooperative system. See the [completeness review](docs/completeness/REPORT.md) and the [current gaps in the product scope](docs/PRODUCT_SCOPE.md#current-gaps).

## Direction

- [docs/PRODUCT_SCOPE.md](docs/PRODUCT_SCOPE.md): what godo is, who it is for, what is in and out of scope, and what "done" means.
- [docs/research/MARKET_ALTERNATIVES.md](docs/research/MARKET_ALTERNATIVES.md): the alternatives users would otherwise pick, and the evidence.
- [docs/completeness/REPORT.md](docs/completeness/REPORT.md): the dated, measured state of the project.

Targets (not yet met): ship as one Go executable plus PostgreSQL; a fully open licence with no enterprise tier; typed Go modules with safe, bundled upgrades. Today migrations and module data are read from disk at runtime and the web client runs as a separate process.

## Tech stack

- Backend: Go (version in `backend/go.mod`) with Gin
- Frontend: React 18, TypeScript, Material-UI, Vite
- Database: PostgreSQL 15; cache: Redis 7
- Tests: Go testing, Vitest, Playwright (E2E)

## Project structure

```
.
├── backend/          # Go server (cmd/server, cmd/godo), internal packages, core migrations, modules/
├── frontend/         # React web client (src/, e2e/)
├── docs/             # Product scope, architecture, API, completeness review
└── docker-compose.yml
```

## Quick start (development only)

```bash
docker compose up -d
```

| Service | URL / port |
|---------|-----------|
| Web client | http://localhost:4000 |
| Backend API | http://localhost:8081 (health: `/health`, API: `/api/v1`) |
| PostgreSQL | localhost:5434 (user, password and database `godo`) |
| Redis | localhost:6380 |

**Warning:** the compose stack runs in development mode (`GODO_DEV=1`) with `admin`/`admin` and `test`/`test` logins and publishes ports on 127.0.0.1 only; never expose it. For a real deployment see [Production first run](docs/GETTING_STARTED.md#production-first-run). See [QUICK_START.md](QUICK_START.md) and [docs/GETTING_STARTED.md](docs/GETTING_STARTED.md).

## Development

- Backend: `cd backend && go build ./... && go test ./...` (`make fmt`, `make lint`)
- Frontend: `cd frontend && npm install && npm run dev`; `npm test`, `npm run lint`, `npm run build`, `npm run test:e2e`

See [CONTRIBUTING.md](CONTRIBUTING.md). Report vulnerabilities privately as described in [SECURITY.md](SECURITY.md).

## License

MIT, see [LICENSE](LICENSE). The long-term licence is not yet decided (see the product scope).
