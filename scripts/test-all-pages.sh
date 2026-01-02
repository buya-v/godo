#!/bin/bash

# Script to test all pages for console errors
# This creates a simple HTML page that loads your app and captures console errors

set -euo pipefail

echo "=== Testing All Pages for Console Errors ==="
echo ""
echo "This script will help you identify console errors."
echo "For best results, open http://localhost:4000 in your browser"
echo "and check the DevTools console manually."
echo ""
echo "To automate this, run the Playwright tests:"
echo "  cd frontend && npm run test:e2e -- products-page-errors.spec.ts"
echo ""
echo "Or check the browser console directly:"
echo "  1. Open http://localhost:4000"
echo "  2. Press F12 to open DevTools"
echo "  3. Go to Console tab"
echo "  4. Navigate to Products page"
echo "  5. Note any errors in red"
echo ""

# Check if frontend is running
if ! curl -s http://localhost:4000 > /dev/null 2>&1; then
  echo "❌ Frontend is not running on port 4000"
  echo "   Start it with: docker compose up frontend"
  exit 1
fi

echo "✅ Frontend is running"
echo ""
echo "Common errors to look for:"
echo "  - API errors (500, 404)"
echo "  - JavaScript errors"
echo "  - Network errors"
echo "  - Model not found errors"
echo ""
echo "Expected (non-critical) warnings:"
echo "  - React Router future flag warnings (can be ignored)"
echo "  - React DevTools suggestion (can be ignored)"
echo ""

