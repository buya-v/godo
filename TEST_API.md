# 🧪 Testing the API

## Prerequisites

1. **Database running**: `docker-compose up -d postgres`
2. **Backend running**: `cd backend && go run ./cmd/server`
3. **Tables exist**: The migration should have created `res_users`, `ir_model`, etc.

## Test Endpoints

### 1. Health Check
```bash
curl http://localhost:8080/health
```

### 2. API Info
```bash
curl http://localhost:8080/api/v1/
```

### 3. List Records (res.users)
```bash
curl http://localhost:8080/api/v1/res.users
```

### 4. Create a User
```bash
curl -X POST http://localhost:8080/api/v1/res.users \
  -H "Content-Type: application/json" \
  -d '{
    "name": "John Doe",
    "login": "john",
    "email": "john@example.com",
    "active": true
  }'
```

### 5. Read a User
```bash
curl http://localhost:8080/api/v1/res.users/1
```

### 6. Update a User
```bash
curl -X PUT http://localhost:8080/api/v1/res.users/1 \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Jane Doe",
    "email": "jane@example.com"
  }'
```

### 7. Delete a User
```bash
curl -X DELETE http://localhost:8080/api/v1/res.users/1
```

### 8. Search and Read
```bash
curl -X POST http://localhost:8080/api/v1/res.users/search_read \
  -H "Content-Type: application/json" \
  -d '{
    "domain": [["name", "ilike", "%john%"]],
    "fields": ["id", "name", "email"],
    "limit": 10
  }'
```

### 9. List with Query Parameters
```bash
# With limit
curl "http://localhost:8080/api/v1/res.users?limit=5"

# With filter
curl "http://localhost:8080/api/v1/res.users?active=true"

# With order
curl "http://localhost:8080/api/v1/res.users?order=name%20ASC"
```

## Expected Responses

### Create (201)
```json
{
  "model": "res.users",
  "id": 1,
  "record": {
    "id": 1,
    "name": "John Doe",
    "login": "john",
    "email": "john@example.com",
    "active": true,
    "created_at": "2025-12-09T10:00:00Z",
    "updated_at": "2025-12-09T10:00:00Z"
  }
}
```

### Read (200)
```json
{
  "model": "res.users",
  "id": 1,
  "record": {
    "id": 1,
    "name": "John Doe",
    ...
  }
}
```

### List (200)
```json
{
  "model": "res.users",
  "count": 2,
  "records": [
    {"id": 1, "name": "John Doe", ...},
    {"id": 2, "name": "Jane Doe", ...}
  ]
}
```

### Error (400/404/500)
```json
{
  "error": "Error message here"
}
```

## Troubleshooting

### "Model not found"
- Check if model is registered in registry
- Verify model name matches exactly (case-sensitive)

### "Table does not exist"
- Run migrations: Check if `res_users` table exists
- Verify database connection

### "Invalid JSON"
- Check Content-Type header: `Content-Type: application/json`
- Verify JSON syntax

### "Validation failed"
- Check required fields
- Verify field types match model definition

---

**Ready to test!** 🚀

