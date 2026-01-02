# 🧪 Testing Guide

## Prerequisites

1. **Database running**: `docker-compose up -d postgres redis`
2. **Backend running**: `cd backend && go run ./cmd/server`
3. **Frontend running**: `cd frontend && npm run dev`

## Default Credentials

- **Login**: `admin`
- **Password**: `admin`

The admin user is automatically created on first backend startup.

---

## Manual Testing

### 1. Backend API Tests

#### Health Check
```bash
curl http://localhost:8080/health
```

#### API Info
```bash
curl http://localhost:8080/api/v1/
```

#### Create User
```bash
curl -X POST http://localhost:8080/api/v1/res.users \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Test User",
    "login": "testuser",
    "password": "test123",
    "email": "test@example.com",
    "active": true
  }'
```

#### Login
```bash
curl -X POST http://localhost:8080/auth/login \
  -H "Content-Type: application/json" \
  -d '{
    "login": "admin",
    "password": "admin"
  }'
```

Save the token from the response.

#### List Users (with token)
```bash
TOKEN="your-token-here"
curl http://localhost:8080/api/v1/res.users \
  -H "Authorization: Bearer $TOKEN"
```

#### Read User
```bash
curl http://localhost:8080/api/v1/res.users/1 \
  -H "Authorization: Bearer $TOKEN"
```

#### Update User
```bash
curl -X PUT http://localhost:8080/api/v1/res.users/1 \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{
    "name": "Updated Name",
    "email": "updated@example.com"
  }'
```

#### Search Users
```bash
curl -X POST http://localhost:8080/api/v1/res.users/search_read \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{
    "domain": [["name", "ilike", "%admin%"]],
    "fields": ["id", "name", "login", "email"],
    "limit": 10
  }'
```

#### Delete User
```bash
curl -X DELETE http://localhost:8080/api/v1/res.users/2 \
  -H "Authorization: Bearer $TOKEN"
```

---

### 2. Frontend Tests

1. **Open**: http://localhost:5173
2. **Login Page**:
   - Should show login form
   - Enter: `admin` / `admin`
   - Click "Sign In"
   - Should redirect to home page

3. **Home Page**:
   - Should show welcome message with user name
   - Should display user list
   - Click "Refresh Users" to reload
   - Click user menu (top right) → Logout
   - Should redirect to login page

4. **Protected Routes**:
   - Try accessing `/` without login → should redirect to `/login`
   - After login, should access home page

---

### 3. CORS Tests

The frontend should be able to make API calls without CORS errors.

**Test in browser console**:
```javascript
fetch('http://localhost:8080/api/v1/res.users', {
  headers: {
    'Authorization': 'Bearer YOUR_TOKEN'
  }
})
.then(r => r.json())
.then(console.log)
```

---

## Expected Behaviors

### ✅ Success Cases

1. **Login**: Returns token and user data
2. **API Calls**: Return data with 200 status
3. **Protected Routes**: Accessible with valid token
4. **Error Handling**: Shows user-friendly error messages

### ❌ Error Cases

1. **Invalid Login**: Returns 401 with error message
2. **Invalid Token**: Returns 401
3. **Missing Fields**: Returns 400 with validation error
4. **Not Found**: Returns 404
5. **Network Error**: Shows connection error message

---

## Troubleshooting

### Backend not starting
- Check database is running: `docker-compose ps`
- Check database connection in `backend/config.yaml`
- Check port 8080 is not in use

### Frontend not connecting
- Check CORS configuration in backend
- Check API base URL in frontend
- Check backend is running on port 8080
- Check browser console for errors

### Authentication failing
- Check token is being stored in localStorage
- Check token is included in Authorization header
- Check token hasn't expired (24 hours)
- Try logging in again

### Database errors
- Check migrations are applied
- Check database connection
- Check table exists: `psql -d odoo_core -c "\dt"`

---

## Next Steps

1. ✅ Manual testing complete
2. ⏳ Add automated tests
3. ⏳ Add integration tests
4. ⏳ Add E2E tests
5. ⏳ Performance testing

---

**Ready for testing!** 🚀

