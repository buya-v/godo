#!/bin/bash

# Test partner update to capture exact error

echo "🔐 Step 1: Login as admin..."
LOGIN_RESPONSE=$(curl -s -X POST http://localhost:8080/auth/login \
  -H "Content-Type: application/json" \
  -d '{"login": "admin", "password": "admin"}')

echo "Login response: $LOGIN_RESPONSE"

TOKEN=$(echo "$LOGIN_RESPONSE" | python3 -c "import sys, json; data=json.load(sys.stdin); print(data.get('token', ''))" 2>/dev/null)

if [ -z "$TOKEN" ] || [ "$TOKEN" == "null" ]; then
  echo "❌ Failed to get token. Response: $LOGIN_RESPONSE"
  exit 1
fi

echo "✅ Token obtained (length: ${#TOKEN})"
echo ""

echo "📝 Step 2: Update partner with ID 1..."
UPDATE_RESPONSE=$(curl -s -X PUT http://localhost:8080/api/v1/res.partner/1 \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{
    "name": "Test Partner Updated",
    "email": "updated@example.com",
    "active": 1,
    "is_company": 0
  }')

echo "Update response: $UPDATE_RESPONSE"
echo ""

echo "📋 Step 3: Checking backend logs..."
echo ""

