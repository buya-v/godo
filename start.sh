#!/bin/bash

# GODO Startup Script
# Sets environment variables and starts backend and frontend

echo "🚀 Starting GODO..."

# Kill existing processes
echo "Stopping existing processes..."
pkill -f "go run cmd/server/main.go" 2>/dev/null
pkill -f "npm run dev" 2>/dev/null
lsof -ti:8080 | xargs kill -9 2>/dev/null
lsof -ti:3000 | xargs kill -9 2>/dev/null

# Set environment variables (matching docker-compose port mapping)
export DB_HOST=localhost
export DB_PORT=5434
export DB_USER=godo
export DB_PASSWORD=godo
export DB_NAME=godo
export REDIS_HOST=localhost
export REDIS_PORT=6380
export GODO_DEV=1

# Start backend
echo "Starting backend server..."
cd backend
go run cmd/server/main.go > /tmp/godo-backend.log 2>&1 &
BACKEND_PID=$!
cd ..

# Wait for backend to start
sleep 3

# Check if backend is running
if curl -s http://localhost:8080/health > /dev/null 2>&1; then
    echo "✅ Backend started successfully (PID: $BACKEND_PID)"
else
    echo "❌ Backend failed to start. Check logs:"
    tail -20 /tmp/godo-backend.log
    exit 1
fi

# Start frontend
echo "Starting frontend server..."
cd frontend
npm run dev > /tmp/godo-frontend.log 2>&1 &
FRONTEND_PID=$!
cd ..

echo ""
echo "✅ GODO is running!"
echo "   Backend:  http://localhost:8080"
echo "   Frontend: http://localhost:4000"
echo ""
echo "Logs:"
echo "   Backend:  tail -f /tmp/godo-backend.log"
echo "   Frontend: tail -f /tmp/godo-frontend.log"
echo ""
echo "PIDs: Backend=$BACKEND_PID Frontend=$FRONTEND_PID"
