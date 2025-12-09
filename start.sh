#!/bin/bash

# godo Startup Script

set -e

echo "🚀 Starting godo..."
echo ""

# Colors
GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Check if Docker is running
if ! docker info > /dev/null 2>&1; then
    echo -e "${YELLOW}⚠️  Docker is not running. Starting services without Docker...${NC}"
    USE_DOCKER=false
else
    USE_DOCKER=true
fi

# Start database and Redis if using Docker
if [ "$USE_DOCKER" = true ]; then
    echo -e "${BLUE}📦 Starting Docker services (PostgreSQL & Redis)...${NC}"
    docker-compose up -d postgres redis
    
    echo -e "${GREEN}✅ Waiting for services to be ready...${NC}"
    sleep 5
    
    # Check if services are ready
    until docker-compose exec -T postgres pg_isready -U odoo > /dev/null 2>&1; do
        echo "Waiting for PostgreSQL..."
        sleep 2
    done
    
    echo -e "${GREEN}✅ PostgreSQL is ready${NC}"
    
    until docker-compose exec -T redis redis-cli ping > /dev/null 2>&1; do
        echo "Waiting for Redis..."
        sleep 2
    done
    
    echo -e "${GREEN}✅ Redis is ready${NC}"
fi

# Setup backend
echo ""
echo -e "${BLUE}🔧 Setting up backend...${NC}"
cd backend

# Install Go dependencies
if [ ! -f "go.sum" ] || [ "go.mod" -nt "go.sum" ]; then
    echo "Installing Go dependencies..."
    go mod tidy
fi

# Copy config if it doesn't exist
if [ ! -f "config.yaml" ]; then
    echo "Creating config.yaml from example..."
    cp config.yaml.example config.yaml
    echo -e "${YELLOW}⚠️  Please update config.yaml with your database credentials${NC}"
fi

# Run migrations
echo "Running database migrations..."
# TODO: Add migration command when migrate tool is installed
# migrate -path ./migrations -database "postgres://odoo:odoo@localhost:5432/odoo?sslmode=disable" up

cd ..

# Setup frontend
echo ""
echo -e "${BLUE}🔧 Setting up frontend...${NC}"
cd frontend

# Install npm dependencies if node_modules doesn't exist
if [ ! -d "node_modules" ]; then
    echo "Installing npm dependencies..."
    npm install
fi

# Create .env file if it doesn't exist
if [ ! -f ".env" ]; then
    echo "Creating .env file..."
    echo "VITE_API_BASE_URL=http://localhost:8080/api/v1" > .env
fi

cd ..

# Start services
echo ""
echo -e "${GREEN}🎯 Starting services...${NC}"
echo ""

# Start backend in background
echo -e "${BLUE}Starting backend server on http://localhost:8080${NC}"
cd backend
go run ./cmd/server &
BACKEND_PID=$!
cd ..

# Wait a bit for backend to start
sleep 3

# Start frontend
echo -e "${BLUE}Starting frontend dev server on http://localhost:3000${NC}"
cd frontend
npm run dev &
FRONTEND_PID=$!
cd ..

echo ""
echo -e "${GREEN}✅ Platform is starting!${NC}"
echo ""
echo "📍 Backend API: http://localhost:8080"
echo "📍 Frontend: http://localhost:3000"
echo "📍 Health Check: http://localhost:8080/health"
echo ""
echo "Press Ctrl+C to stop all services"

# Wait for user interrupt
trap "echo ''; echo 'Stopping services...'; kill $BACKEND_PID $FRONTEND_PID 2>/dev/null; docker-compose down 2>/dev/null; exit" INT TERM

wait

