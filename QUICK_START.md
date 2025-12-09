# Quick Start Guide

## Prerequisites

- Go 1.21+ installed
- Node.js 18+ and npm installed
- Docker & Docker Compose (optional, for database)
- PostgreSQL 15+ (if not using Docker)

## Option 1: Quick Start with Docker (Recommended)

### 1. Start Database & Redis

```bash
docker-compose up -d postgres redis
```

### 2. Setup Backend

```bash
cd backend

# Install Go dependencies
go mod tidy

# Copy config
cp config.yaml.example config.yaml

# Start server
go run ./cmd/server
```

The backend will start on `http://localhost:8080`

### 3. Setup Frontend (in a new terminal)

```bash
cd frontend

# Install dependencies
npm install

# Create .env file
echo "VITE_API_BASE_URL=http://localhost:8080/api/v1" > .env

# Start dev server
npm run dev
```

The frontend will start on `http://localhost:3000`

## Option 2: Use Startup Scripts

### Start Everything

```bash
chmod +x start.sh
./start.sh
```

### Start Backend Only

```bash
chmod +x start-backend.sh
./start-backend.sh
```

### Start Frontend Only

```bash
chmod +x start-frontend.sh
./start-frontend.sh
```

## Option 3: Manual Setup

### Backend Setup

1. **Install Go dependencies:**
   ```bash
   cd backend
   go mod tidy
   ```

2. **Configure database:**
   ```bash
   cp config.yaml.example config.yaml
   # Edit config.yaml with your database settings
   ```

3. **Run migrations:**
   ```bash
   # Install migrate tool first: go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
   migrate -path ./migrations -database "postgres://odoo:odoo@localhost:5432/odoo?sslmode=disable" up
   ```

4. **Start server:**
   ```bash
   go run ./cmd/server
   ```

### Frontend Setup

1. **Install dependencies:**
   ```bash
   cd frontend
   npm install
   ```

2. **Configure API URL:**
   ```bash
   echo "VITE_API_BASE_URL=http://localhost:8080/api/v1" > .env
   ```

3. **Start dev server:**
   ```bash
   npm run dev
   ```

## Verify Installation

1. **Check backend health:**
   ```bash
   curl http://localhost:8080/health
   ```
   Should return: `{"status":"ok","timestamp":...}`

2. **Check frontend:**
   Open browser to `http://localhost:3000`

## Troubleshooting

### Backend won't start

- Check if PostgreSQL is running
- Verify database credentials in `config.yaml`
- Check if port 8080 is available

### Frontend won't start

- Check if Node.js is installed: `node --version`
- Verify npm is installed: `npm --version`
- Check if port 3000 is available

### Database connection errors

- Ensure PostgreSQL is running
- Check database credentials
- Verify database exists: `createdb odoo` (if needed)

## Next Steps

1. Access the platform at `http://localhost:3000`
2. Check API documentation at `http://localhost:8080/api/v1`
3. Start developing business modules!

---

**Note**: The first run will take longer as dependencies are installed.

