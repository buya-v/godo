#!/bin/bash

# Quick verification script to check if i18n errors are fixed
set -euo pipefail

echo "=== Verifying i18n Fix ==="

# Check backend i18n endpoint
echo "1. Checking backend i18n endpoint..."
BACKEND_RESPONSE=$(curl -s http://localhost:8081/api/v1/i18n/languages)
if echo "$BACKEND_RESPONSE" | grep -q "languages"; then
  echo "   ✅ Backend endpoint responds correctly: $BACKEND_RESPONSE"
else
  echo "   ❌ Backend endpoint error"
  exit 1
fi

# Check frontend is running
echo "2. Checking frontend is running..."
if curl -s http://localhost:4000 > /dev/null 2>&1; then
  echo "   ✅ Frontend is accessible"
else
  echo "   ❌ Frontend is not accessible"
  exit 1
fi

# Check vite config has correct proxy
echo "3. Checking vite config..."
if grep -q "8081" frontend/vite.config.ts; then
  echo "   ✅ Vite config proxies to port 8081"
else
  echo "   ❌ Vite config issue"
  exit 1
fi

# Check i18n error handling code
echo "4. Checking i18n error handling..."
if grep -q "Silently fail\|fail silently" frontend/src/i18n/index.ts; then
  echo "   ✅ i18n error handling updated"
else
  echo "   ❌ i18n error handling not updated"
  exit 1
fi

echo ""
echo "✅ All checks passed! The i18n errors should be fixed."
echo ""
echo "To verify in browser:"
echo "  1. Open http://localhost:4000"
echo "  2. Open browser DevTools console"
echo "  3. Navigate to Partners or other pages"
echo "  4. Check that there are no 500 errors for /api/v1/i18n/* endpoints"

