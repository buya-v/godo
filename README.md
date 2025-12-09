# godo

A complete business suite platform built with Go backend, React frontend, and PostgreSQL database.

## Project Structure

```
.
├── backend/          # Go backend application
│   ├── cmd/         # Application entry points
│   ├── internal/     # Internal packages
│   ├── migrations/   # Database migrations
│   └── config.yaml  # Configuration file
├── frontend/        # React frontend application
│   └── src/        # Source code
└── docker-compose.yml  # Docker setup
```

## Quick Start

### Prerequisites

- Go 1.21+
- Node.js 18+
- PostgreSQL 15+
- Docker & Docker Compose (optional)

### Using Docker Compose

```bash
# Start all services
docker-compose up -d

# View logs
docker-compose logs -f

# Stop services
docker-compose down
```

### Manual Setup

#### Backend

```bash
cd backend

# Install dependencies
go mod download

# Copy config
cp config.yaml.example config.yaml

# Run migrations
make migrate-up

# Run server
make run
```

#### Frontend

```bash
cd frontend

# Install dependencies
npm install

# Start development server
npm run dev
```

## Development

### Backend

- Run tests: `make test`
- Run with coverage: `make test-coverage`
- Lint code: `make lint`
- Format code: `make fmt`

### Frontend

- Run tests: `npm test`
- Lint code: `npm run lint`
- Build: `npm run build`

## API Endpoints

- Health check: `GET /health`
- API base: `GET /api/v1/`

## License

MIT
