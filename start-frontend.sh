#!/bin/bash

# Start Frontend Only

set -e

echo "🚀 Starting godo Frontend..."

cd frontend

# Install dependencies if needed
if [ ! -d "node_modules" ]; then
    echo "Installing npm dependencies..."
    npm install
fi

# Create .env if needed
if [ ! -f ".env" ]; then
    echo "VITE_API_BASE_URL=http://localhost:8080/api/v1" > .env
fi

# Start dev server
echo "Starting dev server on http://localhost:3000"
npm run dev

