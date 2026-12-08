# Quick Start

godo is pre-release and for development use only. See [docs/PRODUCT_SCOPE.md](docs/PRODUCT_SCOPE.md) for what it is.

## Prerequisites

- Go (version in `backend/go.mod`)
- Node.js 18+ and npm
- Docker and Docker Compose (for PostgreSQL and Redis)

## Option 1: everything in Docker

```bash
docker compose up -d
docker compose logs -f backend
```

- Web client: http://localhost:4000
- Backend API: http://localhost:8081 (`/health`, `/api/v1`)
- PostgreSQL: localhost:5434, user `godo`, password `godo`, database `godo`
- Redis: localhost:6380

Rebuild the backend after changes: `docker compose build backend && docker compose restart backend`.

## Option 2: databases in Docker, server and client on the host

```bash
docker compose up -d postgres redis
```

Backend (the server applies pending migrations at startup, so run it from `backend/`):

```bash
cd backend
export DB_HOST=localhost DB_PORT=5434 DB_USER=godo DB_PASSWORD=godo DB_NAME=godo
export REDIS_HOST=localhost REDIS_PORT=6380 GODO_DEV=1
go run ./cmd/server          # listens on :8080 unless SERVER_PORT is set
```

Frontend, in a second terminal:

```bash
cd frontend
npm install
VITE_PROXY_TARGET=http://localhost:8080 npm run dev   # serves on :4000
```

`./start.sh` sets the same variables and starts both; check the ports it prints against the above.

## Verify

```bash
curl http://localhost:8081/health     # Docker backend
curl http://localhost:8080/health     # host backend
```

Then open http://localhost:4000. This stack runs in development mode: the seeded logins `admin`/`admin` and `test`/`test` exist only there. Never run godo this way on a reachable network; for production see [Production first run](docs/GETTING_STARTED.md#production-first-run).

## Troubleshooting

- Backend will not start: check `docker compose ps` for healthy `postgres` and `redis`, and that the `DB_*` variables match the ports above.
- Port in use: backend 8081 (Docker) or 8080 (host), web client 4000, PostgreSQL 5434, Redis 6380.
- Logs: `docker compose logs -f backend`.
