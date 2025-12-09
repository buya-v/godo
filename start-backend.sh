#!/bin/bash

# Start Backend Only

set -e

echo "🚀 Starting godo Backend..."

cd backend

# Install dependencies
if [ ! -f "go.sum" ]; then
    echo "Installing Go dependencies..."
    go mod tidy
fi

# Copy config if needed
if [ ! -f "config.yaml" ]; then
    cp config.yaml.example config.yaml
    echo "⚠️  Created config.yaml - please update with your settings"
fi

# Start server
echo "Starting server on http://localhost:8080"
go run ./cmd/server

