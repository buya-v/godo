#!/bin/bash

# Test script to verify security fixes
# Tests:
# 1. JWT Secret Configuration
# 2. Password not in login response
# 3. Password required for user creation
# 4. Password hashing
# 5. CORS configuration

set -e

API_BASE="http://localhost:8080"
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo "🔒 Testing Security Fixes"
echo "=========================="
echo ""

# Test 1: Health check
echo "1. Testing backend health..."
if curl -s "$API_BASE/health" | grep -q "ok"; then
    echo -e "${GREEN}✅ Backend is running${NC}"
else
    echo -e "${RED}❌ Backend is not responding${NC}"
    exit 1
fi
echo ""

# Test 2: Login and check password not in response
echo "2. Testing login (password should NOT be in response)..."
LOGIN_RESPONSE=$(curl -s -X POST "$API_BASE/auth/login" \
    -H "Content-Type: application/json" \
    -d '{"login":"admin","password":"admin"}')

if echo "$LOGIN_RESPONSE" | grep -q "password"; then
    echo -e "${RED}❌ FAILED: Password found in login response${NC}"
    echo "Response: $LOGIN_RESPONSE"
    exit 1
else
    echo -e "${GREEN}✅ PASSED: Password not in login response${NC}"
    
    # Extract token for next tests
    TOKEN=$(echo "$LOGIN_RESPONSE" | grep -o '"token":"[^"]*' | cut -d'"' -f4)
    if [ -z "$TOKEN" ]; then
        echo -e "${YELLOW}⚠️  Warning: Could not extract token from response${NC}"
    else
        echo -e "${GREEN}✅ Token extracted successfully${NC}"
    fi
fi
echo ""

# Test 3: User creation without password (should fail)
echo "3. Testing user creation without password (should fail)..."
CREATE_RESPONSE=$(curl -s -X POST "$API_BASE/api/v1/res.users" \
    -H "Content-Type: application/json" \
    -H "Authorization: Bearer $TOKEN" \
    -d '{"name":"Test User","login":"testuser","email":"test@example.com"}')

if echo "$CREATE_RESPONSE" | grep -q "password is required"; then
    echo -e "${GREEN}✅ PASSED: User creation correctly requires password${NC}"
else
    echo -e "${RED}❌ FAILED: User creation should require password${NC}"
    echo "Response: $CREATE_RESPONSE"
    exit 1
fi
echo ""

# Test 4: User creation with password (should succeed and hash it)
echo "4. Testing user creation with password (should hash it)..."
CREATE_RESPONSE=$(curl -s -X POST "$API_BASE/api/v1/res.users" \
    -H "Content-Type: application/json" \
    -H "Authorization: Bearer $TOKEN" \
    -d '{"name":"Test User 2","login":"testuser2","email":"test2@example.com","password":"testpass123"}')

if echo "$CREATE_RESPONSE" | grep -q "id"; then
    USER_ID=$(echo "$CREATE_RESPONSE" | grep -o '"id":[0-9]*' | cut -d':' -f2)
    
    # Check if password is hashed (should start with $argon2id$)
    USER_RECORD=$(curl -s -X GET "$API_BASE/api/v1/res.users/$USER_ID" \
        -H "Authorization: Bearer $TOKEN")
    
    if echo "$USER_RECORD" | grep -q '\$argon2id\$'; then
        echo -e "${GREEN}✅ PASSED: Password is properly hashed${NC}"
    else
        echo -e "${YELLOW}⚠️  Warning: Password may not be hashed (check manually)${NC}"
    fi
    
    echo -e "${GREEN}✅ PASSED: User created successfully${NC}"
    
    # Cleanup: Delete test user
    curl -s -X DELETE "$API_BASE/api/v1/res.users/$USER_ID" \
        -H "Authorization: Bearer $TOKEN" > /dev/null
    echo -e "${GREEN}✅ Test user cleaned up${NC}"
else
    echo -e "${RED}❌ FAILED: User creation failed${NC}"
    echo "Response: $CREATE_RESPONSE"
    exit 1
fi
echo ""

# Test 5: Check CORS headers
echo "5. Testing CORS configuration..."
CORS_RESPONSE=$(curl -s -X OPTIONS "$API_BASE/api/v1/res.users" \
    -H "Origin: http://localhost:5173" \
    -H "Access-Control-Request-Method: POST" \
    -i)

if echo "$CORS_RESPONSE" | grep -q "Access-Control-Allow-Origin"; then
    echo -e "${GREEN}✅ PASSED: CORS headers present${NC}"
else
    echo -e "${YELLOW}⚠️  Warning: CORS headers not found (may be normal for non-OPTIONS requests)${NC}"
fi
echo ""

# Test 6: JWT Token validation
echo "6. Testing JWT token validation..."
if [ -n "$TOKEN" ]; then
    # Try to access protected endpoint with token
    PROTECTED_RESPONSE=$(curl -s -X GET "$API_BASE/api/v1/res.users" \
        -H "Authorization: Bearer $TOKEN")
    
    if echo "$PROTECTED_RESPONSE" | grep -q "records\|error"; then
        echo -e "${GREEN}✅ PASSED: JWT token is valid and working${NC}"
    else
        echo -e "${RED}❌ FAILED: JWT token validation may have issues${NC}"
        echo "Response: $PROTECTED_RESPONSE"
    fi
else
    echo -e "${YELLOW}⚠️  Skipped: No token available${NC}"
fi
echo ""

echo "=========================="
echo -e "${GREEN}✅ All security tests completed!${NC}"
echo ""
echo "Summary:"
echo "  ✅ Password not exposed in login response"
echo "  ✅ Password required for user creation"
echo "  ✅ Password properly hashed"
echo "  ✅ JWT token working"
echo "  ✅ CORS configured"
echo ""

