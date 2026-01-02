#!/bin/bash

# Quick script to check console errors by inspecting the actual browser
# This uses curl to check API endpoints and logs to identify issues

echo "=== Quick Console Error Check ==="
echo ""

echo "1. Checking backend i18n endpoints..."
curl -s http://localhost:8081/api/v1/i18n/languages | jq . 2>/dev/null || echo "   Response: $(curl -s http://localhost:8081/api/v1/i18n/languages)"
echo ""

echo "2. Checking frontend proxy to i18n..."
curl -s http://localhost:4000/api/v1/i18n/languages | jq . 2>/dev/null || echo "   Response: $(curl -s http://localhost:4000/api/v1/i18n/languages)"
echo ""

echo "3. Checking backend logs for errors..."
docker compose logs backend --tail 50 | grep -i "error\|warn" | tail -10
echo ""

echo "4. Checking frontend logs for errors..."
docker compose logs frontend --tail 50 | grep -i "error\|warn\|proxy" | tail -10
echo ""

echo "=== Summary ==="
echo "If you see 500 errors or connection errors above, those are the issues."
echo "To see actual browser console errors, open http://localhost:4000 in your browser"
echo "and check the DevTools console."

