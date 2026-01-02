# 🚀 Starting the Platform

## Quick Start (Recommended)

### Step 1: Start Database & Redis

```bash
docker-compose up -d postgres redis
```

Wait a few seconds for services to start, then verify:
```bash
docker-compose ps
```

### Step 2: Start Backend

Open a terminal and run:

```bash
cd backend

# Install Go dependencies (first time only)
go mod tidy

# Copy config if needed
cp config.yaml.example config.yaml

# Start the server
go run ./cmd/server
```

You should see:
```
Starting godo
Database connection pool created
Server starting on 0.0.0.0:8080
```

### Step 3: Start Frontend

Open a **new terminal** and run:

```bash
cd frontend

# Install dependencies (first time only)
npm install

# Create .env file
echo "VITE_API_BASE_URL=http://localhost:8080/api/v1" > .env

# Start dev server
npm run dev
```

You should see:
```
VITE v5.x.x  ready in xxx ms

➜  Local:   http://localhost:3000/
```

## Verify It's Working

1. **Backend Health Check:**
   ```bash
   curl http://localhost:8080/health
   ```
   Should return: `{"status":"ok","timestamp":...}`

2. **Frontend:**
   Open browser: `http://localhost:3000`

3. **API Test:**
   ```bash
   curl http://localhost:8080/api/v1/
   ```

## Alternative: Use Startup Scripts

### Start Everything at Once

```bash
./start.sh
```

This will:
- Start Docker services
- Setup backend
- Setup frontend
- Start both servers

Press `Ctrl+C` to stop everything.

### Start Backend Only

```bash
./start-backend.sh
```

### Start Frontend Only

```bash
./start-frontend.sh
```

## Troubleshooting

### "Port already in use"
- Backend (8080): `lsof -ti:8080 | xargs kill -9`
- Frontend (3000): `lsof -ti:3000 | xargs kill -9`

### "Database connection failed"
- Check if PostgreSQL is running: `docker-compose ps`
- Verify credentials in `backend/config.yaml`
- Check logs: `docker-compose logs postgres`

### "Go module errors"
```bash
cd backend
go mod tidy
go mod download
```

### "npm install fails"
```bash
cd frontend
rm -rf node_modules package-lock.json
npm install
```

## Next Steps

Once both servers are running:

1. ✅ Backend API: http://localhost:8080
2. ✅ Frontend UI: http://localhost:3000
3. ✅ Health Check: http://localhost:8080/health

You can now:
- Access the frontend interface
- Make API calls
- Start developing business modules!

---

**Note**: On first run, dependency installation may take a few minutes.

